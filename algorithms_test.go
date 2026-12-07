package weft

import (
	"iter"
	"reflect"
	"testing"
)

type algorithmObservation struct {
	Observation
	nodeLookups     int
	edgeLookups     int
	outgoingCalls   int
	outgoingYielded int
	incomingCalls   int
}

func (o *algorithmObservation) NodeIDs() iter.Seq[NodeID] {
	panic("algorithm enumerated all node IDs")
}

func (o *algorithmObservation) EdgeIDs() iter.Seq[EdgeID] {
	panic("algorithm enumerated all edge IDs")
}

func (o *algorithmObservation) LookupNode(id NodeID) (Node, bool) {
	o.nodeLookups++
	return o.Observation.LookupNode(id)
}

func (o *algorithmObservation) LookupEdge(id EdgeID) (Edge, bool) {
	o.edgeLookups++
	return o.Observation.LookupEdge(id)
}

func (o *algorithmObservation) Outgoing(node NodeID) iter.Seq[EdgeID] {
	o.outgoingCalls++
	return func(yield func(EdgeID) bool) {
		for edgeID := range o.Observation.Outgoing(node) {
			o.outgoingYielded++
			if !yield(edgeID) {
				return
			}
		}
	}
}

func (o *algorithmObservation) Incoming(node NodeID) iter.Seq[EdgeID] {
	o.incomingCalls++
	return o.Observation.Incoming(node)
}

func (o *algorithmObservation) resetTraversalCounts() {
	o.edgeLookups = 0
	o.outgoingCalls = 0
	o.outgoingYielded = 0
}

func graphForAlgorithms(t *testing.T) Snapshot {
	t.Helper()
	g, err := NewGraph(
		[]Node{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "isolated"}},
		[]Edge{
			{ID: "loop", From: "a", To: "a"},
			{ID: "ab-1", From: "a", To: "b"},
			{ID: "ab-2", From: "a", To: "b"},
			{ID: "ac", From: "a", To: "c"},
			{ID: "bc", From: "b", To: "c"},
			{ID: "ca", From: "c", To: "a"},
			{ID: "cd", From: "c", To: "d"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func collectNodes(seq iter.Seq[NodeID]) []NodeID {
	var nodes []NodeID
	for node := range seq {
		nodes = append(nodes, node)
	}
	return nodes
}

func TestBreadthFirstDiscoveryOrderAndRepeatability(t *testing.T) {
	observation := &algorithmObservation{Observation: graphForAlgorithms(t)}
	seq := BreadthFirst(observation, "a")
	for range 2 {
		if got, want := collectNodes(seq), []NodeID{"a", "b", "c", "d"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("BreadthFirst(a) = %v, want %v", got, want)
		}
	}
	if observation.outgoingCalls != 8 {
		t.Fatalf("repeatable sequence requested Outgoing %d times, want 4 per iteration", observation.outgoingCalls)
	}
	if observation.edgeLookups != 14 {
		t.Fatalf("repeatable sequence looked up %d edges, want 7 per iteration", observation.edgeLookups)
	}
}

func TestBreadthFirstStopsAtDiscoveryAndAtStart(t *testing.T) {
	observation := &algorithmObservation{Observation: graphForAlgorithms(t)}
	var got []NodeID
	for node := range BreadthFirst(observation, "a") {
		got = append(got, node)
		if node == "b" {
			break
		}
	}
	if want := []NodeID{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("early-stopped traversal yielded %v, want %v", got, want)
	}
	if observation.outgoingCalls != 1 || observation.outgoingYielded != 2 || observation.edgeLookups != 2 {
		t.Fatalf("early stop counts = adjacency calls %d, yielded edges %d, edge lookups %d; want 1, 2, 2", observation.outgoingCalls, observation.outgoingYielded, observation.edgeLookups)
	}

	observation.resetTraversalCounts()
	for range BreadthFirst(observation, "a") {
		break
	}
	if observation.outgoingCalls != 0 || observation.outgoingYielded != 0 || observation.edgeLookups != 0 {
		t.Fatalf("stopping at start touched adjacency: calls %d, yielded edges %d, lookups %d", observation.outgoingCalls, observation.outgoingYielded, observation.edgeLookups)
	}
}

func TestReachabilityAndDegreesUseAdjacency(t *testing.T) {
	observation := &algorithmObservation{Observation: graphForAlgorithms(t)}
	if !Reachable(observation, "a", "d") {
		t.Fatal("Reachable(a, d) = false, want true")
	}
	if observation.outgoingYielded != 7 || observation.edgeLookups != 7 {
		t.Fatalf("reachability examined %d edges with %d lookups, want 7 each", observation.outgoingYielded, observation.edgeLookups)
	}
	observation.resetTraversalCounts()
	if Reachable(observation, "d", "b") {
		t.Fatal("Reachable(d, b) = true, want false")
	}
	if observation.outgoingCalls != 1 {
		t.Fatalf("unreachable search requested Outgoing %d times, want once for d", observation.outgoingCalls)
	}

	observation.nodeLookups = 0
	if got := OutDegree(observation, "a"); got != 4 {
		t.Fatalf("OutDegree(a) = %d, want 4", got)
	}
	if got := InDegree(observation, "a"); got != 2 {
		t.Fatalf("InDegree(a) = %d, want 2", got)
	}
	if got := OutDegree(observation, "isolated"); got != 0 {
		t.Fatalf("OutDegree(isolated) = %d, want 0", got)
	}
	if got := InDegree(observation, "isolated"); got != 0 {
		t.Fatalf("InDegree(isolated) = %d, want 0", got)
	}
	if got := InDegree(observation, "missing"); got != 0 {
		t.Fatalf("InDegree(missing) = %d, want 0", got)
	}
	if got := OutDegree(observation, "missing"); got != 0 {
		t.Fatalf("OutDegree(missing) = %d, want 0", got)
	}
	if observation.nodeLookups != 0 {
		t.Fatalf("degree queries looked up %d nodes, want no lookup", observation.nodeLookups)
	}
}

func TestMissingIsolatedAndReflexiveReachability(t *testing.T) {
	observation := &algorithmObservation{Observation: graphForAlgorithms(t)}
	if got := collectNodes(BreadthFirst(observation, "missing")); len(got) != 0 {
		t.Fatalf("BreadthFirst(missing) = %v, want empty sequence", got)
	}
	if Reachable(observation, "missing", "missing") {
		t.Fatal("missing start and target should not be reachable")
	}
	if Reachable(observation, "isolated", "missing") {
		t.Fatal("missing target should not be reachable")
	}
	if !Reachable(observation, "isolated", "isolated") {
		t.Fatal("existing isolated node should be reachable from itself")
	}
	if got, want := collectNodes(BreadthFirst(observation, "isolated")), []NodeID{"isolated"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("BreadthFirst(isolated) = %v, want %v", got, want)
	}
}

func TestAlgorithmsWorkWithReverseFilterCompositionAndNestedViews(t *testing.T) {
	base := graphForAlgorithms(t)
	filtered := Filter(base, func(node Node) bool { return node.ID != "d" }, nil)
	composed, err := Compose([]Observation{filtered, filtered})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name          string
		observation   Observation
		start, target NodeID
		wantReachable bool
		wantTraversal []NodeID
		wantInDegree  int
		wantOutDegree int
	}{
		{name: "snapshot", observation: base, start: "a", target: "d", wantReachable: true, wantTraversal: []NodeID{"a", "b", "c", "d"}, wantInDegree: 2, wantOutDegree: 4},
		{name: "reverse", observation: Reverse(base), start: "d", target: "a", wantReachable: true, wantTraversal: []NodeID{"d", "c", "a", "b"}, wantInDegree: 0, wantOutDegree: 1},
		{name: "filtered", observation: filtered, start: "a", target: "d", wantTraversal: []NodeID{"a", "b", "c"}, wantInDegree: 2, wantOutDegree: 4},
		{name: "composed", observation: composed, start: "a", target: "c", wantReachable: true, wantTraversal: []NodeID{"a", "b", "c"}, wantInDegree: 2, wantOutDegree: 4},
		{name: "nested", observation: Filter(Reverse(Subgraph(base, []NodeID{"a", "b", "c"}, []EdgeID{"ab-1", "ab-2", "ac", "bc", "ca"})), nil, nil), start: "c", target: "a", wantReachable: true, wantTraversal: []NodeID{"c", "a", "b"}, wantInDegree: 1, wantOutDegree: 2},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			observation := &algorithmObservation{Observation: test.observation}
			if got := Reachable(observation, test.start, test.target); got != test.wantReachable {
				t.Fatalf("Reachable(%s, %s) = %v, want %v", test.start, test.target, got, test.wantReachable)
			}
			if got := collectNodes(BreadthFirst(observation, test.start)); !reflect.DeepEqual(got, test.wantTraversal) {
				t.Fatalf("BreadthFirst(%s) = %v, want %v", test.start, got, test.wantTraversal)
			}
			if got := InDegree(observation, test.start); got != test.wantInDegree {
				t.Fatalf("InDegree(%s) = %d, want %d", test.start, got, test.wantInDegree)
			}
			if got := OutDegree(observation, test.start); got != test.wantOutDegree {
				t.Fatalf("OutDegree(%s) = %d, want %d", test.start, got, test.wantOutDegree)
			}
		})
	}
}
