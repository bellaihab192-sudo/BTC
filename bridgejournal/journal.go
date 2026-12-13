package bridgejournal

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "math/big"
 "os"
 "path/filepath"
 "sort"
 "strings"
 "sync"
 "time"
)

const Version = 1

type Event struct {
 EventID string `json:"event_id"`
 NetworkID string `json:"network_id"`
 NetworkGenesis string `json:"network_genesis"`
 AssetKey string `json:"asset_key"`
 TxID string `json:"tx_id"`
 EventIndex uint32 `json:"event_index"`
 BlockID string `json:"block_or_ledger_id"`
 Height uint64 `json:"block_height_or_ledger_index"`
 From string `json:"from,omitempty"`
 To string `json:"to,omitempty"`
 AmountBaseUnits string `json:"amount_base_units"`
 Decimals uint8 `json:"decimals"`
 ObservedAt time.Time `json:"observed_at"`
 Finality uint64 `json:"confirmations_or_finality"`
 RequiredFinality uint64 `json:"required_confirmations_or_finality"`
 VerificationSource string `json:"verification_source"`
 State string `json:"state"`
 Version int `json:"journal_version"`
 ContentHash string `json:"content_hash"`
}
type diskState struct {
 Version int `json:"version"`
 NetworkID string `json:"network_id"`
 NetworkGenesis string `json:"network_genesis"`
 Events map[string]Event `json:"events"`
}
type Journal struct { mu sync.RWMutex; path string; state diskState }

func Open(path, networkID, genesis string) (*Journal,error) {
 if strings.TrimSpace(path)=="" || strings.TrimSpace(networkID)=="" || strings.TrimSpace(genesis)=="" { return nil,errors.New("journal path and immutable local network identity are required") }
 j:=&Journal{path:path,state:diskState{Version:Version,NetworkID:networkID,NetworkGenesis:genesis,Events:map[string]Event{}}}
 b,err:=os.ReadFile(path)
 if err==nil {
  var st diskState
  if err=json.Unmarshal(b,&st); err!=nil { return nil,fmt.Errorf("decode journal: %w",err) }
  if st.Version!=Version || st.NetworkID!=networkID || st.NetworkGenesis!=genesis || st.Events==nil { return nil,errors.New("journal identity or version mismatch") }
  for id,e:=range st.Events { if id!=e.EventID || id!=eventID(e) || e.NetworkID!=networkID || e.NetworkGenesis!=genesis || e.RequiredFinality==0 || e.ContentHash!=contentHash(e) { return nil,fmt.Errorf("journal integrity failure for event %s",id) } }
  j.state=st
 } else if !os.IsNotExist(err) { return nil,err }
 return j,nil
}
func eventID(e Event) string {
 raw,_:=json.Marshal([]string{e.NetworkID,e.NetworkGenesis,e.TxID,fmt.Sprint(e.EventIndex)})
 h:=sha256.Sum256(append([]byte("gross-chain/event/v1\x00"),raw...)); return hex.EncodeToString(h[:])
}
func contentHash(e Event) string { e.ContentHash=""; b,_:=json.Marshal(e); h:=sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// AppendObservation is an internal adapter API. It never credits, mints, unlocks or spends assets.
func (j *Journal) AppendObservation(e Event) (Event,bool,error) {
 j.mu.Lock(); defer j.mu.Unlock()
 if e.NetworkID!=j.state.NetworkID || e.NetworkGenesis!=j.state.NetworkGenesis { return Event{},false,errors.New("event belongs to a different network identity") }
 if strings.TrimSpace(e.AssetKey)=="" || strings.TrimSpace(e.TxID)=="" || strings.TrimSpace(e.BlockID)=="" || strings.TrimSpace(e.VerificationSource)=="" { return Event{},false,errors.New("asset, transaction, block, and verification source are required") }
 n,ok:=new(big.Int).SetString(e.AmountBaseUnits,10); if !ok || n.Sign()<=0 || strings.HasPrefix(e.AmountBaseUnits,"+") { return Event{},false,errors.New("amount_base_units must be a positive integer string") }
 if e.Decimals>30 { return Event{},false,errors.New("asset decimals out of range") }
 if e.RequiredFinality==0 { return Event{},false,errors.New("required finality must be explicitly configured") }
 if e.ObservedAt.IsZero() { e.ObservedAt=time.Now().UTC() }; e.ObservedAt=e.ObservedAt.UTC(); e.State="observed"; e.Version=Version
 id:=eventID(e); if old,exists:=j.state.Events[id]; exists {
  if !sameObservation(old,e) { return Event{},false,errors.New("conflicting payload for an existing source event; manual review required") }
  return old,false,nil
 }
 e.EventID=id; e.ContentHash=contentHash(e)
 next:=j.state; next.Events=make(map[string]Event,len(j.state.Events)+1); for k,v:=range j.state.Events { next.Events[k]=v }; next.Events[id]=e
 if err:=j.persist(next); err!=nil { return Event{},false,err }; j.state=next; return e,true,nil
}
func sameObservation(a,b Event) bool {
 return a.NetworkID==b.NetworkID && a.NetworkGenesis==b.NetworkGenesis &&
  a.AssetKey==b.AssetKey && a.TxID==b.TxID && a.EventIndex==b.EventIndex &&
  a.BlockID==b.BlockID && a.Height==b.Height && a.From==b.From &&
  a.To==b.To && a.AmountBaseUnits==b.AmountBaseUnits &&
  a.Decimals==b.Decimals && a.RequiredFinality==b.RequiredFinality && a.VerificationSource==b.VerificationSource
}
func allowed(from,to string) bool {
 switch from {
 case "observed": return to=="confirming"||to=="rejected"||to=="reorged"||to=="manual_review"
 case "confirming": return to=="finalized"||to=="rejected"||to=="reorged"||to=="manual_review"
 case "manual_review": return to=="confirming"||to=="rejected"||to=="reorged"
 default: return false
 }
}
// Transition makes finalized and rejected events immutable terminal records.
func (j *Journal) Transition(id,nextState string,finality uint64) (Event,error) {
 j.mu.Lock(); defer j.mu.Unlock(); e,ok:=j.state.Events[id]; if !ok { return Event{},errors.New("unknown event") }
 if !allowed(e.State,nextState) { return Event{},fmt.Errorf("invalid event state transition %s -> %s",e.State,nextState) }
 if (nextState=="confirming" || nextState=="finalized") && finality==0 { return Event{},errors.New("confirmation finality must be positive") }
 if (nextState=="confirming" || nextState=="finalized") && finality<e.Finality { return Event{},fmt.Errorf("finality cannot decrease from %d to %d",e.Finality,finality) }
 if nextState=="finalized" && finality<e.RequiredFinality { return Event{},fmt.Errorf("finality %d is below required threshold %d",finality,e.RequiredFinality) }
 if nextState=="finalized" && e.State!="confirming" { return Event{},errors.New("event must pass through confirming before finalization") }
 e.State=nextState; e.Finality=finality; e.ContentHash=contentHash(e)
 next:=j.state; next.Events=make(map[string]Event,len(j.state.Events)); for k,v:=range j.state.Events { next.Events[k]=v }; next.Events[id]=e
 if err:=j.persist(next); err!=nil { return Event{},err }; j.state=next; return e,nil
}
func (j *Journal) persist(st diskState) error {
 if err:=os.MkdirAll(filepath.Dir(j.path),0700); err!=nil { return err }
 b,err:=json.MarshalIndent(st,"","  "); if err!=nil { return err }; tmp:=j.path+".tmp"
 f,err:=os.OpenFile(tmp,os.O_CREATE|os.O_TRUNC|os.O_WRONLY,0600); if err!=nil { return err }
 if _,err=f.Write(b); err!=nil { _=f.Close(); _=os.Remove(tmp); return err }
 if err=f.Sync(); err!=nil { _=f.Close(); _=os.Remove(tmp); return err }
 if err=f.Close(); err!=nil { _=os.Remove(tmp); return err }
 if err=os.Rename(tmp,j.path); err!=nil { _=os.Remove(tmp); return err }
 dir,err:=os.Open(filepath.Dir(j.path)); if err!=nil { return err }; defer dir.Close()
 return dir.Sync()
}
func (j *Journal) Events() ([]Event,error) {
 j.mu.RLock(); defer j.mu.RUnlock(); out:=make([]Event,0,len(j.state.Events))
 for _,e:=range j.state.Events { if e.ContentHash!=contentHash(e) { return nil,errors.New("journal event integrity check failed") }; out=append(out,e) }
 sort.Slice(out,func(i,k int)bool { if out[i].ObservedAt.Equal(out[k].ObservedAt) { return out[i].EventID<out[k].EventID }; return out[i].ObservedAt.Before(out[k].ObservedAt) }); return out,nil
}
func (j *Journal) Status() map[string]any {
 j.mu.RLock(); defer j.mu.RUnlock(); counts:=map[string]int{}; for _,e:=range j.state.Events { counts[e.State]++ }
 return map[string]any{"service":"GROSS CHAIN event journal","journal_version":Version,"network_id":j.state.NetworkID,"network_genesis":j.state.NetworkGenesis,"event_count":len(j.state.Events),"state_counts":counts,"ingestion_enabled":false,"bridge_execution_enabled":false,"mint_credit_enabled":false,"market_data_enabled":false,"status":"indexer_foundation_only","reason":"No external chain adapter or independent finality verifier is configured"}
}
