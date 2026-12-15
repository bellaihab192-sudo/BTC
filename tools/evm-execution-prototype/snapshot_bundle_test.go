package execution

import (
	"errors"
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
