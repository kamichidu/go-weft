package graphfile

import (
	"iter"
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
	g, _ := weft.NewGraph([]weft.Node{{ID: "new"}}, nil)
	if err := Save(path, g); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := loaded.LookupNode("new"); !ok {
		t.Fatal("new graph not published")
	}
}

func TestSaveEncodeFailurePreservesTargetAndCleansTemporary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "graph.jsonl")
	if err := os.WriteFile(path, []byte("prior"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Save(path, brokenObservation{})
	if err == nil {
		t.Fatal("expected encode failure")
	}
	got, readErr := os.ReadFile(path)
	if readErr != nil || string(got) != "prior" {
		t.Fatalf("prior target changed: %q %v", got, readErr)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("temporary file remains: %v", entries)
	}
}

type brokenObservation struct{}

func (brokenObservation) NodeIDs() iter.Seq[weft.NodeID] {
	return func(y func(weft.NodeID) bool) { y("missing") }
}
func (brokenObservation) EdgeIDs() iter.Seq[weft.EdgeID]           { return func(func(weft.EdgeID) bool) {} }
func (brokenObservation) LookupNode(weft.NodeID) (weft.Node, bool) { return weft.Node{}, false }
func (brokenObservation) LookupEdge(weft.EdgeID) (weft.Edge, bool) { return weft.Edge{}, false }
func (brokenObservation) Outgoing(weft.NodeID) iter.Seq[weft.EdgeID] {
	return func(func(weft.EdgeID) bool) {}
}
func (brokenObservation) Incoming(weft.NodeID) iter.Seq[weft.EdgeID] {
	return func(func(weft.EdgeID) bool) {}
}
