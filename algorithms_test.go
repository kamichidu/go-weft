package weft

import (
	"errors"
	"iter"
	"reflect"
	"testing"
)

type algorithmObservation struct {
	Observation
	outgoing int
	incoming int
}

func (o *algorithmObservation) NodeIDs() iter.Seq[NodeID] {
	panic("algorithm enumerated all node IDs")
}

func (o *algorithmObservation) EdgeIDs() iter.Seq[EdgeID] {
	panic("algorithm enumerated all edge IDs")
}

func (o *algorithmObservation) Outgoing(node NodeID) iter.Seq[EdgeID] {
	o.outgoing++
	return o.Observation.Outgoing(node)
}

func (o *algorithmObservation) Incoming(node NodeID) iter.Seq[EdgeID] {
	o.incoming++
	return o.Observation.Incoming(node)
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

func TestBreadthFirstReachabilityAndEarlyStopUseAdjacency(t *testing.T) {
	base := graphForAlgorithms(t)
	observation := &algorithmObservation{Observation: base}

	seq, err := BreadthFirst(observation, "a")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := collectNodes(seq), []NodeID{"a", "b", "c", "d"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("BreadthFirst(a) = %v, want %v", got, want)
	}
	if observation.outgoing != 4 {
		t.Fatalf("BreadthFirst requested Outgoing %d times, want once per reached node", observation.outgoing)
	}

	observation.outgoing = 0
	seq, err = BreadthFirst(observation, "a")
	if err != nil {
		t.Fatal(err)
	}
	var stopped []NodeID
	for node := range seq {
		stopped = append(stopped, node)
		if node == "b" {
			break
		}
	}
	if got, want := stopped, []NodeID{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("early-stopped traversal yielded %v, want %v", got, want)
	}
	if observation.outgoing != 1 {
		t.Fatalf("early-stopped traversal requested Outgoing %d times, want 1", observation.outgoing)
	}

	observation.outgoing = 0
	reachable, err := Reachable(observation, "a", "d")
	if err != nil || !reachable {
		t.Fatalf("Reachable(a, d) = %v, %v; want true, nil", reachable, err)
	}
	if observation.outgoing > 3 {
		t.Fatalf("reachability explored %d nodes after finding d", observation.outgoing)
	}
	if reachable, err := Reachable(observation, "a", "a"); err != nil || !reachable {
		t.Fatalf("Reachable(a, a) = %v, %v; want true, nil", reachable, err)
	}
	observation.outgoing = 0
	reachable, err = Reachable(observation, "d", "b")
	if err != nil || reachable {
		t.Fatalf("Reachable(d, b) = %v, %v; want false, nil", reachable, err)
	}
	if observation.outgoing != 1 {
		t.Fatalf("unreachable search requested Outgoing %d times, want 1 for d", observation.outgoing)
	}
}

func TestDegreesCountParallelEdgesAndSelfLoops(t *testing.T) {
	observation := &algorithmObservation{Observation: graphForAlgorithms(t)}
	if got, err := OutDegree(observation, "a"); err != nil || got != 4 {
		t.Fatalf("OutDegree(a) = %d, %v; want 4, nil", got, err)
	}
	if got, err := InDegree(observation, "a"); err != nil || got != 2 {
		t.Fatalf("InDegree(a) = %d, %v; want 2, nil", got, err)
	}
	if got, err := OutDegree(observation, "isolated"); err != nil || got != 0 {
		t.Fatalf("OutDegree(isolated) = %d, %v; want 0, nil", got, err)
	}
	if got, err := InDegree(observation, "isolated"); err != nil || got != 0 {
		t.Fatalf("InDegree(isolated) = %d, %v; want 0, nil", got, err)
	}
	if observation.outgoing != 2 || observation.incoming != 2 {
		t.Fatalf("degree access paths = outgoing:%d incoming:%d", observation.outgoing, observation.incoming)
	}
}

func TestMissingAndIsolatedNodes(t *testing.T) {
	base := graphForAlgorithms(t)
	observation := &algorithmObservation{Observation: base}
	if _, err := Reachable(observation, "missing", "isolated"); !errors.Is(err, ErrNodeNotFound) {
		t.Fatalf("Reachable with missing start error = %v, want ErrNodeNotFound", err)
	}
	if reachable, err := Reachable(observation, "isolated", "absent"); err != nil || reachable {
		t.Fatalf("Reachable(isolated, absent) = %v, %v; want false, nil", reachable, err)
	}
	seq, err := BreadthFirst(observation, "isolated")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := collectNodes(seq), []NodeID{"isolated"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("BreadthFirst(isolated) = %v, want %v", got, want)
	}
	if _, err := BreadthFirst(observation, "missing"); !errors.Is(err, ErrNodeNotFound) {
		t.Fatalf("BreadthFirst with missing start error = %v, want ErrNodeNotFound", err)
	}
	if _, err := InDegree(observation, "missing"); !errors.Is(err, ErrNodeNotFound) {
		t.Fatalf("InDegree with missing node error = %v, want ErrNodeNotFound", err)
	}
	if _, err := OutDegree(observation, "missing"); !errors.Is(err, ErrNodeNotFound) {
		t.Fatalf("OutDegree with missing node error = %v, want ErrNodeNotFound", err)
	}
}

func TestAlgorithmsWorkWithReverseFilterAndComposition(t *testing.T) {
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
			reachable, err := Reachable(observation, test.start, test.target)
			if err != nil || reachable != test.wantReachable {
				t.Fatalf("Reachable(%s, %s) = %v, %v; want %v", test.start, test.target, reachable, err, test.wantReachable)
			}
			seq, err := BreadthFirst(observation, test.start)
			if err != nil {
				t.Fatal(err)
			}
			if got := collectNodes(seq); !reflect.DeepEqual(got, test.wantTraversal) {
				t.Fatalf("BreadthFirst(%s) = %v, want %v", test.start, got, test.wantTraversal)
			}
			if got, err := InDegree(observation, test.start); err != nil || got != test.wantInDegree {
				t.Fatalf("InDegree(%s) = %d, %v; want %d", test.start, got, err, test.wantInDegree)
			}
			if got, err := OutDegree(observation, test.start); err != nil || got != test.wantOutDegree {
				t.Fatalf("OutDegree(%s) = %d, %v; want %d", test.start, got, err, test.wantOutDegree)
			}
		})
	}
}
