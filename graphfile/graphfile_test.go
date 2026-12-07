package graphfile

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/kamichidu/go-weft"
)

func TestSaveReplacesAtomicallyAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "graph.jsonl")
	if err := os.WriteFile(path, []byte("old data"), 0o600); err != nil {
		t.Fatal(err)
	}
	old, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	g, _ := weft.NewGraph([]weft.Node{{ID: "new"}}, nil)
	if err := Save(path, g); err != nil {
		t.Fatal(err)
	}
	oldContents, err := io.ReadAll(old)
	if err != nil || string(oldContents) != "old data" {
		t.Fatalf("old open file changed during replacement: %q %v", oldContents, err)
	}
	newContents, err := os.ReadFile(path)
	if err != nil || string(newContents) == "old data" {
		t.Fatalf("path was not atomically replaced: %q %v", newContents, err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := loaded.LookupNode("new"); !ok {
		t.Fatal("new graph not published")
	}
}

func TestSaveRenameFailurePreservesTargetAndCleansTemporary(t *testing.T) {
	parent := t.TempDir()
	path := filepath.Join(parent, "graph.jsonl")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "marker"), []byte("prior"), 0o600); err != nil {
		t.Fatal(err)
	}
	g, _ := weft.NewGraph([]weft.Node{{ID: "new"}}, nil)
	err := Save(path, g)
	if err == nil {
		t.Fatal("expected rename failure")
	}
	got, readErr := os.ReadFile(filepath.Join(path, "marker"))
	if readErr != nil || string(got) != "prior" {
		t.Fatalf("prior target changed: %q %v", got, readErr)
	}
	entries, _ := os.ReadDir(parent)
	if len(entries) != 1 {
		t.Fatalf("temporary file remains: %v", entries)
	}
}
