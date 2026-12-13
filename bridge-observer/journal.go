package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type bridgeObservation struct {
	TxID string `json:"txid"`
	Vout uint32 `json:"vout"`
	State string `json:"state"`
	BlockHash string `json:"block_hash,omitempty"`
	BlockHeight int64 `json:"block_height,omitempty"`
	Confirmations int64 `json:"confirmations"`
	AmountSatoshis int64 `json:"amount_satoshis,omitempty"`
	ScriptPubKey string `json:"script_pub_key,omitempty"`
	ProofVerified bool `json:"proof_verified"`
	ObservedAt time.Time `json:"observed_at"`
}

type eventJournal struct {
	mu sync.Mutex
	file *os.File
	latest map[string]bridgeObservation
}

func openEventJournal(path string) (*eventJournal, error) {
	if path == "" { return nil, errors.New("OBSERVER_JOURNAL_PATH is required") }
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil { return nil, err }
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0600); if err != nil { return nil, err }
	j := &eventJournal{file:f, latest:map[string]bridgeObservation{}}
	scanner := bufio.NewScanner(f); scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		var ev bridgeObservation
		if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil { f.Close(); return nil, errors.New("journal contains invalid JSON; refusing unsafe startup") }
		j.latest[ev.TxID+":"+jsonNumber(ev.Vout)] = ev
	}
	if err := scanner.Err(); err != nil { f.Close(); return nil, err }
	return j, nil
}
func jsonNumber(v uint32) string { b,_:=json.Marshal(v); return string(b) }

func (j *eventJournal) record(ev bridgeObservation) error {
	j.mu.Lock(); defer j.mu.Unlock()
	key:=ev.TxID+":"+jsonNumber(ev.Vout)
	if prev,ok:=j.latest[key]; ok && prev.State==ev.State && prev.BlockHash==ev.BlockHash && prev.Confirmations==ev.Confirmations && prev.AmountSatoshis==ev.AmountSatoshis && prev.ProofVerified==ev.ProofVerified { return nil }
	ev.ObservedAt=time.Now().UTC()
	b,err:=json.Marshal(ev); if err!=nil { return err }; b=append(b,'\n')
	if _,err=j.file.Write(b); err!=nil { return err }; if err=j.file.Sync(); err!=nil { return err }
	j.latest[key]=ev
	return nil
}
func (j *eventJournal) lookup(txid string, vout uint32) (bridgeObservation, bool) {
	j.mu.Lock(); defer j.mu.Unlock()
	ev,ok:=j.latest[txid+":"+jsonNumber(vout)]
	return ev,ok
}
func (j *eventJournal) snapshot() []bridgeObservation {
	j.mu.Lock(); defer j.mu.Unlock()
	out:=make([]bridgeObservation,0,len(j.latest)); for _,ev:=range j.latest { out=append(out,ev) }; return out
}
func (j *eventJournal) close() error { return j.file.Close() }
