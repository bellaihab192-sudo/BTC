package withdrawal

import (
	"crypto/ed25519"
	"encoding/hex"
	"strings"
	"testing"

	"bitcoin-core-v3/internal/core"
)

func testReserveChain(t *testing.T, tagged bool, coinbase bool) (*core.Chain, string, string, string) {
	t.Helper()
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed { seed[i] = byte(i+1) }
	private := ed25519.NewKeyFromSeed(seed)
	reserve := core.Address(private.Public().(ed25519.PublicKey))
	recipientSeed := make([]byte, ed25519.SeedSize)
	for i := range recipientSeed { recipientSeed[i] = byte(200-i) }
	recipient := core.Address(ed25519.NewKeyFromSeed(recipientSeed).Public().(ed25519.PublicKey))
	chain := core.NewGenesis(1)
	txid := strings.Repeat("a",64)
	outpoint := core.Outpoint{TxID:txid,Index:0}
	output := core.TxOutput{Value:10000,Address:reserve,AssetID:core.AssetID}
	if tagged { output.PoolID="official-reserve-pool" }
	chain.UTXOs[core.Key(outpoint)] = core.UTXO{Outpoint:outpoint,Output:output,Coinbase:coinbase,Height:0}
	return chain,reserve,recipient,hex.EncodeToString(seed)
}

func TestNativeReserveSigningKeyMatches(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed { seed[i] = byte(i + 1) }
	private := ed25519.NewKeyFromSeed(seed)
	reserve := core.Address(private.Public().(ed25519.PublicKey))
	seedHex := hex.EncodeToString(seed)
	if !NativeReserveSigningKeyMatches(seedHex, reserve) {
		t.Fatal("matching seed must verify against the official reserve address")
	}
	if NativeReserveSigningKeyMatches(seedHex, reserve+"x") {
		t.Fatal("different reserve address must not verify")
	}
	if NativeReserveSigningKeyMatches("not-hex", reserve) {
		t.Fatal("invalid seed must not verify")
	}
	if NativeReserveSigningKeyMatches("", reserve) {
		t.Fatal("missing seed must not verify")
	}
}

func TestSignNativeReserveWithdrawalCreatesConsensusValidTransaction(t *testing.T) {
	chain,reserve,destination,seed := testReserveChain(t,false,false)
	result,err:=SignNativeReserveWithdrawal(chain,reserve,seed,NativeReserveSignRequest{
		NetworkID:"btc-native",ChainID:core.NetworkID,ReserveAddress:reserve,
		Destination:destination,AmountSatoshis:6000,FeeSatoshis:1000,
		Inputs:[]NativeReserveInput{{TxID:strings.Repeat("a",64),Index:0}},
	})
	if err!=nil { t.Fatal(err) }
	if !result.Signed || result.Broadcast || result.TxID!=result.Transaction.ID {
		t.Fatalf("unexpected signer result: %+v",result)
	}
	if result.InputSatoshis!=10000 || result.ChangeSatoshis!=3000 || result.FeeSatoshis!=1000 {
		t.Fatalf("incorrect native reserve accounting: %+v",result)
	}
	if err:=chain.ValidateTransaction(result.Transaction);err!=nil { t.Fatalf("signed tx is not consensus valid: %v",err) }
}

func TestSignNativeReserveWithdrawalRejectsWrongReserveKey(t *testing.T) {
	chain,reserve,destination,_:=testReserveChain(t,false,false)
	other:=make([]byte,ed25519.SeedSize)
	_,err:=SignNativeReserveWithdrawal(chain,reserve,hex.EncodeToString(other),NativeReserveSignRequest{
		NetworkID:"btc-native",ChainID:core.NetworkID,ReserveAddress:reserve,
		Destination:destination,AmountSatoshis:1000,FeeSatoshis:100,
		Inputs:[]NativeReserveInput{{TxID:strings.Repeat("a",64),Index:0}},
	})
	if err==nil || !strings.Contains(err.Error(),"does not control") { t.Fatalf("expected reserve key mismatch, got %v",err) }
}

func TestSignNativeReserveWithdrawalRejectsTaggedReserveOutput(t *testing.T) {
	chain,reserve,destination,seed:=testReserveChain(t,true,false)
	_,err:=SignNativeReserveWithdrawal(chain,reserve,seed,NativeReserveSignRequest{
		NetworkID:"btc-native",ChainID:core.NetworkID,ReserveAddress:reserve,
		Destination:destination,AmountSatoshis:1000,FeeSatoshis:100,
		Inputs:[]NativeReserveInput{{TxID:strings.Repeat("a",64),Index:0}},
	})
	if err==nil || !strings.Contains(err.Error(),"tagged liquidity") { t.Fatalf("expected tagged output rejection, got %v",err) }
}

func TestSignNativeReserveWithdrawalRejectsImmatureCoinbase(t *testing.T) {
	chain,reserve,destination,seed:=testReserveChain(t,false,true)
	_,err:=SignNativeReserveWithdrawal(chain,reserve,seed,NativeReserveSignRequest{
		NetworkID:"btc-native",ChainID:core.NetworkID,ReserveAddress:reserve,
		Destination:destination,AmountSatoshis:1000,FeeSatoshis:100,
		Inputs:[]NativeReserveInput{{TxID:strings.Repeat("a",64),Index:0}},
	})
	if err==nil || !strings.Contains(err.Error(),"immature coinbase") { t.Fatalf("expected immature coinbase rejection, got %v",err) }
}

func TestSignNativeReserveWithdrawalRejectsWrongChain(t *testing.T) {
	chain,reserve,destination,seed:=testReserveChain(t,false,false)
	_,err:=SignNativeReserveWithdrawal(chain,reserve,seed,NativeReserveSignRequest{
		NetworkID:"bitcoin-mainnet",ChainID:core.NetworkID,ReserveAddress:reserve,
		Destination:destination,AmountSatoshis:1000,FeeSatoshis:100,
		Inputs:[]NativeReserveInput{{TxID:strings.Repeat("a",64),Index:0}},
	})
	if err==nil { t.Fatal("expected wrong network rejection") }
}
