package execution

import (
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotPublishesBTCAndEVMAsOneGeneration(t *testing.T) {
	root:=t.TempDir()
	parent:=""
	tipA:="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if err:=PublishSnapshot(root,parent,tipA,[]byte("btc-a"),[]byte("evm-a")); err!=nil { t.Fatal(err) }
	m,b,e,err:=ReadPublishedSnapshot(root)
	if err!=nil { t.Fatal(err) }
	if m.NewTip!=tipA || string(b)!="btc-a" || string(e)!="evm-a" { t.Fatal("published generation mismatch") }
	tipB:="bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err:=PublishSnapshot(root,tipA,tipB,[]byte("btc-b"),[]byte("evm-b")); err!=nil { t.Fatal(err) }
	m,b,e,err=ReadPublishedSnapshot(root)
	if err!=nil { t.Fatal(err) }
	if m.ParentTip!=tipA || m.NewTip!=tipB || string(b)!="btc-b" || string(e)!="evm-b" { t.Fatal("new generation mismatch") }
}

func TestSnapshotRejectsWrongParentAndDoesNotMoveCanonicalTip(t *testing.T) {
	root:=t.TempDir()
	tipA:="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	tipB:="bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err:=PublishSnapshot(root,"",tipA,[]byte("btc-a"),[]byte("evm-a")); err!=nil { t.Fatal(err) }
	if err:=PublishSnapshot(root,tipB,"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",[]byte("btc-c"),[]byte("evm-c")); !errors.Is(err,ErrSnapshotParentMismatch) { t.Fatalf("got %v",err) }
	m,_,_,err:=ReadPublishedSnapshot(root); if err!=nil { t.Fatal(err) }
	if m.NewTip!=tipA { t.Fatal("failed transition changed canonical tip") }
}

func TestSnapshotIgnoresOrphanGenerationAndDetectsCorruption(t *testing.T) {
	root:=t.TempDir()
	tip:="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	orphan:=filepath.Join(root,"generation-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	if err:=os.MkdirAll(orphan,0700); err!=nil { t.Fatal(err) }
	if _,_,_,err:=ReadPublishedSnapshot(root); !errors.Is(err,os.ErrNotExist) { t.Fatalf("orphan treated as canonical: %v",err) }
	if err:=PublishSnapshot(root,"",tip,[]byte("btc"),[]byte("evm")); err!=nil { t.Fatal(err) }
	if err:=os.WriteFile(filepath.Join(root,"generation-"+tip,"evm.snapshot"),[]byte("tampered"),0600); err!=nil { t.Fatal(err) }
	if _,_,_,err:=ReadPublishedSnapshot(root); !errors.Is(err,ErrSnapshotCorrupt) { t.Fatalf("got %v",err) }
}

func TestRecoverSnapshotPublicationCompletesOnlyVerifiedOrphan(t *testing.T) {
	root:=t.TempDir()
	parent:=""
	tip:="dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
	btc,evm:=[]byte("durable-btc"),[]byte("durable-evm")
	dir:=filepath.Join(root,"generation-"+tip)
	if err:=os.MkdirAll(dir,0700); err!=nil { t.Fatal(err) }
	m:=SnapshotManifest{Version:1,ParentTip:parent,NewTip:tip,BitcoinSHA256:digest(btc),EVMSHA256:digest(evm)}
	mb,err:=json.Marshal(m); if err!=nil { t.Fatal(err) }
	for name,data:=range map[string][]byte{"bitcoin.snapshot":btc,"evm.snapshot":evm,"manifest.json":mb} {
		if err:=writeDurable(filepath.Join(dir,name),data,0600); err!=nil { t.Fatal(err) }
	}
	if err:=syncDir(dir); err!=nil { t.Fatal(err) }
	if err:=RecoverSnapshotPublication(root,parent,tip); err!=nil { t.Fatal(err) }
	got,gotBTC,gotEVM,err:=ReadPublishedSnapshot(root)
	if err!=nil { t.Fatal(err) }
	if got.NewTip!=tip || string(gotBTC)!=string(btc) || string(gotEVM)!=string(evm) { t.Fatal("recovered snapshot mismatch") }
}

func TestRecoverSnapshotPublicationRejectsWrongParentAndCorruption(t *testing.T) {
	root:=t.TempDir()
	parent:=""
	tip:="eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	dir:=filepath.Join(root,"generation-"+tip)
	if err:=os.MkdirAll(dir,0700); err!=nil { t.Fatal(err) }
	btc,evm:=[]byte("btc"),[]byte("evm")
	m:=SnapshotManifest{Version:1,ParentTip:parent,NewTip:tip,BitcoinSHA256:digest(btc),EVMSHA256:digest(evm)}
	mb,_:=json.Marshal(m)
	for name,data:=range map[string][]byte{"bitcoin.snapshot":btc,"evm.snapshot":evm,"manifest.json":mb} {
		if err:=writeDurable(filepath.Join(dir,name),data,0600); err!=nil { t.Fatal(err) }
	}
	if err:=RecoverSnapshotPublication(root,"ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff",tip); !errors.Is(err,ErrSnapshotParentMismatch) { t.Fatalf("wrong parent: %v",err) }
	if err:=os.WriteFile(filepath.Join(dir,"evm.snapshot"),[]byte("tampered"),0600); err!=nil { t.Fatal(err) }
	if err:=RecoverSnapshotPublication(root,parent,tip); !errors.Is(err,ErrSnapshotCorrupt) { t.Fatalf("corrupt recovery: %v",err) }
	if _,_,_,err:=ReadPublishedSnapshot(root); !errors.Is(err,os.ErrNotExist) { t.Fatalf("corrupt generation became canonical: %v",err) }
}

func TestRebuildAndPublishRequiresHeavierBranchAndSuccessfulReplay(t *testing.T) {
	root:=t.TempDir()
	parent:=""
	tipA:="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	tipB:="bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err:=PublishSnapshot(root,parent,tipA,[]byte("btc-a"),[]byte("evm-a")); err!=nil { t.Fatal(err) }

	called:=false
	err:=RebuildAndPublishCanonicalSnapshot(root,tipA,tipB,big.NewInt(10),big.NewInt(10),func()([]byte,[]byte,error){
		called=true; return []byte("btc-b"),[]byte("evm-b"),nil
	})
	if err==nil || called { t.Fatal("equal-work branch should be rejected before replay") }

	replayErr:=errors.New("invalid EVM state root")
	err=RebuildAndPublishCanonicalSnapshot(root,tipA,tipB,big.NewInt(10),big.NewInt(11),func()([]byte,[]byte,error){
		return nil,nil,replayErr
	})
	if !errors.Is(err,replayErr) { t.Fatalf("expected replay error, got %v",err) }
	m,_,_,err:=ReadPublishedSnapshot(root); if err!=nil { t.Fatal(err) }
	if m.NewTip!=tipA { t.Fatal("failed replay changed published tip") }

	err=RebuildAndPublishCanonicalSnapshot(root,tipA,tipB,big.NewInt(10),big.NewInt(11),func()([]byte,[]byte,error){
		return []byte("btc-b"),[]byte("evm-b"),nil
	})
	if err!=nil { t.Fatal(err) }
	m,btc,evm,err:=ReadPublishedSnapshot(root); if err!=nil { t.Fatal(err) }
	if m.NewTip!=tipB || string(btc)!="btc-b" || string(evm)!="evm-b" { t.Fatal("successful heavier replay was not published as a pair") }
}


func TestSnapshotRejectsOversizedMetadataBeforeParsing(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "CURRENT"), make([]byte, maxSnapshotTipFileBytes+1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ReadPublishedSnapshot(root); !errors.Is(err, ErrSnapshotCorrupt) {
		t.Fatalf("oversized CURRENT error = %v, want ErrSnapshotCorrupt", err)
	}

	if err := os.Remove(filepath.Join(root, "CURRENT")); err != nil {
		t.Fatal(err)
	}
	tip := "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	dir := filepath.Join(root, "generation-"+tip)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "CURRENT"), []byte(tip+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), make([]byte, maxSnapshotManifestBytes+1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ReadPublishedSnapshot(root); !errors.Is(err, ErrSnapshotCorrupt) {
		t.Fatalf("oversized manifest error = %v, want ErrSnapshotCorrupt", err)
	}
}
