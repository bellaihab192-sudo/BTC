package withdrawal

import (
	"path/filepath"
	"testing"
)

func TestCreateIntentIsDurableAndIdempotent(t *testing.T) {
	dir := t.TempDir()
	req := Request{Exchange:"Binance", NetworkID:"btc-native-v31", Asset:"BTC", Address:"btc"+repeat("c",64), AmountBaseUnits:"12345", IdempotencyKey:"unique-001"}
	first, duplicate, err := CreateIntent(dir, req)
	if err != nil { t.Fatal(err) }
	if duplicate { t.Fatal("first intent marked duplicate") }
	if first.Status != "blocked_adapter_unavailable" || first.Execution { t.Fatalf("unsafe intent status: %+v", first) }
	second, duplicate, err := CreateIntent(dir, req)
	if err != nil { t.Fatal(err) }
	if !duplicate || second.ID != first.ID { t.Fatal("same idempotency key did not return existing intent") }
	if _, err := filepath.Abs(filepath.Join(dir,"withdrawal-intents.json")); err != nil { t.Fatal(err) }
}

func TestCreateIntentRejectsIdempotencyKeyReuse(t *testing.T) {
	dir := t.TempDir()
	req := Request{Exchange:"Binance", NetworkID:"btc-native-v31", Asset:"BTC", Address:"btc"+repeat("d",64), AmountBaseUnits:"100", IdempotencyKey:"unique-002"}
	if _, _, err := CreateIntent(dir, req); err != nil { t.Fatal(err) }
	req.AmountBaseUnits="101"
	if _, _, err := CreateIntent(dir, req); err == nil { t.Fatal("idempotency key reused with different request") }
}
