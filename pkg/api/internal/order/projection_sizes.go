package order

import "github.com/glycerine/g3/pkg/ast"

// ProjectionSizes remembers how far the tables of one kind of ground
// projection grew. A context that proves a sequence of related batches
// rebuilds these tables for every batch at nearly the same size, so the next
// build reserves each table once instead of growing it from one element.
// The sizes are plain counts: nothing of an earlier projection is retained,
// and a wrong guess only changes how often a table grows. Each context owns
// its sizes and uses them from its own goroutine.
type ProjectionSizes struct {
	input, children, terms, arguments int
	sources, symbols, applications    int
	// The Boolean encoding of the same projection.
	gates, nodes, clauses, vars int
}

// The parser stops beyond 12,000 input nodes and grounding beyond 65,000
// terms, so no table needs a larger reservation.
const (
	projectionInputLimit = 12_001
	projectionTermLimit  = 65_001
)

// reserveSize returns the capacity for a table that last held n elements: a
// quarter more than last time, at most limit. Zero means no reservation.
func reserveSize(n, limit int) int {
	if n <= 0 {
		return 0
	}
	return min(n+n/4+4, limit)
}

// record remembers the final table sizes of a finished projection.
func (s *ProjectionSizes) record(g *groundProjection) {
	if s == nil {
		return
	}
	k := &g.compiler
	*s = ProjectionSizes{
		input: len(g.input), children: len(g.children), terms: len(g.terms), arguments: len(g.arguments),
		sources: len(g.sourceIDs), symbols: len(g.symbols), applications: len(g.applications),
		gates: len(k.gates), nodes: len(k.nodes), clauses: len(k.Clauses), vars: k.Vars,
	}
}

// reserveGates presizes the gate table and node list of a compiler that has
// neither yet. Both hold at most bitCompilerLimit gates.
func (s *ProjectionSizes) reserveGates(k *bitCompiler) {
	var gates, nodes int
	if s != nil {
		gates, nodes = reserveSize(s.gates, bitCompilerLimit), reserveSize(s.nodes, bitCompilerLimit)
	}
	if k.gates == nil {
		k.gates = make(map[uint64]int32, gates)
	}
	if cap(k.nodes) == 0 && nodes != 0 {
		k.nodes = make([]bitGate, 0, nodes)
	}
}

// newSizedGroundProjection is newGroundProjection with every table reserved
// from the remembered sizes. Without sizes it builds the ordinary projection.
func newSizedGroundProjection(m *ast.ASTManager, steps uint32, s *ProjectionSizes) groundProjection {
	if s == nil || s.input == 0 {
		return newGroundProjection(m, steps)
	}
	g := groundProjection{
		manager:      m,
		sizes:        s,
		input:        make([]projectionNode, 1, max(1, reserveSize(s.input, projectionInputLimit))),
		terms:        make([]groundApplication, 1, max(1, reserveSize(s.terms, projectionTermLimit))),
		sourceIDs:    make(map[ast.ASTHandle]uint32, reserveSize(s.sources, projectionInputLimit)),
		symbols:      make(map[ast.ASTHandle]uint32, reserveSize(s.symbols, projectionInputLimit)),
		applications: make(map[uint64]uint32, reserveSize(s.applications, projectionTermLimit)),
		constants:    make(map[ast.ASTHandle]uint32),
		compiler:     bitCompiler{m: m, ceiling: int(min(steps, 500_000))},
	}
	if n := reserveSize(s.children, 4*projectionInputLimit); n != 0 {
		g.children = make([]uint32, 0, n)
	}
	if n := reserveSize(s.arguments, 4*projectionTermLimit); n != 0 {
		g.arguments = make([]uint32, 0, n)
	}
	return g
}
