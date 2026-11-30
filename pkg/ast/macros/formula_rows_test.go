package macros_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/glycerine/g3/pkg/ast"
	"github.com/glycerine/g3/pkg/ast/macros"
)

func formulaRowsAtoms(t testing.TB, m *ast.ASTManager, n int) []ast.ASTHandle {
	t.Helper()
	b, err := m.MkBoolSort()
	must(t, err)
	atoms := make([]ast.ASTHandle, n)
	for i := range atoms {
		atoms[i], err = m.MkApp(declaration(t, m, fmt.Sprintf("row-%d", i), nil, b), nil)
		must(t, err)
		ref, err := m.NewRef(atoms[i])
		must(t, err)
		t.Cleanup(func() { must(t, m.DelRef(&ref)) })
	}
	return atoms
}

func formulaRowsCycle(m *ast.ASTManager, owner *macros.Manager, atoms []ast.ASTHandle) error {
	batch, err := owner.NewFormulaBatch(len(atoms))
	if err != nil {
		return err
	}
	for _, atom := range atoms {
		if err = batch.Insert(macros.Formula{Expression: atom}); err != nil {
			_ = batch.Close()
			return err
		}
	}
	if batch.Len() != len(atoms) {
		_ = batch.Close()
		return fmt.Errorf("batch holds %d of %d rows", batch.Len(), len(atoms))
	}
	for i, atom := range atoms {
		row, err := batch.At(i)
		if err != nil || row.Expression != atom || !row.Proof.IsNull() {
			_ = batch.Close()
			return fmt.Errorf("row %d changed: %v", i, err)
		}
	}
	return batch.Close()
}

// A closed batch hands its cleared storage to the next batch of the same
// owner. Every row releases its references exactly once.
func TestFormulaBatchRecyclesRowsThroughItsOwner(t *testing.T) {
	m := fixture(t)
	owner, err := macros.NewManager(m)
	must(t, err)
	t.Cleanup(func() { must(t, owner.Close()) })
	atoms := formulaRowsAtoms(t, m, 96)
	before, err := m.GetRefCount(atoms[0])
	must(t, err)

	must(t, formulaRowsCycle(m, owner, atoms))
	warm := testing.AllocsPerRun(20, func() { must(t, formulaRowsCycle(m, owner, atoms)) })
	if warm != 1 {
		t.Fatalf("a recycled batch made %v allocations, want only its header", warm)
	}
	// A narrower batch reuses the same storage, and a recycled row never
	// exposes an earlier batch's formula.
	batch, err := owner.NewFormulaBatch(4)
	must(t, err)
	if batch.Len() != 0 {
		t.Fatal("a recycled batch started with rows")
	}
	if _, err = batch.At(0); err == nil {
		t.Fatal("a recycled batch exposed a stale row")
	}
	must(t, batch.Insert(macros.Formula{Expression: atoms[1]}))
	if !batch.MatchesJustification(0, atoms[1], ast.ASTHandle{}) || batch.MatchesJustification(1, atoms[1], ast.ASTHandle{}) {
		t.Fatal("recycled rows do not match the inserted formula")
	}
	must(t, batch.Close())
	must(t, batch.Close())

	owner.ReleaseFormulaRows()
	cold := testing.AllocsPerRun(1, func() {
		must(t, formulaRowsCycle(m, owner, atoms))
		owner.ReleaseFormulaRows()
	})
	if cold != 2 {
		t.Fatalf("after release a batch made %v allocations, want header and rows", cold)
	}
	after, err := m.GetRefCount(atoms[0])
	must(t, err)
	if after != before {
		t.Fatalf("reference count went from %d to %d", before, after)
	}
}

// A batch without an owner keeps the original behavior, and growth past the
// reserved width still works for a recycled batch.
func TestFormulaBatchGrowsPastReservedWidth(t *testing.T) {
	m := fixture(t)
	owner, err := macros.NewManager(m)
	must(t, err)
	t.Cleanup(func() { must(t, owner.Close()) })
	atoms := formulaRowsAtoms(t, m, 40)
	for _, make := range []func() (*macros.FormulaBatch, error){
		func() (*macros.FormulaBatch, error) { return macros.NewFormulaBatch(m) },
		func() (*macros.FormulaBatch, error) { return macros.NewFormulaBatchSized(m, nil, 3) },
		func() (*macros.FormulaBatch, error) { return owner.NewFormulaBatch(3) },
		func() (*macros.FormulaBatch, error) { return owner.NewFormulaBatch(0) },
	} {
		batch, err := make()
		must(t, err)
		for _, atom := range atoms {
			must(t, batch.Insert(macros.Formula{Expression: atom}))
		}
		for i, atom := range atoms {
			if !batch.MatchesJustification(i, atom, ast.ASTHandle{}) {
				t.Fatalf("row %d lost its formula", i)
			}
		}
		must(t, batch.Close())
	}
	if _, err = (*macros.Manager)(nil).NewFormulaBatch(1); err == nil {
		t.Fatal("a nil owner produced a batch")
	}
	(*macros.Manager)(nil).ReleaseFormulaRows()
}

// Each solver owns its recycler. Solvers running on separate goroutines
// share no row storage, so this test is also a data-race check.
func TestFormulaRowsOwnersAreIndependentAcrossGoroutines(t *testing.T) {
	const owners, rounds = 4, 200
	type worker struct {
		m     *ast.ASTManager
		owner *macros.Manager
		atoms []ast.ASTHandle
	}
	workers := make([]worker, owners)
	for i := range workers {
		m := fixture(t)
		owner, err := macros.NewManager(m)
		must(t, err)
		t.Cleanup(func() { must(t, owner.Close()) })
		workers[i] = worker{m: m, owner: owner, atoms: formulaRowsAtoms(t, m, 8+8*i)}
	}
	errs := make([]error, owners)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := workers[i]
			for round := 0; round < rounds && errs[i] == nil; round++ {
				errs[i] = formulaRowsCycle(w.m, w.owner, w.atoms)
				if round%50 == 49 {
					w.owner.ReleaseFormulaRows()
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
