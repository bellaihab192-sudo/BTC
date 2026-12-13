package depositledger

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T)(Binding,FinalizedEvent){
	t.Helper()
	pub,_,err:=ed25519.GenerateKey(rand.Reader);if err!=nil{t.Fatal(err)}
	h:=sha256.Sum256(pub)
	address:="btc"+hex.EncodeToString(h[:])
	return Binding{AccountID:"account-1",Address:address,PublicKey:hex.EncodeToString(pub)},FinalizedEvent{
		EventID:"event-001",NetworkID:"btc-mainnet-v10",NetworkGenesis:"genesis-001",AssetKey:"ethereum:erc20:USDC",
		TxID:"0xtx",BlockID:"0xblock",To:address,AmountBaseUnits:"1250000",Decimals:6,Finality:20,RequiredFinality:12,
		State:"finalized",VerificationSource:"verified-observer",
	}
}
func TestOnlyFinalizedBoundDepositIsCreditedOnce(t *testing.T){
	path:=filepath.Join(t.TempDir(),"ledger.json")
	l,err:=Open(path,"btc-mainnet-v10","genesis-001");if err!=nil{t.Fatal(err)}
	b,e:=fixture(t)
	first,created,err:=l.ApplyFinalizedDeposit(b,e);if err!=nil||!created{t.Fatalf("credit failed: %v %v",created,err)}
	second,created,err:=l.ApplyFinalizedDeposit(b,e);if err!=nil||created||second.PayloadHash!=first.PayloadHash{t.Fatalf("duplicate was not idempotent: %v %v",created,err)}
	balance,err:=l.Balance(b.AccountID,e.AssetKey);if err!=nil||balance!="1250000"{t.Fatalf("balance=%s err=%v",balance,err)}
	reopened,err:=Open(path,"btc-mainnet-v10","genesis-001");if err!=nil{t.Fatal(err)}
	balance,err=reopened.Balance(b.AccountID,e.AssetKey);if err!=nil||balance!="1250000"{t.Fatalf("persisted balance=%s err=%v",balance,err)}
}
func TestRejectsUnfinalizedWrongAddressAndWrongNetwork(t *testing.T){
	l,_:=Open(filepath.Join(t.TempDir(),"ledger.json"),"btc-mainnet-v10","genesis-001")
	b,e:=fixture(t)
	cases:=[]struct{name string;mutate func(*Binding,*FinalizedEvent)}{
		{"unfinalized",func(_ *Binding,e *FinalizedEvent){e.State="confirming"}},
		{"insufficient finality",func(_ *Binding,e *FinalizedEvent){e.Finality=2}},
		{"wrong recipient",func(_ *Binding,e *FinalizedEvent){e.To="btc"+strings.Repeat("0",64)}},
		{"wrong genesis",func(_ *Binding,e *FinalizedEvent){e.NetworkGenesis="other"}},
		{"wrong network",func(_ *Binding,e *FinalizedEvent){e.NetworkID="other"}},
		{"wrong public key",func(b *Binding,_ *FinalizedEvent){b.PublicKey=strings.Repeat("00",32)}},
	}
	for _,tc:=range cases{t.Run(tc.name,func(t *testing.T){bb,ee:=b,e;tc.mutate(&bb,&ee);if _,_,err:=l.ApplyFinalizedDeposit(bb,ee);err==nil{t.Fatal("unsafe deposit was credited")}})}
}
func TestRejectsConflictingReplayAndInvalidAmounts(t *testing.T){
	l,_:=Open(filepath.Join(t.TempDir(),"ledger.json"),"btc-mainnet-v10","genesis-001")
	b,e:=fixture(t)
	if _,_,err:=l.ApplyFinalizedDeposit(b,e);err!=nil{t.Fatal(err)}
	changed:=e;changed.AmountBaseUnits="999"
	if _,_,err:=l.ApplyFinalizedDeposit(b,changed);err==nil{t.Fatal("conflicting event replay accepted")}
	invalid:=e;invalid.EventID="event-002";invalid.AmountBaseUnits="-1"
	if _,_,err:=l.ApplyFinalizedDeposit(b,invalid);err==nil{t.Fatal("negative amount accepted")}
}
