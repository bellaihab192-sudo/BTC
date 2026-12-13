package bridgejournal

import (
 "path/filepath"
 "testing"
 "time"
)
func sample() Event { return Event{NetworkID:"btc-mainnet-v10",NetworkGenesis:"genesis-abc",AssetKey:"ethereum:erc20:USDC",TxID:"0xabc",EventIndex:2,BlockID:"0xblock",Height:99,To:"btc-address",AmountBaseUnits:"1000000",Decimals:6,ObservedAt:time.Date(2026,1,1,0,0,0,0,time.UTC),Finality:1,RequiredFinality:12,VerificationSource:"test-fixture"} }
func TestAppendIsIdempotentAndPersistent(t *testing.T) {
 path:=filepath.Join(t.TempDir(),"journal.json"); j,err:=Open(path,"btc-mainnet-v10","genesis-abc"); if err!=nil { t.Fatal(err) }
 first,created,err:=j.AppendObservation(sample()); if err!=nil||!created { t.Fatalf("first append: %v %v",created,err) }
 second,created,err:=j.AppendObservation(sample()); if err!=nil||created||second.EventID!=first.EventID { t.Fatalf("duplicate append: %v %v",created,err) }
 reopened,err:=Open(path,"btc-mainnet-v10","genesis-abc"); if err!=nil { t.Fatal(err) }; events,err:=reopened.Events(); if err!=nil||len(events)!=1 { t.Fatalf("events=%d err=%v",len(events),err) }
}
func TestNetworkIdentityAndStateTransitions(t *testing.T) {
 j,err:=Open(filepath.Join(t.TempDir(),"journal.json"),"btc-mainnet-v10","genesis-abc"); if err!=nil { t.Fatal(err) }
 e,_,err:=j.AppendObservation(sample()); if err!=nil { t.Fatal(err) }
 if _,err=j.Transition(e.EventID,"finalized",12); err==nil { t.Fatal("observed event finalized without confirming state") }
 if _,err=j.Transition(e.EventID,"confirming",1); err!=nil { t.Fatal(err) }
 if _,err=j.Transition(e.EventID,"finalized",11); err==nil { t.Fatal("event finalized below required finality") }
 if _,err=j.Transition(e.EventID,"finalized",12); err!=nil { t.Fatal(err) }
 if _,err=j.Transition(e.EventID,"reorged",0); err==nil { t.Fatal("finalized event must be immutable") }
 bad:=sample(); bad.NetworkGenesis="other-genesis"; if _,_,err=j.AppendObservation(bad); err==nil { t.Fatal("foreign network event accepted") }
}
func TestRejectsInvalidAmountAndTerminalTransitions(t *testing.T) {
 j,_:=Open(filepath.Join(t.TempDir(),"journal.json"),"btc-mainnet-v10","genesis-abc")
 e:=sample(); e.AmountBaseUnits="1.5"; if _,_,err:=j.AppendObservation(e); err==nil { t.Fatal("fractional base units accepted") }
 e=sample(); stored,_,err:=j.AppendObservation(e); if err!=nil { t.Fatal(err) }
 if _,err=j.Transition(stored.EventID,"reorged",0); err!=nil { t.Fatal(err) }
 if _,err=j.Transition(stored.EventID,"finalized",20); err==nil { t.Fatal("reorged event revived") }
}

func TestConflictingReplayRequiresManualReview(t *testing.T) {
 j,err:=Open(filepath.Join(t.TempDir(),"journal.json"),"btc-mainnet-v10","genesis-abc")
 if err!=nil { t.Fatal(err) }
 original:=sample()
 if _,created,err:=j.AppendObservation(original); err!=nil||!created { t.Fatalf("append: created=%v err=%v",created,err) }
 changed:=original
 changed.AmountBaseUnits="2000000"
 if _,created,err:=j.AppendObservation(changed); err==nil||created { t.Fatal("conflicting amount replay was silently accepted") }
}

func TestConflictingBlockReplayRequiresManualReview(t *testing.T) {
 j,err:=Open(filepath.Join(t.TempDir(),"journal.json"),"btc-mainnet-v10","genesis-abc")
 if err!=nil { t.Fatal(err) }
 original:=sample()
 if _,_,err=j.AppendObservation(original); err!=nil { t.Fatal(err) }
 changed:=original
 changed.BlockID="different-block"
 if _,_,err=j.AppendObservation(changed); err==nil { t.Fatal("conflicting block replay was silently accepted") }
}

func TestJournalStatusNeverEnablesCredits(t *testing.T) {
 j,err:=Open(filepath.Join(t.TempDir(),"journal.json"),"btc-mainnet-v10","genesis-abc")
 if err!=nil { t.Fatal(err) }
 status:=j.Status()
 for _,key:=range []string{"ingestion_enabled","bridge_execution_enabled","mint_credit_enabled","market_data_enabled"} {
  if status[key]!=false { t.Fatalf("%s unexpectedly enabled",key) }
 }
}

func TestRequiresExplicitFinalityPolicy(t *testing.T) {
 j,err:=Open(filepath.Join(t.TempDir(),"journal.json"),"btc-mainnet-v10","genesis-abc")
 if err!=nil { t.Fatal(err) }
 e:=sample();e.RequiredFinality=0
 if _,_,err=j.AppendObservation(e);err==nil { t.Fatal("event without a finality policy was accepted") }
}

func TestEventIDIsDomainSeparatedByNetworkIdentity(t *testing.T) {
 e:=sample()
 first:=eventID(e)
 e.NetworkID="different-network"
 if second:=eventID(e); second==first { t.Fatal("event IDs collided across network identities") }
 e.NetworkID="btc-mainnet-v10"
 e.NetworkGenesis="different-genesis"
 if third:=eventID(e); third==first { t.Fatal("event IDs collided across genesis identities") }
}

func TestEventIDTupleEncodingCannotCollideOnSeparators(t *testing.T) {
 a:=sample()
 a.NetworkID="chain|part"
 a.NetworkGenesis="genesis"
 b:=sample()
 b.NetworkID="chain"
 b.NetworkGenesis="part|genesis"
 if eventID(a)==eventID(b) { t.Fatal("event ID tuple encoding collided on embedded separators") }
}

func TestConflictingFinalityPolicyRequiresManualReview(t *testing.T) {
 j,err:=Open(filepath.Join(t.TempDir(),"journal.json"),"btc-mainnet-v10","genesis-abc")
 if err!=nil { t.Fatal(err) }
 original:=sample()
 if _,created,err:=j.AppendObservation(original);err!=nil||!created { t.Fatalf("append: created=%v err=%v",created,err) }
 changed:=original
 changed.RequiredFinality=24
 if _,created,err:=j.AppendObservation(changed);err==nil||created { t.Fatal("changed finality policy was silently accepted for an existing event") }
}

func TestConfirmationFinalityCannotMoveBackwards(t *testing.T) {
 j,err:=Open(filepath.Join(t.TempDir(),"journal.json"),"btc-mainnet-v10","genesis-abc")
 if err!=nil { t.Fatal(err) }
 e,_,err:=j.AppendObservation(sample())
 if err!=nil { t.Fatal(err) }
 if _,err=j.Transition(e.EventID,"confirming",8);err!=nil { t.Fatal(err) }
 if _,err=j.Transition(e.EventID,"confirming",7);err==nil { t.Fatal("confirmation finality moved backwards") }
 if _,err=j.Transition(e.EventID,"finalized",12);err!=nil { t.Fatal(err) }
}
func TestConfirmationRequiresPositiveFinality(t *testing.T) {
 j,err:=Open(filepath.Join(t.TempDir(),"journal.json"),"btc-mainnet-v10","genesis-abc")
 if err!=nil { t.Fatal(err) }
 e,_,err:=j.AppendObservation(sample())
 if err!=nil { t.Fatal(err) }
 if _,err=j.Transition(e.EventID,"confirming",0);err==nil { t.Fatal("zero-confirmation event entered confirming state") }
}
