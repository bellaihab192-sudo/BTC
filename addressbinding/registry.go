package addressbinding

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const addressPrefix = "btc"
const challengeTTL = 5 * time.Minute

type Binding struct {
	AccountID string    `json:"account_id"`
	Address   string    `json:"address"`
	PublicKey string    `json:"public_key"`
	BoundAt   time.Time `json:"bound_at"`
}
type diskState struct {
	Version int                `json:"version"`
	Genesis string              `json:"network_genesis"`
	Bindings map[string]Binding `json:"bindings_by_address"`
}
type Challenge struct {
	AccountID string
	Address string
	PublicKey string
	Nonce string
	ExpiresAt time.Time
}
type Registry struct {
	mu sync.Mutex
	path string
	genesis string
	bindings map[string]Binding
	challenges map[string]Challenge
	now func() time.Time
}

func Open(path, genesis string) (*Registry,error) {
	if strings.TrimSpace(path)=="" || strings.TrimSpace(genesis)=="" { return nil,errors.New("registry path and immutable network genesis are required") }
	r:=&Registry{path:path,genesis:genesis,bindings:map[string]Binding{},challenges:map[string]Challenge{},now:time.Now}
	b,err:=os.ReadFile(path)
	if err==nil {
		var st diskState
		if err=json.Unmarshal(b,&st);err!=nil{return nil,fmt.Errorf("decode address registry: %w",err)}
		if st.Version!=1 || st.Genesis!=genesis || st.Bindings==nil{return nil,errors.New("address registry identity or version mismatch")}
		for address,binding:=range st.Bindings {
			if address!=binding.Address || !validBinding(binding) { return nil,errors.New("address registry integrity validation failed") }
		}
		r.bindings=st.Bindings
	} else if !os.IsNotExist(err) { return nil,err }
	return r,nil
}

func validBinding(b Binding) bool {
	pub,err:=hex.DecodeString(b.PublicKey)
	if err!=nil || len(pub)!=ed25519.PublicKeySize || b.AccountID=="" { return false }
	h:=sha256.Sum256(pub)
	return b.Address==addressPrefix+hex.EncodeToString(h[:])
}

// IssueChallenge must receive the account ID from trusted server-side authentication,
// never from an untrusted request field.
func (r *Registry) IssueChallenge(authenticatedAccountID,address,publicKey string) (Challenge,error) {
	r.mu.Lock(); defer r.mu.Unlock()
	if strings.TrimSpace(authenticatedAccountID)=="" { return Challenge{},errors.New("authenticated account identity is required") }
	pub,err:=hex.DecodeString(publicKey)
	if err!=nil || len(pub)!=ed25519.PublicKeySize { return Challenge{},errors.New("invalid Ed25519 public key") }
	h:=sha256.Sum256(pub)
	if address!=addressPrefix+hex.EncodeToString(h[:]) { return Challenge{},errors.New("public key does not control the supplied network address") }
	var nonce [32]byte
	if _,err=rand.Read(nonce[:]);err!=nil{return Challenge{},err}
	c:=Challenge{AccountID:authenticatedAccountID,Address:address,PublicKey:strings.ToLower(publicKey),Nonce:hex.EncodeToString(nonce[:]),ExpiresAt:r.now().Add(challengeTTL)}
	r.challenges[c.Nonce]=c
	return c,nil
}

func SigningMessage(genesis string,c Challenge) []byte {
	return []byte("GROSS-CHAIN-ADDRESS-BINDING-v1\n"+genesis+"\n"+c.AccountID+"\n"+c.Address+"\n"+c.PublicKey+"\n"+c.Nonce+"\n"+c.ExpiresAt.UTC().Format(time.RFC3339Nano))
}

// Confirm consumes the one-time challenge and persists the account/address binding.
// It proves key control; it does not itself authenticate the account or credit deposits.
func (r *Registry) Confirm(nonce,signatureHex string) (Binding,error) {
	r.mu.Lock(); defer r.mu.Unlock()
	c,ok:=r.challenges[nonce]
	if !ok { return Binding{},errors.New("unknown or already consumed challenge") }
	delete(r.challenges,nonce)
	if !r.now().Before(c.ExpiresAt) { return Binding{},errors.New("address binding challenge expired") }
	sig,err:=hex.DecodeString(signatureHex)
	if err!=nil || len(sig)!=ed25519.SignatureSize { return Binding{},errors.New("invalid Ed25519 signature encoding") }
	pub,_:=hex.DecodeString(c.PublicKey)
	if !ed25519.Verify(ed25519.PublicKey(pub),SigningMessage(r.genesis,c),sig) { return Binding{},errors.New("address ownership signature verification failed") }
	if prior,exists:=r.bindings[c.Address];exists && prior.AccountID!=c.AccountID { return Binding{},errors.New("address is already bound to another account") }
	b:=Binding{AccountID:c.AccountID,Address:c.Address,PublicKey:c.PublicKey,BoundAt:r.now().UTC()}
	next:=make(map[string]Binding,len(r.bindings)+1)
	for k,v:=range r.bindings { next[k]=v }
	next[b.Address]=b
	if err:=r.persist(next);err!=nil{return Binding{},err}
	r.bindings=next
	return b,nil
}

func (r *Registry) Lookup(address string) (Binding,bool) {
	r.mu.Lock(); defer r.mu.Unlock()
	b,ok:=r.bindings[address]
	return b,ok
}
func (r *Registry) persist(bindings map[string]Binding) error {
	dir:=filepath.Dir(r.path)
	if err:=os.MkdirAll(dir,0700);err!=nil{return err}
	data,err:=json.MarshalIndent(diskState{Version:1,Genesis:r.genesis,Bindings:bindings},"","  ")
	if err!=nil{return err}
	tmp:=r.path+".tmp"
	f,err:=os.OpenFile(tmp,os.O_CREATE|os.O_TRUNC|os.O_WRONLY,0600);if err!=nil{return err}
	if _,err=f.Write(data);err!=nil{_ = f.Close();_ = os.Remove(tmp);return err}
	if err=f.Sync();err!=nil{_ = f.Close();_ = os.Remove(tmp);return err}
	if err=f.Close();err!=nil{_ = os.Remove(tmp);return err}
	if err=os.Rename(tmp,r.path);err!=nil{_ = os.Remove(tmp);return err}
	d,err:=os.Open(dir);if err!=nil{return err};defer d.Close()
	return d.Sync()
}
