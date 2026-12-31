package withdrawal

import (
	"crypto/sha256"
	"errors"
	"math/big"
		"regexp"
	"strings"
)

type Network struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Asset               string `json:"asset"`
	AddressFormat       string `json:"address_format"`
	RequiresDestination bool   `json:"requires_destination_tag"`
	ExecutionEnabled    bool   `json:"execution_enabled"`
	Reason              string `json:"reason,omitempty"`
}

type Request struct {
	Exchange        string `json:"exchange"`
	NetworkID       string `json:"network_id"`
	Asset           string `json:"asset"`
	Address         string `json:"address"`
	AmountBaseUnits string `json:"amount_base_units"`
	DestinationTag  string `json:"destination_tag,omitempty"`
	IdempotencyKey  string `json:"idempotency_key"`
}

var networks = []Network{
	{ID:"btc-native",Name:"BTC Native V31",Asset:"BTC",AddressFormat:"btc + 64 lowercase hex",ExecutionEnabled:false,Reason:"Native-chain withdrawal requires a configured, audited signing and custody adapter; no external exchange deposit is implied."},
	{ID:"bitcoin-mainnet",Name:"Bitcoin Mainnet",Asset:"BTC",AddressFormat:"Base58Check or Bech32/Bech32m mainnet address",ExecutionEnabled:false,Reason:"V31 exposes an authenticated Bitcoin Core PSBT signing endpoint, but execution remains disabled until the dedicated reserve wallet, external UTXO reservations, broadcaster, finality observer, and exchange mapping are verified."},
	{ID:"ethereum-mainnet",Name:"Ethereum Mainnet",Asset:"ETH",AddressFormat:"EVM 0x address",ExecutionEnabled:false,Reason:"Geth integration is not yet an enabled external withdrawal signer/broadcaster."},
	{ID:"bnb-smart-chain",Name:"BNB Smart Chain",Asset:"BNB",AddressFormat:"EVM 0x address",ExecutionEnabled:false,Reason:"No verified BSC RPC, signer, or withdrawal adapter is configured."},
}

func Networks() []Network { out:=make([]Network,len(networks)); copy(out,networks); return out }

func validBaseUnits(value string) bool {
	if value=="" { return false }; n,ok:=new(big.Int).SetString(value,10); return ok && n.Sign()>0
}

func NormalizeRequest(r Request) Request {
	r.Exchange = strings.ToLower(strings.TrimSpace(r.Exchange))
	r.NetworkID = strings.ToLower(strings.TrimSpace(r.NetworkID))
	// Keep the historical API spelling as an input alias, but expose and persist
	// the canonical network registry ID used by BTC1 settlement: btc-native.
	if r.NetworkID == "btc-native-v31" { r.NetworkID = "btc-native" }
	r.Asset = strings.ToUpper(strings.TrimSpace(r.Asset))
	r.Address = strings.TrimSpace(r.Address)
	r.AmountBaseUnits = strings.TrimSpace(r.AmountBaseUnits)
	r.DestinationTag = strings.TrimSpace(r.DestinationTag)
	r.IdempotencyKey = strings.TrimSpace(r.IdempotencyKey)
	return r
}

func Validate(r Request) error {
	r = NormalizeRequest(r)
	if r.Exchange=="" { return errors.New("exchange is required") }
	if r.IdempotencyKey=="" { return errors.New("idempotency_key is required") }
	if !validBaseUnits(r.AmountBaseUnits) { return errors.New("amount_base_units must be a positive integer string") }
	var n *Network
	for i:=range networks { if networks[i].ID==r.NetworkID { n=&networks[i]; break } }
	if n==nil { return errors.New("unsupported network_id") }
	if r.Asset!=n.Asset { return errors.New("asset does not match selected network") }
	switch n.ID {
	case "btc-native":
		if !regexp.MustCompile(`^btc[0-9a-f]{64}$`).MatchString(r.Address) { return errors.New("address does not match BTC Native V31 format") }
	case "bitcoin-mainnet":
		if !validBitcoinMainnetAddress(r.Address) { return errors.New("invalid Bitcoin Mainnet address or checksum") }
	case "ethereum-mainnet","bnb-smart-chain":
		if !regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`).MatchString(r.Address) { return errors.New("address does not match EVM address format") }
	}
	if n.RequiresDestination && strings.TrimSpace(r.DestinationTag)=="" { return errors.New("destination_tag is required for selected network") }
	return nil
}

const base58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

func validBitcoinMainnetAddress(a string) bool {
	if strings.HasPrefix(strings.ToLower(a),"bc1") { return validBech32Address(a) }
	if len(a)<26 || len(a)>35 { return false }
	n:=big.NewInt(0); base:=big.NewInt(58)
	for _,ch:=range a {
		i:=strings.IndexRune(base58Alphabet,ch); if i<0 { return false }
		n.Mul(n,base); n.Add(n,big.NewInt(int64(i)))
	}
	decoded:=n.Bytes()
	leading:=0; for leading<len(a) && a[leading]=='1' { leading++ }
	raw:=make([]byte,leading+len(decoded)); copy(raw[leading:],decoded)
	if len(raw)!=25 { return false }
	if raw[0]!=0x00 && raw[0]!=0x05 { return false }
	first:=sha256.Sum256(raw[:21]); second:=sha256.Sum256(first[:])
	for i:=0;i<4;i++ { if raw[21+i]!=second[i] { return false } }
	return true
}

const bech32Charset = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"

func bech32Polymod(values []byte) uint32 {
	generators:=[]uint32{0x3b6a57b2,0x26508e6d,0x1ea119fa,0x3d4233dd,0x2a1462b3}
	chk:=uint32(1)
	for _,v:=range values {
		top:=chk>>25; chk=(chk&0x1ffffff)<<5^uint32(v)
		for i:=0;i<5;i++ { if (top>>i)&1!=0 { chk^=generators[i] } }
	}
	return chk
}

func validBech32Address(address string) bool {
	if len(address)<14 || len(address)>90 || (address!=strings.ToLower(address) && address!=strings.ToUpper(address)) { return false }
	a:=strings.ToLower(address); pos:=strings.LastIndexByte(a,'1')
	if pos<1 || pos+7>len(a) || a[:pos]!="bc" { return false }
	data:=make([]byte,0,len(a)-pos-1)
	for _,ch:=range a[pos+1:] { v:=strings.IndexRune(bech32Charset,ch); if v<0 { return false }; data=append(data,byte(v)) }
	version:=data[0]; if version>16 { return false }
	values:=make([]byte,0,len(data)+5)
	for _,ch:=range []byte("bc") { values=append(values,ch>>5) }
	values=append(values,0)
	for _,ch:=range []byte("bc") { values=append(values,ch&31) }
	values=append(values,data...)
	check:=bech32Polymod(values)
	if version==0 { if check!=1 { return false } } else if check!=0x2bc830a3 { return false }
	// A witness program must decode to 2..40 bytes; v0 only permits 20 or 32.
	program:=data[1:len(data)-6]
	if len(program)<2 || len(program)>65 { return false }
	bits:=uint(0); acc:=uint32(0); out:=0
	for _,v:=range program { acc=((acc<<5)|uint32(v))&0x0fff; bits+=5; for bits>=8 { bits-=8; out++ } }
	if bits>=5 || ((acc<< (8-bits))&0xff)!=0 { return false }
	if out<2 || out>40 { return false }
	if version==0 && out!=20 && out!=32 { return false }
	return true
}
