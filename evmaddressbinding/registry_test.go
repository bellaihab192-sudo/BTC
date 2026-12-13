package evmaddressbinding

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeVerifier struct { address string; fail bool; seen []byte }
func (f *fakeVerifier) RecoverPersonalSignAddress(message []byte, signature string)(string,error){
	f.seen=append([]byte(nil),message...)
	if f.fail||signature!="test-signature"{return "",errors.New("invalid test signature")}
	return f.address,nil
}

func TestNetworkScopedEVMAddressBindingAndReplayProtection(t *testing.T){
	address:="0x1234567890abcdef1234567890abcdef12345678"
	v:=&fakeVerifier{address:address}
	path:=filepath.Join(t.TempDir(),"registry.json")
	r,err:=Open(path,v);if err!=nil{t.Fatal(err)}
	c,err:=r.IssueChallenge("authenticated-account",1,"0x"+strings.Repeat("ab",32),address);if err!=nil{t.Fatal(err)}
	b,err:=r.Confirm(c.Nonce,"test-signature");if err!=nil{t.Fatal(err)}
	if b.AccountID!="authenticated-account"||b.ChainID!=1||b.Address!=address{t.Fatal("incorrect EVM binding")}
	if _,err=r.Confirm(c.Nonce,"test-signature");err==nil{t.Fatal("challenge replay accepted")}
	reopened,err:=Open(path,v);if err!=nil{t.Fatal(err)}
	if got,ok:=reopened.Lookup(1,"0x"+strings.Repeat("ab",32),address);!ok||got.AccountID!=b.AccountID{t.Fatal("binding not persisted")}
	if _,ok:=reopened.Lookup(56,"0x"+strings.Repeat("ab",32),address);ok{t.Fatal("binding leaked across chain IDs")}
}

func TestRejectsWrongAddressAndConsumesFailedChallenge(t *testing.T){
	v:=&fakeVerifier{address:"0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	r,err:=Open(filepath.Join(t.TempDir(),"registry.json"),v);if err!=nil{t.Fatal(err)}
	c,err:=r.IssueChallenge("acct",56,"0x"+strings.Repeat("cd",32),"0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb");if err!=nil{t.Fatal(err)}
	if _,err=r.Confirm(c.Nonce,"test-signature");err==nil{t.Fatal("wrong recovered address accepted")}
	if _,err=r.Confirm(c.Nonce,"test-signature");err==nil{t.Fatal("failed challenge was reusable")}
}

func TestRejectsMissingVerifierAndExpiredChallenge(t *testing.T){
	if _,err:=Open(filepath.Join(t.TempDir(),"registry.json"),nil);err==nil{t.Fatal("nil verifier accepted")}
	v:=&fakeVerifier{address:"0x1234567890abcdef1234567890abcdef12345678"}
	r,err:=Open(filepath.Join(t.TempDir(),"registry.json"),v);if err!=nil{t.Fatal(err)}
	now:=time.Now().UTC();r.now=func()time.Time{return now}
	c,err:=r.IssueChallenge("acct",1,"0x"+strings.Repeat("ab",32),v.address);if err!=nil{t.Fatal(err)}
	now=now.Add(challengeTTL+time.Second)
	if _,err=r.Confirm(c.Nonce,"test-signature");err==nil{t.Fatal("expired challenge accepted")}
}

func TestRejectsInvalidNetworkAndAddressInputs(t *testing.T){
	v:=&fakeVerifier{}
	r,err:=Open(filepath.Join(t.TempDir(),"registry.json"),v);if err!=nil{t.Fatal(err)}
	if _,err=r.IssueChallenge("acct",0,"0x"+strings.Repeat("ab",32),"0x1234");err==nil{t.Fatal("invalid network/address accepted")}
	if _,err=r.IssueChallenge("",1,"0x"+strings.Repeat("ab",32),"0x1234567890abcdef1234567890abcdef12345678");err==nil{t.Fatal("unauthenticated account accepted")}
}
