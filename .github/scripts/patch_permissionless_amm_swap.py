#!/usr/bin/env python3
from pathlib import Path
import sys

root = Path(sys.argv[1])
types = root / "internal/core/types.go"
tests = root / "internal/core/amm_reserve_consensus_test.go"
src = types.read_text()
old = '''\t\tpubBytes, e := hex.DecodeString(in.PublicKey)
\t\tif e != nil || len(pubBytes) != ed25519.PublicKeySize {
\t\t\treturn errors.New("invalid public key")
\t\t}
\t\tpub := ed25519.PublicKey(pubBytes)
\t\tif Address(pub) != u.Output.Address {
\t\t\treturn errors.New("input owner mismatch")
\t\t}
\t\tsig, e := hex.DecodeString(in.Signature)
\t\tif e != nil || !ed25519.Verify(pub, tx.signingBytes(i), sig) {
\t\t\treturn errors.New("invalid signature")
\t\t}
'''
new = '''\t\t// A pool_swap spends the complete canonical reserve set under the
\t\t// deterministic AMM transition rules below. Reserve UTXOs are protocol
\t\t// state, not trader-authorized inputs, so they must be unsigned. Every
\t\t// non-reserve input (including the trader's inputs) still requires its
\t\t// normal Ed25519 owner signature.
\t\tisPoolReserve := tx.AMMAction == "pool_swap" && tx.AMMPoolID != "" && u.Output.AMMReservePoolID == tx.AMMPoolID
\t\tif isPoolReserve {
\t\t\tif in.PublicKey != "" || in.Signature != "" {
\t\t\t\treturn errors.New("AMM reserve inputs must not carry signatures")
\t\t\t}
\t\t} else {
\t\t\tpubBytes, e := hex.DecodeString(in.PublicKey)
\t\t\tif e != nil || len(pubBytes) != ed25519.PublicKeySize {
\t\t\t\treturn errors.New("invalid public key")
\t\t\t}
\t\t\tpub := ed25519.PublicKey(pubBytes)
\t\t\tif Address(pub) != u.Output.Address {
\t\t\t\treturn errors.New("input owner mismatch")
\t\t\t}
\t\t\tsig, e := hex.DecodeString(in.Signature)
\t\t\tif e != nil || !ed25519.Verify(pub, tx.signingBytes(i), sig) {
\t\t\t\treturn errors.New("invalid signature")
\t\t\t}
\t\t}
'''
if old not in src:
    raise SystemExit("signature validation anchor not found; refusing to patch")
types.write_text(src.replace(old, new, 1))

test_src = tests.read_text()
for func_name in ("TestAMMSwapIsValidatedAgainstCanonicalReserves", "TestAMMSwapCommitsUpdatedReservesIntoBlockUTXOSet"):
    start = test_src.index("func " + func_name)
    next_func = test_src.find("\nfunc ", start + 1)
    if next_func < 0:
        next_func = len(test_src)
    chunk = test_src[start:next_func]
    chunk = chunk.replace("reservePub, reservePriv, err := ed25519.GenerateKey", "reservePub, _, err := ed25519.GenerateKey", 1)
    chunk = chunk.replace("reservePub, reservePriv, _ := ed25519.GenerateKey", "reservePub, _, _ := ed25519.GenerateKey", 1)
    test_src = test_src[:start] + chunk + test_src[next_func:]

old_loop = '''\tfor i := range tx.Inputs {
\t\tkey := reservePriv
\t\tif i == 2 {
\t\t\tkey = traderPriv
\t\t}
\t\tif err := SignInput(&tx, i, key); err != nil {
\t\t\tt.Fatal(err)
\t\t}
\t}'''
new_loop = '''\tif err := SignInput(&tx, 2, traderPriv); err != nil {
\t\tt.Fatal(err)
\t}'''
test_src = test_src.replace(old_loop, new_loop)
old_bad_loop = '''\tfor i := range bad.Inputs {
\t\tkey := reservePriv
\t\tif i == 2 {
\t\t\tkey = traderPriv
\t\t}
\t\tif err := SignInput(&bad, i, key); err != nil {
\t\t\tt.Fatal(err)
\t\t}
\t}'''
new_bad_loop = '''\tif err := SignInput(&bad, 2, traderPriv); err != nil {
\t\tt.Fatal(err)
\t}'''
test_src = test_src.replace(old_bad_loop, new_bad_loop)

marker = 'func TestAMMSwapCommitsUpdatedReservesIntoBlockUTXOSet(t *testing.T) {'
if marker not in test_src:
    raise SystemExit("AMM block test insertion point not found; refusing to patch")
if "TestAMMSwapAllowsUnsignedProtocolReserves" not in test_src:
    test = r'''
func TestAMMSwapAllowsUnsignedProtocolReserves(t *testing.T) {
	reservePub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	traderPub, traderPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	reserveOwner, trader := Address(reservePub), Address(traderPub)
	pool := AMMPoolRegistration{ID: "btc-usd-permissionless", Asset0: "btc:native", Asset1: "token:usd", FeeBPS: 30}
	r0, r1, ti := Outpoint{TxID: "permissionless-reserve-a", Index: 0}, Outpoint{TxID: "permissionless-reserve-b", Index: 0}, Outpoint{TxID: "permissionless-trader", Index: 0}
	utxos := map[string]UTXO{
		Key(r0): {Outpoint: r0, Output: TxOutput{Value: 100_000, Address: reserveOwner, AMMReservePoolID: pool.ID}},
		Key(r1): {Outpoint: r1, Output: TxOutput{Value: 200_000, Address: reserveOwner, AssetID: pool.Asset1, AMMReservePoolID: pool.ID}},
		Key(ti): {Outpoint: ti, Output: TxOutput{Value: 10_000, Address: trader}},
	}
	tx := Transaction{AMMAction: "pool_swap", AMMPoolID: pool.ID,
		Inputs: []TxInput{{Previous: r0}, {Previous: r1}, {Previous: ti}},
		Outputs: []TxOutput{
			{Value: 110_000, Address: reserveOwner, AMMReservePoolID: pool.ID},
			{Value: 181_868, Address: reserveOwner, AssetID: pool.Asset1, AMMReservePoolID: pool.ID},
			{Value: 18_132, Address: trader, AssetID: pool.Asset1},
		}}
	if err := SignInput(&tx, 2, traderPriv); err != nil { t.Fatal(err) }
	tx.RefreshID()
	if err := tx.Validate(utxos); err != nil { t.Fatalf("unsigned protocol reserves with signed trader input rejected: %v", err) }
	if err := validateAMMTransition(tx, utxos, map[string]AMMPoolRegistration{pool.ID: pool}); err != nil { t.Fatalf("permissionless swap transition rejected: %v", err) }

	withReserveSig := tx
	withReserveSig.Inputs = append([]TxInput(nil), tx.Inputs...)
	withReserveSig.Inputs[0].PublicKey = "00"
	withReserveSig.RefreshID()
	if err := withReserveSig.Validate(utxos); err == nil { t.Fatal("signed protocol reserve input accepted") }

	unsignedTrader := tx
	unsignedTrader.Inputs = append([]TxInput(nil), tx.Inputs...)
	unsignedTrader.Inputs[2].PublicKey = ""
	unsignedTrader.Inputs[2].Signature = ""
	unsignedTrader.RefreshID()
	if err := unsignedTrader.Validate(utxos); err == nil { t.Fatal("unsigned trader input accepted") }

	ordinary := tx
	ordinary.AMMAction = ""
	ordinary.AMMPoolID = ""
	ordinary.RefreshID()
	if err := ordinary.Validate(utxos); err == nil { t.Fatal("ordinary transaction bypassed reserve signatures") }
}

'''
    test_src = test_src.replace(marker, test + marker, 1)
tests.write_text(test_src)
print("permissionless AMM reserve-input consensus prototype and regression tests applied")
