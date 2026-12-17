package p2p

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"sync"
	"time"

	"bitcoin-core-v3/internal/core"
)

const ProtocolVersion = 1

type Message struct {
	Type        string            `json:"type"`
	NetworkID   string            `json:"network_id,omitempty"`
	GenesisHash string            `json:"genesis_hash,omitempty"`
	Protocol    int               `json:"protocol_version,omitempty"`
	Accepted    bool              `json:"accepted,omitempty"`
	Reason      string            `json:"reason,omitempty"`
	Chain       *core.Chain       `json:"chain,omitempty"`
	Tx          *core.Transaction `json:"tx,omitempty"`
}
type Node struct {
	Addr          string
	Chain         *core.Chain
	Peers         map[string]bool
	Mu            sync.Mutex
	OnUpdate      func()
	OnTransaction func(core.Transaction) error
	OnReorg       func(orphaned, attached []core.Transaction)
}

func New(addr string, c *core.Chain, onUpdate func()) *Node {
	return &Node{Addr: addr, Chain: c, Peers: map[string]bool{}, OnUpdate: onUpdate}
}
func (n *Node) AddPeer(addr string) { n.Mu.Lock(); n.Peers[addr] = true; n.Mu.Unlock() }
func (n *Node) Listen() error {
	ln, e := net.Listen("tcp", n.Addr)
	if e != nil { return e }
	go func() {
		for {
			conn, e := ln.Accept()
			if e != nil { continue }
			go n.handle(conn)
		}
	}()
	return nil
}
func (n *Node) handle(conn net.Conn) {
	defer conn.Close()
	authenticated := false
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 4096), 32*1024*1024)
	for sc.Scan() {
		var m Message
		if json.Unmarshal(sc.Bytes(), &m) != nil { return }
		if m.Type == "handshake" {
			n.Mu.Lock()
			genesis := n.Chain.Blocks[0].Hash
			n.Mu.Unlock()
			accepted := m.NetworkID == core.NetworkID && m.GenesisHash == genesis && m.Protocol == ProtocolVersion
			response := Message{Type:"handshake_ack", NetworkID:core.NetworkID, GenesisHash:genesis, Protocol:ProtocolVersion, Accepted:accepted}
			if !accepted { response.Reason = "network, genesis, or protocol mismatch" }
			if json.NewEncoder(conn).Encode(response) != nil || !accepted {
                log.Printf("P2P V31 handshake rejected remote=%s reason=%s", conn.RemoteAddr(), response.Reason)
                return
            }
            log.Printf("P2P V31 handshake accepted remote=%s network=%s protocol=%d", conn.RemoteAddr(), core.NetworkID, ProtocolVersion)
            authenticated = true
			continue
		}
		if m.Type == "getchain" {
			if !authenticated {
				_ = json.NewEncoder(conn).Encode(Message{Type:"error", Reason:"handshake required"})
				return
			}
			n.Mu.Lock()
			chain := n.Chain
			n.Mu.Unlock()
			_ = json.NewEncoder(conn).Encode(Message{Type:"chain", Chain:chain})
			return
		}
		if m.Type == "chain" && m.Chain != nil {
			if !authenticated {
				_ = json.NewEncoder(conn).Encode(Message{Type:"error", Reason:"handshake required"})
				return
			}
			err := n.acceptChain(m.Chain)
			ack := Message{Type: "chain_ack", Accepted: err == nil}
			if err != nil { ack.Reason = err.Error() }
			_ = json.NewEncoder(conn).Encode(ack)
			return
		}
		if m.Type == "announce" && m.Chain != nil {
			if !authenticated { return }
			err := n.acceptChain(m.Chain)
			ack := Message{Type: "announce_ack", Accepted: err == nil}
			if err != nil { ack.Reason = err.Error() }
			if json.NewEncoder(conn).Encode(ack) == nil && err == nil {
				log.Printf("P2P V31 block announcement accepted remote=%s height=%d", conn.RemoteAddr(), len(m.Chain.Blocks)-1)
			} else if err != nil {
				log.Printf("P2P V31 block announcement rejected remote=%s reason=%s", conn.RemoteAddr(), err)
			}
			return
		}
		if m.Type == "transaction" && m.Tx != nil {
			if !authenticated { return }
			var err error
			if n.OnTransaction == nil {
				err = errors.New("transaction validator is not configured")
			} else {
				err = n.OnTransaction(*m.Tx)
			}
			ack := Message{Type: "transaction_ack", Accepted: err == nil}
			if err != nil { ack.Reason = err.Error() }
			_ = json.NewEncoder(conn).Encode(ack)
			return
		}
	}
}
func (n *Node) acceptChain(remote *core.Chain) error {
	if remote == nil || len(remote.Blocks) == 0 { return errors.New("peer supplied an empty chain") }
	n.Mu.Lock()
	if remote.Difficulty != n.Chain.Difficulty {
		n.Mu.Unlock()
		return errors.New("peer chain has incompatible difficulty")
	}
	// Replay the complete candidate history from the locally configured Genesis.
	// This rebuilds every consensus-derived index and ignores peer state caches.
	old := n.Chain
	candidate, err := core.ReplayCanonical(remote.Blocks, old.Difficulty)
	if err != nil {
		n.Mu.Unlock()
		return errors.New("peer chain failed consensus validation: " + err.Error())
	}
	oldWork, newWork := old.ChainWork(), candidate.ChainWork()
	cmp := newWork.Cmp(oldWork)
	if cmp < 0 || (cmp == 0 && candidate.Blocks[len(candidate.Blocks)-1].Hash >= old.Blocks[len(old.Blocks)-1].Hash) {
		n.Mu.Unlock()
		return nil
	}
	common := 0
	for common < len(old.Blocks) && common < len(candidate.Blocks) && old.Blocks[common].Hash == candidate.Blocks[common].Hash { common++ }
	orphaned := make([]core.Transaction, 0)
	for _, block := range old.Blocks[common:] {
		if len(block.Transactions) > 1 { orphaned = append(orphaned, block.Transactions[1:]...) }
	}
	attached := make([]core.Transaction, 0)
	for _, block := range candidate.Blocks[common:] {
		if len(block.Transactions) > 1 { attached = append(attached, block.Transactions[1:]...) }
	}
	// Replace the complete canonical state in one critical section. Updating
	// only Blocks/UTXOs/Issued leaves AMM registries and fee ledgers stale after reorg.
	*n.Chain = *candidate
	onUpdate, onReorg := n.OnUpdate, n.OnReorg
	n.Mu.Unlock()
	if onReorg != nil { onReorg(orphaned, attached) }
	if onUpdate != nil { onUpdate() }
	return nil
}
func (n *Node) Sync(addr string) error {
	// A public TCP proxy can reset connections briefly while its target
	// container is becoming ready. Retry the complete authenticated exchange.
	delays := []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}
	var lastErr error
	for attempt := 0; attempt <= len(delays); attempt++ {
		if err := n.syncOnce(addr); err == nil {
            n.AddPeer(addr)
            n.Mu.Lock()
            height := len(n.Chain.Blocks) - 1
            genesis := n.Chain.Blocks[0].Hash
            n.Mu.Unlock()
            log.Printf("P2P V31 sync complete peer=%s height=%d genesis=%s", addr, height, genesis)
            return nil
		} else {
			lastErr = err
			var networkErr net.Error
			if !errors.As(err, &networkErr) && !errors.Is(err, io.EOF) {
				return err
			}
		}
		if attempt < len(delays) {
			time.Sleep(delays[attempt])
		}
	}
	return lastErr
}

func (n *Node) syncOnce(addr string) error {
	conn, e := net.DialTimeout("tcp", addr, 5*time.Second)
	if e != nil { return e }
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(25*time.Second))
	n.Mu.Lock()
	genesis := n.Chain.Blocks[0].Hash
	n.Mu.Unlock()
	enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
	if e = enc.Encode(Message{Type:"handshake", NetworkID:core.NetworkID, GenesisHash:genesis, Protocol:ProtocolVersion}); e != nil { return e }
	var ack Message
	if e = dec.Decode(&ack); e != nil { return e }
	if ack.Type != "handshake_ack" || !ack.Accepted || ack.NetworkID != core.NetworkID || ack.GenesisHash != genesis || ack.Protocol != ProtocolVersion {
		if ack.Reason != "" { return errors.New("peer handshake rejected: " + ack.Reason) }
		return errors.New("peer handshake mismatch")
	}
	if e = enc.Encode(Message{Type:"getchain"}); e != nil { return e }
	var m Message
	if e = dec.Decode(&m); e != nil { return e }
	if m.Type != "chain" || m.Chain == nil { return errors.New("invalid peer response") }
	return n.acceptChain(m.Chain)
}
func (n *Node) Broadcast() {
	n.Mu.Lock()
	peers := make([]string, 0, len(n.Peers))
	for p := range n.Peers { peers = append(peers, p) }
	n.Mu.Unlock()
	for _, p := range peers {
		go func(addr string) {
			conn, e := net.DialTimeout("tcp", addr, 2*time.Second)
			if e != nil { return }
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(5*time.Second))
			enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
			n.Mu.Lock()
			genesis, chain := n.Chain.Blocks[0].Hash, n.Chain
			n.Mu.Unlock()
			if enc.Encode(Message{Type:"handshake", NetworkID:core.NetworkID, GenesisHash:genesis, Protocol:ProtocolVersion}) != nil { return }
			var ack Message
			if dec.Decode(&ack) != nil || ack.Type != "handshake_ack" || !ack.Accepted || ack.NetworkID != core.NetworkID || ack.GenesisHash != genesis || ack.Protocol != ProtocolVersion { return }
			if enc.Encode(Message{Type:"announce", Chain:chain}) != nil { return }
			var result Message
			if dec.Decode(&result) != nil || result.Type != "announce_ack" || !result.Accepted {
				log.Printf("P2P V31 block announcement failed peer=%s reason=%s", addr, result.Reason)
				return
			}
		}(p)
	}
}
type TransactionRelayResult struct {
	TotalPeers    int      `json:"total_peers"`
	AcceptedPeers int      `json:"accepted_peers"`
	FailedPeers   []string `json:"failed_peers"`
}

// BroadcastTransaction waits for every known peer's authenticated validation
// acknowledgement. A local mempool acceptance is not reported as a successful
// relay unless at least one peer confirms durable acceptance.
func (n *Node) BroadcastTransaction(tx core.Transaction) TransactionRelayResult {
	n.Mu.Lock()
	peers := make([]string, 0, len(n.Peers))
	genesis := n.Chain.Blocks[0].Hash
	for p := range n.Peers { peers = append(peers, p) }
	n.Mu.Unlock()

	result := TransactionRelayResult{TotalPeers: len(peers), FailedPeers: make([]string, 0)}
	if len(peers) == 0 {
		result.FailedPeers = append(result.FailedPeers, "no_connected_peers")
		return result
	}

	type peerResult struct { addr string; err error }
	results := make(chan peerResult, len(peers))
	for _, addr := range peers {
		go func(addr string) {
			conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
			if err != nil { results <- peerResult{addr, err}; return }
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(8*time.Second))
			enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
			if err = enc.Encode(Message{Type:"handshake", NetworkID:core.NetworkID, GenesisHash:genesis, Protocol:ProtocolVersion}); err != nil {
				results <- peerResult{addr, err}; return
			}
			var ack Message
			if err = dec.Decode(&ack); err != nil {
				results <- peerResult{addr, err}; return
			}
			if ack.Type != "handshake_ack" || !ack.Accepted || ack.NetworkID != core.NetworkID || ack.GenesisHash != genesis || ack.Protocol != ProtocolVersion {
				reason := ack.Reason
				if reason == "" { reason = "peer handshake rejected or mismatched" }
				results <- peerResult{addr, errors.New(reason)}; return
			}
			if err = enc.Encode(Message{Type:"transaction", Tx:&tx}); err != nil {
				results <- peerResult{addr, err}; return
			}
			var response Message
			if err = dec.Decode(&response); err != nil {
				results <- peerResult{addr, err}; return
			}
			if response.Type != "transaction_ack" || !response.Accepted {
				reason := response.Reason
				if reason == "" { reason = "peer did not acknowledge transaction acceptance" }
				results <- peerResult{addr, errors.New(reason)}; return
			}
			results <- peerResult{addr, nil}
		}(addr)
	}
	for range peers {
		r := <-results
		if r.err == nil { result.AcceptedPeers++ } else {
			result.FailedPeers = append(result.FailedPeers, r.addr+": "+r.err.Error())
			log.Printf("P2P V31 transaction relay failed peer=%s txid=%s reason=%s", r.addr, tx.ID, r.err)
		}
	}
	return result
}
