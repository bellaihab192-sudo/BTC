package main

import ("testing"; "path/filepath")

func TestQuantity(t *testing.T) {
	for _,tc:=range []struct{in,want string}{{"0x0","0"},{"0x10","16"},{"0xffff","65535"}} {
		got,err:=quantity(tc.in); if err!=nil || got.String()!=tc.want { t.Fatalf("quantity(%q) = %v, %v; want %s",tc.in,got,err,tc.want) }
	}
	for _,bad:=range []string{"","10","0x","0xzz","-0x1"} { if _,err:=quantity(bad); err==nil { t.Fatalf("quantity(%q) unexpectedly succeeded",bad) } }
}
func TestTopicAddress(t *testing.T) {
	got,err:=topicAddress("0x0000000000000000000000001234567890abcdef1234567890abcdef12345678")
	if err!=nil || got!="0x1234567890abcdef1234567890abcdef12345678" { t.Fatalf("topicAddress = %q, %v",got,err) }
	if _,err:=topicAddress("0x1000000000000000000000001234567890abcdef1234567890abcdef12345678"); err==nil { t.Fatal("accepted non-canonical indexed address") }
}
func TestCleanAddress(t *testing.T) {
	if _,err:=cleanAddress("0x1234"); err==nil { t.Fatal("accepted short address") }
	if _,err:=cleanAddress("0xzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"); err==nil { t.Fatal("accepted non-hex address") }
}

func TestStateStoreIdempotentAndReorgReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "events.json")
	store, err := newStateStore(path)
	if err != nil { t.Fatal(err) }
	event := observation{ChainID:"1", GenesisHash:"0xgenesis", TxHash:"0xabc", LogIndex:"0x0", BlockNumber:"0xa", CreditCreated:false}
	if err := store.ReplaceRange("0xa","0xa", []observation{event}); err != nil { t.Fatal(err) }
	if err := store.ReplaceRange("0xa","0xa", []observation{event}); err != nil { t.Fatal(err) }
	got, err := store.Events()
	if err != nil || len(got)!=1 { t.Fatalf("events after replay = %d, %v",len(got),err) }
	// A canonical rescan with no matching log removes the stale event (reorg).
	if err := store.ReplaceRange("0xa","0xa", nil); err != nil { t.Fatal(err) }
	got, err = store.Events()
	if err != nil || len(got)!=0 { t.Fatalf("events after reorg replacement = %d, %v",len(got),err) }
}
func TestStateStoreRejectsCreditAndRequiresPath(t *testing.T) {
	if _,err:=newStateStore(""); err==nil { t.Fatal("empty state path accepted") }
	store,err:=newStateStore(filepath.Join(t.TempDir(),"events.json")); if err!=nil { t.Fatal(err) }
	event:=observation{ChainID:"1",TxHash:"0xabc",LogIndex:"0x0",BlockNumber:"0x1",CreditCreated:true}
	if err:=store.ReplaceRange("0x1","0x1",[]observation{event}); err==nil { t.Fatal("credit-created event accepted") }
}

func TestEventKeyIncludesGenesisIdentity(t *testing.T) {
	a := observation{ChainID:"1", GenesisHash:"0xaaa", TxHash:"0xabc", LogIndex:"0x0"}
	b := observation{ChainID:"1", GenesisHash:"0xbbb", TxHash:"0xabc", LogIndex:"0x0"}
	if eventKey(a)==eventKey(b) { t.Fatal("different genesis identities collided") }
}
