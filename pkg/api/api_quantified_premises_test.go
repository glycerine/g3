package api

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/glycerine/g3/pkg/api/internal/order"
	"github.com/glycerine/g3/pkg/ast"
	"github.com/glycerine/g3/pkg/solver"
)

func TestQuantifiedPremisesAcrossSiblingGoals(t *testing.T) {
	var cached order.QuantifiedPremises
	for owner := 0; owner < 2; owner++ {
		c, s := orderSolver(t, quantifiedGoalDeclarations+
			"(assert (p a))(assert (not (r a b)))(assert (forall ((x A)) (p x)))(assert (exists ((x B)) (r (f a) x)))")
		m, err := c.Manager()
		astTestMust(t, err)
		roots, err := solver.Assertions(s.solver)
		astTestMust(t, err)
		check := func(rows []ast.ASTHandle, budget uint32, admitted bool) {
			t.Helper()
			want, err := order.ProjectQuantifiedGoal(m, rows, budget)
			astTestMust(t, err)
			got, err := cached.Project(m, rows, budget)
			astTestMust(t, err)
			if (got != nil) != admitted || (want != nil) != admitted {
				t.Fatalf("projection admission at budget %d: cached %v, fresh %v, want %v", budget, got != nil, want != nil, admitted)
			}
			if got != nil && (got.Vars != want.Vars || got.Work != want.Work || !slices.Equal(got.Clauses, want.Clauses)) {
				t.Fatalf("changing the goal or premises changed the projected clauses or work: cached %+v, fresh %+v", got, want)
			}
		}
		first := roots[:3]
		otherGoal := []ast.ASTHandle{roots[0], roots[1], roots[3]}
		reordered := []ast.ASTHandle{roots[1], roots[0], roots[3]}
		for _, rows := range [][]ast.ASTHandle{first, otherGoal, reordered, roots[1:], first} {
			check(rows, orderProofSteps, true)
		}
		check(first, 2, false)
		check(otherGoal, orderProofSteps, true)
		m.ResourceLimit().IncCancel()
		check(first, orderProofSteps, false)
		m.ResourceLimit().DecCancel()
		check(first, orderProofSteps, true)
	}
}

// quantifiedScratchInput has shared premises followed by goals of very
// different widths. Each goal has one quantifier, so every row is admitted.
func quantifiedScratchInput(width int) string {
	var b strings.Builder
	b.WriteString(quantifiedGoalDeclarations)
	b.WriteString("(declare-fun g (A A) A)(declare-fun s (A A) Bool)")
	b.WriteString("(assert (p a))(assert (not (r a b)))(assert (forall ((x A)) (=> (p x) (p (f x)))))")
	// A narrow goal, then a wide one whose ground part nests width applications.
	b.WriteString("(assert (forall ((x A)) (p x)))")
	term := "a"
	conjuncts := make([]string, 0, width)
	for i := 0; i < width; i++ {
		term = "(g " + term + " (f " + term + "))"
		if i%7 == 0 {
			term = "(f a)"
		}
		conjuncts = append(conjuncts, fmt.Sprintf("(or (s %s a) (not (p (f %s))) flag)", term, term))
	}
	b.WriteString("(assert (and (forall ((x A)(y A)) (=> (s x y) (p (g x y)))) " + strings.Join(conjuncts, " ") + "))")
	b.WriteString("(assert (not (exists ((x B)) (r (f (f a)) x))))")
	b.WriteString("(assert (= flag (forall ((x A)) (s x (f x)))))")
	return b.String()
}

// The batch scratch must not leak one goal's terms, gates or marks into the
// next. Alternate wide and narrow goals, exhausted budgets, a canceled call
// and a changed base, and compare every result with a projection that
// borrows nothing.
func TestQuantifiedPremisesScratchMatchesFreshProjection(t *testing.T) {
	c, s := orderSolver(t, quantifiedScratchInput(48))
	m, err := c.Manager()
	astTestMust(t, err)
	roots, err := solver.Assertions(s.solver)
	astTestMust(t, err)
	base, goals := roots[:3], roots[3:]
	var cached order.QuantifiedPremises
	compare := func(rows []ast.ASTHandle, budget uint32) bool {
		t.Helper()
		want, err := order.ProjectQuantifiedGoal(m, rows, budget)
		astTestMust(t, err)
		got, err := cached.Project(m, rows, budget)
		astTestMust(t, err)
		if (got == nil) != (want == nil) {
			t.Fatalf("admission at budget %d: scratch %v, fresh %v", budget, got != nil, want != nil)
		}
		if got != nil && (got.Vars != want.Vars || got.Work != want.Work || !slices.Equal(got.Clauses, want.Clauses)) {
			t.Fatalf("scratch changed the projection at budget %d: %d vars %d clauses %d work, fresh %d vars %d clauses %d work",
				budget, got.Vars, len(got.Clauses), got.Work, want.Vars, len(want.Clauses), want.Work)
		}
		return got != nil
	}
	with := func(goal ast.ASTHandle) []ast.ASTHandle { return append(slices.Clone(base), goal) }
	admitted := 0
	for round := 0; round < 3; round++ {
		for _, i := range []int{1, 0, 1, 2, 0, 3, 1} {
			rows := with(goals[i])
			if compare(rows, orderProofSteps) {
				admitted++
			}
			// Stop inside parsing, grounding and gate construction.
			for _, budget := range []uint32{3, 40, 400, 2500} {
				compare(rows, budget)
			}
		}
		m.ResourceLimit().IncCancel()
		compare(with(goals[1]), orderProofSteps)
		m.ResourceLimit().DecCancel()
		// A different base discards the parsed premises but keeps the scratch.
		compare([]ast.ASTHandle{base[1], base[0], goals[1]}, orderProofSteps)
		compare(append(slices.Clone(base[:2]), goals[0]), orderProofSteps)
	}
	if admitted < 15 {
		t.Fatalf("only %d of 21 full-budget projections were admitted", admitted)
	}
	// Once warm, a repeated goal allocates its result and little else: here
	// 17 allocations against 92 for a projection that borrows nothing.
	rows := with(goals[1])
	compare(rows, orderProofSteps)
	fresh := testing.AllocsPerRun(5, func() {
		if q, err := order.ProjectQuantifiedGoal(m, rows, orderProofSteps); q == nil || err != nil {
			t.Fatal("fresh projection failed", err)
		}
	})
	warm := testing.AllocsPerRun(5, func() {
		if q, err := cached.Project(m, rows, orderProofSteps); q == nil || err != nil {
			t.Fatal("scratch projection failed", err)
		}
	})
	if warm*3 > fresh {
		t.Fatalf("a warm projection made %v allocations against %v fresh", warm, fresh)
	}
}

// Size memory carried from one batch to the next only reserves storage. A
// memory that is absent, exact, far too small or far too large must leave
// every projection and every ground refutation unchanged.
func TestProofSizeMemoryDoesNotChangeProjections(t *testing.T) {
	type fixture struct {
		m     *ast.ASTManager
		roots []ast.ASTHandle
	}
	load := func(width int) fixture {
		c, s := orderSolver(t, quantifiedScratchInput(width))
		m, err := c.Manager()
		astTestMust(t, err)
		roots, err := solver.Assertions(s.solver)
		astTestMust(t, err)
		return fixture{m, roots}
	}
	small, wide := load(3), load(90)
	// One memory serves a small batch, then a wide one, then a small one
	// again, so each batch after the first starts from a wrong size.
	var quantified, ground order.ProjectionSizes
	for round, f := range []fixture{small, wide, small, wide, wide} {
		base, goals := f.roots[:3], f.roots[3:]
		cached := order.QuantifiedPremises{Sizes: &quantified}
		remembered := order.GroundPremises{Sizes: &ground}
		var plain order.GroundPremises
		for pass := 0; pass < 2; pass++ {
			for i, goal := range goals {
				rows := append(slices.Clone(base), goal)
				for _, budget := range []uint32{orderProofSteps, 300, 5} {
					want, err := order.ProjectQuantifiedGoal(f.m, rows, budget)
					astTestMust(t, err)
					got, err := cached.Project(f.m, rows, budget)
					astTestMust(t, err)
					if (got == nil) != (want == nil) || got != nil && (got.Vars != want.Vars || got.Work != want.Work || !slices.Equal(got.Clauses, want.Clauses)) {
						t.Fatalf("round %d goal %d budget %d: size memory changed the projection", round, i, budget)
					}
				}
				want, err := plain.Refutes(f.m, rows, orderProofSteps)
				astTestMust(t, err)
				got, err := remembered.Refutes(f.m, rows, orderProofSteps)
				astTestMust(t, err)
				if got != want {
					t.Fatalf("round %d goal %d: size memory changed the ground refutation from %v to %v", round, i, want, got)
				}
			}
		}
	}
	if quantified == (order.ProjectionSizes{}) {
		t.Fatal("the quantified premises recorded no sizes")
	}
	// Ground goals build the shared term index. Chains of different lengths
	// alternate, so its remembered size is wrong for every rebuild but one.
	chain := func(length int) fixture {
		var input strings.Builder
		input.WriteString("(declare-sort U 0)(declare-const a U)")
		for i := 0; i <= length; i++ {
			fmt.Fprintf(&input, "(declare-fun p%d (U) Bool)", i)
		}
		for i := 0; i < length; i++ {
			fmt.Fprintf(&input, "(assert (forall ((x U)) (=> (p%d x) (p%d x))))", i, i+1)
		}
		fmt.Fprintf(&input, "(assert (and (p0 a) (not (p%d a))))(assert (and (p%d a) (not (p0 a))))", length, length)
		c, s := orderSolver(t, input.String())
		m, err := c.Manager()
		astTestMust(t, err)
		roots, err := solver.Assertions(s.solver)
		astTestMust(t, err)
		return fixture{m, roots}
	}
	short, long := chain(4), chain(40)
	for round, f := range []fixture{short, long, short, long, long} {
		base := f.roots[:len(f.roots)-2]
		remembered := order.GroundPremises{Sizes: &ground}
		for i := 0; i < 6; i++ {
			rows := append(slices.Clone(base), f.roots[len(base)+i%2])
			got, err := remembered.Refutes(f.m, rows, orderProofSteps)
			if err != nil || got != (i%2 == 0) {
				t.Fatalf("round %d goal %d: ground refutation returned %v, %v", round, i, got, err)
			}
		}
		if ground == (order.ProjectionSizes{}) {
			t.Fatal("the ground premises recorded no sizes")
		}
	}
	// With an exact memory the base parse of the next batch reserves its
	// tables once: fewer bytes than growing them from one element.
	rows := append(slices.Clone(wide.roots[:3]), wide.roots[4])
	measure := func(sizes *order.ProjectionSizes) uint64 {
		const batches = 20
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for i := 0; i < batches; i++ {
			batch := order.QuantifiedPremises{Sizes: sizes}
			if q, err := batch.Project(wide.m, rows, orderProofSteps); q == nil || err != nil {
				t.Fatal("projection failed", err)
			}
		}
		runtime.ReadMemStats(&after)
		return (after.TotalAlloc - before.TotalAlloc) / batches
	}
	if grown, reserved := measure(nil), measure(&quantified); reserved >= grown {
		t.Fatalf("a remembered batch allocated %d bytes, an unremembered one %d", reserved, grown)
	}
}

// Every batch owns its scratch. Batches of independent solvers running on
// separate goroutines share no storage, so this is also a data-race check.
func TestQuantifiedPremisesScratchIsOwnedByOneBatch(t *testing.T) {
	const owners, rounds = 4, 40
	type worker struct {
		m      *ast.ASTManager
		rows   [][]ast.ASTHandle
		want   []*order.BooleanProblem
		cached order.QuantifiedPremises
	}
	workers := make([]worker, owners)
	for i := range workers {
		c, s := orderSolver(t, quantifiedScratchInput(12+9*i))
		m, err := c.Manager()
		astTestMust(t, err)
		roots, err := solver.Assertions(s.solver)
		astTestMust(t, err)
		w := worker{m: m}
		for _, goal := range roots[3:] {
			rows := append(slices.Clone(roots[:3]), goal)
			want, err := order.ProjectQuantifiedGoal(m, rows, orderProofSteps)
			astTestMust(t, err)
			w.rows, w.want = append(w.rows, rows), append(w.want, want)
		}
		workers[i] = w
	}
	errs := make([]error, owners)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := &workers[i]
			for round := 0; round < rounds && errs[i] == nil; round++ {
				j := (round*3 + i) % len(w.rows)
				got, err := w.cached.Project(w.m, w.rows[j], orderProofSteps)
				want := w.want[j]
				switch {
				case err != nil:
					errs[i] = err
				case (got == nil) != (want == nil):
					errs[i] = fmt.Errorf("goal %d admission changed", j)
				case got != nil && (got.Vars != want.Vars || got.Work != want.Work || !slices.Equal(got.Clauses, want.Clauses)):
					errs[i] = fmt.Errorf("goal %d projection changed", j)
				}
			}
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("owner %d: %v", i, err)
		}
	}
}

func appleQuantifiedPremisesFixture(b *testing.B) (*ast.ASTManager, []ast.ASTHandle) {
	b.Helper()
	input := appleBenchmarkInput(b, "dramc_nb2-71")
	c, err := NewSMTContext()
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { astTestMust(b, c.Close()) })
	s, err := c.NewSolver()
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { astTestMust(b, s.Close()) })
	if err = s.LoadSMT2String(input); err != nil {
		b.Fatal(err)
	}
	m, err := c.Manager()
	if err != nil {
		b.Fatal(err)
	}
	roots, err := solver.Assertions(s.solver)
	if err != nil {
		b.Fatal(err)
	}
	return m, roots
}

func BenchmarkAppleQuantifiedPremises(b *testing.B) {
	m, roots := appleQuantifiedPremisesFixture(b)
	for _, mode := range []string{"Fresh", "Reuse"} {
		b.Run(mode, func(b *testing.B) {
			var premises *order.QuantifiedPremises
			if mode == "Reuse" {
				premises = &order.QuantifiedPremises{}
			}
			ref, err := premises.Project(m, roots, orderProofSteps)
			if err != nil || ref == nil {
				b.Fatalf("initial projection: %v", err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				got, err := premises.Project(m, roots, orderProofSteps)
				if err != nil || got == nil || got.Work != ref.Work || len(got.Clauses) != len(ref.Clauses) {
					b.Fatalf("repeated projection: %v", err)
				}
			}
		})
	}
}

// Measure what remains reachable while consumers hold the emitted problems.
// All projections share the source AST so its storage is outside the delta.
func BenchmarkAppleQuantifiedProblemLiveHeap(b *testing.B) {
	m, roots := appleQuantifiedPremisesFixture(b)
	const batch = 16
	var total int64
	for i := 0; i < b.N; i++ {
		var before, after runtime.MemStats
		var problems [batch]*order.BooleanProblem
		runtime.GC()
		runtime.ReadMemStats(&before)
		for j := range problems {
			problem, err := order.ProjectQuantifiedGoal(m, roots, orderProofSteps)
			if err != nil || problem == nil || len(problem.Clauses) == 0 {
				b.Fatalf("empty quantified problem: %v", err)
			}
			problems[j] = problem
		}
		runtime.GC()
		runtime.ReadMemStats(&after)
		runtime.KeepAlive(problems)
		total += int64(after.HeapAlloc) - int64(before.HeapAlloc)
	}
	b.ReportMetric(float64(total)/float64(b.N)/batch, "live-B/problem")
}

// Measure the premise indexes retained by independently owned solvers after
// loading the source ASTs. Run with -benchtime=2x to exercise a cache hit.
func BenchmarkQuantifiedPremiseWorkers(b *testing.B) {
	for _, tc := range []struct {
		name    string
		workers int
		input   string
	}{
		{"Small", 1024, quantifiedGoalDeclarations + "(assert (p a))(assert (not (r a b)))(assert (forall ((x A)) (p x)))"},
		{"Apple", 16, appleBenchmarkInput(b, "dramc_nb2-71")},
	} {
		b.Run(tc.name, func(b *testing.B) {
			type worker struct {
				manager  *ast.ASTManager
				rows     []ast.ASTHandle
				premises order.QuantifiedPremises
			}
			workers := make([]worker, tc.workers)
			for i := range workers {
				ctx, s := orderSolver(b, tc.input)
				manager, err := ctx.Manager()
				astTestMust(b, err)
				rows, err := solver.Assertions(s.solver)
				astTestMust(b, err)
				workers[i] = worker{manager: manager, rows: rows}
			}
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				for j := range workers {
					w := &workers[j]
					q, err := w.premises.Project(w.manager, w.rows, orderProofSteps)
					if q == nil || err != nil {
						b.Fatalf("worker %d projection failed: %v", j, err)
					}
				}
			}
			b.StopTimer()
			runtime.GC()
			runtime.ReadMemStats(&after)
			runtime.KeepAlive(workers)
			b.ReportMetric(float64(int64(after.HeapAlloc)-int64(before.HeapAlloc))/float64(tc.workers), "live-B/worker")
		})
	}
}
