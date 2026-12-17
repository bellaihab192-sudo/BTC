from pathlib import Path
import sys

path = Path(sys.argv[1])
source = path.read_text()
old = '''\t\tif e := acceptPending(tx); e != nil {
\t\t\tif errors.Is(e, errInputReserved) {
\t\t\t\thttp.Error(w, "input already reserved by pending transaction", http.StatusConflict)
\t\t\t} else {
\t\t\t\thttp.Error(w, e.Error(), http.StatusBadRequest)
\t\t\t}
\t\t\treturn
\t\t}
\t\tnode.BroadcastTransaction(tx)
\t\tjson.NewEncoder(w).Encode(map[string]string{"status": "accepted_and_relayed_to_known_peers", "txid": tx.ID})'''
new = '''\t\tif e := acceptPending(tx); e != nil {
\t\t\tif errors.Is(e, errInputReserved) {
\t\t\t\thttp.Error(w, "input already reserved by pending transaction", http.StatusConflict)
\t\t\t} else {
\t\t\t\thttp.Error(w, e.Error(), http.StatusBadRequest)
\t\t\t}
\t\t\treturn
\t\t}
\t\trelay := node.BroadcastTransaction(tx)
\t\tw.Header().Set("Content-Type", "application/json")
\t\tw.Header().Set("Cache-Control", "no-store")
\t\tif relay.AcceptedPeers > 0 {
\t\t\tjson.NewEncoder(w).Encode(map[string]any{
\t\t\t\t"status": "accepted_and_acknowledged_by_peers",
\t\t\t\t"txid": tx.ID,
\t\t\t\t"local_mempool": "accepted_and_persisted",
\t\t\t\t"relay": relay,
\t\t\t})
\t\t\treturn
\t\t}
\t\tw.WriteHeader(http.StatusAccepted)
\t\tjson.NewEncoder(w).Encode(map[string]any{
\t\t\t"status": "accepted_locally_relay_unconfirmed",
\t\t\t"txid": tx.ID,
\t\t\t"local_mempool": "accepted_and_persisted",
\t\t\t"warning": "No peer acknowledged acceptance; do not treat this transaction as delivered to the recipient.",
\t\t\t"relay": relay,
\t\t})'''
if old not in source:
    if 'accepted_and_acknowledged_by_peers' in source and 'accepted_locally_relay_unconfirmed' in source:
        print("wallet relay response already installed")
        raise SystemExit(0)
    raise SystemExit("expected production /tx handler was not found; refusing to patch an unknown source")
path.write_text(source.replace(old, new, 1))
print("installed truthful production /tx peer-acknowledgement response")
