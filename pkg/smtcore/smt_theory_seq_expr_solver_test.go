package smtcore

import (
	"testing"

	utext "github.com/glycerine/g3/pkg/util/text"
)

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

// Setup decides once. A solver that deferred its kernel in an ordinary setup
// does not build it in a repeated setup that runs under allocation
// injection, where the original code found the kernel already built. Building
// there would charge the injected budget for work the source did earlier.
func TestSMTTheorySeqRepeatedSetupKeepsDeferral(t *testing.T) {
	parent, theory := seqExprSolverFixture(t)
	m := parent.manager
	astTestMust(t, theory.Setup())
	used := m.Budget().Used()
	m.Budget().FailAfter(0)
	err := theory.Setup()
	m.Budget().FailAfter(-1)
	astTestMust(t, err)
	if theory.exprSolver != nil || !theory.exprSolverDeferred {
		t.Fatal("a repeated setup under injection built the deferred kernel")
	}
	if after := m.Budget().Used(); after != used {
		t.Fatalf("a repeated setup changed the budget from %d to %d", used, after)
	}
	// The first use still builds it.
	if theory.seqExprSolver() == nil || theory.exprSolver == nil {
		t.Fatal("the deferred kernel is no longer built on first use")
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

// A traced run keeps the source construction point: the kernel is built
// during setup.
func TestSMTTheorySeqBuildsExpressionSolverAtSetupWhenTraced(t *testing.T) {
	parent, theory := seqExprSolverFixture(t)
	m := parent.manager
	stream, err := utext.NewNumericTextStream(utext.NumericTextStreamConfig{Budget: m.Budget()})
	astTestMust(t, err)
	m.TraceStream = stream
	err = theory.Setup()
	m.TraceStream = nil
	astTestMust(t, stream.Close())
	astTestMust(t, err)
	if theory.exprSolver == nil || theory.exprSolverDeferred {
		t.Fatal("a traced run deferred the nested kernel")
	}
	if theory.seqExprSolver() == nil {
		t.Fatal("the eager nested solver is not reachable")
	}
}

// An allocation injection campaign compares the budget around one operation
// with a warmed-up ordinary baseline, so it defers like an ordinary run.
// Setup reserves nothing, and an injected failure surfaces from the first
// use, which a later use can retry.
func TestSMTTheorySeqDefersExpressionSolverUnderInjection(t *testing.T) {
	parent, theory := seqExprSolverFixture(t)
	m := parent.manager
	used := m.Budget().Used()
	m.Budget().FailAfter(0)
	err := theory.Setup()
	if err != nil || theory.exprSolver != nil || !theory.exprSolverDeferred || m.Budget().Used() != used {
		m.Budget().FailAfter(-1)
		t.Fatal("setup under injection built or reserved the nested kernel", err)
	}
	err = theory.buildExprSolver()
	m.Budget().FailAfter(-1)
	if err == nil || theory.exprSolver != nil || !theory.exprSolverDeferred {
		t.Fatal("an injected failure on first use was not reported", err)
	}
	if theory.seqExprSolver() == nil || theory.exprSolverDeferred {
		t.Fatal("the nested kernel could not be built after a failed attempt")
	}
}
