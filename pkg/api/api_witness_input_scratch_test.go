package api

import (
	"testing"

	"github.com/glycerine/g3/pkg/ast"
	"github.com/glycerine/g3/pkg/solver"
	"github.com/glycerine/g3/pkg/util/control"
)

// The reused stack and visited set must not carry a term, a binder depth or
// a partial walk from one validation into the next. Interleave accepted
// inputs, an input with a free variable, and walks that stop on their
// resource limit, and compare each answer with a validation on new storage.
func TestProofInputScratchMatchesFreshValidation(t *testing.T) {
	c, s := orderSolver(t, quantifiedScratchInput(24)+
		"(assert (forall ((x A)) (! (=> (p x) (p (f x))) :pattern ((f x)))))"+
		"(assert (exists ((x A)(y B)) (and (r x y) (forall ((z A)) (! (s z x) :no-pattern (f z))))))")
	m, err := c.Manager()
	astTestMust(t, err)
	roots, err := solver.Assertions(s.solver)
	astTestMust(t, err)
	sort, err := m.GetSort(roots[0])
	astTestMust(t, err)
	free, err := m.MkVar(3, sort)
	astTestMust(t, err)
	open, err := m.MkNot(free)
	astTestMust(t, err)
	ref, err := m.NewRef(open)
	astTestMust(t, err)
	t.Cleanup(func() { astTestMust(t, m.DelRef(&ref)) })

	limit, err := control.NewReslimit(m.Budget())
	astTestMust(t, err)
	t.Cleanup(limit.Close)
	var sizes proofInputSizes
	run := func(scratch *proofInputScratch, rows []ast.ASTHandle, steps uint32) (bool, uint64) {
		t.Helper()
		astTestMust(t, limit.Push(steps))
		before := limit.Count()
		var ok bool
		var err error
		if scratch == nil {
			ok, err = validProofInput(m, rows, limit)
		} else {
			ok, err = scratch.valid(m, rows, limit, &sizes)
		}
		spent := limit.Count() - before
		limit.Pop()
		astTestMust(t, err)
		return ok, spent
	}
	inputs := [][]ast.ASTHandle{
		roots, roots[:1], {open}, roots[3:], {roots[2], open, roots[4]}, nil, roots[len(roots)-2:],
		{roots[0], roots[0], roots[0]},
	}
	var scratch proofInputScratch
	accepted, rejected := 0, 0
	for round := 0; round < 4; round++ {
		if round%2 == 1 {
			// A new batch has no storage. It reserves from sizes that the
			// last walk of the previous batch left behind, right or wrong.
			scratch = proofInputScratch{}
		}
		for i, rows := range inputs {
			for _, steps := range []uint32{0, 1, 7, 60, 1 << 20} {
				want, wantSpent := run(nil, rows, steps)
				got, gotSpent := run(&scratch, rows, steps)
				if got != want || gotSpent != wantSpent {
					t.Fatalf("round %d input %d steps %d: scratch returned %v after %d steps, new storage %v after %d",
						round, i, steps, got, gotSpent, want, wantSpent)
				}
				if got {
					accepted++
				} else {
					rejected++
				}
				if len(scratch.stack) != 0 {
					t.Fatal("the scratch kept a visible stack entry")
				}
			}
		}
	}
	if accepted == 0 || rejected == 0 {
		t.Fatalf("%d accepted and %d rejected validations", accepted, rejected)
	}
	// The remembered sizes are the peak stack and the visited count of the
	// last walk, and a new scratch reserves both from them at once.
	run(&scratch, roots, 1<<20)
	if sizes.stack < len(roots) || sizes.seen < len(roots) || sizes.stack > 80_000 {
		t.Fatalf("remembered %+v for %d roots", sizes, len(roots))
	}
	fresh := proofInputScratch{}
	if ok, _ := run(&fresh, roots, 1<<20); !ok || cap(fresh.stack) != sizes.reserve(sizes.stack) {
		t.Fatalf("a new scratch reserved %d stack entries for a remembered peak of %d", cap(fresh.stack), sizes.stack)
	}
	if got := (proofInputSizes{}).reserve(1 << 30); got != 80_001 {
		t.Fatalf("an oversized memory reserved %d entries", got)
	}
	// Once warm, a repeated validation allocates nothing.
	if allocs := testing.AllocsPerRun(10, func() { run(&scratch, roots, 1<<20) }); allocs != 0 {
		t.Fatalf("a warm validation made %v allocations", allocs)
	}
}
