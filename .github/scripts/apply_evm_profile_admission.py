#!/usr/bin/env python3
"""Wire strict EVM consensus-profile admission into node startup without activation."""
from pathlib import Path
import sys

root = Path(sys.argv[1])
main = root / "cmd/node/main.go"
source = main.read_text()

def once(old, new, label):
    global source
    if new in source:
        return
    if source.count(old) != 1:
        raise SystemExit(f"{label}: expected exactly one insertion anchor")
    source = source.replace(old, new, 1)

once(
    '\t"bitcoin-core-v3/internal/core"\n',
    '\t"bitcoin-core-v3/internal/core"\n\tevm "bitcoin-core-v3/internal/evm"\n',
    "EVM package import",
)
once(
    '\tnewWallet := flag.String("new-wallet", "", "create wallet file and exit")\n',
    '\tnewWallet := flag.String("new-wallet", "", "create wallet file and exit")\n'
    '\tevmProfilePath := flag.String("evm-consensus-profile", "", "optional explicitly approved EVM consensus profile JSON")\n',
    "EVM profile flag",
)
once(
    '\tif e := os.MkdirAll(*data, 0700); e != nil {\n',
    '\tevmProfileConfigured := false\n'
    '\tevmProfileFingerprint := ""\n'
    '\tevmProfileChainID := ""\n'
    '\tif strings.TrimSpace(*evmProfilePath) != "" {\n'
    '\t\tprofile, fingerprint, profileErr := evm.LoadConsensusProfile(*evmProfilePath)\n'
    '\t\tif profileErr != nil {\n'
    '\t\t\tlog.Fatalf("EVM consensus profile rejected; refusing startup: %v", profileErr)\n'
    '\t\t}\n'
    '\t\tif profile.NetworkID != core.NetworkID {\n'
    '\t\t\tlog.Fatalf("EVM consensus profile network ID %q does not match native BTC network ID %q; refusing startup", profile.NetworkID, core.NetworkID)\n'
    '\t\t}\n'
    '\t\tevmProfileConfigured = true\n'
    '\t\tevmProfileFingerprint = fingerprint\n'
    '\t\tevmProfileChainID = profile.ChainID\n'
    '\t\tlog.Printf("EVM consensus profile admitted (fingerprint=%s); execution remains disabled until canonical transition integration is complete", fingerprint)\n'
    '\t}\n'
    '\tif e := os.MkdirAll(*data, 0700); e != nil {\n',
    "profile admission before node state load",
)
once(
    '\tmux := http.NewServeMux()\n',
    '\tmux := http.NewServeMux()\n'
    '\tmux.HandleFunc("/api/v1/evm/status", func(w http.ResponseWriter, r *http.Request) {\n'
    '\t\tw.Header().Set("Content-Type", "application/json")\n'
    '\t\tw.Header().Set("Cache-Control", "no-store")\n'
    '\t\tif r.Method != http.MethodGet { http.Error(w, "GET required", http.StatusMethodNotAllowed); return }\n'
    '\t\t_ = json.NewEncoder(w).Encode(map[string]any{\n'
    '\t\t\t"network_id": core.NetworkID, "profile_configured": evmProfileConfigured,\n'
    '\t\t\t"chain_id": evmProfileChainID,\n'
    '\t\t\t"profile_fingerprint": evmProfileFingerprint, "consensus_integrated": false,\n'
    '\t\t\t"execution_enabled": false, "block_acceptance_enabled": false,\n'
    '\t\t\t"status": "profile_admission_only_not_activated",\n'
    '\t\t})\n'
    '\t})\n',
    "EVM status endpoint",
)
main.write_text(source)
print("installed strict EVM profile startup admission and non-activation status endpoint")
