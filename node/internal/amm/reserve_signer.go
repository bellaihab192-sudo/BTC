package amm

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"

	"bitcoin-core-v3/internal/core"
)

const (
	ReserveSignerPath = "/v1/amm/sign"
	maxSignerResponse = 1 << 20
)

// ReserveSignRequest is a narrowly scoped request. The signer must independently
// enforce the same pool, owner, input, expiry, and policy checks before signing.
type ReserveSignRequest struct {
	NetworkID string           `json:"network_id"`
	RequestID string           `json:"request_id"`
	PoolID    string           `json:"pool_id"`
	ExpiresAt int64            `json:"expires_at"`
	Tx        core.Transaction `json:"transaction"`
	Indexes   []int            `json:"reserve_input_indexes"`
}

// ReserveSigner signs only the listed canonical reserve inputs. It never
// receives or returns private key material.
type ReserveSigner interface {
	SignReserveInputs(context.Context, string, core.Transaction, map[string]core.UTXO) (core.Transaction, error)
}

type RemoteReserveSigner struct {
	Endpoint  string
	BearerToken string
	OwnerAddress string
	Timeout time.Duration
	Client *http.Client
}

func (s *RemoteReserveSigner) SignReserveInputs(ctx context.Context, poolID string, tx core.Transaction, utxos map[string]core.UTXO) (core.Transaction, error) {
	if s == nil || strings.TrimSpace(s.Endpoint) == "" || strings.TrimSpace(s.BearerToken) == "" || strings.TrimSpace(s.OwnerAddress) == "" {
		return core.Transaction{}, errors.New("AMM reserve signer is not fully configured")
	}
	if tx.AMMAction != "pool_swap" || tx.AMMPoolID != poolID || poolID == "" {
		return core.Transaction{}, errors.New("signer accepts only the requested canonical pool_swap")
	}
	indexes := make([]int, 0)
	for i, in := range tx.Inputs {
		u, ok := utxos[core.Key(in.Previous)]
		if !ok {
			return core.Transaction{}, fmt.Errorf("missing canonical input %d", i)
		}
		if u.Output.AMMReservePoolID == poolID {
			if u.Output.Address != s.OwnerAddress {
				return core.Transaction{}, errors.New("AMM reserve owner does not match configured signer owner")
			}
			indexes = append(indexes, i)
		}
	}
	if len(indexes) == 0 {
		return core.Transaction{}, errors.New("transaction has no reserve inputs for the selected pool")
	}
	parsed, err := url.Parse(s.Endpoint)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && !(parsed.Scheme == "http" && isPrivateSignerHost(parsed.Hostname()))) {
		return core.Transaction{}, errors.New("signer endpoint must use HTTPS or a private loopback/Railway internal host")
	}
	timeout := s.Timeout
	if timeout <= 0 || timeout > 30*time.Second { timeout = 10*time.Second }
	client := s.Client
	if client == nil { client = &http.Client{Timeout: timeout} }
	reqIDBytes := make([]byte, 16)
	if _, err := rand.Read(reqIDBytes); err != nil { return core.Transaction{}, err }
	reqBody := ReserveSignRequest{
		NetworkID: core.NetworkID,
		RequestID: hex.EncodeToString(reqIDBytes),
		PoolID: poolID,
		ExpiresAt: time.Now().Add(2*time.Minute).Unix(),
		Tx: tx,
		Indexes: indexes,
	}
	body, err := json.Marshal(reqBody)
	if err != nil { return core.Transaction{}, err }
	endpoint := strings.TrimRight(s.Endpoint, "/") + ReserveSignerPath
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil { return core.Transaction{}, err }
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer " + s.BearerToken)
	resp, err := client.Do(httpReq)
	if err != nil { return core.Transaction{}, fmt.Errorf("AMM signer request failed: %w", err) }
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSignerResponse+1))
	if err != nil { return core.Transaction{}, err }
	if len(raw) > maxSignerResponse { return core.Transaction{}, errors.New("AMM signer response exceeds size limit") }
	if resp.StatusCode != http.StatusOK { return core.Transaction{}, fmt.Errorf("AMM signer rejected request (HTTP %d)", resp.StatusCode) }
	var envelope struct { Transaction core.Transaction `json:"transaction"` }
	if err := json.Unmarshal(raw, &envelope); err != nil { return core.Transaction{}, errors.New("invalid AMM signer response") }
	if err := verifySignedReserveTransaction(tx, envelope.Transaction, poolID, indexes, s.OwnerAddress, utxos); err != nil {
		return core.Transaction{}, err
	}
	return envelope.Transaction, nil
}

func isPrivateSignerHost(host string) bool {
	if strings.HasSuffix(strings.ToLower(host), ".railway.internal") { return true }
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func verifySignedReserveTransaction(unsigned, signed core.Transaction, poolID string, indexes []int, owner string, utxos map[string]core.UTXO) error {
	if signed.AMMAction != unsigned.AMMAction || signed.AMMPoolID != unsigned.AMMPoolID ||
		signed.AMMAsset0 != unsigned.AMMAsset0 || signed.AMMAsset1 != unsigned.AMMAsset1 ||
		signed.AMMFeeBPS != unsigned.AMMFeeBPS || signed.AMMFeeAsset != unsigned.AMMFeeAsset ||
		signed.LiquidityAction != unsigned.LiquidityAction || signed.PoolID != unsigned.PoolID ||
		!reflect.DeepEqual(signed.Outputs, unsigned.Outputs) || len(signed.Inputs) != len(unsigned.Inputs) {
		return errors.New("signer modified transaction intent or outputs")
	}
	selected := make(map[int]bool, len(indexes))
	for _, i := range indexes { selected[i] = true }
	for i := range unsigned.Inputs {
		if signed.Inputs[i].Previous != unsigned.Inputs[i].Previous { return errors.New("signer modified transaction outpoints") }
		if selected[i] {
			u, ok := utxos[core.Key(unsigned.Inputs[i].Previous)]
			if !ok || u.Output.AMMReservePoolID != poolID || u.Output.Address != owner {
				return errors.New("signer attempted to sign an input outside its authorized reserve")
			}
			pubBytes, err := hex.DecodeString(signed.Inputs[i].PublicKey)
			if err != nil || len(pubBytes) != ed25519.PublicKeySize || core.Address(ed25519.PublicKey(pubBytes)) != owner {
				return errors.New("signer returned a public key that does not own the reserve")
			}
			if signed.Inputs[i].Signature == "" { return errors.New("signer omitted reserve input signature") }
		} else if signed.Inputs[i].PublicKey != unsigned.Inputs[i].PublicKey || signed.Inputs[i].Signature != unsigned.Inputs[i].Signature {
			return errors.New("signer modified a non-reserve input signature")
		}
	}
	if signed.ID == "" { return errors.New("signer omitted transaction id") }
	if err := signed.Validate(utxos); err != nil { return fmt.Errorf("signed transaction failed consensus input validation: %w", err) }
	return nil
}
