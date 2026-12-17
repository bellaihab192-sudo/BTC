from pathlib import Path
import sys

root = Path(sys.argv[1])
path = root / "internal/p2p/p2p_test.go"
source = path.read_text()
old = """\tselect {
\tcase received := <-got:
\t\tif received.ID != tx.ID {
\t\t\tt.Fatalf("got %q, want %q", received.ID, tx.ID)
\t\t}
\tcase <-done:
\t\tt.Fatal("connection closed before transaction dispatch")
\t}
"""
new = """\tcheckReceived := func(received core.Transaction) {
\t\tt.Helper()
\t\tif received.ID != tx.ID {
\t\t\tt.Fatalf("got %q, want %q", received.ID, tx.ID)
\t\t}
\t}
\tselect {
\tcase received := <-got:
\t\tcheckReceived(received)
\tcase <-done:
\t\t// handle returns immediately after dispatch. The callback may have
\t\t// filled the buffered channel just before done became ready; inspect
\t\t// that channel before reporting a dispatch failure.
\t\tselect {
\t\tcase received := <-got:
\t\t\tcheckReceived(received)
\t\tdefault:
\t\t\tt.Fatal("connection closed before transaction dispatch")
\t\t}
\t}
"""
if old not in source:
    if "checkReceived := func(received core.Transaction)" in source:
        print("internal p2p test race fix already installed")
        raise SystemExit(0)
    raise SystemExit("expected flaky select block not found; refusing to patch")
path.write_text(source.replace(old, new, 1))
print("fixed race in internal/p2p transaction dispatch test")
