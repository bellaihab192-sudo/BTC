package execution

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
)

func writeStartupProfile(t *testing.T, path string) ConsensusProfile {
	t.Helper()
	profile := validConsensusProfileFixture()
	encoded, err := json.Marshal(profile)
	if err != nil { t.Fatal(err) }
	if err := os.WriteFile(path, encoded, 0600); err != nil { t.Fatal(err) }
	return profile
}

func TestOpenCanonicalStartupRecoversOnlyPublishedPairedState(t *testing.T) {
	dataDir := t.TempDir()
	profilePath := filepath.Join(dataDir, "evm-consensus.json")
	profile := writeStartupProfile(t, profilePath)
	fingerprint, err := profile.Fingerprint()
	if err != nil { t.Fatal(err) }

	database, closeDatabase, err := OpenPersistentStateDatabase(filepath.Join(dataDir, "geth", "state"))
	if err != nil { t.Fatal(err) }
	genesis, err := state.New(types.EmptyRootHash, database)
	if err != nil { t.Fatal(err) }
	descriptor, root, err := PersistStateSnapshot(genesis, database, 0, false)
	if err != nil { t.Fatal(err) }
	if err := closeDatabase(); err != nil { t.Fatal(err) }

	journal, err := NewAtomicJournal(filepath.Join(dataDir, "canonical-btc-evm"))
	if err != nil { t.Fatal(err) }
	genesisTip := "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	if err := journal.CommitPair("", genesisTip, []byte("validated-btc-genesis-snapshot"), descriptor, root.Hex(), fingerprint); err != nil {
		t.Fatal(err)
	}

	startup, err := OpenCanonicalStartup(dataDir, profilePath)
	if err != nil { t.Fatalf("open paired canonical startup: %v", err) }
	defer func() {
		if err := startup.Close(); err != nil { t.Errorf("close startup: %v", err) }
	}()
	if startup.Coordinator == nil || startup.EVMState == nil ||
		string(startup.BitcoinSnapshot) != "validated-btc-genesis-snapshot" ||
		startup.EVMDescriptor.Root != root ||
		startup.ChainConfig.ChainID.String() != ProductionChainID {
		t.Fatal("startup did not recover the exact paired BTC/EVM generation")
	}
}

func TestOpenCanonicalStartupFailsClosedWithoutPairedHEAD(t *testing.T) {
	dataDir := t.TempDir()
	profilePath := filepath.Join(dataDir, "evm-consensus.json")
	writeStartupProfile(t, profilePath)
	if _, err := OpenCanonicalStartup(dataDir, profilePath); err == nil {
		t.Fatal("startup accepted missing paired BTC/EVM HEAD")
	}
}
