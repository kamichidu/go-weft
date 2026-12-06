// Package weft provides a small directed graph with immutable published
// observations.
package weft

import (
	"errors"
	"fmt"
	"sort"
	"sync/atomic"
)

// NodeID and EdgeID are separate, independently scoped identity types. Callers
// supply values that are globally scoped within the corresponding identity
// type. Equal values of the same type denote the same identity across graph
// states, while that identity's graph-relative representation may differ.
type NodeID string
type EdgeID string

// ContentRef is an opaque reference to externally owned immutable content.
// Weft neither stores nor resolves the referenced bytes.
type ContentRef string

// Node is a graph-relative node representation.
type Node struct {
	ID         NodeID
	ContentRef *ContentRef
}

// Edge is a graph-relative directed edge representation.
type Edge struct {
	ID         EdgeID
	From       NodeID
	To         NodeID
	ContentRef *ContentRef
}

// Observation is the read contract for one selected graph. Implementations
// return independent slices and content-reference values so callers cannot
// mutate the observed graph.
type Observation interface {
	NodeIDs() []NodeID
	EdgeIDs() []EdgeID
	LookupNode(NodeID) (Node, bool)
	LookupEdge(EdgeID) (Edge, bool)
	Outgoing(NodeID) []EdgeID
	Incoming(NodeID) []EdgeID
}

// Snapshot is an immutable graph observation. Its zero value is an empty
// graph. A Snapshot pins its complete state, independent of later publication.
type Snapshot struct {
	state *graphState
}

type graphState struct {
	nodes    map[NodeID]Node
	edges    map[EdgeID]Edge
	nodeIDs  []NodeID
	edgeIDs  []EdgeID
	outgoing map[NodeID][]EdgeID
	incoming map[NodeID][]EdgeID
}

var (
	ErrDuplicateNode = errors.New("duplicate node ID")
	ErrDuplicateEdge = errors.New("duplicate edge ID")
	ErrMissingNode   = errors.New("edge endpoint node does not exist")
)

// NewGraph constructs a graph from node and edge representations. The input
// slices and optional references are copied. Every edge endpoint must occur in
// nodes; parallel edges and self-loops are allowed.
func NewGraph(nodes []Node, edges []Edge) (Snapshot, error) {
	s := &graphState{
		nodes:    make(map[NodeID]Node, len(nodes)),
		edges:    make(map[EdgeID]Edge, len(edges)),
		outgoing: make(map[NodeID][]EdgeID, len(nodes)),
		incoming: make(map[NodeID][]EdgeID, len(nodes)),
	}
	for _, node := range nodes {
		if _, exists := s.nodes[node.ID]; exists {
			return Snapshot{}, fmt.Errorf("%w: %q", ErrDuplicateNode, node.ID)
		}
		s.nodes[node.ID] = cloneNode(node)
		s.nodeIDs = append(s.nodeIDs, node.ID)
	}
	for _, edge := range edges {
		if _, exists := s.edges[edge.ID]; exists {
			return Snapshot{}, fmt.Errorf("%w: %q", ErrDuplicateEdge, edge.ID)
		}
		if _, exists := s.nodes[edge.From]; !exists {
			return Snapshot{}, fmt.Errorf("%w: %q: %q", ErrMissingNode, edge.ID, edge.From)
		}
		if _, exists := s.nodes[edge.To]; !exists {
			return Snapshot{}, fmt.Errorf("%w: %q: %q", ErrMissingNode, edge.ID, edge.To)
		}
		stored := cloneEdge(edge)
		s.edges[edge.ID] = stored
		s.edgeIDs = append(s.edgeIDs, edge.ID)
		s.outgoing[edge.From] = append(s.outgoing[edge.From], edge.ID)
		s.incoming[edge.To] = append(s.incoming[edge.To], edge.ID)
	}
	sort.Slice(s.nodeIDs, func(i, j int) bool { return s.nodeIDs[i] < s.nodeIDs[j] })
	sort.Slice(s.edgeIDs, func(i, j int) bool { return s.edgeIDs[i] < s.edgeIDs[j] })
	for id := range s.outgoing {
		sort.Slice(s.outgoing[id], func(i, j int) bool { return s.outgoing[id][i] < s.outgoing[id][j] })
	}
	for id := range s.incoming {
		sort.Slice(s.incoming[id], func(i, j int) bool { return s.incoming[id][i] < s.incoming[id][j] })
	}
	return Snapshot{state: s}, nil
}

func cloneRef(ref *ContentRef) *ContentRef {
	if ref == nil {
		return nil
	}
	value := *ref
	return &value
}

func cloneNode(node Node) Node {
	node.ContentRef = cloneRef(node.ContentRef)
	return node
}

func cloneEdge(edge Edge) Edge {
	edge.ContentRef = cloneRef(edge.ContentRef)
	return edge
}

func (g Snapshot) graph() *graphState {
	if g.state == nil {
		return &graphState{}
	}
	return g.state
}

// NodeIDs returns the graph's node identities in sorted order.
func (g Snapshot) NodeIDs() []NodeID {
	return append([]NodeID(nil), g.graph().nodeIDs...)
}

// EdgeIDs returns the graph's edge identities in sorted order.
func (g Snapshot) EdgeIDs() []EdgeID {
	return append([]EdgeID(nil), g.graph().edgeIDs...)
}

// LookupNode returns a copy of the node representation for id.
func (g Snapshot) LookupNode(id NodeID) (Node, bool) {
	node, ok := g.graph().nodes[id]
	if !ok {
		return Node{}, false
	}
	return cloneNode(node), true
}

// LookupEdge returns a copy of the edge representation for id.
func (g Snapshot) LookupEdge(id EdgeID) (Edge, bool) {
	edge, ok := g.graph().edges[id]
	if !ok {
		return Edge{}, false
	}
	return cloneEdge(edge), true
}

// Outgoing returns the IDs of edges whose source is id, in sorted order.
func (g Snapshot) Outgoing(id NodeID) []EdgeID {
	return append([]EdgeID(nil), g.graph().outgoing[id]...)
}

// Incoming returns the IDs of edges whose target is id, in sorted order.
func (g Snapshot) Incoming(id NodeID) []EdgeID {
	return append([]EdgeID(nil), g.graph().incoming[id]...)
}

// Publisher holds the graph selected for subsequent operations. Operations
// should call Load once and use that returned Snapshot for their full duration.
type Publisher struct {
	state atomic.Pointer[graphState]
}

// NewPublisher creates a publisher initialized to initial.
func NewPublisher(initial Snapshot) *Publisher {
	p := &Publisher{}
	p.Publish(initial)
	return p
}

// Load selects and pins the currently published observation.
func (p *Publisher) Load() Snapshot {
	return Snapshot{state: p.state.Load()}
}

// Publish makes snapshot available to operations that load afterward. Existing
// snapshots remain valid and unchanged.
func (p *Publisher) Publish(snapshot Snapshot) {
	p.state.Store(snapshot.state)
}
