package api

import (
	"testing"

	"github.com/glycerine/g3/pkg/util/lbool"
)

// The sequence theory builds the kernel behind its regular expression
// automata on first use. That use can fall inside an allocation injection
// campaign, so check an armed budget as well as an ordinary one. The expected
// answers match this fork's native Z3.
func TestSequenceRegexMembershipAcrossNestedSolverConstruction(t *testing.T) {
	cases := []struct {
		name, script string
		want         lbool.LBool
	}{
		{"repeated word", `(declare-const x String)
(assert (str.in.re x (re.+ (str.to.re "ab"))))
(assert (= (str.len x) 4))`, lbool.True},
		{"odd length", `(declare-const x String)
(assert (str.in.re x (re.* (str.to.re "ab"))))
(assert (= (str.len x) 3))`, lbool.False},
		{"two memberships", `(declare-const x String)(declare-const y String)
(assert (str.in.re x (re.++ (str.to.re "a") (re.* (re.union (str.to.re "b") (str.to.re "c"))))))
(assert (str.in.re y (re.+ (str.to.re "bc"))))
(assert (= x (str.++ "a" y)))
(assert (= (str.len y) 4))`, lbool.True},
		{"disjoint languages", `(declare-const x String)
(assert (str.in.re x (re.++ (str.to.re "a") (re.* (str.to.re "b")))))
(assert (str.in.re x (re.++ (re.* (str.to.re "b")) (str.to.re "a"))))
(assert (> (str.len x) 1))`, lbool.False},
	}
	for _, tc := range cases {
		for _, mode := range []string{"ordinary", "injection armed"} {
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				c, err := NewSMTContext()
				astTestMust(t, err)
				t.Cleanup(func() { astTestMust(t, c.Close()) })
				m, err := c.Manager()
				astTestMust(t, err)
				if mode == "injection armed" {
					// The injection never fires: every reservation of
					// the first-use construction is merely counted.
					m.Budget().FailAfter(1 << 40)
					t.Cleanup(func() { m.Budget().FailAfter(-1) })
				}
				s, err := c.NewSolver()
				astTestMust(t, err)
				t.Cleanup(func() { astTestMust(t, s.Close()) })
				astTestMust(t, s.LoadSMT2String(tc.script))
				for round := 0; round < 2; round++ {
					got, err := s.Check()
					if err != nil || got != tc.want {
						t.Fatalf("check %d returned %v, %v, want %v", round, got, err, tc.want)
					}
				}
			})
		}
	}
}
