package weft

import (
	"errors"
	"iter"
	"sync"
	"testing"
)

func ref(value ContentRef) *ContentRef { return &value }

func collect[T comparable](seq iter.Seq[T]) map[T]struct{} {
	values := make(map[T]struct{})
	for value := range seq {
		values[value] = struct{}{}
	}
	return values
}

func TestTypedIDsAreDistinctAndGraphRelative(t *testing.T) {
	var nodeID NodeID = "shared"
	var edgeID EdgeID = "shared"
	if any(nodeID) == any(edgeID) {
		t.Fatal("NodeID and EdgeID must remain distinct types")
	}

	first, err := NewGraph(
		[]Node{{ID: nodeID, ContentRef: ref("first")}, {ID: "b"}},
		[]Edge{{ID: edgeID, From: nodeID, To: "b"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewGraph(
		[]Node{{ID: nodeID, ContentRef: ref("second")}, {ID: "c"}},
		[]Edge{{ID: edgeID, From: "c", To: nodeID}},
	)
	if err != nil {
		t.Fatal(err)
	}

	n, _ := first.LookupNode(nodeID)
	if got := *n.ContentRef; got != "first" {
		t.Fatalf("first representation content = %q", got)
	}
	e, _ := first.LookupEdge(edgeID)
	if e.From != nodeID || e.To != "b" {
		t.Fatalf("first edge representation = %+v", e)
	}
	n, _ = second.LookupNode(nodeID)
	if got := *n.ContentRef; got != "second" {
		t.Fatalf("second representation content = %q", got)
	}
	e, _ = second.LookupEdge(edgeID)
	if e.From != "c" || e.To != nodeID {
		t.Fatalf("second edge representation = %+v", e)
	}
}

func TestMultigraphClosureAndAdjacency(t *testing.T) {
	g, err := NewGraph(
		[]Node{{ID: "b"}, {ID: "a"}},
		[]Edge{
			{ID: "loop", From: "a", To: "a"},
			{ID: "parallel-2", From: "a", To: "b"},
			{ID: "parallel-1", From: "a", To: "b"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := collect(g.NodeIDs()), map[NodeID]struct{}{"a": {}, "b": {}}; !equalSets(got, want) {
		t.Fatalf("NodeIDs() = %v, want %v", got, want)
	}
	if got, want := collect(g.EdgeIDs()), map[EdgeID]struct{}{"loop": {}, "parallel-1": {}, "parallel-2": {}}; !equalSets(got, want) {
		t.Fatalf("EdgeIDs() = %v, want %v", got, want)
	}
	if got, want := collect(g.Outgoing("a")), map[EdgeID]struct{}{"loop": {}, "parallel-1": {}, "parallel-2": {}}; !equalSets(got, want) {
		t.Fatalf("Outgoing(a) = %v, want %v", got, want)
	}
	if got, want := collect(g.Incoming("a")), map[EdgeID]struct{}{"loop": {}}; !equalSets(got, want) {
		t.Fatalf("Incoming(a) = %v, want %v", got, want)
	}
	if got, want := collect(g.Incoming("b")), map[EdgeID]struct{}{"parallel-1": {}, "parallel-2": {}}; !equalSets(got, want) {
		t.Fatalf("Incoming(b) = %v, want %v", got, want)
	}
}

func equalSets[T comparable](left, right map[T]struct{}) bool {
	if len(left) != len(right) {
		return false
	}
	for value := range left {
		if _, ok := right[value]; !ok {
			return false
		}
	}
	return true
}

func TestEnumerationStopsEarly(t *testing.T) {
	g, err := NewGraph([]Node{{ID: "a"}, {ID: "b"}, {ID: "c"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for range g.NodeIDs() {
		count++
		break
	}
	if count != 1 {
		t.Fatalf("iteration visited %d nodes after break, want 1", count)
	}
}

func TestNewGraphRejectsDuplicateIDsAndMissingEndpoints(t *testing.T) {
	_, err := NewGraph([]Node{{ID: "a"}, {ID: "a"}}, nil)
	if !errors.Is(err, ErrDuplicateNode) {
		t.Fatalf("duplicate node error = %v", err)
	}
	_, err = NewGraph([]Node{{ID: "a"}}, []Edge{
		{ID: "e", From: "a", To: "a"},
		{ID: "e", From: "a", To: "a"},
	})
	if !errors.Is(err, ErrDuplicateEdge) {
		t.Fatalf("duplicate edge error = %v", err)
	}
	_, err = NewGraph([]Node{{ID: "a"}}, []Edge{{ID: "e", From: "a", To: "missing"}})
	if !errors.Is(err, ErrMissingNode) {
		t.Fatalf("missing target error = %v", err)
	}
}

func TestContentReferencesAreCopiedAndNilMeansAbsent(t *testing.T) {
	input := ref("before")
	nodes := []Node{{ID: "a", ContentRef: input}, {ID: "b"}}
	edges := []Edge{{ID: "e", From: "a", To: "b", ContentRef: input}}
	g, err := NewGraph(nodes, edges)
	if err != nil {
		t.Fatal(err)
	}
	*input = "after"
	*nodes[0].ContentRef = "changed node input"
	*edges[0].ContentRef = "changed edge input"

	n, _ := g.LookupNode("a")
	e, _ := g.LookupEdge("e")
	if *n.ContentRef != "before" || *e.ContentRef != "before" {
		t.Fatalf("constructor did not copy references: node=%q edge=%q", *n.ContentRef, *e.ContentRef)
	}
	*n.ContentRef = "changed returned node"
	*e.ContentRef = "changed returned edge"
	n, _ = g.LookupNode("a")
	e, _ = g.LookupEdge("e")
	if *n.ContentRef != "before" || *e.ContentRef != "before" {
		t.Fatalf("lookup exposed internal references: node=%q edge=%q", *n.ContentRef, *e.ContentRef)
	}
	absent, _ := g.LookupNode("b")
	if absent.ContentRef != nil {
		t.Fatalf("absent content reference = %v, want nil", absent.ContentRef)
	}
}

func TestCallerSelectedSnapshotsRemainStable(t *testing.T) {
	old, err := NewGraph([]Node{{ID: "n", ContentRef: ref("old")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	newer, err := NewGraph([]Node{{ID: "n", ContentRef: ref("new")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var selected Observation = old
	inFlight := selected
	selected = newer

	oldNode, _ := inFlight.LookupNode("n")
	newNode, _ := selected.LookupNode("n")
	if *oldNode.ContentRef != "old" || *newNode.ContentRef != "new" {
		t.Fatalf("selected observations changed: old=%q new=%q", *oldNode.ContentRef, *newNode.ContentRef)
	}
}

func TestConcurrentReadsOfImmutableSnapshot(t *testing.T) {
	g, err := NewGraph([]Node{{ID: "n", ContentRef: ref("content")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				node, ok := g.LookupNode("n")
				if !ok || node.ContentRef == nil || *node.ContentRef != "content" {
					t.Errorf("invalid observation: node=%+v found=%v", node, ok)
					return
				}
			}
		}()
	}
	wg.Wait()
}
