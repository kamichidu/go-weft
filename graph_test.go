package weft

import (
	"errors"
	"reflect"
	"sync"
	"testing"
)

func ref(value ContentRef) *ContentRef { return &value }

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
	if got, want := g.NodeIDs(), []NodeID{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("NodeIDs() = %v, want %v", got, want)
	}
	if got, want := g.EdgeIDs(), []EdgeID{"loop", "parallel-1", "parallel-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("EdgeIDs() = %v, want %v", got, want)
	}
	if got, want := g.Outgoing("a"), []EdgeID{"loop", "parallel-1", "parallel-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Outgoing(a) = %v, want %v", got, want)
	}
	if got, want := g.Incoming("a"), []EdgeID{"loop"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Incoming(a) = %v, want %v", got, want)
	}
	if got, want := g.Incoming("b"), []EdgeID{"parallel-1", "parallel-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Incoming(b) = %v, want %v", got, want)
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

func TestPublishedSnapshotsRemainStable(t *testing.T) {
	old, err := NewGraph([]Node{{ID: "n", ContentRef: ref("old")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	newer, err := NewGraph([]Node{{ID: "n", ContentRef: ref("new")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := NewPublisher(old)
	selected := p.Load()
	p.Publish(newer)

	oldNode, _ := selected.LookupNode("n")
	newNode, _ := p.Load().LookupNode("n")
	if *oldNode.ContentRef != "old" || *newNode.ContentRef != "new" {
		t.Fatalf("publication changed selected observations: old=%q new=%q", *oldNode.ContentRef, *newNode.ContentRef)
	}
}

func TestConcurrentPublishAndRead(t *testing.T) {
	first, err := NewGraph([]Node{{ID: "n", ContentRef: ref("first")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewGraph([]Node{{ID: "n", ContentRef: ref("second")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := NewPublisher(first)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				obs := p.Load()
				node, ok := obs.LookupNode("n")
				if !ok || node.ContentRef == nil || (*node.ContentRef != "first" && *node.ContentRef != "second") {
					t.Errorf("invalid observation: node=%+v found=%v", node, ok)
					return
				}
			}
		}()
	}
	for i := 0; i < 500; i++ {
		if i%2 == 0 {
			p.Publish(second)
		} else {
			p.Publish(first)
		}
	}
	wg.Wait()
}
