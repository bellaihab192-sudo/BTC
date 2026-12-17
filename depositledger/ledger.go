package depositledger

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Binding struct {
	AccountID string
	Address string
	PublicKey string
}
type FinalizedEvent struct {
	EventID string
	NetworkID string
	NetworkGenesis string
	AssetKey string
	TxID string
	BlockID string
	To string
	AmountBaseUnits string
	Decimals uint8
	Finality uint64
	RequiredFinality uint64
	State string
	VerificationSource string
	SourceNetworkID string
	SourceNetworkGenesis string
}
type Credit struct {
	EventID string `json:"event_id"`
	AccountID string `json:"account_id"`
	Address string `json:"address"`
	AssetKey string `json:"asset_key"`
	AmountBaseUnits string `json:"amount_base_units"`
	Decimals uint8 `json:"decimals"`
	CreditedAt time.Time `json:"credited_at"`
	PayloadHash string `json:"payload_hash"`
}
type diskState struct {
	Version int `json:"version"`
	NetworkID string `json:"network_id"`
	NetworkGenesis string `json:"network_genesis"`
	Credits map[string]Credit `json:"credits_by_event_id"`
}
type Ledger struct {
	mu sync.RWMutex
	path string
	networkID string
	genesis string
	verifierKey ed25519.PublicKey
	credits map[string]Credit
	now func() time.Time
}

func Open(path,networkID,genesis string)(*Ledger,error){
	if strings.TrimSpace(path)==""||strings.TrimSpace(networkID)==""||strings.TrimSpace(genesis)==""{return nil,errors.New("ledger path and immutable network identity are required")}
	l:=&Ledger{path:path,networkID:networkID,genesis:genesis,credits:map[string]Credit{},now:time.Now}
	b,err:=os.ReadFile(path)
	if err==nil{
		var st diskState
		if err=json.Unmarshal(b,&st);err!=nil{return nil,fmt.Errorf("decode deposit ledger: %w",err)}
		if st.Version!=1||st.NetworkID!=networkID||st.NetworkGenesis!=genesis||st.Credits==nil{return nil,errors.New("deposit ledger identity or version mismatch")}
		for id,c:=range st.Credits{if id!=c.EventID||c.PayloadHash!=hashCredit(c){return nil,fmt.Errorf("deposit ledger integrity failure for event %s",id)}}
		l.credits=st.Credits
	}else if !os.IsNotExist(err){return nil,err}
	return l,nil
}

// OpenWithVerifier opens the local BTC ledger with one explicitly trusted
// observer-attestor public key. The key must belong to an independently operated
// verifier that checks source-chain canonicality and finality before signing.
func OpenWithVerifier(path, networkID, genesis, verifierPublicKeyHex string) (*Ledger, error) {
	key, err := hex.DecodeString(strings.TrimSpace(verifierPublicKeyHex))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, errors.New("trusted verifier public key must be a 32-byte Ed25519 key")
	}
	l, err := Open(path, networkID, genesis)
	if err != nil { return nil, err }
	l.verifierKey = ed25519.PublicKey(append([]byte(nil), key...))
	return l, nil
}

// AttestationMessage returns the canonical bytes an authorized verifier must sign.
// The signature binds both the local ledger destination identity and the external
// source-chain identity, asset, amount, recipient, event ID and finality metadata.
func AttestationMessage(event FinalizedEvent) ([]byte, error) {
	return json.Marshal(event)
}

// ApplyFinalizedDeposit deliberately refuses unsigned caller-supplied events.
// Use ApplyAttestedDeposit with a signature from the configured trusted verifier.
func (l *Ledger) ApplyFinalizedDeposit(binding Binding, event FinalizedEvent) (Credit, bool, error) {
	return Credit{}, false, errors.New("unsigned finalized events are not accepted; a trusted verifier attestation is required")
}

// ApplyAttestedDeposit verifies an Ed25519 attestation before accounting. This is
// still an internal primitive: it does not prove that the verifier itself is honest,
// does not verify chain proofs, and does not mint spendable native-chain UTXOs.
func (l *Ledger) ApplyAttestedDeposit(binding Binding, event FinalizedEvent, signatureHex string) (Credit, bool, error) {
	if len(l.verifierKey) != ed25519.PublicKeySize {
		return Credit{}, false, errors.New("trusted verifier key is not configured")
	}
	sig, err := hex.DecodeString(strings.TrimSpace(signatureHex))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return Credit{}, false, errors.New("invalid verifier attestation signature encoding")
	}
	message, err := AttestationMessage(event)
	if err != nil { return Credit{}, false, err }
	if !ed25519.Verify(l.verifierKey, message, sig) {
		return Credit{}, false, errors.New("verifier attestation signature is invalid")
	}
	return l.applyFinalizedDeposit(binding, event)
}

func addressForPublicKey(publicKey string)(string,error){
	pub,err:=hex.DecodeString(publicKey)
	if err!=nil||len(pub)!=32{return "",errors.New("binding has invalid Ed25519 public key")}
	h:=sha256.Sum256(pub)
	return "btc"+hex.EncodeToString(h[:]),nil
}
func hashCredit(c Credit)string{
	c.PayloadHash=""
	b,_:=json.Marshal(c)
	h:=sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// ApplyFinalizedDeposit is an internal accounting primitive, not an HTTP endpoint.
// Callers must obtain Binding from the authenticated address registry and Event from
// the independently verified GROSS CHAIN journal. It never mints native-chain UTXOs.
func(l *Ledger)applyFinalizedDeposit(binding Binding,event FinalizedEvent)(Credit,bool,error){
	l.mu.Lock();defer l.mu.Unlock()
	if strings.TrimSpace(binding.AccountID)==""||strings.TrimSpace(binding.Address)==""{return Credit{},false,errors.New("verified account binding is required")}
	expected,err:=addressForPublicKey(binding.PublicKey);if err!=nil||expected!=binding.Address{return Credit{},false,errors.New("account binding public key does not control its address")}
	if event.EventID==""||event.TxID==""||event.BlockID==""||event.VerificationSource==""||event.SourceNetworkID==""||event.SourceNetworkGenesis==""{return Credit{},false,errors.New("complete source event and external network identity are required")}
	if event.NetworkID!=l.networkID||event.NetworkGenesis!=l.genesis{return Credit{},false,errors.New("deposit event targets a different local ledger identity")}
	if event.State!="finalized"||event.RequiredFinality==0||event.Finality<event.RequiredFinality{return Credit{},false,errors.New("deposit event has not met its configured finality policy")}
	if event.To!=binding.Address{return Credit{},false,errors.New("deposit recipient does not match the verified account binding")}
	if strings.TrimSpace(event.AssetKey)==""||event.Decimals>30{return Credit{},false,errors.New("invalid asset identity or decimals")}
	amount,ok:=new(big.Int).SetString(event.AmountBaseUnits,10)
	if !ok||amount.Sign()<=0||strings.HasPrefix(event.AmountBaseUnits,"+"){return Credit{},false,errors.New("deposit amount must be a positive base-unit integer")}
	c:=Credit{EventID:event.EventID,AccountID:binding.AccountID,Address:binding.Address,AssetKey:event.AssetKey,AmountBaseUnits:amount.String(),Decimals:event.Decimals,CreditedAt:l.now().UTC()}
	c.PayloadHash=hashCredit(c)
	if old,exists:=l.credits[event.EventID];exists{
		if old.AccountID!=c.AccountID||old.Address!=c.Address||old.AssetKey!=c.AssetKey||old.AmountBaseUnits!=c.AmountBaseUnits||old.Decimals!=c.Decimals{
			return Credit{},false,errors.New("event was already credited with conflicting account or amount; manual reconciliation required")
		}
		return old,false,nil
	}
	next:=make(map[string]Credit,len(l.credits)+1)
	for k,v:=range l.credits{next[k]=v}
	next[c.EventID]=c
	if err:=l.persist(next);err!=nil{return Credit{},false,err}
	l.credits=next
	return c,true,nil
}

func(l *Ledger)Balance(accountID,assetKey string)(string,error){
	if strings.TrimSpace(accountID)==""||strings.TrimSpace(assetKey)==""{return "0",errors.New("account and asset identity are required")}
	l.mu.RLock();defer l.mu.RUnlock()
	total:=new(big.Int)
	for _,c:=range l.credits{if c.AccountID==accountID&&c.AssetKey==assetKey{n,ok:=new(big.Int).SetString(c.AmountBaseUnits,10);if !ok{return "0",errors.New("corrupt credited amount")};total.Add(total,n)}}
	return total.String(),nil
}
func(l *Ledger)Credits()[]Credit{
	l.mu.RLock();defer l.mu.RUnlock()
	out:=make([]Credit,0,len(l.credits));for _,c:=range l.credits{out=append(out,c)}
	return out
}
func(l *Ledger)persist(credits map[string]Credit)error{
	dir:=filepath.Dir(l.path);if err:=os.MkdirAll(dir,0700);err!=nil{return err}
	b,err:=json.MarshalIndent(diskState{Version:1,NetworkID:l.networkID,NetworkGenesis:l.genesis,Credits:credits},"","  ");if err!=nil{return err}
	tmp:=l.path+".tmp";f,err:=os.OpenFile(tmp,os.O_CREATE|os.O_TRUNC|os.O_WRONLY,0600);if err!=nil{return err}
	if _,err=f.Write(b);err!=nil{_ = f.Close();_ = os.Remove(tmp);return err}
	if err=f.Sync();err!=nil{_ = f.Close();_ = os.Remove(tmp);return err}
	if err=f.Close();err!=nil{_ = os.Remove(tmp);return err}
	if err=os.Rename(tmp,l.path);err!=nil{_ = os.Remove(tmp);return err}
	d,err:=os.Open(dir);if err!=nil{return err};defer d.Close();return d.Sync()
}
