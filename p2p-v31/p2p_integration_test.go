package p2p

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"bitcoin-core-v3/internal/core"
	"bitcoin-core-v3/internal/wallet"
)

// TestTwoIndependentNodesSynchronizeAndPropagateBlock exercises the V31
// handshake, initial chain sync, and subsequent block announcement over TCP.
func TestTwoIndependentNodesSynchronizeAndPropagateBlock(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	receivedTx := make(chan core.Transaction, 1)
	nodeA := New("node-a", core.NewGenesis(1), nil)
	nodeA.OnTransaction = func(tx core.Transaction) error { receivedTx <- tx; return nil }
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go nodeA.handle(conn)
		}
	}()

	nodeB := New("node-b", core.NewGenesis(1), nil)
	if err := nodeB.Sync(ln.Addr().String()); err != nil {
		t.Fatalf("node B initial sync failed: %v", err)
	}

	nodeB.Mu.Lock()
	_, err = nodeB.Chain.Mine("btc6a296345425b9f4f2d37b7124809986c01547ed7e40feb5c22e67a66d97f337d", nil)
	wantHeight := len(nodeB.Chain.Blocks) - 1
	wantHash := nodeB.Chain.Blocks[len(nodeB.Chain.Blocks)-1].Hash
	nodeB.Mu.Unlock()
	if err != nil {
		t.Fatalf("node B failed to mine integration block: %v", err)
	}

	nodeB.Broadcast()

	deadline := time.Now().Add(5 * time.Second)
	adopted := false
	for time.Now().Before(deadline) {
		nodeA.Mu.Lock()
		gotHeight := len(nodeA.Chain.Blocks) - 1
		gotHash := nodeA.Chain.Blocks[len(nodeA.Chain.Blocks)-1].Hash
		nodeA.Mu.Unlock()
		if gotHeight == wantHeight && gotHash == wantHash {
			adopted = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !adopted {
		nodeA.Mu.Lock()
		gotHeight := len(nodeA.Chain.Blocks) - 1
		gotHash := nodeA.Chain.Blocks[len(nodeA.Chain.Blocks)-1].Hash
		nodeA.Mu.Unlock()
		t.Fatalf("node A did not adopt node B block: got height=%d hash=%s; want height=%d hash=%s",
			gotHeight, gotHash, wantHeight, wantHash)
	}

	tx := core.Transaction{ID: "v31-two-node-integration-tx"}
	relay := nodeB.BroadcastTransaction(tx)
	if relay.TotalPeers != 1 || relay.AcceptedPeers != 1 || len(relay.FailedPeers) != 0 {
		t.Fatalf("sender did not receive durable peer acceptance acknowledgement: %+v", relay)
	}
	select {
	case got := <-receivedTx:
		if got.ID != tx.ID {
			t.Fatalf("node A received transaction %q, want %q", got.ID, tx.ID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("node A did not receive transaction broadcast from node B")
	}
}


// TestP2PRejectsEVMCommitmentUntilConsensusExecutionIsConfigured verifies
// that peer synchronization cannot bypass the canonical AddBlock fail-closed
// guard. This is deliberately a rejection test, not an EVM activation test.
func TestP2PRejectsEVMCommitmentUntilConsensusExecutionIsConfigured(t *testing.T) {
    local := New("local", core.NewGenesis(1), nil)
    remote := core.NewGenesis(1)

    remote.Mine("btc6a296345425b9f4f2d37b7124809986c01547ed7e40feb5c22e67a66d97f337d", nil)
    height := uint64(len(remote.Blocks) - 1)
    block := remote.Blocks[len(remote.Blocks)-1]
    block.EVM = &core.EVMBlockCommitment{
        Version: 1,
        StateRoot: "unverified-state-root",
        TransactionsRoot: "unverified-transactions-root",
        ReceiptsRoot: "unverified-receipts-root",
        LogsBloom: "unverified-bloom",
    }
    block.Hash = ""
    raw, err := json.Marshal(block)
    if err != nil {
        t.Fatal(err)
    }
    block.Hash = core.DoubleHash(raw)
    for !core.HasWork(block.Hash, remote.ExpectedDifficulty(height)) {
        block.Nonce++
        block.Hash = ""
        raw, err = json.Marshal(block)
        if err != nil {
            t.Fatal(err)
        }
        block.Hash = core.DoubleHash(raw)
    }
    remote.Blocks[len(remote.Blocks)-1] = block

    local.acceptChain(remote)
    if got := len(local.Chain.Blocks); got != 1 {
        t.Fatalf("peer chain with unvalidated EVM commitment was adopted: height=%d", got-1)
    }
    if got := local.Chain.Blocks[0].Hash; got != core.NewGenesis(1).Blocks[0].Hash {
        t.Fatalf("local canonical genesis changed after rejected peer chain: %s", got)
    }
}


// TestSignedUTXOTransferIsPersistedAndVisibleAsPendingAcrossTwoNodes exercises
// a real signed spend, receiver validation, durable mempool persistence,
// pending wallet history, and the pending-to-confirmed transition.
func TestSignedUTXOTransferIsPersistedAndVisibleAsPendingAcrossTwoNodes(t *testing.T) {
    sender, err := wallet.New()
    if err != nil { t.Fatal(err) }
    receiver, err := wallet.New()
    if err != nil { t.Fatal(err) }

    receiverChain := core.NewGenesis(1)
    if _, err := receiverChain.Mine(sender.Address, nil); err != nil { t.Fatal(err) }
    // Coinbase outputs require 100 confirmations before they can be spent.
    for i := 0; i < int(core.CoinbaseMaturity); i++ {
        if _, err := receiverChain.Mine(sender.Address, nil); err != nil { t.Fatalf("mine maturity block %d: %v", i+1, err) }
    }

    listener, err := net.Listen("tcp", "127.0.0.1:0")
    if err != nil { t.Fatal(err) }
    defer listener.Close()

    mempoolPath := filepath.Join(t.TempDir(), "mempool.json")
    var mempoolMu sync.Mutex
    pending := make(map[string]core.Transaction)
    receiverNode := New("receiver", receiverChain, nil)
    receiverNode.OnTransaction = func(tx core.Transaction) error {
        if err := receiverChain.ValidateTransaction(tx); err != nil { return err }
        mempoolMu.Lock()
        defer mempoolMu.Unlock()
        if _, exists := pending[tx.ID]; exists { return nil }
        spent := make(map[string]bool)
        for _, ptx := range pending {
            for _, in := range ptx.Inputs { spent[core.Key(in.Previous)] = true }
        }
        for _, in := range tx.Inputs {
            if spent[core.Key(in.Previous)] { return errors.New("input already reserved") }
        }
        pending[tx.ID] = tx
        data, err := json.Marshal(pending)
        if err != nil { delete(pending, tx.ID); return err }
        tmp := mempoolPath + ".tmp"
        if err := os.WriteFile(tmp, data, 0600); err != nil { delete(pending, tx.ID); return err }
        if err := os.Rename(tmp, mempoolPath); err != nil { delete(pending, tx.ID); return err }
        return nil
    }

    serverDone := make(chan struct{})
    go func() {
        defer close(serverDone)
        for {
            conn, acceptErr := listener.Accept()
            if acceptErr != nil { return }
            go receiverNode.handle(conn)
        }
    }()

    senderNode := New("sender", core.NewGenesis(1), nil)
    if err := senderNode.Sync(listener.Addr().String()); err != nil {
        t.Fatalf("sender failed to sync receiver chain: %v", err)
    }
    // Wallet.CreateTransaction accepts a UTXO slice and does not itself
    // filter coinbase maturity. Select only consensus-spendable inputs here.
    nextHeight := uint64(len(senderNode.Chain.Blocks))
    allUTXOs := senderNode.Chain.FindUTXOs(sender.Address)
    utxos := make([]core.UTXO, 0, len(allUTXOs))
    for _, u := range allUTXOs {
        if !u.Coinbase || (nextHeight >= u.Height && nextHeight-u.Height >= core.CoinbaseMaturity) {
            utxos = append(utxos, u)
        }
    }
    tx, err := sender.CreateTransaction(utxos, receiver.Address, core.Unit, 0)
    if err != nil { t.Fatalf("create signed transfer: %v", err) }

    relay := senderNode.BroadcastTransaction(tx)
    if relay.TotalPeers != 1 || relay.AcceptedPeers != 1 || len(relay.FailedPeers) != 0 {
        t.Fatalf("sender did not receive receiver's durable acceptance ACK: %+v", relay)
    }

    deadline := time.Now().Add(3 * time.Second)
    for time.Now().Before(deadline) {
        mempoolMu.Lock()
        _, ok := pending[tx.ID]
        mempoolMu.Unlock()
        if ok { break }
        time.Sleep(10 * time.Millisecond)
    }
    mempoolMu.Lock()
    _, accepted := pending[tx.ID]
    pendingSlice := make([]core.Transaction, 0, len(pending))
    for _, ptx := range pending { pendingSlice = append(pendingSlice, ptx) }
    mempoolMu.Unlock()
    if !accepted { t.Fatal("receiver did not persist transaction to mempool") }
    if _, err := os.Stat(mempoolPath); err != nil { t.Fatalf("mempool persistence file missing: %v", err) }

    // Simulate a process restart by loading the exact persisted mempool file
    // into a fresh in-memory map; the restored transaction must remain pending.
    persisted, err := os.ReadFile(mempoolPath)
    if err != nil { t.Fatalf("read persisted mempool after restart: %v", err) }
    restartedPending := make(map[string]core.Transaction)
    if err := json.Unmarshal(persisted, &restartedPending); err != nil {
        t.Fatalf("restore persisted mempool after restart: %v", err)
    }
    restoredTx, restored := restartedPending[tx.ID]
    if !restored { t.Fatal("accepted transaction was lost after mempool restart") }
    restoredHistory := receiverChain.WalletHistory(receiver.Address, []core.Transaction{restoredTx})
    if len(restoredHistory) != 1 || restoredHistory[0].Status != "pending" {
        t.Fatalf("restored transaction is not pending after restart: %+v", restoredHistory)
    }

    history := receiverChain.WalletHistory(receiver.Address, pendingSlice)
    if len(history) != 1 || history[0].Status != "pending" || history[0].ReceivedSatoshi != core.Unit {
        t.Fatalf("recipient pending history incorrect: %+v", history)
    }
    if got := receiverChain.Balance(receiver.Address); got != 0 {
        t.Fatalf("pending transfer changed confirmed balance before block inclusion: %d", got)
    }

    if _, err := receiverChain.Mine("btcminer", []core.Transaction{tx}); err != nil {
        t.Fatalf("mine block containing accepted transfer: %v", err)
    }
    if got := receiverChain.Balance(receiver.Address); got != core.Unit {
        t.Fatalf("confirmed recipient balance = %d, want %d", got, core.Unit)
    }
    if got := receiverChain.WalletHistory(receiver.Address, nil); len(got) != 1 || got[0].Status != "confirmed" {
        t.Fatalf("pending transaction did not transition to confirmed history: %+v", got)
    }
}
