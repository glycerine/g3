package smtcore

import "testing"

func seqExprSolverFixture(t *testing.T) (*SMTKernel, *SMTTheorySeq) {
	t.Helper()
	m, config := smtModelGeneratorFixture(t)
	parent := smtTestKernel(t, m)
	if err := parent.ConfigurePreprocessing(config.Context, config.Globals, config.Params); err != nil {
		t.Fatal("parent configuration", err)
	}
	family, err := m.SequenceFamilyID()
	astTestMust(t, err)
	theory, err := NewSMTTheorySeq(family)
	astTestMust(t, err)
	astTestMust(t, parent.internalizer.RegisterTheory(theory))
	return parent, theory
}

// An ordinary solver builds the nested kernel of its regular expression
// solver only when the first automaton asks for it.
func TestSMTTheorySeqDefersExpressionSolverKernel(t *testing.T) {
	parent, theory := seqExprSolverFixture(t)
	m := parent.manager
	before := m.Stats()
	astTestMust(t, theory.Setup())
	if theory.exprSolver != nil || !theory.exprSolverDeferred {
		t.Fatal("setup built the nested kernel in an ordinary run")
	}
	astTestMust(t, theory.Setup())
	if after := m.Stats(); after.LiveNodes != before.LiveNodes || after.LiveReferences != before.LiveReferences {
		t.Fatalf("deferred setup changed the manager: %+v, was %+v", after, before)
	}
	solver := theory.seqExprSolver()
	if solver == nil || theory.exprSolver == nil || theory.exprSolverDeferred {
		t.Fatal("the first use did not build the nested kernel")
	}
	child := theory.exprSolver.kernel
	if child == parent || child.manager != m || child.smtParams != parent.smtParams || !child.smtParamsBorrowed {
		t.Fatal("the nested kernel did not borrow the parent configuration")
	}
	// Building the kernel creates no AST node, so deferring it cannot change
	// the identity of any later term.
	if after := m.Stats(); after.LiveNodes != before.LiveNodes {
		t.Fatalf("the nested kernel created %d AST nodes", after.LiveNodes-before.LiveNodes)
	}
	if again := theory.seqExprSolver(); again != solver || theory.exprSolver.kernel != child {
		t.Fatal("a second use rebuilt the nested kernel")
	}
	astTestMust(t, theory.Close())
	if theory.exprSolver != nil {
		t.Fatal("closing the theory kept its nested kernel")
	}
	// The nested kernel released everything it held: the manager is in the
	// state an identical theory leaves when it never built one.
	unusedParent, unused := seqExprSolverFixture(t)
	astTestMust(t, unused.Setup())
	astTestMust(t, unused.Close())
	after, want := m.Stats(), unusedParent.manager.Stats()
	if after.LiveNodes != want.LiveNodes || after.LiveParameters != want.LiveParameters ||
		after.LiveInfos != want.LiveInfos || after.LiveReferences != want.LiveReferences {
		t.Fatalf("closing a used nested kernel left %+v, an unused theory leaves %+v", after, want)
	}
}

// A theory that is closed before any regular expression never builds one.
func TestSMTTheorySeqClosesWithoutExpressionSolver(t *testing.T) {
	parent, theory := seqExprSolverFixture(t)
	before := parent.manager.Stats()
	astTestMust(t, theory.Setup())
	astTestMust(t, theory.Close())
	if theory.exprSolver != nil {
		t.Fatal("close built a nested kernel")
	}
	// Close releases only the references the theory took when it was
	// registered. It creates and frees no AST node.
	after := parent.manager.Stats()
	if after.LiveNodes != before.LiveNodes || after.LiveReferences > before.LiveReferences {
		t.Fatalf("an unused sequence theory changed the manager: %+v, was %+v", after, before)
	}
}

// A setup profile without sequences never builds the kernel, even on demand.
func TestSMTTheorySeqSkippedSetupHasNoExpressionSolver(t *testing.T) {
	_, theory := seqExprSolverFixture(t)
	astTestMust(t, theory.Setup())
	theory.setupSkipped = true
	if theory.seqExprSolver() != nil || theory.exprSolver != nil {
		t.Fatal("a skipped setup built the nested kernel")
	}
}

// Allocation-failure runs keep the source construction point: the kernel is
// built during setup, where an injected failure is reported.
func TestSMTTheorySeqBuildsExpressionSolverAtSetupUnderInjection(t *testing.T) {
	parent, theory := seqExprSolverFixture(t)
	m := parent.manager
	m.Budget().FailAfter(1 << 40)
	err := theory.Setup()
	m.Budget().FailAfter(-1)
	astTestMust(t, err)
	if theory.exprSolver == nil || theory.exprSolverDeferred {
		t.Fatal("an allocation-injection run deferred the nested kernel")
	}
	if theory.seqExprSolver() == nil {
		t.Fatal("the eager nested solver is not reachable")
	}

	_, failing := seqExprSolverFixture(t)
	fm := failing.m
	fm.Budget().FailAfter(0)
	err = failing.Setup()
	fm.Budget().FailAfter(-1)
	if err == nil || failing.exprSolver != nil {
		t.Fatal("an injected failure during setup was not reported", err)
	}
}
