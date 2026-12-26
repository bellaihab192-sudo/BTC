package p2p

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"sort"
	"sync"
	"time"

	"bitcoin-core-v3/internal/core"
)

const ProtocolVersion = 1

const maxInboundConnections = 64
const maxPeerMessageBytes = 8 << 20

// PeerFreshnessWindow bounds how long a successful authenticated sync counts as fresh.
const PeerFreshnessWindow = 45 * time.Second

type Message struct {
	Type        string            `json:"type"`
	NetworkID   string            `json:"network_id,omitempty"`
	GenesisHash string            `json:"genesis_hash,omitempty"`
	Protocol    int               `json:"protocol_version,omitempty"`
	PeerAddress string            `json:"peer_address,omitempty"`
	Accepted    bool              `json:"accepted,omitempty"`
	Reason      string            `json:"reason,omitempty"`
	Chain       *core.Chain       `json:"chain,omitempty"`
	Tx          *core.Transaction `json:"tx,omitempty"`
}
type PeerTip struct {
	Height int
	TipHash string
}

type Node struct {
	Addr          string
	AdvertiseAddr string
	Chain         *core.Chain
	Peers         map[string]bool
	PeerLastSeen  map[string]time.Time
	PeerTips      map[string]PeerTip
	Mu            sync.Mutex
	OnUpdate      func()
	OnTransaction func(core.Transaction) error
	// OnCanonicalBranch runs after a peer branch has passed native consensus
	// validation but before it replaces the in-memory canonical chain. When
	// configured, it must durably commit any paired consensus state (for
	// example BTC/EVM) and return an error to veto adoption. It must not mutate
	// either supplied chain or call back into Node while the chain lock is held.
	OnCanonicalBranch func(oldChain, candidate *core.Chain, orphaned, attached []core.Transaction) error
	OnReorg       func(orphaned, attached []core.Transaction)
	inboundSlots  chan struct{}
}

func New(addr string, c *core.Chain, onUpdate func()) *Node {
	return &Node{Addr: addr, Chain: c, Peers: map[string]bool{}, PeerLastSeen: map[string]time.Time{}, PeerTips: map[string]PeerTip{}, OnUpdate: onUpdate}
}

// adoptCanonicalState replaces every consensus-derived field while preserving
// the Chain pointer shared by the node's RPC and mining handlers.
func adoptCanonicalState(dst, candidate *core.Chain) {
	*dst = *candidate
}
func (n *Node) AddPeer(addr string) { n.Mu.Lock(); n.Peers[addr] = true; n.Mu.Unlock() }
type Status struct {
	NetworkID string   `json:"network_id"`
	GenesisHash string `json:"genesis_hash"`
	Height int         `json:"height"`
	TipHash string     `json:"tip_hash"`
	PeerCount int      `json:"peer_count"` // configured/known peers
	ActivePeerCount int `json:"active_peer_count"` // peers with a successful authenticated sync within PeerFreshnessWindow
	SynchronizedPeerCount int `json:"synchronized_peer_count"` // fresh peers whose last synced canonical tip matches this node
	PeerLastSeen map[string]time.Time `json:"peer_last_seen"`
	Peers []string     `json:"peers"`
	ProtocolVersion int `json:"protocol_version"`
}

func (n *Node) Status() Status {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	status := Status{NetworkID: core.NetworkID, ProtocolVersion: ProtocolVersion, Peers: make([]string, 0, len(n.Peers)), PeerLastSeen: make(map[string]time.Time, len(n.PeerLastSeen))}
	if n.Chain != nil && len(n.Chain.Blocks) > 0 {
		status.GenesisHash = n.Chain.Blocks[0].Hash
		status.Height = len(n.Chain.Blocks) - 1
		status.TipHash = n.Chain.Blocks[len(n.Chain.Blocks)-1].Hash
	}
	cutoff := time.Now().Add(-PeerFreshnessWindow)
	for peer := range n.Peers {
		status.Peers = append(status.Peers, peer)
		if seen, ok := n.PeerLastSeen[peer]; ok {
			status.PeerLastSeen[peer] = seen
			if !seen.Before(cutoff) {
				status.ActivePeerCount++
				if tip, ok := n.PeerTips[peer]; ok && tip.Height == status.Height && tip.TipHash != "" && tip.TipHash == status.TipHash {
					status.SynchronizedPeerCount++
				}
			}
		}
	}
	sort.Strings(status.Peers)
	status.PeerCount = len(status.Peers)
	return status
}

// SetAdvertiseAddr configures the externally reachable P2P endpoint announced
// during handshake. It must be the public TCP address, not a bind/proxy source.
func (n *Node) SetAdvertiseAddr(addr string) { n.Mu.Lock(); n.AdvertiseAddr = addr; n.Mu.Unlock() }

func validPeerAddress(addr string) bool {
	if addr == "" || len(addr) > 255 {
		return false
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || host == "" || port == "" {
		return false
	}
	for _, r := range port {
		if r < '0' || r > '9' { return false }
	}
	p, err := net.LookupPort("tcp", port)
	return err == nil && p > 0 && p <= 65535
}

func (n *Node) advertisedAddress() string {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	return n.AdvertiseAddr
}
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
			response := Message{Type: "handshake_ack", NetworkID: core.NetworkID, GenesisHash: genesis, Protocol: ProtocolVersion, PeerAddress: n.advertisedAddress(), Accepted: accepted}
			if !accepted {
				response.Reason = "network, genesis, or protocol mismatch"
			}
			if json.NewEncoder(conn).Encode(response) != nil || !accepted {
				log.Printf("P2P V31 handshake rejected remote=%s reason=%s", conn.RemoteAddr(), response.Reason)
				return
			}
			log.Printf("P2P V31 handshake accepted remote=%s network=%s protocol=%d", conn.RemoteAddr(), core.NetworkID, ProtocolVersion)
			authenticated = true
			if validPeerAddress(m.PeerAddress) && m.PeerAddress != n.advertisedAddress() {
				n.AddPeer(m.PeerAddress)
			}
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
			response := Message{Type: "transaction_ack", Accepted: false}
			if n.OnTransaction == nil {
				response.Reason = "transaction handler is unavailable"
			} else if err := n.OnTransaction(*m.Tx); err != nil {
				response.Reason = err.Error()
			} else {
				response.Accepted = true
			}
			_ = json.NewEncoder(conn).Encode(response)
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
	for _, b := range remote.Blocks[1:] {
		if err := candidate.AddBlock(b); err != nil {
			n.Mu.Unlock()
			return errors.New("peer chain failed consensus validation: " + err.Error())
		}
	}
	old := n.Chain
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
	if n.OnCanonicalBranch != nil {
		if err := n.OnCanonicalBranch(old, candidate, orphaned, attached); err != nil {
			n.Mu.Unlock()
			return errors.New("canonical branch commit rejected: " + err.Error())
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
// MaintainPeer periodically re-authenticates and synchronizes a configured peer.
// This keeps a node from remaining permanently isolated after a startup race or
// a temporary network interruption.
func (n *Node) MaintainPeer(addr string, interval time.Duration) {
	if !validPeerAddress(addr) { log.Printf("P2P V31 maintenance skipped invalid peer address=%q", addr); return }
	if interval <= 0 { interval = 15 * time.Second }
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
			if err := n.Sync(addr); err != nil {
				log.Printf("P2P V31 periodic sync failed peer=%s err=%v", addr, err)
			}
		}
	}()
}

func (n *Node) Sync(addr string) error {
	// A public TCP proxy can reset connections briefly while its target
	// container is becoming ready. Retry the complete authenticated exchange.
	delays := []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}
	var lastErr error
	for attempt := 0; attempt <= len(delays); attempt++ {
		if remoteAddr, err := n.syncOnce(addr); err == nil {
			n.Mu.Lock()
			if n.PeerLastSeen == nil { n.PeerLastSeen = map[string]time.Time{} }
			n.Peers[addr] = true
			n.PeerLastSeen[addr] = time.Now().UTC()
			if validPeerAddress(remoteAddr) && remoteAddr != n.AdvertiseAddr {
				n.Peers[remoteAddr] = true
				n.PeerLastSeen[remoteAddr] = time.Now().UTC()
				if tip, ok := n.PeerTips[addr]; ok {
					n.PeerTips[remoteAddr] = tip
				}
			}
			n.Mu.Unlock()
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

func (n *Node) syncOnce(addr string) (string, error) {
	conn, e := net.DialTimeout("tcp", addr, 5*time.Second)
	if e != nil {
		return "", e
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(25 * time.Second))
	n.Mu.Lock()
	genesis := n.Chain.Blocks[0].Hash
	n.Mu.Unlock()
	enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
	if e = enc.Encode(Message{Type: "handshake", NetworkID: core.NetworkID, GenesisHash: genesis, Protocol: ProtocolVersion, PeerAddress: n.advertisedAddress()}); e != nil {
		return "", e
	}
	var ack Message
	if e = dec.Decode(&ack); e != nil {
		return "", e
	}
	if ack.Type != "handshake_ack" || !ack.Accepted || ack.NetworkID != core.NetworkID || ack.GenesisHash != genesis || ack.Protocol != ProtocolVersion {
		if ack.Reason != "" {
			return "", errors.New("peer handshake rejected: " + ack.Reason)
		}
		return "", errors.New("peer handshake mismatch")
	}
	if e = enc.Encode(Message{Type: "getchain"}); e != nil {
		return "", e
	}
	var m Message
	if e = dec.Decode(&m); e != nil {
		return "", e
	}
	if m.Type != "chain" || m.Chain == nil {
		return "", errors.New("invalid peer response")
	}
	if err := n.acceptChain(m.Chain); err != nil {
		return "", err
	}
	remoteTip := PeerTip{Height: len(m.Chain.Blocks) - 1, TipHash: m.Chain.Blocks[len(m.Chain.Blocks)-1].Hash}
	n.Mu.Lock()
	if n.PeerTips == nil { n.PeerTips = map[string]PeerTip{} }
	n.PeerTips[addr] = remoteTip
	n.Mu.Unlock()
	return ack.PeerAddress, nil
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
			if enc.Encode(Message{Type: "handshake", NetworkID: core.NetworkID, GenesisHash: genesis, Protocol: ProtocolVersion, PeerAddress: n.advertisedAddress()}) != nil {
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
type TransactionRelayResult struct {
	Attempted int      `json:"attempted"`
	Accepted  int      `json:"accepted"`
	Errors    []string `json:"errors,omitempty"`
}

// BroadcastTransaction waits for each known peer to validate and persist the
// transaction in its local mempool. A successful socket write is not an ACK.
func (n *Node) BroadcastTransaction(tx core.Transaction) TransactionRelayResult {
	n.Mu.Lock()
	peers := make([]string, 0, len(n.Peers))
	for p := range n.Peers {
		peers = append(peers, p)
	}
	genesis := n.Chain.Blocks[0].Hash
	advertised := n.AdvertiseAddr
	n.Mu.Unlock()

	result := TransactionRelayResult{Attempted: len(peers)}
	if len(peers) == 0 {
		return result
	}
	type peerResult struct { accepted bool; err error }
	results := make(chan peerResult, len(peers))
	for _, peer := range peers {
		go func(addr string) {
			conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
			if err != nil { results <- peerResult{err: err}; return }
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
			if err = enc.Encode(Message{Type: "handshake", NetworkID: core.NetworkID, GenesisHash: genesis, Protocol: ProtocolVersion, PeerAddress: advertised}); err != nil {
				results <- peerResult{err: err}; return
			}
			var handshake Message
			if err = dec.Decode(&handshake); err != nil {
				results <- peerResult{err: err}; return
			}
			if handshake.Type != "handshake_ack" || !handshake.Accepted || handshake.NetworkID != core.NetworkID || handshake.GenesisHash != genesis || handshake.Protocol != ProtocolVersion {
				if handshake.Reason == "" { handshake.Reason = "peer handshake rejected" }
				results <- peerResult{err: errors.New(handshake.Reason)}; return
			}
			if err = enc.Encode(Message{Type: "transaction", Tx: &tx}); err != nil {
				results <- peerResult{err: err}; return
			}
			var ack Message
			if err = dec.Decode(&ack); err != nil {
				results <- peerResult{err: err}; return
			}
			if ack.Type != "transaction_ack" {
				results <- peerResult{err: errors.New("peer returned an invalid transaction acknowledgement")}; return
			}
			if !ack.Accepted {
				if ack.Reason == "" { ack.Reason = "peer rejected transaction" }
				results <- peerResult{err: errors.New(ack.Reason)}; return
			}
			results <- peerResult{accepted: true}
		}(peer)
	}
	for range peers {
		r := <-results
		if r.accepted { result.Accepted++ } else if r.err != nil { result.Errors = append(result.Errors, r.err.Error()) }
	}
	return result
}
