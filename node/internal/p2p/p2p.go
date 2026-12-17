package p2p

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"time"

	"bitcoin-core-v3/internal/core"
)

type Message struct {
	Type  string            `json:"type"`
	Chain *core.Chain       `json:"chain,omitempty"`
	Tx    *core.Transaction `json:"tx,omitempty"`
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
	if e != nil {
		return e
	}
	go func() {
		for {
			conn, e := ln.Accept()
			if e != nil {
				continue
			}
			go n.handle(conn)
		}
	}()
	return nil
}
func (n *Node) handle(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 4096), 32*1024*1024)
	for sc.Scan() {
		var m Message
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			return
		}
		if m.Type == "getchain" {
			_ = json.NewEncoder(conn).Encode(Message{Type: "chain", Chain: n.Chain})
			return
		}
		if m.Type == "chain" && m.Chain != nil {
			n.acceptChain(m.Chain)
			return
		}
		if m.Type == "announce" && m.Chain != nil {
			n.acceptChain(m.Chain)
			return
		}
		if m.Type == "transaction" && m.Tx != nil {
			if n.OnTransaction != nil {
				_ = n.OnTransaction(*m.Tx)
			}
			return
		}
	}
}
func (n *Node) acceptChain(remote *core.Chain) {
	if remote == nil || len(remote.Blocks) == 0 {
		return
	}

	n.Mu.Lock()
	if remote.Difficulty != n.Chain.Difficulty {
		n.Mu.Unlock()
		return
	}
	// Rebuild from the locally configured genesis and validate every block.
	// Never trust peer-supplied UTXO or issuance state.
	candidate := core.NewGenesis(n.Chain.Difficulty)
	if remote.Blocks[0].Hash != candidate.Blocks[0].Hash {
		n.Mu.Unlock()
		return
	}
	for _, b := range remote.Blocks[1:] {
		if err := candidate.AddBlock(b); err != nil {
			n.Mu.Unlock()
			return
		}
	}

	old := n.Chain
	oldWork, newWork := old.ChainWork(), candidate.ChainWork()
	cmp := newWork.Cmp(oldWork)
	// Select the valid branch with the greatest accumulated proof of work,
	// not simply the greatest height. A deterministic tip-hash tie break
	// prevents peers from oscillating between equal-work branches.
	if cmp < 0 || (cmp == 0 && candidate.Blocks[len(candidate.Blocks)-1].Hash >= old.Blocks[len(old.Blocks)-1].Hash) {
		n.Mu.Unlock()
		return
	}

	common := 0
	for common < len(old.Blocks) && common < len(candidate.Blocks) && old.Blocks[common].Hash == candidate.Blocks[common].Hash {
		common++
	}
	orphaned := make([]core.Transaction, 0)
	for _, block := range old.Blocks[common:] {
		if len(block.Transactions) > 1 {
			orphaned = append(orphaned, block.Transactions[1:]...)
		}
	}
	attached := make([]core.Transaction, 0)
	for _, block := range candidate.Blocks[common:] {
		if len(block.Transactions) > 1 {
			attached = append(attached, block.Transactions[1:]...)
		}
	}

	n.Chain.Blocks = candidate.Blocks
	n.Chain.UTXOs = candidate.UTXOs
	n.Chain.Issued = candidate.Issued
	onUpdate, onReorg := n.OnUpdate, n.OnReorg
	n.Mu.Unlock()

	if onReorg != nil {
		onReorg(orphaned, attached)
	}
	if onUpdate != nil {
		onUpdate()
	}
}

func (n *Node) Sync(addr string) error {
	conn, e := net.DialTimeout("tcp", addr, 3*time.Second)
	if e != nil {
		return e
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	if e = json.NewEncoder(conn).Encode(Message{Type: "getchain"}); e != nil {
		return e
	}
	var m Message
	if e = json.NewDecoder(conn).Decode(&m); e != nil {
		return e
	}
	if m.Type != "chain" || m.Chain == nil {
		return errors.New("invalid peer response")
	}
	n.acceptChain(m.Chain)
	n.AddPeer(addr)
	return nil
}
func (n *Node) Broadcast() {
	n.Mu.Lock()
	peers := make([]string, 0, len(n.Peers))
	for p := range n.Peers {
		peers = append(peers, p)
	}
	n.Mu.Unlock()
	for _, p := range peers {
		go func(addr string) {
			conn, e := net.DialTimeout("tcp", addr, 2*time.Second)
			if e != nil {
				return
			}
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			_ = json.NewEncoder(conn).Encode(Message{Type: "announce", Chain: n.Chain})
		}(p)
	}
}

// BroadcastTransaction relays a signed transaction to known peers. Peers must
// independently validate it before adding it to their own mempool.
func (n *Node) BroadcastTransaction(tx core.Transaction) {
	n.Mu.Lock()
	peers := make([]string, 0, len(n.Peers))
	for p := range n.Peers {
		peers = append(peers, p)
	}
	n.Mu.Unlock()
	for _, p := range peers {
		go func(addr string) {
			conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
			if err != nil {
				return
			}
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			_ = json.NewEncoder(conn).Encode(Message{Type: "transaction", Tx: &tx})
		}(p)
	}
}
