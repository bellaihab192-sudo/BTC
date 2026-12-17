package bridgejournal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

var observerIngestionEnabled atomic.Bool

type observerStatus struct {
	Network     string `json:"network"`
	GenesisHash string `json:"genesis_hash"`
	Synced      bool   `json:"synced"`
}
type observerEvent struct {
	TxID           string `json:"txid"`
	Vout           uint32 `json:"vout"`
	State          string `json:"state"`
	BlockHash      string `json:"block_hash"`
	BlockHeight    int64  `json:"block_height"`
	Confirmations  int64  `json:"confirmations"`
	AmountSatoshis int64  `json:"amount_satoshis"`
	ScriptPubKey   string `json:"script_pub_key"`
	ProofVerified  bool   `json:"proof_verified"`
}
type observerEventsResponse struct {
	Events []observerEvent `json:"events"`
}

const bitcoinGenesis = "000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f"

func observerHTTPClient(rawURL string) (*http.Client, string, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(rawURL), "/"))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return nil, "", errors.New("BTC_OBSERVER_URL must be an HTTP(S) URL without embedded credentials")
	}
	if u.Scheme == "http" && !strings.HasSuffix(strings.ToLower(u.Hostname()), ".railway.internal") && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" {
		return nil, "", errors.New("unencrypted observer URL is permitted only on Railway private networking or localhost")
	}
	return &http.Client{Timeout: 12 * time.Second}, u.String(), nil
}

func fetchObserver(ctx context.Context, client *http.Client, base, token, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("observer returned HTTP %d", resp.StatusCode)
	}
	dec := json.NewDecoder(io.LimitReader(resp.Body, 2<<20))
	return dec.Decode(out)
}

func (j *Journal) updateFinality(id string, finality uint64) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	e, ok := j.state.Events[id]
	if !ok {
		return errors.New("unknown event")
	}
	if finality <= e.Finality {
		return nil
	}
	e.Finality = finality
	e.ContentHash = contentHash(e)
	next := j.state
	next.Events = make(map[string]Event, len(j.state.Events))
	for k, v := range j.state.Events {
		next.Events[k] = v
	}
	next.Events[id] = e
	if err := j.persist(next); err != nil {
		return err
	}
	j.state = next
	return nil
}

func (j *Journal) findBitcoinEvent(txid string, vout uint32) (Event, bool) {
	j.mu.RLock()
	defer j.mu.RUnlock()
	for _, e := range j.state.Events {
		if strings.EqualFold(e.TxID, txid) && e.EventIndex == vout && strings.HasPrefix(e.VerificationSource, "bitcoin-mainnet-observer:") {
			return e, true
		}
	}
	return Event{}, false
}

// StartBitcoinObserverSync imports verified observations only. It never creates
// local-chain credits, mints, unlocks, signs, or broadcasts assets.
func StartBitcoinObserverSync(ctx context.Context, j *Journal, localNetworkID, localGenesis, rawURL, token string) error {
	if strings.TrimSpace(token) == "" {
		return errors.New("BTC_OBSERVER_API_TOKEN is required")
	}
	client, base, err := observerHTTPClient(rawURL)
	if err != nil {
		return err
	}
	go func() {
		syncOnce := func() {
			reqCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
			defer cancel()
			var status observerStatus
			if err := fetchObserver(reqCtx, client, base, token, "/bridge/btc/status", &status); err != nil || status.Network != "main" || status.GenesisHash != bitcoinGenesis || !status.Synced {
				observerIngestionEnabled.Store(false)
				return
			}
			var snapshot observerEventsResponse
			if err := fetchObserver(reqCtx, client, base, token, "/bridge/btc/events", &snapshot); err != nil {
				observerIngestionEnabled.Store(false)
				return
			}
			for _, observed := range snapshot.Events {
				if observed.State == "reorged" {
					if prior, ok := j.findBitcoinEvent(observed.TxID, observed.Vout); ok && prior.State != "reorged" {
						_, _ = j.Transition(prior.EventID, "reorged", 0)
					}
					continue
				}
				if !observed.ProofVerified || (observed.State != "confirming" && observed.State != "confirmed_observation") ||
					len(observed.TxID) != 64 || observed.BlockHash == "" || observed.BlockHeight < 0 || observed.AmountSatoshis <= 0 || observed.ScriptPubKey == "" {
					continue
				}
				event := Event{
					NetworkID: localNetworkID, NetworkGenesis: localGenesis,
					AssetKey: "bitcoin:mainnet:BTC", TxID: strings.ToLower(observed.TxID),
					EventIndex: observed.Vout, BlockID: observed.BlockHash,
					Height: uint64(observed.BlockHeight), To: strings.ToLower(observed.ScriptPubKey),
					AmountBaseUnits: fmt.Sprint(observed.AmountSatoshis), Decimals: 8,
					Finality:           uint64(observed.Confirmations),
					VerificationSource: "bitcoin-mainnet-observer:" + bitcoinGenesis,
				}
				stored, _, err := j.AppendObservation(event)
				if err == nil {
					_ = j.updateFinality(stored.EventID, uint64(observed.Confirmations))
				}
			}
			observerIngestionEnabled.Store(true)
		}
		syncOnce()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				observerIngestionEnabled.Store(false)
				return
			case <-ticker.C:
				syncOnce()
			}
		}
	}()
	return nil
}
