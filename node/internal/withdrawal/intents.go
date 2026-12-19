package withdrawal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Intent struct {
	ID             string  `json:"id"`
	Request        Request `json:"request"`
	Status         string  `json:"status"`
	CreatedAt      string  `json:"created_at"`
	Execution      bool    `json:"execution_enabled"`
	Explanation    string  `json:"explanation"`
}

var intentMu sync.Mutex

// CreateIntent durably records an idempotent preflight request. It never signs,
// broadcasts, reserves funds, or claims that an exchange deposit was made.
func CreateIntent(dir string, request Request) (Intent, bool, error) {
	request = normalizeRequest(request)
	if err := Validate(request); err != nil { return Intent{}, false, err }
	if err := os.MkdirAll(dir, 0700); err != nil { return Intent{}, false, err }
	intentMu.Lock()
	defer intentMu.Unlock()

	path := filepath.Join(dir, "withdrawal-intents.json")
	var intents []Intent
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &intents); err != nil { return Intent{}, false, errors.New("withdrawal intent store is corrupt; refusing new intents") }
	} else if !os.IsNotExist(err) { return Intent{}, false, err }

	for _, existing := range intents {
		if existing.Request.IdempotencyKey == request.IdempotencyKey {
			if existing.Request != request { return Intent{}, false, errors.New("idempotency key already used for a different withdrawal request") }
			return existing, true, nil
		}
	}
	sum := sha256.Sum256([]byte(request.IdempotencyKey))
	intent := Intent{
		ID: hex.EncodeToString(sum[:]), Request: request,
		Status: "blocked_adapter_unavailable", CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Execution: false,
		Explanation: "Request is recorded for tracking only. A verified network signer, broadcaster, finality observer, and exchange network mapping are not configured; no funds were moved.",
	}
	intents = append(intents, intent)
	raw, err := json.MarshalIndent(intents, "", "  ")
	if err != nil { return Intent{}, false, err }
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0600); err != nil { return Intent{}, false, err }
	if err := os.Rename(tmp, path); err != nil { _ = os.Remove(tmp); return Intent{}, false, err }
	return intent, false, nil
}

func GetIntent(dir, id string) (Intent, error) {
	if id == "" { return Intent{}, errors.New("intent id is required") }
	raw, err := os.ReadFile(filepath.Join(dir, "withdrawal-intents.json"))
	if err != nil { return Intent{}, err }
	var intents []Intent
	if err := json.Unmarshal(raw, &intents); err != nil { return Intent{}, errors.New("withdrawal intent store is corrupt") }
	for _, intent := range intents { if intent.ID == id { return intent, nil } }
	return Intent{}, os.ErrNotExist
}
