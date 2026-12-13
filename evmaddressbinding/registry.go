// Package evmaddressbinding defines a fail-closed, network-scoped EVM address
// ownership registry. A production secp256k1/EIP-191 recovery implementation must
// be injected; this package intentionally ships no permissive/default verifier.
package evmaddressbinding

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const challengeTTL = 5 * time.Minute

var addressPattern = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)

// PersonalSignVerifier must recover the signer from the exact EIP-191
// personal_sign message bytes and a 65-byte secp256k1 signature. Implementations
// must validate v/r/s, reject malleable signatures, and return a checksummed or
// lowercase 20-byte EVM address. Chain/genesis replay protection is in the message.
type PersonalSignVerifier interface {
	RecoverPersonalSignAddress(message []byte, signatureHex string) (string, error)
}

type Binding struct {
	AccountID string    `json:"account_id"`
	ChainID uint64      `json:"chain_id"`
	GenesisHash string  `json:"genesis_hash"`
	Address string      `json:"address"`
	BoundAt time.Time   `json:"bound_at"`
}

type Challenge struct {
	AccountID string
	ChainID uint64
	GenesisHash string
	Address string
	Nonce string
	ExpiresAt time.Time
}

type diskState struct {
	Version int `json:"version"`
	Bindings map[string]Binding `json:"bindings"`
}

type Registry struct {
	mu sync.Mutex
	path string
	verifier PersonalSignVerifier
	bindings map[string]Binding
	challenges map[string]Challenge
	now func() time.Time
}

// OpenWithEIP191 configures the concrete secp256k1/EIP-191 verifier.
func OpenWithEIP191(path string) (*Registry, error) {
	return Open(path, EIP191Verifier{})
}

func Open(path string, verifier PersonalSignVerifier) (*Registry, error) {
	if strings.TrimSpace(path)=="" { return nil, errors.New("registry path is required") }
	if verifier==nil { return nil, errors.New("an audited EIP-191 signature verifier is required") }
	r:=&Registry{path:path,verifier:verifier,bindings:map[string]Binding{},challenges:map[string]Challenge{},now:time.Now}
	data,err:=os.ReadFile(path)
	if err==nil {
		var state diskState
		if err=json.Unmarshal(data,&state);err!=nil{return nil,fmt.Errorf("decode EVM binding registry: %w",err)}
		if state.Version!=1||state.Bindings==nil{return nil,errors.New("EVM binding registry version or state invalid")}
		for key,b:=range state.Bindings {
			if key!=bindingKey(b.ChainID,b.GenesisHash,b.Address)||!validBinding(b){return nil,errors.New("EVM binding registry integrity validation failed")}
		}
		r.bindings=state.Bindings
	} else if !os.IsNotExist(err) { return nil,err }
	return r,nil
}

func validBinding(b Binding) bool {
	return strings.TrimSpace(b.AccountID)!="" && b.ChainID>0 &&
		isHash(b.GenesisHash) && addressPattern.MatchString(b.Address)
}
func isHash(s string) bool {
	if len(s)!=66||!strings.HasPrefix(strings.ToLower(s),"0x"){return false}
	_,err:=hex.DecodeString(s[2:]);return err==nil
}
func bindingKey(chainID uint64, genesis,address string) string {
	return fmt.Sprintf("%d:%s:%s",chainID,strings.ToLower(genesis),strings.ToLower(address))
}

// IssueChallenge requires accountID from trusted server-side authentication.
func (r *Registry) IssueChallenge(authenticatedAccountID string, chainID uint64, genesisHash,address string) (Challenge,error) {
	r.mu.Lock();defer r.mu.Unlock()
	if strings.TrimSpace(authenticatedAccountID)==""||chainID==0||!isHash(genesisHash)||!addressPattern.MatchString(address) {
		return Challenge{},errors.New("authenticated account, chain identity, genesis hash, and EVM address are required")
	}
	var nonce [32]byte
	if _,err:=rand.Read(nonce[:]);err!=nil{return Challenge{},err}
	c:=Challenge{AccountID:authenticatedAccountID,ChainID:chainID,GenesisHash:strings.ToLower(genesisHash),Address:strings.ToLower(address),Nonce:hex.EncodeToString(nonce[:]),ExpiresAt:r.now().Add(challengeTTL)}
	r.challenges[c.Nonce]=c
	return c,nil
}

// SigningMessage is an EIP-191 personal_sign payload with explicit local-account,
// EVM chain ID, genesis hash, address, nonce and expiry domain separation.
func SigningMessage(c Challenge) []byte {
	return []byte(fmt.Sprintf("GROSS CHAIN EVM ADDRESS BINDING v1\nAccount: %s\nChain ID: %d\nGenesis: %s\nAddress: %s\nNonce: %s\nExpires: %s",
		c.AccountID,c.ChainID,strings.ToLower(c.GenesisHash),strings.ToLower(c.Address),c.Nonce,c.ExpiresAt.UTC().Format(time.RFC3339Nano)))
}

// Confirm consumes the nonce before signature verification, preventing retries
// after any failed attempt. The injected verifier must perform actual secp256k1
// recovery; a mock verifier is suitable only for unit tests.
func (r *Registry) Confirm(nonce,signatureHex string) (Binding,error) {
	r.mu.Lock();defer r.mu.Unlock()
	c,ok:=r.challenges[nonce];if !ok{return Binding{},errors.New("unknown or already consumed EVM challenge")}
	delete(r.challenges,nonce)
	if !r.now().Before(c.ExpiresAt){return Binding{},errors.New("EVM address challenge expired")}
	recovered,err:=r.verifier.RecoverPersonalSignAddress(SigningMessage(c),signatureHex)
	if err!=nil{return Binding{},fmt.Errorf("EVM signature recovery failed: %w",err)}
	if !addressPattern.MatchString(recovered)||strings.ToLower(recovered)!=c.Address{return Binding{},errors.New("EVM signature does not control the challenged address")}
	key:=bindingKey(c.ChainID,c.GenesisHash,c.Address)
	if prior,exists:=r.bindings[key];exists&&prior.AccountID!=c.AccountID{return Binding{},errors.New("EVM address is already bound to another account on this network")}
	b:=Binding{AccountID:c.AccountID,ChainID:c.ChainID,GenesisHash:c.GenesisHash,Address:c.Address,BoundAt:r.now().UTC()}
	next:=make(map[string]Binding,len(r.bindings)+1);for k,v:=range r.bindings{next[k]=v};next[key]=b
	if err:=r.persist(next);err!=nil{return Binding{},err}
	r.bindings=next
	return b,nil
}

func (r *Registry) Lookup(chainID uint64,genesisHash,address string)(Binding,bool) {
	r.mu.Lock();defer r.mu.Unlock()
	b,ok:=r.bindings[bindingKey(chainID,genesisHash,address)];return b,ok
}

func (r *Registry) persist(bindings map[string]Binding) error {
	dir:=filepath.Dir(r.path);if err:=os.MkdirAll(dir,0700);err!=nil{return err}
	data,err:=json.MarshalIndent(diskState{Version:1,Bindings:bindings},"","  ");if err!=nil{return err}
	tmp:=r.path+".tmp";f,err:=os.OpenFile(tmp,os.O_CREATE|os.O_TRUNC|os.O_WRONLY,0600);if err!=nil{return err}
	if _,err=f.Write(data);err!=nil{_ = f.Close();_ = os.Remove(tmp);return err}
	if err=f.Sync();err!=nil{_ = f.Close();_ = os.Remove(tmp);return err}
	if err=f.Close();err!=nil{_ = os.Remove(tmp);return err}
	if err=os.Rename(tmp,r.path);err!=nil{_ = os.Remove(tmp);return err}
	d,err:=os.Open(dir);if err!=nil{return err};defer d.Close();return d.Sync()
}
