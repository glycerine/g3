package api

import (
	"github.com/glycerine/g3/pkg/ast"
	"github.com/glycerine/g3/pkg/util/control"
)

func (s *witnessClauseSet) acceptsInput(parent *ast.ASTManager, assertions []ast.ASTHandle) (bool, error) {
	if s.err != nil {
		return false, s.failure()
	}
	return validProofInput(parent, assertions, s.m.ResourceLimit())
}

// Translation visits shared subterms and quantifier annotations. Bound this
// initial traversal as well as the later ground search. The binder depth is
// part of the key because a shared de Bruijn variable can be free in one root
// and bound in another.
func validProofInput(parent *ast.ASTManager, assertions []ast.ASTHandle, limit *control.Reslimit) (bool, error) {
	var scratch proofInputScratch
	return scratch.valid(parent, assertions, limit, nil)
}

// proofInputSizes remembers how far one kind of validation grew its stack
// and visited set. The first validation of the next batch reserves both
// once. Only the two counts outlive a batch.
type proofInputSizes struct{ stack, seen int }

// reserve adds a quarter of headroom to a remembered count. The walk itself
// stops at 80,000 entries.
func (proofInputSizes) reserve(n int) int {
	if n <= 0 {
		return 0
	}
	return min(n+n/4+4, 80_001)
}

type proofInputEntry struct {
	term  ast.ASTHandle
	depth uint32
}

// proofInputScratch keeps the traversal stack and visited set of the input
// validation between the calls of one proof batch. Each call starts with both
// empty; only their capacity carries over. The owning batch state belongs to
// one solver and runs on its goroutine.
type proofInputScratch struct {
	stack []proofInputEntry
	seen  map[proofInputEntry]bool
}

// valid is validProofInput on reused storage. A scratch without storage
// reserves it from the remembered sizes, and every walk reports its own.
func (s *proofInputScratch) valid(parent *ast.ASTManager, assertions []ast.ASTHandle, limit *control.Reslimit, sizes *proofInputSizes) (bool, error) {
	type entry = proofInputEntry
	var remembered proofInputSizes
	if sizes != nil {
		remembered = *sizes
	}
	stack := s.stack[:0]
	if cap(stack) == 0 {
		if n := remembered.reserve(remembered.stack); n != 0 {
			stack = make([]entry, 0, n)
		}
	}
	peak := 0
	// Keep whatever the stack grew to, also when the walk stops early.
	defer func() {
		s.stack = stack[:0]
		if sizes != nil {
			*sizes = proofInputSizes{stack: peak, seen: len(s.seen)}
		}
	}()
	for _, root := range assertions {
		depth, err := parent.GetDepth(root)
		if err != nil || depth > 192 {
			return false, err
		}
		stack = append(stack, entry{term: root})
	}
	if s.seen == nil {
		s.seen = make(map[entry]bool, remembered.reserve(remembered.seen))
	} else {
		clear(s.seen)
	}
	seen := s.seen
	for len(stack) > 0 {
		peak = max(peak, len(stack))
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[v] {
			continue
		}
		seen[v] = true
		if len(seen) > 80_000 || !limit.Inc() {
			return false, nil
		}
		kind, _, args, err := parent.NodeShape(v.term)
		if err != nil {
			return false, err
		}
		switch kind {
		case ast.ASTVar:
			i, err := parent.GetVarIndex(v.term)
			if err != nil || i >= v.depth {
				return false, err
			}
		case ast.ASTApp:
			if args > 8192 || len(stack)+int(args) > 80_000 {
				return false, nil
			}
			for i := uint32(0); i < args; i++ {
				x, err := parent.GetArg(v.term, i)
				if err != nil {
					return false, err
				}
				stack = append(stack, entry{x, v.depth})
			}
		case ast.ASTQuantifier:
			n, err := parent.GetNumDeclarations(v.term)
			if err != nil || n == 0 || n > maxWitnessBinders {
				return false, err
			}
			level := v.depth + n
			body, err := parent.GetQuantifierBody(v.term)
			if err != nil {
				return false, err
			}
			stack = append(stack, entry{body, level})
			np, err := parent.GetNumPatterns(v.term)
			if err != nil || np > 256 {
				return false, err
			}
			for i := uint32(0); i < np; i++ {
				p, err := parent.GetPattern(v.term, i)
				if err != nil {
					return false, err
				}
				stack = append(stack, entry{p, level})
			}
			nn, err := parent.GetNumNoPatterns(v.term)
			if err != nil || nn > 256 {
				return false, err
			}
			for i := uint32(0); i < nn; i++ {
				p, err := parent.GetNoPattern(v.term, i)
				if err != nil {
					return false, err
				}
				stack = append(stack, entry{p, level})
			}
		default:
			return false, nil
		}
	}
	return true, nil
}
