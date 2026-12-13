#!/usr/bin/env python3
from pathlib import Path
import sys

main = Path(sys.argv[1])
journal = Path(sys.argv[2])

src = main.read_text()
anchor = '\tjournal, err := bridgejournal.Open(filepath.Join(*data, "gross-chain-journal.json"), core.NetworkID, c.Blocks[0].Hash)\n\tif err != nil {\n\t\tlog.Fatalf("open GROSS CHAIN event journal: %v", err)\n\t}\n'
injection = anchor + '''
	// Optional read-only Bitcoin Mainnet observer ingestion. This records
	// verified observations only; it never creates spendable local-chain credit.
	observerURL := strings.TrimSpace(os.Getenv("BTC_OBSERVER_URL"))
	if observerURL != "" {
		observerToken := strings.TrimSpace(os.Getenv("BTC_OBSERVER_API_TOKEN"))
		if observerToken == "" {
			log.Printf("GROSS CHAIN observer sync disabled: BTC_OBSERVER_API_TOKEN is missing")
		} else if err := bridgejournal.StartBitcoinObserverSync(context.Background(), journal, core.NetworkID, c.Blocks[0].Hash, observerURL, observerToken); err != nil {
			log.Printf("GROSS CHAIN observer sync disabled: %v", err)
		}
	}
'''
if 'StartBitcoinObserverSync(' not in src:
    if anchor not in src:
        raise SystemExit("GROSS CHAIN journal initialization anchor not found")
    src = src.replace(anchor, injection, 1)
main.write_text(src)

j = journal.read_text()
old = '"ingestion_enabled":false'
new = '"ingestion_enabled":observerIngestionEnabled.Load()'
if old in j:
    j = j.replace(old, new, 1)
elif new not in j:
    raise SystemExit("journal ingestion status field anchor not found")
journal.write_text(j)
print("read-only Bitcoin observer sync adapter wired into production node")
