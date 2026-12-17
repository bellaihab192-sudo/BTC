package addressbinding

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"testing"
	"time"
)

func testKey(t *testing.T)(ed25519.PublicKey,ed25519.PrivateKey,string) {
	t.Helper()
	pub,priv,err:=ed25519.GenerateKey(rand.Reader);if err!=nil{t.Fatal(err)}
	h:=sha256ForTest(pub)
	return pub,priv,addressPrefix+hex.EncodeToString(h[:])
}
func sha256ForTest(b []byte) [32]byte { return sha256.Sum256(b) }

func TestChallengeProofBindsAddressToAuthenticatedAccount(t *testing.T) {
	path:=filepath.Join(t.TempDir(),"registry.json")
	r,err:=Open(path,"mainnet-genesis-123");if err!=nil{t.Fatal(err)}
	pub,priv,address:=testKey(t)
	c,err:=r.IssueChallenge("account-from-auth-middleware",address,hex.EncodeToString(pub));if err!=nil{t.Fatal(err)}
	sig:=ed25519.Sign(priv,SigningMessage("mainnet-genesis-123",c))
	b,err:=r.Confirm(c.Nonce,hex.EncodeToString(sig));if err!=nil{t.Fatal(err)}
	if b.AccountID!="account-from-auth-middleware"||b.Address!=address{t.Fatal("wrong account/address binding")}
	if _,err=r.Confirm(c.Nonce,hex.EncodeToString(sig));err==nil{t.Fatal("challenge replay accepted")}
	reopened,err:=Open(path,"mainnet-genesis-123");if err!=nil{t.Fatal(err)}
	got,ok:=reopened.Lookup(address);if !ok||got.AccountID!=b.AccountID{t.Fatal("binding did not persist")}
}

func TestRejectsWrongKeyAndCrossAccountAddressClaim(t *testing.T) {
	r,err:=Open(filepath.Join(t.TempDir(),"registry.json"),"genesis");if err!=nil{t.Fatal(err)}
	pub,priv,address:=testKey(t)
	c,err:=r.IssueChallenge("acct-a",address,hex.EncodeToString(pub));if err!=nil{t.Fatal(err)}
	otherPub,otherPriv,_:=testKey(t)
	_ = otherPub
	badSig:=ed25519.Sign(otherPriv,SigningMessage("genesis",c))
	if _,err=r.Confirm(c.Nonce,hex.EncodeToString(badSig));err==nil{t.Fatal("wrong-key signature accepted")}
	c,err=r.IssueChallenge("acct-a",address,hex.EncodeToString(pub));if err!=nil{t.Fatal(err)}
	sig:=ed25519.Sign(priv,SigningMessage("genesis",c))
	if _,err=r.Confirm(c.Nonce,hex.EncodeToString(sig));err!=nil{t.Fatal(err)}
	c,err=r.IssueChallenge("acct-b",address,hex.EncodeToString(pub));if err!=nil{t.Fatal(err)}
	sig=ed25519.Sign(priv,SigningMessage("genesis",c))
	if _,err=r.Confirm(c.Nonce,hex.EncodeToString(sig));err==nil{t.Fatal("address takeover by another account accepted")}
}

func TestChallengeExpiresAndNetworkDomainIsSigned(t *testing.T) {
	r,err:=Open(filepath.Join(t.TempDir(),"registry.json"),"genesis-a");if err!=nil{t.Fatal(err)}
	pub,priv,address:=testKey(t)
	now:=time.Now().UTC()
	r.now=func()time.Time{return now}
	c,err:=r.IssueChallenge("acct",address,hex.EncodeToString(pub));if err!=nil{t.Fatal(err)}
	sigForA:=ed25519.Sign(priv,SigningMessage("genesis-a",c))
	if ed25519.Verify(pub,SigningMessage("genesis-b",c),sigForA){t.Fatal("signature was valid across network genesis domains")}
	now=now.Add(challengeTTL+time.Second)
	sig:=ed25519.Sign(priv,SigningMessage("genesis-a",c))
	if _,err=r.Confirm(c.Nonce,hex.EncodeToString(sig));err==nil{t.Fatal("expired challenge accepted")}
}
