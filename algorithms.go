package weft

import "iter"

// Reachable reports whether target is reachable from start by following
// directed edges in g. An absent start or target returns false. An existing
// start is reachable from itself, including when it is isolated. Callers can
// use LookupNode when they need to distinguish absence. The search stops as
// soon as the target is yielded by BreadthFirst. Its work is proportional to
// discovered nodes and adjacency entries examined, plus the costs of the
// initial LookupNode(start), edge lookups, and adjacency iterators; views may
// add their own cost.
func Reachable(g Observation, start, target NodeID) bool {
	for node := range BreadthFirst(g, start) {
		if node == target {
			return true
		}
	}
	return false
}

// BreadthFirst returns a repeatable sequence that yields start first, then
// nodes as they are discovered in breadth-first order. Ties follow g's
// Outgoing iterator order, which is otherwise unspecified by Observation. A
// missing start produces an empty sequence. Returning false from yield stops
// immediately, including during adjacency iteration. Each iteration has fresh
// traversal state. Work is proportional to discovered nodes and adjacency
// entries examined, plus the cost of the initial LookupNode(start), edge
// lookups, and adjacency iterators; views may add their own cost.
func BreadthFirst(g Observation, start NodeID) iter.Seq[NodeID] {
	if _, ok := g.LookupNode(start); !ok {
		return func(func(NodeID) bool) {}
	}
	return func(yield func(NodeID) bool) {
		seen := map[NodeID]struct{}{start: {}}
		queue := []NodeID{start}
		if !yield(start) {
			return
		}
		for head := 0; head < len(queue); head++ {
			node := queue[head]
			for edgeID := range g.Outgoing(node) {
				edge, _ := g.LookupEdge(edgeID)
				if _, ok := seen[edge.To]; ok {
					continue
				}
				seen[edge.To] = struct{}{}
				queue = append(queue, edge.To)
				if !yield(edge.To) {
					return
				}
			}
		}
	}
}

// InDegree returns the number of incoming edge identities for node. Parallel
// edges are counted separately, and a self-loop contributes one incoming edge.
// An absent node has degree zero. Work follows g's Incoming iterator costs.
func InDegree(g Observation, node NodeID) int {
	degree := 0
	for range g.Incoming(node) {
		degree++
	}
	return degree
}

// OutDegree returns the number of outgoing edge identities for node. Parallel
// edges are counted separately, and a self-loop contributes one outgoing edge.
// An absent node has degree zero. Work follows g's Outgoing iterator costs.
func OutDegree(g Observation, node NodeID) int {
	degree := 0
	for range g.Outgoing(node) {
		degree++
	}
	return degree
}
