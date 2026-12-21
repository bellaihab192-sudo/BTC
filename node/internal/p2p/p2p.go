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

const maxInboundConnections = 64
const maxPeerMessageBytes = 8 << 20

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
	// OnEVMBranch validates and durably publishes an entire EVM-bearing candidate
	// branch before P2P adopts its BTC state. It runs while Node.Mu is held and
	// must not call back into this Node.
	OnEVMBranch   func(candidate *core.Chain, branch []core.Block) error
	inboundSlots  chan struct{}
}

func New(addr string, c *core.Chain, onUpdate func()) *Node {
	return &Node{Addr: addr, Chain: c, Peers: map[string]bool{}, OnUpdate: onUpdate}
}

// adoptCanonicalState replaces every consensus-derived field while preserving
// the Chain pointer shared by the node's RPC and mining handlers.
func adoptCanonicalState(dst, candidate *core.Chain) {
	*dst = *candidate
}
func (n *Node) AddPeer(addr string) { n.Mu.Lock(); n.Peers[addr] = true; n.Mu.Unlock() }
func (n *Node) Listen() error {
	ln, e := net.Listen("tcp", n.Addr)
	if e != nil {
		return e
	}
	if n.inboundSlots == nil {
		n.inboundSlots = make(chan struct{}, maxInboundConnections)
	}
	go func() {
		for {
			conn, e := ln.Accept()
			if e != nil {
				continue
			}
			select {
			case n.inboundSlots <- struct{}{}:
				go func(conn net.Conn) {
					defer func() { <-n.inboundSlots }()
					n.handle(conn)
				}(conn)
			default:
				_ = conn.Close()
			}
		}
	}()
	return nil
}
func (n *Node) handle(conn net.Conn) {
	defer conn.Close()
	authenticated := false
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 4096), maxPeerMessageBytes)
	for sc.Scan() {
		var m Message
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			return
		}
		if m.Type == "handshake" {
			n.Mu.Lock()
			genesis := n.Chain.Blocks[0].Hash
			n.Mu.Unlock()
			accepted := m.NetworkID == core.NetworkID && m.GenesisHash == genesis && m.Protocol == ProtocolVersion
			response := Message{Type: "handshake_ack", NetworkID: core.NetworkID, GenesisHash: genesis, Protocol: ProtocolVersion, Accepted: accepted}
			if !accepted {
				response.Reason = "network, genesis, or protocol mismatch"
			}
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
				_ = json.NewEncoder(conn).Encode(Message{Type: "error", Reason: "handshake required"})
				return
			}
			n.Mu.Lock()
			chain := n.Chain
			n.Mu.Unlock()
			_ = json.NewEncoder(conn).Encode(Message{Type: "chain", Chain: chain})
			return
		}
		if m.Type == "chain" && m.Chain != nil {
			if !authenticated {
				_ = json.NewEncoder(conn).Encode(Message{Type: "error", Reason: "handshake required"})
				return
			}
			_ = n.acceptChain(m.Chain)
			return
		}
		if m.Type == "announce" && m.Chain != nil {
			if !authenticated {
				return
			}
			_ = n.acceptChain(m.Chain)
			return
		}
		if m.Type == "transaction" && m.Tx != nil {
			if !authenticated {
				return
			}
			if n.OnTransaction != nil {
				_ = n.OnTransaction(*m.Tx)
			}
			return
		}
	}
}
func (n *Node) acceptChain(remote *core.Chain) error {
	if remote == nil || len(remote.Blocks) == 0 {
		return errors.New("peer supplied an empty chain")
	}
	n.Mu.Lock()
	if remote.Difficulty != n.Chain.Difficulty {
		n.Mu.Unlock()
		return errors.New("peer chain has incompatible difficulty")
	}
	candidate := core.NewGenesis(n.Chain.Difficulty)
	if remote.Blocks[0].Hash != candidate.Blocks[0].Hash {
		n.Mu.Unlock()
		return errors.New("peer chain has incompatible genesis")
	}
	old := n.Chain
	if len(remote.Blocks) > 1 {
		// The EVM callback may durably publish the paired BTC/EVM HEAD. Do not
		// invoke it for a losing peer branch: validate BTC first on the isolated
		// candidate, then gate the callback on the candidate's accumulated work.
		validateWinningBranch := func(candidate *core.Chain, branch []core.Block) error {
			cmp := candidate.ChainWork().Cmp(old.ChainWork())
			if cmp < 0 || (cmp == 0 && candidate.Blocks[len(candidate.Blocks)-1].Hash >= old.Blocks[len(old.Blocks)-1].Hash) {
				return nil
			}
			// Once the local canonical chain contains EVM history, every
			// winning BTC branch must pass through the paired-state coordinator,
			// even when the candidate branch itself carries no EVM payload.
			// Otherwise a native-only reorg could advance BTC while leaving the
			// durable EVM HEAD pinned to an orphaned parent.
			canonicalHasEVM := false
			for _, block := range old.Blocks {
				if block.EVM != nil {
					canonicalHasEVM = true
					break
				}
			}
			hasEVM := false
			for _, block := range branch {
				if block.EVM != nil {
					hasEVM = true
					break
				}
			}
			if n.OnEVMBranch == nil {
				if canonicalHasEVM || hasEVM {
					return errors.New("EVM branch rejected: atomic branch execution is not configured")
				}
				return nil
			}
			// A configured paired-state coordinator must journal every winning
			// BTC branch, including pre-activation branches with no EVM payload.
			return n.OnEVMBranch(candidate, branch)
		}
		if err := candidate.AddBranchWithEVMValidator(remote.Blocks[1:], validateWinningBranch); err != nil {
			n.Mu.Unlock()
			return errors.New("peer chain failed consensus validation: " + err.Error())
		}
	}
	oldWork, newWork := old.ChainWork(), candidate.ChainWork()
	cmp := newWork.Cmp(oldWork)
	if cmp < 0 || (cmp == 0 && candidate.Blocks[len(candidate.Blocks)-1].Hash >= old.Blocks[len(old.Blocks)-1].Hash) {
		n.Mu.Unlock()
		return nil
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
	adoptCanonicalState(n.Chain, candidate)
	onUpdate, onReorg := n.OnUpdate, n.OnReorg
	n.Mu.Unlock()
	if onReorg != nil {
		onReorg(orphaned, attached)
	}
	if onUpdate != nil {
		onUpdate()
	}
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
	if e != nil {
		return e
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(25 * time.Second))
	n.Mu.Lock()
	genesis := n.Chain.Blocks[0].Hash
	n.Mu.Unlock()
	enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
	if e = enc.Encode(Message{Type: "handshake", NetworkID: core.NetworkID, GenesisHash: genesis, Protocol: ProtocolVersion}); e != nil {
		return e
	}
	var ack Message
	if e = dec.Decode(&ack); e != nil {
		return e
	}
	if ack.Type != "handshake_ack" || !ack.Accepted || ack.NetworkID != core.NetworkID || ack.GenesisHash != genesis || ack.Protocol != ProtocolVersion {
		if ack.Reason != "" {
			return errors.New("peer handshake rejected: " + ack.Reason)
		}
		return errors.New("peer handshake mismatch")
	}
	if e = enc.Encode(Message{Type: "getchain"}); e != nil {
		return e
	}
	var m Message
	if e = dec.Decode(&m); e != nil {
		return e
	}
	if m.Type != "chain" || m.Chain == nil {
		return errors.New("invalid peer response")
	}
	return n.acceptChain(m.Chain)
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
			enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
			n.Mu.Lock()
			genesis, chain := n.Chain.Blocks[0].Hash, n.Chain
			n.Mu.Unlock()
			if enc.Encode(Message{Type: "handshake", NetworkID: core.NetworkID, GenesisHash: genesis, Protocol: ProtocolVersion}) != nil {
				return
			}
			var ack Message
			if dec.Decode(&ack) != nil || ack.Type != "handshake_ack" || !ack.Accepted || ack.NetworkID != core.NetworkID || ack.GenesisHash != genesis || ack.Protocol != ProtocolVersion {
				return
			}
			_ = enc.Encode(Message{Type: "announce", Chain: chain})
		}(p)
	}
}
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
			enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
			n.Mu.Lock()
			genesis := n.Chain.Blocks[0].Hash
			n.Mu.Unlock()
			if enc.Encode(Message{Type: "handshake", NetworkID: core.NetworkID, GenesisHash: genesis, Protocol: ProtocolVersion}) != nil {
				return
			}
			var ack Message
			if dec.Decode(&ack) != nil || ack.Type != "handshake_ack" || !ack.Accepted || ack.NetworkID != core.NetworkID || ack.GenesisHash != genesis || ack.Protocol != ProtocolVersion {
				return
			}
			_ = enc.Encode(Message{Type: "transaction", Tx: &tx})
		}(p)
	}
}
