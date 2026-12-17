package execution

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	ErrSnapshotParentMismatch = errors.New("snapshot parent does not match published canonical tip")
	ErrSnapshotCorrupt = errors.New("published execution snapshot is corrupt")
)

// SnapshotManifest describes one immutable BTC+EVM state generation.
// Both payloads are durable before CURRENT is atomically replaced.
type SnapshotManifest struct {
	Version int    `json:"version"`
	ParentTip string `json:"parent_tip"`
	NewTip string `json:"new_tip"`
	BitcoinSHA256 string `json:"bitcoin_sha256"`
	EVMSHA256 string `json:"evm_sha256"`
	EVMStateRoot string `json:"evm_state_root,omitempty"`
	ProfileFingerprint string `json:"profile_fingerprint,omitempty"`
}

const (
	maxSnapshotTipFileBytes = 128
	maxSnapshotManifestBytes = 64 * 1024
)

var snapshotMu sync.Mutex

func readBoundedFile(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(f, maxBytes+1))
	closeErr := f.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if int64(len(data)) > maxBytes {
		return nil, ErrSnapshotCorrupt
	}
	return data, nil
}

func validTipHash(s string) bool {
	if len(s) != 64 { return false }
	_, err := hex.DecodeString(s)
	return err == nil && strings.ToLower(s) == s
}

func digest(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func writeDurable(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil { return err }
	if _, err = f.Write(data); err != nil { _ = f.Close(); return err }
	if err = f.Sync(); err != nil { _ = f.Close(); return err }
	return f.Close()
}

func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil { return err }
	defer f.Close()
	return f.Sync()
}

func readCurrentTip(root string) (string, error) {
	b, err := readBoundedFile(filepath.Join(root, "CURRENT"), maxSnapshotTipFileBytes)
	if os.IsNotExist(err) { return "", nil }
	if err != nil { return "", err }
	tip := strings.TrimSpace(string(b))
	if !validTipHash(tip) { return "", ErrSnapshotCorrupt }
	return tip, nil
}

// PublishSnapshot writes a complete immutable BTC+EVM generation and only then
// atomically publishes its tip. A crash before CURRENT replacement leaves an
// unreachable generation; readers continue using the previous complete one.
// This primitive is deliberately not wired into node consensus or AddBlock.
func PublishSnapshot(root, expectedParent, newTip string, bitcoinState, evmState []byte) error {
	return publishSnapshot(root, expectedParent, newTip, bitcoinState, evmState, "", "")
}

// PublishConsensusSnapshot publishes a version-2 generation bound to the
// validated EVM state root and immutable consensus-profile fingerprint.
// evmDescriptor must be the encoded StateSnapshotDescriptor, not arbitrary
// EVM bytes. The profile fingerprint is SHA-256 hex from ConsensusProfile.
func PublishConsensusSnapshot(root, expectedParent, newTip string, bitcoinState, evmDescriptor []byte, profileFingerprint string) error {
	var descriptor StateSnapshotDescriptor
	if len(evmDescriptor) == 0 || json.Unmarshal(evmDescriptor, &descriptor) != nil ||
		descriptor.Version != 1 || descriptor.Root == ([32]byte{}) ||
		!validSnapshotDigest(profileFingerprint) {
		return errors.New("invalid consensus-bound EVM snapshot metadata")
	}
	return publishSnapshot(root, expectedParent, newTip, bitcoinState, evmDescriptor, descriptor.Root.Hex(), profileFingerprint)
}

func validSnapshotDigest(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value { return false }
	_, err := hex.DecodeString(value)
	return err == nil
}

func publishSnapshot(root, expectedParent, newTip string, bitcoinState, evmState []byte, evmRoot, profileFingerprint string) error {
	if !validTipHash(newTip) || (expectedParent != "" && !validTipHash(expectedParent)) ||
		len(bitcoinState) == 0 || len(evmState) == 0 {
		return errors.New("invalid or incomplete execution snapshot")
	}
	snapshotMu.Lock()
	defer snapshotMu.Unlock()

	if err := os.MkdirAll(root, 0700); err != nil { return err }
	current, err := readCurrentTip(root)
	if err != nil { return err }
	if current != expectedParent { return ErrSnapshotParentMismatch }
	if current == newTip { return errors.New("new tip is already published") }

	stage, final := filepath.Join(root, ".stage-"+newTip), filepath.Join(root, "generation-"+newTip)
	if _, err := os.Stat(final); err == nil { return errors.New("snapshot generation already exists") } else if !os.IsNotExist(err) { return err }
	if err := os.Mkdir(stage, 0700); err != nil { return err }
	defer os.RemoveAll(stage)

	version := 1
	if evmRoot != "" && validSnapshotDigest(profileFingerprint) { version = 2 }
	manifest := SnapshotManifest{Version:version, ParentTip:expectedParent, NewTip:newTip, BitcoinSHA256:digest(bitcoinState), EVMSHA256:digest(evmState), EVMStateRoot:evmRoot, ProfileFingerprint:profileFingerprint}
	mb, err := json.Marshal(manifest); if err != nil { return err }
	for name, data := range map[string][]byte{"bitcoin.snapshot":bitcoinState, "evm.snapshot":evmState, "manifest.json":mb} {
		if err := writeDurable(filepath.Join(stage,name),data,0600); err != nil { return err }
	}
	if err := syncDir(stage); err != nil { return err }
	if err := os.Rename(stage,final); err != nil { return err }
	if err := syncDir(root); err != nil { return err }

	tmp := filepath.Join(root,".CURRENT.tmp")
	_ = os.Remove(tmp)
	if err := writeDurable(tmp,[]byte(newTip+"\n"),0600); err != nil { return err }
	if err := os.Rename(tmp,filepath.Join(root,"CURRENT")); err != nil { return err }
	return syncDir(root)
}

// ReadPublishedSnapshot only follows CURRENT and verifies both payload digests.
// Orphaned staging/generation directories are never considered canonical.
func ReadPublishedSnapshot(root string) (SnapshotManifest, []byte, []byte, error) {
	snapshotMu.Lock()
	defer snapshotMu.Unlock()
	tip, err := readCurrentTip(root)
	if err != nil { return SnapshotManifest{},nil,nil,err }
	if tip == "" { return SnapshotManifest{},nil,nil,os.ErrNotExist }
	dir := filepath.Join(root,"generation-"+tip)
	mb, err := readBoundedFile(filepath.Join(dir,"manifest.json"), maxSnapshotManifestBytes); if err != nil { return SnapshotManifest{},nil,nil,err }
	var m SnapshotManifest
	if err := json.Unmarshal(mb,&m); err != nil { return SnapshotManifest{},nil,nil,fmt.Errorf("%w: manifest: %v",ErrSnapshotCorrupt,err) }
	btc, err := os.ReadFile(filepath.Join(dir,"bitcoin.snapshot")); if err != nil { return SnapshotManifest{},nil,nil,err }
	evm, err := os.ReadFile(filepath.Join(dir,"evm.snapshot")); if err != nil { return SnapshotManifest{},nil,nil,err }
	if (m.Version != 1 && m.Version != 2) || m.NewTip != tip || digest(btc) != m.BitcoinSHA256 || digest(evm) != m.EVMSHA256 || (m.Version == 2 && (!validSnapshotDigest(strings.TrimPrefix(m.EVMStateRoot, "0x")) || !validSnapshotDigest(m.ProfileFingerprint) || !validConsensusSnapshotPayload(m, evm))) {
		return SnapshotManifest{},nil,nil,ErrSnapshotCorrupt
	}
	return m,btc,evm,nil
}

// RecoverSnapshotPublication completes a generation that was durably renamed
// but not yet made canonical before a process crash. It publishes only when
// CURRENT still equals the generation's recorded parent and both payloads
// pass digest verification. It never chooses a generation automatically.
func RecoverSnapshotPublication(root, expectedParent, newTip string) error {
	if !validTipHash(newTip) || (expectedParent != "" && !validTipHash(expectedParent)) {
		return errors.New("invalid recovery tip")
	}
	snapshotMu.Lock()
	defer snapshotMu.Unlock()
	current, err := readCurrentTip(root)
	if err != nil { return err }
	if current != expectedParent { return ErrSnapshotParentMismatch }
	dir := filepath.Join(root, "generation-"+newTip)
	mb, err := readBoundedFile(filepath.Join(dir, "manifest.json"), maxSnapshotManifestBytes)
	if err != nil { return err }
	var m SnapshotManifest
	if err := json.Unmarshal(mb, &m); err != nil { return fmt.Errorf("%w: manifest: %v", ErrSnapshotCorrupt, err) }
	btc, err := os.ReadFile(filepath.Join(dir, "bitcoin.snapshot")); if err != nil { return err }
	evm, err := os.ReadFile(filepath.Join(dir, "evm.snapshot")); if err != nil { return err }
	if (m.Version != 1 && m.Version != 2) || m.ParentTip != expectedParent || m.NewTip != newTip ||
		digest(btc) != m.BitcoinSHA256 || digest(evm) != m.EVMSHA256 || (m.Version == 2 && (!validSnapshotDigest(strings.TrimPrefix(m.EVMStateRoot, "0x")) || !validSnapshotDigest(m.ProfileFingerprint) || !validConsensusSnapshotPayload(m, evm))) {
		return ErrSnapshotCorrupt
	}
	tmp := filepath.Join(root, ".CURRENT.recovery.tmp")
	_ = os.Remove(tmp)
	if err := writeDurable(tmp, []byte(newTip+"\n"), 0600); err != nil { return err }
	if err := os.Rename(tmp, filepath.Join(root, "CURRENT")); err != nil { return err }
	return syncDir(root)
}


// RebuildAndPublishCanonicalSnapshot coordinates a full candidate replay before
// publishing any state. replay must independently validate the complete BTC
// history and rebuild the corresponding EVM state from its canonical blocks.
// The function rejects non-heavier branches and leaves CURRENT unchanged when
// replay fails. It is an orchestration primitive; node chain selection must
// still call it only after the native consensus layer has selected the branch.
func RebuildAndPublishCanonicalSnapshot(
	root, currentTip, candidateTip string,
	currentWork, candidateWork *big.Int,
	replay func() (bitcoinSnapshot []byte, evmSnapshot []byte, err error),
) error {
	if currentWork == nil || candidateWork == nil || replay == nil ||
		!validTipHash(candidateTip) ||
		(currentTip != "" && !validTipHash(currentTip)) {
		return errors.New("invalid canonical snapshot replay request")
	}
	if candidateWork.Cmp(currentWork) <= 0 {
		return errors.New("candidate branch does not have strictly greater cumulative work")
	}
	current, err := readCurrentTip(root)
	if err != nil { return err }
	if current != currentTip { return ErrSnapshotParentMismatch }

	btc, evm, err := replay()
	if err != nil { return fmt.Errorf("candidate canonical replay failed: %w", err) }
	if len(btc) == 0 || len(evm) == 0 {
		return errors.New("candidate replay returned incomplete BTC or EVM snapshot")
	}
	return PublishSnapshot(root, currentTip, candidateTip, btc, evm)
}
