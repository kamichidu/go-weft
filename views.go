package weft

import "iter"

// Filter returns a lazy observation containing the nodes and edges accepted by
// the predicates. A nil predicate accepts every value. An edge is included
// only when its predicate accepts it and both endpoint nodes are present and
// accepted by keepNode.
//
// Predicates must not mutate the received representation or its optional
// content reference, and must return the same result for equal facts while the
// returned view is in use. The input observation must keep its facts stable for
// that same period. In particular, a custom Observation implementation must
// satisfy the Observation contract. Enumeration order is unspecified.
func Filter(g Observation, keepNode func(Node) bool, keepEdge func(Edge) bool) Observation {
	return filteredObservation{graph: g, keepNode: keepNode, keepEdge: keepEdge}
}

type filteredObservation struct {
	graph    Observation
	keepNode func(Node) bool
	keepEdge func(Edge) bool
}

func (g filteredObservation) NodeIDs() iter.Seq[NodeID] {
	return func(yield func(NodeID) bool) {
		for id := range g.graph.NodeIDs() {
			if _, ok := g.LookupNode(id); ok && !yield(id) {
				return
			}
		}
	}
}

func (g filteredObservation) EdgeIDs() iter.Seq[EdgeID] {
	return func(yield func(EdgeID) bool) {
		for id := range g.graph.EdgeIDs() {
			if _, ok := g.LookupEdge(id); ok && !yield(id) {
				return
			}
		}
	}
}

func (g filteredObservation) LookupNode(id NodeID) (Node, bool) {
	node, ok := g.graph.LookupNode(id)
	if !ok || (g.keepNode != nil && !g.keepNode(node)) {
		return Node{}, false
	}
	return node, true
}

func (g filteredObservation) LookupEdge(id EdgeID) (Edge, bool) {
	edge, ok := g.graph.LookupEdge(id)
	if !ok || (g.keepEdge != nil && !g.keepEdge(edge)) {
		return Edge{}, false
	}
	if _, ok := g.LookupNode(edge.From); !ok {
		return Edge{}, false
	}
	if _, ok := g.LookupNode(edge.To); !ok {
		return Edge{}, false
	}
	return edge, true
}

func (g filteredObservation) Outgoing(id NodeID) iter.Seq[EdgeID] {
	return func(yield func(EdgeID) bool) {
		for edgeID := range g.graph.Outgoing(id) {
			if _, ok := g.LookupEdge(edgeID); ok && !yield(edgeID) {
				return
			}
		}
	}
}

func (g filteredObservation) Incoming(id NodeID) iter.Seq[EdgeID] {
	return func(yield func(EdgeID) bool) {
		for edgeID := range g.graph.Incoming(id) {
			if _, ok := g.LookupEdge(edgeID); ok && !yield(edgeID) {
				return
			}
		}
	}
}

// Reverse returns a lazy view with each edge's direction reversed. Node and
// edge identities are unchanged; edge representations are graph-relative, so
// LookupEdge reports the original target as From and source as To. Enumeration
// order is unspecified.
func Reverse(g Observation) Observation {
	return reversedObservation{graph: g}
}

type reversedObservation struct {
	graph Observation
}

func (g reversedObservation) NodeIDs() iter.Seq[NodeID] {
	return g.graph.NodeIDs()
}

func (g reversedObservation) EdgeIDs() iter.Seq[EdgeID] {
	return g.graph.EdgeIDs()
}

func (g reversedObservation) LookupNode(id NodeID) (Node, bool) {
	node, ok := g.graph.LookupNode(id)
	if !ok {
		return Node{}, false
	}
	return node, true
}

func (g reversedObservation) LookupEdge(id EdgeID) (Edge, bool) {
	edge, ok := g.graph.LookupEdge(id)
	if !ok {
		return Edge{}, false
	}
	edge.From, edge.To = edge.To, edge.From
	return edge, true
}

func (g reversedObservation) Outgoing(id NodeID) iter.Seq[EdgeID] {
	return g.graph.Incoming(id)
}

func (g reversedObservation) Incoming(id NodeID) iter.Seq[EdgeID] {
	return g.graph.Outgoing(id)
}

// Subgraph returns a lazy observation restricted to the supplied node and edge
// identities. The identity slices are copied into selection sets. Unknown IDs
// are ignored, and an edge is exposed only if it was selected and both of its
// endpoints are selected nodes present in the input. Enumeration order is
// unspecified.
func Subgraph(g Observation, nodeIDs []NodeID, edgeIDs []EdgeID) Observation {
	nodes := make(map[NodeID]struct{}, len(nodeIDs))
	for _, id := range nodeIDs {
		nodes[id] = struct{}{}
	}
	edges := make(map[EdgeID]struct{}, len(edgeIDs))
	for _, id := range edgeIDs {
		edges[id] = struct{}{}
	}
	return Filter(g,
		func(node Node) bool {
			_, ok := nodes[node.ID]
			return ok
		},
		func(edge Edge) bool {
			_, ok := edges[edge.ID]
			return ok
		},
	)
}
