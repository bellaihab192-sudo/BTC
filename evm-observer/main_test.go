package main

import "testing"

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
