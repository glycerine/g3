package order

import "github.com/glycerine/g3/pkg/ast"

// ProjectQuantifiedGoal builds a propositional relaxation of a quantified goal
// and its premises. A universal Q implies each ground instance B of its body.
// For an existential the implication runs from B to Q. Keeping Q as an independent
// Boolean atom lets the source use the quantifier under any connective. Every
// source model satisfies the resulting implications and the projected roots.
func ProjectQuantifiedGoal(m *ast.ASTManager, assertions []ast.ASTHandle, steps uint32) (*BooleanProblem, error) {
	return (*QuantifiedPremises)(nil).Project(m, assertions, steps)
}

// Project reuses parsed premises across goals in one solver batch. The caller
// holds the assertion roots for the duration of the call.
func (p *QuantifiedPremises) Project(m *ast.ASTManager, assertions []ast.ASTHandle, steps uint32) (*BooleanProblem, error) {
	if len(assertions) < 2 || len(assertions) > 8192 {
		return nil, nil
	}
	eligible, err := projectGoalShape(m, assertions[len(assertions)-1])
	if err != nil || !eligible {
		return nil, err
	}
	var g groundProjection
	if p == nil {
		g = newGroundProjection(m, steps)
	} else {
		g = p.scratch.lend(m, steps, p.Sizes)
	}
	problem, err := g.problem(assertions, false, p)
	if p != nil {
		p.reclaim(&g)
	}
	if err == errBitLimit || err == inapplicable {
		return nil, nil
	}
	return problem, err
}

// projectionScratch keeps goal-local storage between the goals of one batch.
// A projection borrows it for a single Project call and returns it before the
// call ends. Only capacity survives: every map is cleared and every slice is
// truncated or zeroed before its next use. The scratch belongs to one batch
// of one solver and is never shared between goroutines.
type projectionScratch struct {
	sourceIDs, symbols, constants map[ast.ASTHandle]uint32
	applications                  map[uint64]uint32
	gates                         map[uint64]int32
	terms                         []groundApplication
	arguments                     []uint32
	global, local, version        []uint32
	counts                        []uint64
	values                        []int32
	need                          []uint8
	nodes                         []bitGate
	bitRoots                      []bitRoot
	bindings, quantifiers, roots  []uint32
	implications                  []groundImplication
}

// scratchHandleMap clears a retained map, or makes one with room for size
// entries when the scratch has none yet.
func scratchHandleMap(m map[ast.ASTHandle]uint32, size int) map[ast.ASTHandle]uint32 {
	if m == nil {
		return make(map[ast.ASTHandle]uint32, size)
	}
	clear(m)
	return m
}

// zeroedUint32s returns n zero words, reusing buf when it is wide enough.
func zeroedUint32s(buf []uint32, n int) []uint32 {
	if cap(buf) < n {
		return make([]uint32, n)
	}
	buf = buf[:n]
	clear(buf)
	return buf
}

// lend builds an empty projection over the scratch storage. The scratch gives
// up every buffer until reclaim, so a projection that moves a buffer to a
// longer-lived owner cannot leave an alias behind.
//
// The first projection of a batch parses the base into the maps it is lent
// here, so an empty scratch sizes them from the remembered base. The input
// table itself comes from the parsed premises or from readBase.
func (s *projectionScratch) lend(m *ast.ASTManager, steps uint32, sizes *ProjectionSizes) groundProjection {
	var remembered ProjectionSizes
	if sizes != nil {
		remembered = *sizes
	}
	g := groundProjection{
		manager:      m,
		borrowed:     true,
		terms:        append(s.terms[:0], groundApplication{}),
		arguments:    s.arguments[:0],
		sourceIDs:    scratchHandleMap(s.sourceIDs, reserveSize(remembered.sources, projectionInputLimit)),
		symbols:      scratchHandleMap(s.symbols, reserveSize(remembered.symbols, projectionInputLimit)),
		constants:    scratchHandleMap(s.constants, 0),
		applications: s.applications,
		global:       s.global, local: s.local, version: s.version,
		counts:       s.counts,
		termLiterals: s.values,
		bindings:     s.bindings[:0], quantifiers: s.quantifiers[:0], roots: s.roots[:0],
		implications: s.implications[:0],
		compiler: bitCompiler{
			m: m, ceiling: int(min(steps, 500_000)),
			gates: s.gates, nodes: s.nodes[:0], roots: s.bitRoots[:0], need: s.need,
		},
	}
	if g.applications == nil {
		g.applications = make(map[uint64]uint32)
	} else {
		clear(g.applications)
	}
	if g.compiler.gates != nil {
		clear(g.compiler.gates)
	}
	*s = projectionScratch{}
	return g
}

// reclaim takes the projection's storage back once its Boolean problem has
// been copied out. The parsed premises also keep any capacity that the goal
// added behind their prefix, so the next goal appends without copying them.
func (p *QuantifiedPremises) reclaim(g *groundProjection) {
	if g.parsedPremises == p && len(g.input) >= len(p.input) && len(g.children) >= len(p.children) {
		if p.Sizes != nil {
			// Remember the base's own maps and the widest tables a goal
			// needed behind it.
			p.peakInput, p.peakChildren = max(p.peakInput, len(g.input)), max(p.peakChildren, len(g.children))
			*p.Sizes = ProjectionSizes{
				input: p.peakInput, children: p.peakChildren,
				sources: len(p.sourceIDs), symbols: len(p.symbols),
			}
		}
		p.input, p.children = g.input[:len(p.input)], g.children[:len(p.children)]
	}
	p.scratch = projectionScratch{
		sourceIDs: g.sourceIDs, symbols: g.symbols, constants: g.constants,
		applications: g.applications,
		gates:        g.compiler.gates,
		terms:        g.terms,
		arguments:    g.arguments,
		global:       g.global, local: g.local, version: g.version,
		counts:   g.counts,
		values:   g.termLiterals,
		need:     g.compiler.need,
		nodes:    g.compiler.nodes,
		bitRoots: g.compiler.roots,
		bindings: g.bindings, quantifiers: g.quantifiers, roots: g.roots,
		implications: g.implications,
	}
	*g = groundProjection{}
}

func newGroundProjection(m *ast.ASTManager, steps uint32) groundProjection {
	return groundProjection{
		manager:      m,
		input:        []projectionNode{{}},
		terms:        []groundApplication{{}},
		sourceIDs:    make(map[ast.ASTHandle]uint32),
		symbols:      make(map[ast.ASTHandle]uint32),
		applications: make(map[uint64]uint32),
		constants:    make(map[ast.ASTHandle]uint32),
		compiler:     bitCompiler{m: m, ceiling: int(min(steps, 500_000))},
	}
}

// Try a single quantified subformula or a nested quantifier. On incremental
// Apple checks, the ordinary solver resolves combinations of flat quantifiers
// for less work than rebuilding the propositional problem.
func projectGoalShape(m *ast.ASTManager, goal ast.ASTHandle) (bool, error) {
	has, err := m.HasQuantifiers(goal)
	if err != nil || !has {
		return false, err
	}
	seen := make(map[ast.ASTHandle]bool)
	todo := []ast.ASTHandle{goal}
	count := 0
	for len(todo) > 0 {
		h := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if seen[h] {
			continue
		}
		seen[h] = true
		if len(seen) > 512 {
			return false, nil
		}
		head, err := m.NodeHeader(h)
		if err != nil {
			return false, err
		}
		if head.Kind == ast.ASTQuantifier {
			count++
			body, err := m.GetQuantifierBody(h)
			if err != nil {
				return false, err
			}
			nested, err := m.HasQuantifiers(body)
			if err != nil || nested {
				return nested, err
			}
			continue
		}
		if head.NumArgs > 256 {
			return false, nil
		}
		for i := uint32(0); i < head.NumArgs; i++ {
			child, err := m.GetArg(h, i)
			if err != nil {
				return false, err
			}
			todo = append(todo, child)
		}
	}
	return count == 1, nil
}

type groundProjection struct {
	parsedPremises *QuantifiedPremises
	sharedPremises bool
	// A borrowed projection reuses the buffers it was lent, including the
	// zeroed tables below, in place of fresh allocations.
	borrowed     bool
	counts       []uint64
	termLiterals []int32
	// sizes, when remembered, also presizes the Boolean encoding.
	sizes              *ProjectionSizes
	manager            *ast.ASTManager
	compiler           bitCompiler
	input              []projectionNode
	children           []uint32
	sourceIDs, symbols map[ast.ASTHandle]uint32
	constants          map[ast.ASTHandle]uint32

	terms                        []groundApplication
	arguments                    []uint32
	applications                 map[uint64]uint32
	global, local, version       []uint32
	epoch                        uint32
	bindings, quantifiers, roots []uint32
	bindingSorts                 []ast.ASTHandle
	implications                 []groundImplication
}

type groundImplication struct{ from, to uint32 }

type projectionNode struct {
	expr, sort                ast.ASTHandle
	start, count              uint32
	symbol, index             uint32
	operation                 int32
	kind                      ast.ASTKind
	ground, boolean, constant bool
}

const opaqueOperation int32 = -1

func (g *groundProjection) problem(assertions []ast.ASTHandle, seedGoal bool, premises *QuantifiedPremises) (*BooleanProblem, error) {
	g.sharedPremises = seedGoal
	inputs := make([]uint32, len(assertions))
	baseLen := len(inputs) - 1
	if premises == nil {
		if err := g.readInputs(assertions, inputs); err != nil {
			return nil, err
		}
	} else {
		if err := premises.readBase(g, assertions[:baseLen], inputs[:baseLen]); err != nil {
			return nil, err
		}
		if err := g.readInputs(assertions[baseLen:], inputs[baseLen:]); err != nil {
			return nil, err
		}
	}
	if err := g.chooseConstants(inputs); err != nil {
		return nil, err
	}
	if seedGoal {
		// Prefer representatives from the current goal for its sorts. Assert
		// only the shared premises so subsequent goals can reuse their units.
		saved := g.constants
		g.constants = make(map[ast.ASTHandle]uint32)
		if err := g.chooseConstants(inputs[len(inputs)-1:]); err != nil {
			return nil, err
		}
		for src, id := range g.constants {
			saved[src] = id
		}
		g.constants = saved
		inputs = inputs[:len(inputs)-1]
	}
	// The parsed DAG estimates the space needed for a one-shot grounding.
	// Cap the initial reservation for small budgets and wide inputs. The
	// index built for sibling goals grows on demand and outlives this call.
	n := min(len(g.input), g.compiler.ceiling-g.compiler.work+1, 2048)
	if !seedGoal && n >= 16 && !g.borrowed {
		g.terms = make([]groundApplication, 1, n)
		g.applications = make(map[uint64]uint32, n)
		g.arguments = make([]uint32, 0, min(len(g.children), 2*n))
	}
	g.global = zeroedUint32s(g.global, len(g.input))
	g.local = zeroedUint32s(g.local, len(g.input))
	g.version = zeroedUint32s(g.version, len(g.input))
	for _, id := range inputs {
		term, err := g.ground(id, 0)
		if err != nil {
			return nil, err
		}
		g.roots = append(g.roots, term)
	}
	for _, id := range g.quantifiers {
		if err := g.addInstance(id); err != nil {
			return nil, err
		}
	}
	if seedGoal && len(g.implications) == 0 {
		return nil, inapplicable
	}
	return g.booleanProblem()
}

// Count occurrences in the unfolded assertions with one reverse pass over
// the shared DAG. The first most frequent constant of each sort wins ties.
func (g *groundProjection) chooseConstants(inputs []uint32) error {
	count := g.counts
	if cap(count) < len(g.input) {
		count = make([]uint64, len(g.input))
	} else {
		count = count[:len(g.input)]
		clear(count)
	}
	if g.borrowed {
		g.counts = count
	}
	for _, id := range inputs {
		count[id]++
	}
	for i := len(g.input) - 1; i > 0; i-- {
		n := &g.input[i]
		if err := g.compiler.charge(1 + int(n.count)); err != nil {
			return err
		}
		for _, child := range g.children[n.start : n.start+n.count] {
			count[child] = min(uint64(1)<<40, count[i]+count[child])
		}
	}
	for i := 1; i < len(g.input); i++ {
		n := &g.input[i]
		if n.constant && count[g.constants[n.sort]] < count[i] {
			g.constants[n.sort] = uint32(i)
		}
	}
	return nil
}

func (g *groundProjection) read(h ast.ASTHandle, depth int) (uint32, error) {
	if p := g.parsedPremises; p != nil {
		if id := p.sourceIDs[h]; id != 0 {
			return id, nil
		}
	}
	if id := g.sourceIDs[h]; id != 0 {
		return id, nil
	}
	if depth > 192 || len(g.input) > 12000 {
		return 0, errBitLimit
	}
	hd, err := g.manager.NodeHeader(h)
	if err != nil {
		return 0, err
	}
	n := projectionNode{expr: h, kind: hd.Kind, operation: opaqueOperation}
	n.boolean, err = g.manager.HasBoolSort(h)
	if err != nil {
		return 0, err
	}
	symbol := hd.Decl
	switch hd.Kind {
	case ast.ASTVar:
		n.index, err = g.manager.GetVarIndex(h)
		if err == nil {
			n.sort, err = g.manager.GetSort(h)
		}
		// The shared propositional projection treats arithmetic as opaque.
		// Leave obligations with arithmetic binders to the arithmetic solver.
		if err == nil && g.sharedPremises {
			family, e := g.manager.GetFamilyID(n.sort)
			if e != nil {
				return 0, e
			}
			if family != ast.NullFamilyID {
				arith, e := g.manager.ArithmeticFamilyID()
				if e != nil {
					return 0, e
				}
				if family == arith {
					return 0, inapplicable
				}
			}
		}
	case ast.ASTQuantifier:
		if !n.boolean {
			return 0, inapplicable
		}
		symbol = h
		var body ast.ASTHandle
		body, err = g.manager.GetQuantifierBody(h)
		if err != nil {
			return 0, err
		}
		child, err := g.read(body, depth+1)
		if err != nil {
			return 0, err
		}
		if !g.input[child].boolean {
			return 0, inapplicable
		}
		n.start, n.count = uint32(len(g.children)), 1
		g.children = append(g.children, child)
	case ast.ASTApp:
		if hd.NumArgs > 8192 {
			return 0, errBitLimit
		}
		if err = g.compiler.charge(int(hd.NumArgs)); err != nil {
			return 0, err
		}
		n.ground, err = g.manager.IsGround(h)
		if err != nil {
			return 0, err
		}
		n.constant = !n.boolean && hd.NumArgs == 0 && hd.Family == ast.NullFamilyID
		if n.constant {
			n.sort, err = g.manager.GetSort(h)
			if err != nil {
				return 0, err
			}
		}
		n.start, n.count = uint32(len(g.children)), hd.NumArgs
		g.children = append(g.children, make([]uint32, hd.NumArgs)...)
		for j := uint32(0); j < hd.NumArgs; j++ {
			ch, err := g.manager.GetArg(h, j)
			if err != nil {
				return 0, err
			}
			id, err := g.read(ch, depth+1)
			if err != nil {
				return 0, err
			}
			g.children[n.start+j] = id
		}
		if n.boolean && hd.Family == g.manager.BasicFamilyID() {
			n.operation, err = g.booleanOperation(hd.DeclKind, g.children[n.start:n.start+n.count])
		}
	default:
		return 0, inapplicable
	}
	if err != nil {
		return 0, err
	}
	if err = g.compiler.charge(1); err != nil {
		return 0, err
	}
	if !symbol.IsNull() {
		n.symbol = g.symbolID(symbol)
	}
	id := uint32(len(g.input))
	g.input = append(g.input, n)
	g.sourceIDs[h] = id
	return id, nil
}

// Goal-local symbols follow the IDs already assigned to the parsed premises.
func (g *groundProjection) symbolID(symbol ast.ASTHandle) uint32 {
	prefix := 0
	if p := g.parsedPremises; p != nil {
		if id := p.symbols[symbol]; id != 0 {
			return id
		}
		prefix = len(p.symbols)
	}
	if id := g.symbols[symbol]; id != 0 {
		return id
	}
	id := uint32(prefix + len(g.symbols) + 1)
	g.symbols[symbol] = id
	return id
}

// Validate the shapes that will become Boolean gates. Applications from
// other theories can be represented by their exact ground syntax.
func (g *groundProjection) booleanOperation(op int32, args []uint32) (int32, error) {
	op, err := booleanGateShape(op, uint32(len(args)))
	if err != nil || op == opaqueOperation {
		return op, err
	}
	if op == ast.ASTOpEq {
		a, err := g.manager.GetSort(g.input[args[0]].expr)
		if err != nil {
			return 0, err
		}
		b, err := g.manager.GetSort(g.input[args[1]].expr)
		if err != nil {
			return 0, err
		}
		if a != b {
			return 0, inapplicable
		}
		return op, nil
	}
	for _, a := range args {
		if !g.input[a].boolean {
			return 0, inapplicable
		}
	}
	return op, nil
}

// Other basic-family operations can be left as independent propositions.
// Gate encodings consume the arities checked here.
func booleanGateShape(op int32, count uint32) (int32, error) {
	switch op {
	case ast.ASTOpTrue, ast.ASTOpFalse:
		if count != 0 {
			return 0, inapplicable
		}
	case ast.ASTOpAnd, ast.ASTOpOr:
	case ast.ASTOpNot:
		if count != 1 {
			return 0, inapplicable
		}
	case ast.ASTOpImplies, ast.ASTOpIff, ast.ASTOpXor, ast.ASTOpEq:
		if count != 2 {
			return 0, inapplicable
		}
	case ast.ASTOpIte:
		if count != 3 {
			return 0, inapplicable
		}
	default:
		return opaqueOperation, nil
	}
	return op, nil
}
