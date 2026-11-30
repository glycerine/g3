package api

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/glycerine/g3/pkg/api/internal/order"
	"github.com/glycerine/g3/pkg/ast"
	"github.com/glycerine/g3/pkg/solver"
	"github.com/glycerine/g3/pkg/util/control"
	"github.com/glycerine/g3/pkg/util/lbool"
)

// Assuming r(x) leaves four binary clauses whose conjunction is false.
// Dropping any one rule admits a model. The goal is deliberately absent
// from the permanent assertions so a second goal can ask for its opposite.
const branchingGroundInstances = `(declare-sort U 0)
(declare-const a U)
(declare-const b U)
(declare-fun p (U) Bool)
(declare-fun q (U) Bool)
(declare-fun r (U) Bool)
(assert (forall ((x U)) (=> (r x) (or (p x) (q x)))))
(assert (forall ((x U)) (=> (r x) (or (not (p x)) (q x)))))
(assert (forall ((x U)) (=> (r x) (or (p x) (not (q x))))))
(assert (forall ((x U)) (=> (r x) (or (not (p x)) (not (q x))))))
(assert (r a))
(assert (not (r a)))
(assert (r b))`

func TestGroundInstanceSolverChangesPremisesAndAssumptions(t *testing.T) {
	ctx, s := orderSolver(t, branchingGroundInstances)
	m, err := ctx.Manager()
	astTestMust(t, err)
	roots, err := solver.Assertions(s.solver)
	astTestMust(t, err)
	var private groundInstanceSolver
	t.Cleanup(func() { astTestMust(t, private.close()) })
	check := func(base []ast.ASTHandle, goal ast.ASTHandle, steps uint32, want bool) {
		t.Helper()
		xs := append(append([]ast.ASTHandle(nil), base...), goal)
		yes, err := private.prove(s, m, xs, steps, 1)
		if err != nil || yes != want {
			t.Fatalf("base size %d, goal %v, budget %d: proved %t, want %t, error %v", len(base), goal, steps, yes, want, err)
		}
		if len(m.ResourceLimit().Children) != 0 || private.sat.limit.RunSignals != nil || len(private.sat.limit.Limits) != 0 {
			t.Fatal("a query retained its private resource scope")
		}
	}
	base := roots[:4]
	check(base, roots[4], 2_000_000, true)
	if private.sat.solver == nil || private.installed == 0 {
		t.Fatal("expected a residual SAT search")
	}
	check(base, roots[5], 2_000_000, false)
	check(base, roots[6], 2_000_000, true)
	check(roots[:3], roots[4], 2_000_000, false)
	check(base, roots[4], 2_000_000, true)
	m.ResourceLimit().IncCancel()
	check(base, roots[4], 2_000_000, false)
	m.ResourceLimit().DecCancel()
	free, err := m.GetQuantifierBody(base[0])
	astTestMust(t, err)
	check(append(append([]ast.ASTHandle(nil), base...), free), roots[4], 2_000_000, false)
	check(base, roots[4], 2_000_000, true)
	done := make(chan struct{})
	close(done)
	parent := m.ResourceLimit()
	oldSignals := parent.RunSignals
	parent.RunSignals = &control.RunSignals{Done: done}
	check(base, roots[4], 2_000_000, false)
	parent.RunSignals = oldSignals

	// Force an interrupted import of the already compiled problem, then
	// rebuild its residual solver from row zero under a fresh resource scope.
	q, err := private.pool.Project(roots[4], 2_000_000, 1, private.sat.limit)
	astTestMust(t, err)
	astTestMust(t, private.resetSAT())
	astTestMust(t, private.sat.limit.Push(1))
	yes, err := private.search(s, m, q)
	private.sat.limit.Pop()
	if yes || err != nil || private.sat.solver != nil || private.installed != 0 || private.units != 0 {
		t.Fatalf("interrupted installation: proved %t, solver %p, rows %d, units %d, error %v", yes, private.sat.solver, private.installed, private.units, err)
	}
	check(base, roots[4], 2_000_000, true)
	check(base, roots[5], 2_000_000, false)
}

func TestGroundInstanceVerificationBatch(t *testing.T) {
	ctx, donor := orderSolver(t, appleBenchmarkInput(t, "tlb_ground_instance_siblings"))
	m, err := ctx.Manager()
	astTestMust(t, err)
	roots, err := solver.Assertions(donor.solver)
	astTestMust(t, err)
	target, err := ctx.NewSolver()
	astTestMust(t, err)
	t.Cleanup(func() { astTestMust(t, target.Close()) })
	astTestMust(t, target.Assert(roots[0]))
	short := target.BeginOrderProofBatchForGoals(16)
	if short.state.instances != nil {
		t.Fatal("short batch allocated a ground instance solver")
	}
	astTestMust(t, short.Close())
	b := target.BeginOrderProofBatchForGoals(64)
	t.Cleanup(func() { astTestMust(t, b.Close()) })
	live := b.state.plans.reusable(m) && !ast.ASTValidateHandles
	var proofs int
	for _, goal := range roots[1:] {
		yes, err := b.ProveWithGoal(goal)
		astTestMust(t, err)
		if yes {
			proofs++
			continue
		}
		astTestMust(t, target.Push())
		astTestMust(t, target.Assert(goal))
		yes, err = b.Prove()
		astTestMust(t, err)
		if yes {
			proofs++
		} else {
			r, err := target.Check()
			astTestMust(t, err)
			if r != lbool.False {
				t.Fatalf("concrete solver returned %v for an UNSAT sibling", r)
			}
		}
		astTestMust(t, target.Pop(1))
	}
	if live && (b.state.instances == nil || b.state.instances.pool == nil || proofs == 0) {
		t.Fatal("eligible production batch did not reach the ground instance proof", proofs)
	}
	left, err := solver.Assertions(target.solver)
	astTestMust(t, err)
	level, err := target.ScopeLevel()
	astTestMust(t, err)
	if len(left) != 1 || left[0] != roots[0] || level != 0 {
		t.Fatal("verification changed the base", left, level)
	}
}

func BenchmarkVerificationGroundInstanceSiblings(b *testing.B) {
	ctx, source := orderSolver(b, appleBenchmarkInput(b, "tlb_ground_instance_siblings"))
	m, err := ctx.Manager()
	astTestMust(b, err)
	roots, err := solver.Assertions(source.solver)
	astTestMust(b, err)
	b.ReportAllocs()
	var proved int
	var pair [2]ast.ASTHandle
	pair[0] = roots[0]
	for b.Loop() {
		var private groundInstanceSolver
		for _, goal := range roots[1:] {
			pair[1] = goal
			yes, err := private.prove(source, m, pair[:], 2_000_000, 192)
			astTestMust(b, err)
			if yes {
				proved++
			}
		}
		astTestMust(b, private.close())
	}
	b.ReportMetric(float64(len(roots)-1), "goals/op")
	b.ReportMetric(float64(proved)/float64(b.N), "refutations/op")
}

// Measure the private projection above already loaded, independent source
// solvers. Run with -cpu=1 and -benchtime=1x for a resident-heap observation.
func BenchmarkGroundInstanceWorkerMemory(b *testing.B) {
	benchmarkGroundWorkerMemory(b, appleBenchmarkInput(b, "tlb_ground_instance_siblings"), 8, false)
}

func benchmarkGroundWorkerMemory(b *testing.B, input string, workers int, observed bool) {
	type worker struct {
		manager *ast.ASTManager
		source  *APISimpleSolver
		roots   []ast.ASTHandle
		pool    groundInstanceSolver
	}
	owners := make([]worker, workers)
	for i := range owners {
		ctx, source := orderSolver(b, input)
		m, err := ctx.Manager()
		astTestMust(b, err)
		roots, err := solver.Assertions(source.solver)
		astTestMust(b, err)
		owners[i] = worker{manager: m, source: source, roots: roots}
	}
	var active, idle float64
	var proved int
	b.ReportAllocs()
	b.ResetTimer()
	b.StopTimer()
	for i := 0; i < b.N; i++ {
		base := raftLiveHeap()
		b.StartTimer()
		for i := range owners {
			w := &owners[i]
			pair := [2]ast.ASTHandle{w.roots[0]}
			for _, goal := range w.roots[1:] {
				pair[1] = goal
				var yes bool
				var err error
				if observed {
					yes, err = w.pool.proveObserved(w.source, w.manager, pair[:], 350_000, false)
				} else {
					yes, err = w.pool.prove(w.source, w.manager, pair[:], 2_000_000, 192)
				}
				if yes {
					proved++
				}
				astTestMust(b, err)
			}
		}
		b.StopTimer()
		active += raftLiveHeap() - base
		for i := range owners {
			astTestMust(b, owners[i].pool.close())
		}
		idle += raftLiveHeap() - base
	}
	runtime.KeepAlive(owners)
	b.ReportMetric(float64(len(owners[0].roots)-1), "goals/solver")
	b.ReportMetric(float64(proved)/float64(workers*b.N), "refutations/solver")
	b.ReportMetric(active/float64(workers*b.N), "active-B/solver")
	b.ReportMetric(idle/float64(workers*b.N), "released-B/solver")
}

// A pool that reserves its tables, clause stream and unit tables from sizes
// remembered by an earlier pool must emit the same queries as one that grows
// them from nothing, whether those sizes are too small, too large or right.
func TestGroundInstancePoolSizeMemoryKeepsQueries(t *testing.T) {
	wide := func(rules int) string {
		var b strings.Builder
		b.WriteString("(declare-sort U 0)(declare-const a U)(declare-const b U)(declare-const c U)")
		for i := 0; i <= rules; i++ {
			fmt.Fprintf(&b, "(declare-fun p%d (U) Bool)", i)
		}
		for i := 0; i < rules; i++ {
			fmt.Fprintf(&b, "(assert (forall ((x U)) (=> (p%d x) (or (p%d x) (p%d x)))))", i, i+1, (i+2)%(rules+1))
		}
		fmt.Fprintf(&b, "(assert (and (p0 a) (not (p%d a))))(assert (and (p0 b) (p1 c)))(assert (not (p%d c)))", rules, rules)
		return b.String()
	}
	var sizes order.ProjectionSizes
	admitted := 0
	for round, text := range []string{branchingGroundInstances, wide(40), branchingGroundInstances, wide(40), wide(6), wide(40)} {
		ctx, s := orderSolver(t, text)
		m, err := ctx.Manager()
		astTestMust(t, err)
		roots, err := solver.Assertions(s.solver)
		astTestMust(t, err)
		base, goals := roots[:len(roots)-3], roots[len(roots)-3:]
		limit, err := control.NewReslimit(m.Budget())
		astTestMust(t, err)
		t.Cleanup(limit.Close)
		astTestMust(t, limit.Push(1<<30))
		plain, sized := order.NewGroundInstancePool(m, base), order.NewGroundInstancePool(m, base)
		sized.SetSizes(&sizes)
		for pass := 0; pass < 2; pass++ {
			for i, goal := range goals {
				want, err := plain.Project(goal, 2_000_000, 1, limit)
				astTestMust(t, err)
				got, err := sized.Project(goal, 2_000_000, 1, limit)
				astTestMust(t, err)
				if (got == nil) != (want == nil) {
					t.Fatalf("round %d goal %d: admission changed with remembered sizes", round, i)
				}
				if got == nil {
					continue
				}
				admitted++
				if got.Variables != want.Variables || got.Goal != want.Goal || got.Work != want.Work || !slices.Equal(got.Clauses, want.Clauses) {
					t.Fatalf("round %d goal %d: remembered sizes changed the query: %d variables %d clauses goal %d, want %d, %d, %d",
						round, i, got.Variables, len(got.Clauses), got.Goal, want.Variables, len(want.Clauses), want.Goal)
				}
				for _, split := range []bool{false, true} {
					wantConflict, wantComplete := want.Reduce(limit, split)
					gotConflict, gotComplete := got.Reduce(limit, split)
					if gotConflict != wantConflict || gotComplete != wantComplete {
						t.Fatalf("round %d goal %d split %t: reduction changed with remembered sizes", round, i, split)
					}
				}
				if !slices.Equal(got.PermanentUnits(), want.PermanentUnits()) {
					t.Fatalf("round %d goal %d: permanent units changed with remembered sizes", round, i)
				}
			}
		}
		limit.Pop()
		// The next pool starts from this pool's sizes, right or wrong.
		sized.RecordSizes()
		if sizes == (order.ProjectionSizes{}) && !sized.Disabled() && round > 0 {
			t.Fatalf("round %d recorded no sizes", round)
		}
	}
	if admitted < 12 {
		t.Fatalf("only %d queries were admitted", admitted)
	}
}
