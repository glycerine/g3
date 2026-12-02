package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/glycerine/g3/pkg/ast"
	"github.com/glycerine/g3/pkg/util/diagnostic"
	utext "github.com/glycerine/g3/pkg/util/text"
)

func TestSMTLibRunnerQFIDLBranchEvidence(t *testing.T) {
	testArithmeticStrategyBranchEvidence(t, "qfidl")
}

func TestSMTLibRunnerQFLIABranchEvidence(t *testing.T) {
	testArithmeticStrategyBranchEvidence(t, "qflia")
}

func TestSMTLibRunnerQFBVBranchEvidence(t *testing.T) {
	testArithmeticStrategyBranchEvidence(t, "qfbv")
}

func TestSMTLibRunnerQFAUFBVBranchEvidence(t *testing.T) {
	testArithmeticStrategyBranchEvidence(t, "qfaufbv")
}

func TestSMTLibRunnerQFUFBVBranchEvidence(t *testing.T) {
	testArithmeticStrategyBranchEvidence(t, "qfufbv")
}

func TestSMTLibRunnerQFUFBVAckrBranchEvidence(t *testing.T) {
	testArithmeticStrategyBranchEvidence(t, "qfufbv_ackr")
}

func TestSMTLibRunnerQuantifiedArithmeticBranchEvidence(t *testing.T) {
	testArithmeticStrategyBranchEvidence(t, "quant")
}

func TestSMTLibRunnerAUFLIAExpressionLimit(t *testing.T) {
	// The quantified body contributes four nodes and each distinct ground
	// application contributes two. MBQI disabled with auto-config disabled
	// makes the first SMT attempt inconclusive, exposing the fallback count.
	for _, n := range []int{62, 63} {
		t.Run(fmt.Sprint(4+2*n), func(t *testing.T) {
			var script strings.Builder
			script.WriteString("(set-logic AUFLIA)(declare-fun p (Int) Bool)(assert (forall ((x Int)) (! (p x) :pattern ((p x)))))\n")
			for i := 0; i < n; i++ {
				fmt.Fprintf(&script, "(assert (p %d))\n", i)
			}
			script.WriteString("(check-sat-using (using-params auflia :auto_config false :mbqi false))\n")
			level, err := diagnostic.ProcessVerbosityLevel()
			if err != nil {
				t.Fatal(err)
			}
			previous, err := diagnostic.BorrowProcessVerboseStream()
			if err != nil {
				t.Fatal(err)
			}
			stream, err := utext.NewNumericTextStream(utext.NumericTextStreamConfig{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := diagnostic.SetProcessVerboseStream(previous); err != nil {
					t.Error(err)
				}
				if err := diagnostic.SetProcessVerbosityLevel(level); err != nil {
					t.Error(err)
				}
				if err := stream.Close(); err != nil {
					t.Error(err)
				}
			})
			if err = diagnostic.SetProcessVerboseStream(stream); err != nil {
				t.Fatal(err)
			}
			if err = diagnostic.SetProcessVerbosityLevel(10); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err = run(strings.NewReader(script.String()), &out); err != nil {
				t.Fatal(err, out.String())
			}
			verbose, err := stream.String()
			if err != nil {
				t.Fatal(err)
			}
			want := 2
			if n == 63 {
				want = 1
			}
			check := func(origin, output, log string) {
				t.Helper()
				if canonicalOutput(output) != "unknown" {
					t.Fatal(origin, "unexpected result", output)
				}
				if got := strings.Count(log, "(smt.tactic start)"); got != want {
					t.Fatalf("%s: %d SMT attempts, want %d\n%s", origin, got, want, log)
				}
				if !strings.Contains(log, fmt.Sprintf("(simplifier :num-exprs %d ", 4+2*n)) {
					t.Fatal(origin, "fixture lost expression boundary", log)
				}
			}
			check("Go", out.String(), verbose)
			if reference := os.Getenv("G3_CPP_REFERENCE"); reference != "" {
				var native, log bytes.Buffer
				cmd := exec.Command(reference, "-v:10", "-in")
				cmd.Stdin = strings.NewReader(script.String())
				cmd.Stdout = &native
				cmd.Stderr = &log
				if err := cmd.Run(); err != nil {
					t.Fatal(err, native.String(), log.String())
				}
				check("C++", native.String(), log.String())
			}
		})
	}
}

func testArithmeticStrategyBranchEvidence(t *testing.T, prefix string) {
	t.Helper()
	cases := []struct {
		name            string
		require, forbid []string
	}{
		{"quant_auflia_core.smt2", []string{"(ctx-simplify ", "(smt.tactic start)"}, []string{"(solve_eqs ", "(sat-status"}},
		{"quant_uflra_proof.smt2", []string{"(ctx-simplify ", "(smt.tactic start)"}, []string{"(solve_eqs ", "(sat-status"}},
		{"quant_uflra_models_scopes.smt2", []string{"(ctx-simplify ", "(smt.tactic start)"}, []string{"(solve_eqs ", "(sat-status"}},
		{"quant_auflia_models_scopes.smt2", []string{"(ctx-simplify ", "(smt.tactic start)"}, []string{"(solve_eqs ", "(sat-status"}},
		{"quant_auflira_models_scopes.smt2", []string{"(ctx-simplify ", "(solve_eqs ", "(smt.tactic start)"}, []string{"(sat-status"}},
		{"quant_aufnira_models_scopes.smt2", []string{"(ctx-simplify ", "(smt.tactic start)"}, []string{"(solve_eqs ", "(sat-status"}},
		{"quant_ufnia_models_scopes.smt2", []string{"(ctx-simplify ", "(qe-lite ", "(smt.tactic start)"}, []string{"(solve_eqs ", "(sat-status"}},
		{"quant_ufnia_core.smt2", []string{"(ctx-simplify ", "(qe-lite ", "(smt.tactic start)"}, []string{"(solve_eqs ", "(sat-status"}},
		{"qfufbv_ackr_proof_refusal.smt2", []string{"(qfufbv_ackr ", "(smt.tactic start)"}, []string{"(bv-bound-chk ", "(bv-size-reduction ", "(sat-status"}},
		{"qfufbv_ackr_core_refusal.smt2", []string{"(qfufbv_ackr ", "(smt.tactic start)"}, []string{"(bv-bound-chk ", "(bv-size-reduction ", "(sat-status"}},
		{"qfufbv_ackr_smt_fallback.smt2", []string{"(smt.tactic start)"}, []string{"(qfufbv_ackr ", "(sat-status"}},
		{"qfufbv_ackr_smt_eager.smt2", []string{"(qfufbv_ackr ", "(smt.tactic start)"}, []string{"(sat-status"}},
		{"qfufbv_ackr_smt_lazy.smt2", []string{"(qfufbv_ackr ", "(smt.tactic start)"}, []string{"(sat-status"}},
		{"qfufbv_ackr_sat_eager.smt2", []string{"(qfufbv_ackr ", "(bit-blaster ", "(sat-status"}, nil},
		{"qfufbv_ackr_sat_lazy.smt2", []string{"(qfufbv_ackr ", "(ackermannize ", "(bv1-blaster ", "(smt.tactic start)"}, []string{"(card2bv "}},
		{"qfufbv_ackr_incsat_eager.smt2", []string{"(qfufbv_ackr ", "(card2bv ", "(bit-blaster "}, []string{"(sat-status", "(smt.tactic start)"}},
		{"qfufbv_ackr_incsat_lazy.smt2", []string{"(qfufbv_ackr ", "(card2bv ", "(bit-blaster "}, []string{"(sat-status", "(smt.tactic start)"}},
		{"qfufbv_smt_models_scopes.smt2", []string{"(reduce-args ", "(smt.tactic start)"}, []string{"(bit-blaster ", "(sat-status"}},
		{"qfufbv_solver_smt_models_scopes.smt2", []string{"(reduce-args ", "(smt.tactic start)"}, []string{"(bit-blaster ", "(sat-status"}},
		{"qfufbv_reduce_models_scopes.smt2", []string{"(:reduced-funcs 1)", "(smt.tactic start)"}, []string{"(bit-blaster ", "(sat-status"}},
		{"qfufbv_solver_reduce_models_scopes.smt2", []string{"(:reduced-funcs 1)", "(smt.tactic start)"}, []string{"(bit-blaster ", "(sat-status"}},
		{"qfufbv_sat_models_scopes.smt2", []string{"(:reduced-funcs 1)", "(bit-blaster ", "(aig ", "(sat-status"}, nil},
		{"qfufbv_solver_sat_models_scopes.smt2", []string{"(:reduced-funcs 1)", "(bit-blaster ", "(aig ", "(sat-status"}, nil},
		{"qfufbv_proof.smt2", []string{"(smt.tactic start)"}, []string{"(reduce-args ", "(bv-size-reduction ", "(sat-status"}},
		{"qfufbv_core.smt2", []string{"(smt.tactic start)"}, []string{"(reduce-args ", "(bv-size-reduction ", "(sat-status"}},
		{"qfaufbv_models_scopes.smt2", []string{"(bv-size-reduction ", "(max-bv-sharing ", "(smt.tactic start)"}, []string{"(sat-status"}},
		{"qfaufbv_solver_models_scopes.smt2", []string{"(bv-size-reduction ", "(max-bv-sharing ", "(smt.tactic start)"}, []string{"(sat-status"}},
		{"qfaufbv_extensional_models.smt2", []string{"(bv-size-reduction ", "(max-bv-sharing ", "(smt.tactic start)"}, []string{"(sat-status"}},
		{"qfaufbv_core.smt2", []string{"(max-bv-sharing ", "(smt.tactic start)"}, []string{"(bv-size-reduction ", "(sat-status"}},
		{"qfaufbv_proof.smt2", []string{"(max-bv-sharing ", "(smt.tactic start)"}, []string{"(bv-size-reduction ", "(sat-status"}},
		{"qfbv_sat_models_scopes.smt2", []string{"(ackermannize ", "(bit-blaster ", "(aig ", "(sat-status"}, []string{"(bv1-blaster "}},
		{"qfbv_solver_sat_models_scopes.smt2", []string{"(ackermannize ", "(bit-blaster ", "(aig ", "(sat-status"}, []string{"(bv1-blaster "}},
		{"qfbv_equality_models.smt2", []string{"(bv1-blaster ", "(smt.tactic start)"}, []string{"(bit-blaster ", "(sat-status"}},
		{"qfbv_solver_equality_models.smt2", []string{"(bv1-blaster ", "(smt.tactic start)"}, []string{"(bit-blaster ", "(sat-status"}},
		{"qfbv_uf_models.smt2", []string{"(ackermannize ", "(bit-blaster ", "(aig ", "(sat-status"}, []string{"(bv1-blaster "}},
		{"qfbv_div0_fallback.smt2", []string{"(ackermannize ", "(smt.tactic start)"}, []string{"(bit-blaster ", "(sat-status"}},
		{"qfbv_core.smt2", []string{"(bit-blaster "}, []string{"(ackermannize ", "(bv-size-reduction "}},
		{"qfbv_proof.smt2", []string{"(bit-blaster "}, []string{"(ackermannize ", "(bv-size-reduction ", "(aig ", "(sat-status"}},
		{"qflia_solver_pb_sat_pipeline.smt2", []string{"(pb-tactic start)", "(pb2bv ", "(bit-blaster ", "(sat-status"}, nil},
		{"qflia_solver_quasi_pb.smt2", []string{"(lia2sat-tactic start)", "(lia2pb ", "(pb2bv "}, []string{"(bounded-tactic start)"}},
		{"qflia_solver_bounded.smt2", []string{"(bounded-tactic start)", "(no-cut-smt-tactic start)", "(smt.tactic start)"}, []string{"(sat-status"}},
		{"qflia_solver_unbounded_ilp.smt2", []string{"(ilp-model-finder-tactic start)", "(no-cut-smt-tactic start)", "(smt.tactic start)"}, []string{"(pb-tactic start)", "(sat-status"}},
		{"qflia_solver_unbounded_disjunction.smt2", []string{"(bounded-tactic start)", "(smt.tactic start)"}, []string{"(no-cut-smt-tactic start)", "(sat-status"}},
		{"qflia_solver_core_guard.smt2", nil, []string{"(sat-status"}},
		{"qflia_solver_proof_guard.smt2", nil, []string{"(sat-status"}},
		{"qfidl_solver_disequality_models_scopes.smt2", []string{"(diff-neq :num-exprs 0"}, []string{"(sat-status"}},
		{"qfidl_solver_disequality_pigeonhole.smt2", []string{"(diff-neq :num-exprs 1"}, []string{"(lia2pb ", "(sat-status"}},
		{"qfidl_solver_bv_sat_pipeline.smt2", []string{"(pb2bv ", "(bit-blaster ", "(sat-status"}, nil},
		{"qfidl_solver_smt_fallback.smt2", []string{"(diff-neq ", "(pb2bv ", "(smt.tactic start)"}, []string{"(sat-status"}},
		{"qfidl_solver_core_route.smt2", nil, []string{"(diff-neq ", "(sat-status"}},
		{"qfidl_solver_proof_route.smt2", nil, []string{"(diff-neq ", "(sat-status"}},
		{"qfidl_disequality_models_scopes.smt2", []string{"(diff-neq :num-exprs 0"}, []string{"(sat-status"}},
		{"qfidl_disequality_pigeonhole.smt2", []string{"(diff-neq :num-exprs 1"}, []string{"(lia2pb ", "(sat-status"}},
		{"qfidl_bv_sat_pipeline.smt2", []string{"(pb2bv ", "(bit-blaster ", "(sat-status"}, nil},
		{"qfidl_smt_fallback.smt2", []string{"(diff-neq ", "(pb2bv ", "(smt.tactic start)"}, []string{"(sat-status"}},
		{"qfidl_core_route.smt2", []string{"(smt.tactic start)"}, []string{"(diff-neq ", "(sat-status"}},
		{"qfidl_proof_route.smt2", []string{"(smt.tactic start)"}, []string{"(diff-neq ", "(sat-status"}},
	}
	for _, tc := range cases {
		if prefix == "qfufbv" && strings.HasPrefix(tc.name, "qfufbv_ackr_") {
			continue
		}
		if !strings.HasPrefix(tc.name, prefix+"_") {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			script, err := os.ReadFile(filepath.Join("test_vectors", tc.name))
			if err != nil {
				t.Fatal(err)
			}
			level, err := diagnostic.ProcessVerbosityLevel()
			if err != nil {
				t.Fatal(err)
			}
			previous, err := diagnostic.BorrowProcessVerboseStream()
			if err != nil {
				t.Fatal(err)
			}
			stream, err := utext.NewNumericTextStream(utext.NumericTextStreamConfig{})
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				for _, err := range []error{diagnostic.SetProcessVerbosityLevel(level), diagnostic.SetProcessVerboseStream(previous), stream.Close()} {
					if err != nil {
						t.Error(err)
					}
				}
			}()
			if err = diagnostic.SetProcessVerboseStream(stream); err != nil {
				t.Fatal(err)
			}
			if err = diagnostic.SetProcessVerbosityLevel(10); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err = run(bytes.NewReader(script), &output); err != nil {
				t.Fatal(err, output.String())
			}
			goVerbose, err := stream.String()
			if err != nil {
				t.Fatal(err)
			}
			check := func(origin, text string) {
				t.Helper()
				for _, s := range tc.require {
					if !strings.Contains(text, s) {
						t.Fatalf("%s missing route evidence %q\n%s", origin, s, text)
					}
				}
				for _, s := range tc.forbid {
					if strings.Contains(text, s) {
						t.Fatalf("%s entered unexpected stage %q\n%s", origin, s, text)
					}
				}
			}
			check("Go", goVerbose)
			if canonicalOutput(output.String()) != canonicalOutput(scriptResults[tc.name]) {
				t.Fatal("diagnostics changed the result", output.String())
			}
			if reference := os.Getenv("G3_CPP_REFERENCE"); reference != "" {
				var native, verbose bytes.Buffer
				cmd := exec.Command(reference, "-v:10", "-in")
				cmd.Stdin = bytes.NewReader(script)
				cmd.Stdout = &native
				cmd.Stderr = &verbose
				if err = cmd.Run(); err != nil {
					t.Fatal(err, native.String(), verbose.String())
				}
				check("C++", verbose.String())
				if canonicalOutput(native.String()) != canonicalOutput(output.String()) {
					t.Fatal("source result mismatch", native.String(), output.String())
				}
			}
		})
	}
}

func TestSMTLibRunnerMaxBVSharingStepFrontiers(t *testing.T) {
	reference := os.Getenv("G3_CPP_REFERENCE")
	if reference == "" {
		t.Skip("set G3_CPP_REFERENCE to prebuilt z3")
	}
	for limit := 0; limit <= 40; limit++ {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			script := fmt.Sprintf(`(set-logic QF_BV)
(declare-const a (_ BitVec 8))
(declare-const b (_ BitVec 8))
(declare-const c (_ BitVec 8))
(declare-const d (_ BitVec 8))
(assert (= (bvadd a b) c))
(assert (= (bvadd b c a d) (bvadd a b c d)))
(check-sat-using (using-params max-bv-sharing :max_steps %d))
(get-info :reason-unknown)
`, limit)
			var actual bytes.Buffer
			if err := run(strings.NewReader(script), &actual); err != nil {
				t.Fatal(err, actual.String())
			}
			cmd := exec.Command(reference, "-in")
			cmd.Stdin = strings.NewReader(script)
			native, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatal(err, string(native))
			}
			if canonicalOutput(actual.String()) != canonicalOutput(string(native)) {
				t.Fatalf("Go: %s\nC++: %s", actual.String(), native)
			}
		})
	}
}

func TestSMTLibRunnerBitBlastStepFrontiers(t *testing.T) {
	reference := os.Getenv("G3_CPP_REFERENCE")
	if reference == "" {
		t.Skip("set G3_CPP_REFERENCE to prebuilt z3")
	}
	for limit := 0; limit <= 60; limit++ {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			script := fmt.Sprintf(`(set-logic QF_BV)
(declare-const a (_ BitVec 3))
(declare-const b (_ BitVec 3))
(declare-const c (_ BitVec 3))
(assert (= (bvadd a b) c))
(assert (= (bvmul a c) b))
(check-sat-using (using-params bit-blast :max_steps %d))
(get-info :reason-unknown)
`, limit)
			var actual bytes.Buffer
			if err := run(strings.NewReader(script), &actual); err != nil {
				t.Fatal(err, actual.String())
			}
			cmd := exec.Command(reference, "-in")
			cmd.Stdin = strings.NewReader(script)
			native, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatal(err, string(native))
			}
			if canonicalOutput(actual.String()) != canonicalOutput(string(native)) {
				t.Fatalf("Go: %s\nC++: %s", actual.String(), native)
			}
		})
	}
}

var scriptResults = map[string]string{
	// AUDIT.md parsers_shell_01-F8: expression, attribute and missing-argument texts.
	"parse_errors_expression_texts.smt2": "(error \"line 1 column 8: invalid expression, unexpected ')'\")\n(error \"line 2 column 22: invalid attribute value, symbol expected\")\n(error \"line 3 column 45: invalid weight attribute, integer expected\")\n(error \"line 4 column 20: invalid s-expression, unexpected ')'\")\n(error \"line 5 column 8: invalid command, argument(s) missing\")\n(error \"line 6 column 9: invalid command, argument(s) missing\")\n(error \"line 7 column 12: assert-soft requires a formulas as argument.\")\n(error \"line 8 column 9: invalid simplify command, argument expected\")\n(error \"line 9 column 16: invalid simplify command, argument expected\")\n(error \"line 10 column 6: invalid query command, argument expected\")\n(error \"line 11 column 5: invalid rule, expected formula\")\nok\n",
	// AUDIT.md parsers_shell_01-F8: parse_next_cmd_arg and define-const texts.
	"parse_errors_command_arguments.smt2": "(error \"line 1 column 25: invalid constant definition, sort mismatch\")\n(error \"line 2 column 26: invalid command argument, numeral expected\")\n(error \"line 3 column 25: invalid command argument, unsigned integer expected\")\n(error \"line 4 column 23: invalid command argument, true/false expected\")\n(error \"line 5 column 20: invalid command argument, true/false expected\")\n(error \"line 6 column 25: invalid command argument, unsigned integer expected\")\n(error \"line 7 column 20: invalid command argument, true/false expected\")\n(error \"line 8 column 25: invalid function/constant definition, sort mismatch\")\nok\n",
	// AUDIT.md parsers_shell_01-F8: parse_ext_cmd arity and option-value texts.
	"parse_errors_ext_cmd_arity.smt2": "(error \"line 1 column 19: invalid command, too many arguments\")\n(error \"line 2 column 22: invalid command, too many arguments\")\n(error \"line 3 column 13: invalid command, too many arguments\")\n(error \"line 4 column 14: invalid command, argument(s) missing\")\n(error \"line 5 column 15: invalid option value\")\n(error \"line 6 column 15: invalid option value\")\n(error \"line 7 column 9: invalid command, argument(s) missing\")\n(error \"line 8 column 10: invalid command argument, keyword expected\")\nok\n",
	// AUDIT.md parsers_shell_01-F15: dbg-sexpr prints atoms as sexpr::display_atom.
	"dbg_sexpr_atoms.smt2": "(\"a\\\"b\\n\" #x0f #b1 -3 1/4 (dbg-sexpr) a b :kw #x0 #x0 12 3/2)\n",
	// AUDIT.md cmd_context_01-F11: declare_map_cmd's own checks and texts.
	"declare_map_errors.smt2": "(error \"line 2 column 43: Array sort is not available\")\n(error \"line 3 column 18: invalid map declaration, empty sort list\")\ndone\n",
	// AUDIT.md cmd_context_01-F10: a popped macro name keeps its m_macros entry.
	"macro_name_survives_pop.smt2": "(error \"line 5 column 21: invalid function declaration reference, named expressions (aka macros) cannot be referenced g\")\nok\n",
	// AUDIT.md cmd_context_01-F12: stream_ref::set's message carries no OS error.
	"output_channel_open_failure.smt2": "(error \"line 1 column 37: failed to set output stream '/nonexistent/dir/x'\")\nafter\n",
	// AUDIT.md cmd_context_02-F7: produce-unsat-cores is tested first.
	"get_unsat_core_disabled.smt2": "unsat\n(error \"line 3 column 15: unsat core construction is not enabled, use command (set-option :produce-unsat-cores true)\")\n",
	// AUDIT.md cmd_context_02-F8: smt2parser's own arity texts, reported
	// at the closing paren.
	"sort_constructor_arity_error.smt2": "(error \"line 2 column 23: invalid number of parameters to sort constructor\")\n(error \"line 4 column 17: sort constructor expects parameters\")\n(error \"line 6 column 27: invalid number of parameters to sort constructor\")\ndone\n",
	// AUDIT.md parsers_shell_01-F11: the header arity is not checked
	// against the par binder.
	"datatype_header_arity_unchecked.smt2": "sat\n(model \n  (define-fun l () (L Int Real)\n    (cons 0 nil))\n  (define-fun x () (A Int)\n    a)\n)\n",
	"macro_manager_destroy_order.smt2":     "sat\n",
	"macro_expand_rewriter_lifetime.smt2":  "sat\n",
	"idl_dense_big_constants.smt2":         "sat\n(((- x y) 4000000001)\n ((- y z) 0)\n ((- x z) 4000000001))\nsat\n",
	// xform.karr: mk_karr_invariants' inner datalog context rejects the
	// loop-counter rules (fork fix #A frees the transformer's rule set; see
	// ast_event_digests.txt).
	"fixedpoint_spacer_karr_infinite_sorts.smt2": "(error \"query failed: Rule contains infinite sorts in rule <null>:\np(0,0).\n\")\nunknown\n",
	// AUDIT.md FUZZ-F5: declare-rel argument errors are parse_ext_cmd's
	// (CPK_SYMBOL, CPK_SORT_LIST, CPK_SYMBOL...) and dl_declare_rel_cmd's.
	"plugins6_declare_rel_arguments.smt2": "(error \"line 1 column 14: invalid command argument, symbol expected\")\n(error \"line 2 column 15: expecting sort list starting with '('\")\n(error \"line 3 column 21: invalid command argument, symbol expected\")\n(error \"line 4 column 31: invalid command argument, symbol expected\")\n(error \"line 5 column 25: invalid sort, symbol, '_' or '(' expected\")\n(error \"line 6 column 21: invalid command argument, symbol expected\")\n(error \"line 7 column 12: at least 2 arguments expected\")\n(error \"line 8 column 14: at least 2 arguments expected\")\n(error \"line 9 column 22: invalid command argument, symbol expected\")\nunsat\n",
	// AUDIT.md FUZZ-F5: without Z3_fixedpoint_init the external relation
	// plugin is not registered, so declare-rel ... external_relation reports
	// rel_context::get_ordinary_relation_plugin's error and the relation
	// keeps the default representation.
	"plugins6_external_relation_missing.smt2": "(error \"line 2 column 38: relation plugin external_relation does not exist\")\n(error \"line 3 column 39: relation plugin external_relation does not exist\")\n(error \"line 4 column 57: relation plugin external_relation does not exist\")\nunsat\nsat\n(or (= (:var 0) true) (= (:var 0) false))\nsat\n(or (= (:var 0) true) (= (:var 0) false))\n",
	// AUDIT.md FUZZ-F5: mk_rule_inliner keeps the source rule set when
	// dropping the rules of inlinable predicates is all it would do
	// (transform_rules' something_done; rlimit and -v:2 in
	// TestPlugins6InlinerNoop*).
	"plugins6_inliner_noop.smt2": "unsat\n",
	// AUDIT.md FUZZ-F5: check_relation over tr_sparse queried twice; the
	// second query resets the negation-dependent relations
	// (check_relation::reset through the table filter).
	"plugins5_check_tr_sparse_requery.smt2": "sat\n(= (:var 0) #b00)\nsat\n(= (:var 0) #b00)\n",
	// AUDIT.md FUZZ-F5: recursive stratum delta registers (-v:2 in
	// TestPlugins5FavouriteTableVerbose).
	"plugins5_delta_registers.smt2": "sat\n(or (and (= (:var 0) true) (= (:var 1) true))\n    (and (= (:var 0) false) (= (:var 1) true)))\n",
	// AUDIT.md FUZZ-F5 (relation plugins): set_predicate_representation
	// accepts a table plugin that cannot handle the predicate's signature
	// (tr_sparse for a nullary predicate, tr_bitvector for 40-bit rows);
	// mk_empty_relation passes over it, while the registers of the
	// predicate's rules still get the requested plugin where it can.
	"plugins5_nullary_tr_sparse.smt2": "sat\ntrue\nsat\n(and (= (:var 0) #x00001) (= (:var 1) #x00002))\n",
	"plugins5_wide_tr_bitvector.smt2": "sat\ntrue\nsat\n(and (= (:var 0) #x00001) (= (:var 1) #x00002))\n",
	// AUDIT.md FUZZ-F5 (relation plugins): datalog.default_relation
	// tr_hashtable / tr_bitvector makes that table_relation plugin the
	// favourite (relation_manager::register_plugin), so the predicates and
	// registers mk_empty_relation creates are hash / bitvector tables (rows
	// in that table's order); g3 used the default table (sparse).
	"plugins5_tr_hashtable_favourite.smt2": "sat\n(or (and (= (:var 0) #b110) (= (:var 1) #b001))\n    (and (= (:var 0) #b110) (= (:var 1) #b010))\n    (and (= (:var 0) #b001) (= (:var 1) #b010))\n    (and (= (:var 0) #b110) (= (:var 1) #b100))\n    (and (= (:var 0) #b001) (= (:var 1) #b011))\n    (and (= (:var 0) #b010) (= (:var 1) #b100))\n    (and (= (:var 0) #b001) (= (:var 1) #b100))\n    (and (= (:var 0) #b110) (= (:var 1) #b011))\n    (and (= (:var 0) #b010) (= (:var 1) #b011))\n    (and (= (:var 0) #b011) (= (:var 1) #b100)))\n",
	"plugins5_tr_bitvector_favourite.smt2": "sat\n(or (and (= (:var 0) #x00001) (= (:var 1) #x00002))\n    (and (= (:var 0) #x00002) (= (:var 1) #x00003))\n    (and (= (:var 0) #x00009) (= (:var 1) #x00001))\n    (and (= (:var 0) #x00009) (= (:var 1) #x00002))\n    (and (= (:var 0) #x00001) (= (:var 1) #x00003))\n    (and (= (:var 0) #x00009) (= (:var 1) #x00003)))\nsat\n(or (= (:var 0) #b010) (= (:var 0) #b111))\nsat\ntrue\n",
	// AUDIT.md FUZZ-F5 (relation plugins): with the bound_relation
	// favourite, a predicate with an explicit tr_sparse representation is a
	// table_relation of the sparse plugin next to the bound relations
	// (rel_context::set_predicate_representation); the program runs on the
	// relation plugins (g3 reported an unsupported bound fragment).
	"plugins5_bound_tr_sparse.smt2": "sat\n(or (= (:var 0) #b10) (= (:var 0) #b01))\nsat\n(or (= (:var 0) #b01) (= (:var 0) #b10))\n",
	// fork fix #C (table_base::complement of several columns; z3 4.7.1 stops
	// on VERIFY(sig.first_functional() == 1)).
	"plugins4_doc_table_full_columns.smt2": "sat\n(and (= (:var 0) #b00)\n     (= (:var 1) #b01)\n     (or (and (= (:var 0) #b00) (= (:var 1) #b00) (= (:var 2) true))\n         (and (= (:var 0) #b00) (= (:var 1) #b01) (= (:var 2) true))\n         (and (= (:var 0) #b00) (= (:var 1) #b10) (= (:var 2) true))\n         (and (= (:var 0) #b00) (= (:var 1) #b11) (= (:var 2) true))\n         (and (= (:var 0) #b01) (= (:var 1) #b00) (= (:var 2) true))\n         (and (= (:var 0) #b01) (= (:var 1) #b01) (= (:var 2) true))\n         (and (= (:var 0) #b01) (= (:var 1) #b10) (= (:var 2) true))\n         (and (= (:var 0) #b01) (= (:var 1) #b11) (= (:var 2) true))\n         (and (= (:var 0) #b10) (= (:var 1) #b00) (= (:var 2) true))\n         (and (= (:var 0) #b10) (= (:var 1) #b01) (= (:var 2) true))\n         (and (= (:var 0) #b10) (= (:var 1) #b10) (= (:var 2) true))\n         (and (= (:var 0) #b10) (= (:var 1) #b11) (= (:var 2) true))\n         (and (= (:var 0) #b11) (= (:var 1) #b00) (= (:var 2) true))\n         (and (= (:var 0) #b11) (= (:var 1) #b01) (= (:var 2) true))\n         (and (= (:var 0) #b11) (= (:var 1) #b10) (= (:var 2) true))\n         (and (= (:var 0) #b11) (= (:var 1) #b11) (= (:var 2) true))))\n",
	// fork fix #B (a table_relation of a signature its table plugin cannot
	// handle gets the appropriate plugin's table; z3 4.7.1 segfaults).
	"plugins4_check_tr_sparse_mixed.smt2": "sat\n(or (= (:var 0) true) (= (:var 0) false))\n",
	// fork fix #A (check_relation_plugin offers no operation unless every
	// argument is a check_relation; z3 4.7.1 aborts with std::bad_cast):
	// a Bool table joined with a check_relation over udoc, and p_E_chk_bound.
	"plugins4_check_doc_mixed_join.smt2": "sat\n(and (= (:var 0) #b101)\n     (or (= (:var 0) #b000)\n         (= (:var 0) #b001)\n         (= (:var 0) #b010)\n         (= (:var 0) #b011)\n         (= (:var 0) #b100)\n         (= (:var 0) #b101)\n         (= (:var 0) #b110)\n         (= (:var 0) #b111)))\n",
	"plugins4_check_bound_mixed.smt2":    "(error \"query failed: operation was not verified\")\nunknown\n",
	// AUDIT.md FUZZ-F5 (relation plugins): check_relation over any relation
	// plugin, chosen by name (rel_context::updt_params): bound_relation and
	// interval_relation fail mk_empty's check (their empty relation's
	// formula is true); karr_relation without xform.karr and the bare table
	// name hashtable name no relation plugin (no base); tr_* is the table's
	// table_relation plugin.
	"plugins4_check_bound_empty.smt2":      "(error \"query failed: operation was not verified\")\nunknown\n",
	"plugins4_check_interval_rule.smt2":    "(error \"query failed: operation was not verified\")\nunknown\n",
	"plugins4_check_karr_no_xform.smt2":    "unknown\napproximated relations\n",
	"plugins4_check_karr_xform_bool.smt2":  "(error \"query failed: operation was not verified\")\nunknown\n",
	"plugins4_check_tr_sparse.smt2":        "sat\n(= (:var 0) #b00)\n",
	"plugins4_check_tr_hashtable.smt2":     "sat\n(or (= (:var 0) #b10) (= (:var 0) #b01))\n",
	"plugins4_check_hashtable_nobase.smt2": "sat\n(or (= (:var 0) #b01) (= (:var 0) #b10))\n",

	"plugins3_interval_filter_gt.smt2": "sat\n",
	"plugins3_interval_filter_ge.smt2": "sat\n",
	"plugins3_bound_filter_gt.smt2":    "sat\n",
	"plugins3_pentagon_filter_ge.smt2": "sat\n",
	// AUDIT.md FUZZ-F5 (relation plugins): doc and check_relation programs
	// with Int/Bool predicates and doc/table joins run the compiled route.
	// plugins3_doc_table_join: the product_relation union of the
	// udoc/table join results keeps no correlation between the columns, as
	// in z3 and the fork.
	"plugins3_check_doc_int.smt2":            "unsat\n",
	"plugins3_check_doc_mixed_int_bool.smt2": "sat\n",
	"plugins3_check_relation_favourite.smt2": "unknown\napproximated relations\n",
	"plugins3_doc_mixed_int_bool.smt2":       "sat\n",
	"plugins3_doc_table_join.smt2":           "sat\n(and (or (= (:var 0) #b11) (= (:var 0) #b01))\n     (or (and (= (:var 0) #b00) (= (:var 1) false))\n         (and (= (:var 0) #b11) (= (:var 1) true))\n         (and (= (:var 0) #b01) (= (:var 1) false))\n         (and (= (:var 0) #b11) (= (:var 1) false))\n         (and (= (:var 0) #b10) (= (:var 1) true))\n         (and (= (:var 0) #b10) (= (:var 1) false))\n         (and (= (:var 0) #b00) (= (:var 1) true))\n         (and (= (:var 0) #b01) (= (:var 1) true))))\n",
	"plugins3_doc_table_union_error.smt2":    "(error \"query failed: trying to perform unsupported union operation on relations of kinds doc, product_relation and doc\")\nunknown\n",
	"plugins3_requested_doc_int.smt2":        "unsat\n",
	// AUDIT.md FUZZ-F5 (relation plugins): sieve_relation in product
	// relations; product and sieve kinds (fork fixes: z3 4.7.1 segfaults on
	// the mixed Int/Bool programs).
	"plugins2_product_kind_spec.smt2":     "sat\n(or (and (= (:var 0) true) (= (:var 1) true))\n    (and (= (:var 0) false) (= (:var 1) true)))\n",
	"plugins2_sieve_negated_mixed.smt2":   "sat\n(or (= (:var 0) true) (= (:var 0) false))\n",
	"plugins2_sieve_join_answer.smt2":     "sat\n(or (and (= (:var 0) true) (= (:var 1) true))\n    (and (= (:var 0) true) (= (:var 1) false))\n    (and (= (:var 0) false) (= (:var 1) true))\n    (and (= (:var 0) false) (= (:var 1) false)))\n",
	"plugins2_sieve_interval_filter.smt2": "sat\n(or (= (:var 0) true) (= (:var 0) false))\n",
	"plugins2_sieve_product_kinds.smt2":   "sat\n(or (and (= (:var 0) true) (= (:var 1) false))\n    (and (= (:var 0) false) (= (:var 1) true)))\n",
	"plugins2_sieve_two_negations.smt2":   "sat\n(or (= (:var 0) true) (= (:var 0) false))\n",
	// AUDIT.md FUZZ-F5 (relation plugins): karr_relation_plugin, registered
	// with fixedpoint.xform.karr, in the compiled pipeline.
	"plugins_arith_karr_favourite_empty_body.smt2":    "unsat\n",
	"plugins_arith_karr_favourite_unbound_total.smt2": "unknown\napproximated relations\n",
	// plugins_doc 06: doc next to Int/Real plugin and product relations.
	"datalog_doc_int_unbound.smt2":         "unknown\napproximated relations\n",
	"datalog_doc_checked_int_unbound.smt2": "unknown\napproximated relations\n",
	"datalog_doc_unused_int_relation.smt2": "(error \"query failed: Guard expression is not handled(= (:var 1) (bvadd #b01 (:var 0)))\")\nunknown\n",
	// AUDIT.md FUZZ-F5 (relation plugins): several relation kinds make a
	// product_relation kind (rel_context::set_predicate_representation).
	"plugins_arith_product_table_interval.smt2": "unsat\n",
	"plugins_arith_product_interval_bound.smt2": "sat\n",
	// plugins_doc 04: bit-blast, Bool table relations next to udoc,
	// requested doc/table kinds, check_relation(doc) with another favourite.
	"datalog_doc_bit_blast.smt2":                  "sat\n(and (= (:var 0) true) (= (:var 1) false))\n",
	"datalog_doc_bool_tables.smt2":                "sat\n(= (:var 0) false)\nsat\nsat\n(= (:var 0) #b00)\n",
	"datalog_doc_requested.smt2":                  "sat\n(or (and (= (:var 0) #b001) (= (:var 1) #b010))\n    (and (= (:var 0) #b010) (= (:var 1) #b011))\n    (and (= (:var 0) #b001) (= (:var 1) #b011)))\n",
	"datalog_doc_explicit_table.smt2":             "sat\n(and (= (:var 0) #b001) (= (:var 1) #b011))\nsat\n(= (:var 0) #b011)\n",
	"datalog_doc_checked_interval_favourite.smt2": "sat\nsat\n(= (:var 0) #b01)\n",
	// AUDIT.md FUZZ-F5 (relation plugins): with fixedpoint.xform.karr the
	// Int/Real predicates still get bound/interval relations.
	"plugins_arith_karr_xform_bound_empty_body.smt2": "unsat\n",
	"plugins_arith_karr_xform_unbound_total.smt2":    "unknown\napproximated relations\n",
	// AUDIT.md FUZZ-F5 (relation plugins): Int/Real predicates use the
	// registered bound_relation/interval_relation plugins in the compiled
	// rule pipeline (rel_context, relation_manager::mk_*_fn).
	"plugins_arith_interval_empty_body.smt2":           "unsat\n",
	"plugins_arith_bound_empty_body.smt2":              "unsat\n",
	"plugins_arith_pentagon_unbound_total.smt2":        "unknown\napproximated relations\n",
	"plugins_arith_interval_negation_unsupported.smt2": "(error \"query failed: trying to perform unsupported filter_by_negation on relations of kinds interval_relation and interval_relation\")\nunknown\n",
	// AUDIT duality_iz3 round 2 (fork fix): a rewrite that two
	// propagate_values rounds mixed is renamed through the proof's other
	// hypothesis-free constant equations; err is reachable.
	"duality_iz3_second_round_rewrite.smt2": "sat\n",
	// AST-id fidelity (ast_ids batch 2): check_length_concat_concat builds
	// n1 = n2 before its conflict test; see ast_event_digests.txt.
	"str_concat_length_eq_atom_ids.smt2": "sat\n",
	// AUDIT duality_iz3 (fork fix): iZ3 proves a rewrite or and-elim on a
	// formula that propagate_values mixed across frames by renaming the
	// substituted constants back (rewrite singleton and, flattened and,
	// => true; mixed conjunction elimination without localization).
	"duality_iz3_mixed_rewrite.smt2":  "unsat\n(fixedpoint \n(define-fun err () Bool\n  false)\n(define-fun @Fail!0 () Bool\n  false)\n(define-fun q0 ((x!0 Int)) Bool\n  (or (= x!0 0) (= x!0 1)))\n(define-fun q1 ((x!0 Int)) Bool\n  false)\n)\n\n",
	"duality_iz3_singleton_and.smt2":  "unsat\n(fixedpoint \n(define-fun err () Bool\n  false)\n(define-fun @Fail!1 () Bool\n  false)\n(define-fun q0 ((x!0 Int)) Bool\n  (= x!0 1))\n(define-fun q2 ((x!0 Int)) Bool\n  (= x!0 1))\n(define-fun q1 ((x!0 Int)) Bool\n  false)\n)\n\n",
	"duality_iz3_mixed_and_elim.smt2": "unsat\n(fixedpoint \n(define-fun err () Bool\n  false)\n(define-fun @Fail!0 () Bool\n  false)\n(define-fun q0 ((x!0 Int)) Bool\n  (= x!0 2))\n(define-fun q2 ((x!0 Int)) Bool\n  false)\n)\n\n",
	"duality_iz3_flattened_and.smt2":  "unsat\n(fixedpoint \n(define-fun err () Bool\n  false)\n(define-fun @Fail!0 () Bool\n  false)\n(define-fun inv ((x!0 Int) (x!1 Int)) Bool\n  (or (and (= x!1 5) (= x!0 0)) (not (>= x!0 11))))\n(define-fun aux ((x!0 Int)) Bool\n  true)\n)\n\n",
	// plugins_doc: check_relation_plugin over udoc_plugin.
	"datalog_doc_checked_negation_guard.smt2":   "sat\n(or (and (= (:var 0) #x3) (= (:var 1) #x3))\n    (and (= (:var 0) #x2) (= (:var 1) #x3)))\n",
	"datalog_doc_checked_negation_partial.smt2": "sat\n(or (and (= (:var 0) #b001) (= (:var 1) #b010))\n    (and (= (:var 0) #b011) (= (:var 1) #b010))\n    (and (= (:var 0) #b010) (= (:var 1) #b001)))\n",
	// plugins_doc: udoc_plugin relations run through the compiled
	// instructions (relation_manager relation-level dispatch).
	"datalog_doc_plugin_closure.smt2":           "sat\n(or (and (= (:var 0) #x1) (= (:var 1) #x2))\n    (and (= (:var 0) #x2) (= (:var 1) #x3))\n    (and (= (:var 0) #x3) (= (:var 1) #x4))\n    (and (= (:var 0) #x4) (= (:var 1) #x1))\n    (and (= (:var 0) #x5) (= (:var 1) #x5))\n    (and (= (:var 0) #x4) (= (:var 1) #x2))\n    (and (= (:var 0) #x1) (= (:var 1) #x3))\n    (and (= (:var 0) #x2) (= (:var 1) #x4))\n    (and (= (:var 0) #x3) (= (:var 1) #x1))\n    (and (= (:var 0) #x3) (= (:var 1) #x2))\n    (and (= (:var 0) #x4) (= (:var 1) #x3))\n    (and (= (:var 0) #x1) (= (:var 1) #x4))\n    (and (= (:var 0) #x2) (= (:var 1) #x1))\n    (and (= (:var 0) #x2) (= (:var 1) #x2))\n    (and (= (:var 0) #x3) (= (:var 1) #x3))\n    (and (= (:var 0) #x4) (= (:var 1) #x4))\n    (and (= (:var 0) #x1) (= (:var 1) #x1)))\n",
	"datalog_doc_plugin_negation_guard.smt2":    "sat\n(or (and (= (:var 0) #x3) (= (:var 1) #x3))\n    (and (= (:var 0) #x2) (= (:var 1) #x3)))\n",
	"datalog_doc_plugin_identical_extract.smt2": "sat\n(or (= (:var 0) #x5) (= (:var 0) #x3))\nsat\n(= (:var 0) #x2)\n",
	"datalog_doc_plugin_negation_partial.smt2":  "sat\n(or (and (= (:var 0) #b001) (= (:var 1) #b010))\n    (and (= (:var 0) #b011) (= (:var 1) #b010))\n    (and (= (:var 0) #b010) (= (:var 1) #b001)))\n",
	"datalog_doc_plugin_concat_range.smt2":      "sat\n(or (= (:var 0) #x34) (= (:var 0) #x12))\nsat\n(or (= (:var 0) #x1) (= (:var 0) #x3))\n",
	"datalog_doc_plugin_nullary.smt2":           "sat\n(= (:var 0) #b10)\nsat\n",
	// duality_itp_sat round 2: a quantified background axiom reached
	// backgroundLiteralProofs, which asked a quantifier for its family id; the
	// derivation printing failed with "AST source precondition".
	"duality_quantified_axiom_certificate.smt2": "sat\n(derivation\n(step s!5 (p 0)\n rule!1  (subst\n    (= x 0)\n  )\n  (labels  )\n  (ref   ))\n(step s!4 (p 2)\n rule!2  (subst\n    (= x 0)\n    (= y 2)\n  )\n  (labels  )\n  (ref  s!5  ))\n(step s!3 (p 4)\n rule!2  (subst\n    (= x 2)\n    (= y 4)\n  )\n  (labels  )\n  (ref  s!4  ))\n(step s!2 (err)\n rule!3  (subst\n    (= x 4)\n  )\n  (labels  )\n  (ref  s!3  ))\n(step s!1 (@Fail!0)\n rule!4  (subst\n  )\n  (labels  )\n  (ref  s!2  ))\n)\n(model \n\"@under2 -> false\n@b_2 -> true\n@b_1 -> true\n@under4 -> false\n@b_3 -> true\n@b_5 -> true\n@under5 -> false\n@under3 -> false\n@b_4 -> true\nf -> {\n  0 -> 2\n  else -> 4\n}\n\")\n\n",
	// duality_itp_sat round 2: an and axiom with a quantified conjunct.
	"duality_quantified_axiom_conjunct_certificate.smt2": "sat\n(derivation\n(step s!5 (p 0)\n rule!1  (subst\n    (= x 0)\n  )\n  (labels  )\n  (ref   ))\n(step s!4 (p 2)\n rule!2  (subst\n    (= x 0)\n    (= y 2)\n  )\n  (labels  )\n  (ref  s!5  ))\n(step s!3 (p 4)\n rule!2  (subst\n    (= x 2)\n    (= y 4)\n  )\n  (labels  )\n  (ref  s!4  ))\n(step s!2 (err)\n rule!3  (subst\n    (= x 4)\n  )\n  (labels  )\n  (ref  s!3  ))\n(step s!1 (@Fail!0)\n rule!4  (subst\n  )\n  (labels  )\n  (ref  s!2  ))\n)\n(model \n\"@under2 -> false\n@b_2 -> true\n@b_1 -> true\n@under4 -> false\n@b_3 -> true\nc -> 1\n@b_5 -> true\n@under5 -> false\n@under3 -> false\n@b_4 -> true\nf -> {\n  0 -> 2\n  else -> 4\n}\n\")\n\n",
	// duality_itp_sat (fork fix): Duality's solvers check only itp quantifiers
	// with MBQI, so z3 4.7.1 answered sat for err <- p(x) & forall z. z > x;
	// validate_counterexample rejects the derivation: incompleteness.
	"duality_itp_unchecked_sat.smt2": "(error \"query failed: incompleteness\")\nunknown\n",
	// duality_itp_sat (fork fix): err <- forall y. y > 0 => p(y), p = {1}; the
	// sat derivation does not derive p for every positive y: incompleteness.
	"duality_itp_relation_under_forall.smt2": "(error \"query failed: incompleteness\")\nunknown\n",
	// duality_itp_sat (fork fix): a quantified rule whose derivation holds keeps
	// its sat and certificate after validate_counterexample.
	"duality_itp_valid_quantified_sat.smt2": "sat\n(derivation\n(step s!3 (p 0)\n rule!1  (subst\n    (= x 0)\n  )\n  (labels  )\n  (ref   ))\n(step s!2 (err)\n rule!3  (subst\n    (= x 0)\n  )\n  (labels  )\n  (ref  s!3  ))\n(step s!1 (@Fail!0)\n rule!4  (subst\n  )\n  (labels  )\n  (ref  s!2  ))\n)\n(model \n\"@under2 -> false\n@b_2 -> true\n@b_3 -> true\n@b_1 -> true\n@under3 -> false\nz!3 -> 1\n\")\n\n",
	// duality_itp_sat (fork fix): a quantified background axiom; the derivation
	// is validated with the axiom and stays sat.
	"duality_itp_quantified_axiom.smt2": "sat\n",
	// propagate_length asserts m.mk_and(n, items) -> |concat| = k: one leaf
	// gives the premise (and x), not x (z3str3 model choice followed it).
	"str_z3str3_length_popup_and.smt2": "sat\n(model \n  (define-fun b () String\n    \"Dzzzz\")\n  (define-fun a () String\n    \"Dzz\")\n  (define-fun d () String\n    \"\")\n  (define-fun y () String\n    \"zzD\")\n)\n",
	// Fork fix (owner decision 2026-11-15): theory_str orders its expression-keyed
	// std::map/std::set containers by AST id, not heap address.
	"str_z3str3_id_order.smt2": "sat\n(model \n  (define-fun c () String\n    \"abcabcabcabcabc\")\n  (define-fun y () String\n    \"abcabc\")\n  (define-fun d () String\n    \"abcabcabcabcabc\")\n  (define-fun x () String\n    \"abcabcabc\")\n  (define-fun a () String\n    \"bc\")\n)\n",
	// rlimit_agree2: the limit is reached in max_bv_sharing inside the
	// inc_sat_solver's preprocessing; internalize_goal catches only tactic
	// exceptions, so the rewriter exception escapes optimize() and
	// cmd_context::check_sat reports it while m_check_sat_result is the opt
	// context (m_solver's reason, opt statistics).
	"opt_rlimit_sat_preprocess_escape.smt2": "(error \"line 5 column 10: max. resource limit exceeded\")\n(:reason-unknown \"no reason given\")\n(objectives\n (  (interval 0 21))\n)\n",
	// Duality zbug round 3 (fork fix): err <- forall z. p(z) with p = {1}; the
	// infeasible candidate comes back unchanged, so Duality reports incompleteness
	// (z3 4.7.1 livelocks; g3 answered an unsound sat with param-less edge solvers).
	"duality_quantified_body_incompleteness.smt2": "(error \"query failed: incompleteness\")\nunknown\n",
	// gaps_misc2: opt::context display_assignment and get_model after an optimize()
	// that threw or stopped undecided; cmd_context::check_sat rethrows the
	// exception as a cmd_exception.
	"opt_lex_exception_objectives_display.smt2":       "(error \"line 11 column 10: max. resource limit exceeded\")\n(objectives\n (p  (interval 0 1))\n (x  (interval 7 0))\n (y  (interval 7 0))\n)\n(error \"line 13 column 10: model is not available\")\n(error \"line 14 column 10: max. resource limit exceeded\")\n(objectives\n (p  (interval 0 1))\n (x  (interval 7 0))\n (y  (interval 7 0))\n)\n(error \"line 16 column 10: max. resource limit exceeded\")\n(objectives\n (p  (interval 0 1))\n (x  (interval 7 0))\n (y  (interval 7 0))\n)\n(error \"line 18 column 10: max. resource limit exceeded\")\n",
	"opt_pareto_undecided_initial_model_display.smt2": "unknown\n(objectives\n (p  (interval 0 1))\n (x  (interval 7 4))\n (y  (interval 7 0))\n)\n(model \n  (define-fun x () Int\n    4)\n  (define-fun y () Int\n    0)\n  (define-fun a () Bool\n    false)\n)\nunknown\n(objectives\n (p  (interval 0 1))\n (x  (interval 7 4))\n (y  (interval 7 0))\n)\nunknown\n(objectives\n (p  (interval 0 1))\n (x  (interval 7 3))\n (y  (interval 7 0))\n)\nunknown\n",
	"opt_box_exception_bounds_display.smt2":           "(error \"line 12 column 10: max. resource limit exceeded\")\n(objectives\n (x  (interval (* (- 1) oo) 0))\n (y  (interval 0 oo))\n (z  (interval (+ (/ 15.0 2.0) (* (- 1.0) epsilon)) oo))\n ((+ x y)  (interval (* (- 1) oo) 0))\n)\n(model \n  (define-fun z () Real\n    0.0)\n  (define-fun y () Int\n    0)\n  (define-fun x () Int\n    0)\n)\nunknown\n(objectives\n (x  (interval (* (- 1) oo) 0))\n (y  (interval 0 oo))\n (z  (interval (+ (/ 15.0 2.0) (* (- 1.0) epsilon)) oo))\n ((+ x y)  (interval (* (- 1) oo) 0))\n)\nunknown\n(objectives\n (x  (interval (* (- 1) oo) 0))\n (y  (interval 0 oo))\n (z  (interval (+ (/ 15.0 2.0) (* (- 1.0) epsilon)) oo))\n ((+ x y)  (interval (* (- 1) oo) 0))\n)\n",

	// Duality zbug round 2 (fork fix): get_proof hyper-resolve steps carry the
	// substitution in variable order, literal positions and the false head.
	"duality_get_proof_hyper_resolve.smt2": "unsat\n((proof\n(let (($x32 (forall ((x Int) (y Int) )(! (let (($x30 (q0 x y)))\n (=> (and (= x 2) (= y 7)) $x30)) :qid k!4))\n ))\n (let (($x69 (forall ((k!10 Int) (k!00 Int) )(=> (and (> k!10 1) (q0 k!10 k!00)) false))\n ))\n ((_ hyper-res 7 2 2 0) (asserted $x69) ((_ hyper-res 7 2) (asserted $x32) (q0 2 7)) false)))))\n\n",
	// Duality zbug round 2 (fork fix): after RemoveDeadNodes each edge prints
	// its own clause's variables.
	"duality_certificate_dead_edge.smt2": "sat\n(derivation\n(step s!3 (q0 1)\n rule!1  (subst\n    (= x 1)\n  )\n  (labels  )\n  (ref   ))\n(step s!2 (err)\n rule!4  (subst\n    (= x 1)\n  )\n  (labels  )\n  (ref  s!3  ))\n(step s!1 (@Fail!0)\n rule!5  (subst\n  )\n  (labels  )\n  (ref  s!2  ))\n)\n(model \n\"@b_2 -> true\n@b_3 -> true\n@under2 -> false\n@b_1 -> true\n@under3 -> false\n\")\n\n",
	// Duality zbug round 2: background axioms reach only the interpolating
	// solver, not aux_solver, so covering checks ignore them as in z3.
	"duality_background_large_distinct.smt2": "unsat\n(fixedpoint \n(define-fun err () Bool\n  (= c0 c1))\n(define-fun @Fail!3 () Bool\n  (= c0 c1))\n(define-fun q ((x!0 Int)) Bool\n  (= x!0 c0))\n)\n\nunsat\n(fixedpoint \n(define-fun err () Bool\n  false)\n(define-fun @Fail!27 () Bool\n  false)\n(define-fun q ((x!0 Int)) Bool\n  (= x!0 c0))\n)\n\n",
	"duality_certificate_background_witness.smt2": "sat\n(derivation\n(step s!2 (q 0)\n rule!1  (subst\n    (= x 0)\n  )\n  (labels  )\n  (ref   ))\n(step s!1 (@Fail!0)\n rule!3  (subst\n  )\n  (labels  )\n  (ref  s!2  ))\n)\n(model \n\"@b_2 -> true\nc0 -> 0\n@under2 -> false\nk!0!3 -> 0\n@b_1 -> true\nc1 -> (- 1)\n\")\n\nunsat\n(fixedpoint \n(define-fun err () Bool\n  (= c0 c1))\n(define-fun @Fail!8 () Bool\n  (= c0 c1))\n(define-fun q ((x!0 Int)) Bool\n  (= x!0 c0))\n)\n\n",
	"duality_validate_counterexample_lifetimes.smt2": "sat\nunsat\n",
	"duality_background_axiom_cover.smt2":    "unsat\n(fixedpoint \n(define-fun err () Bool\n  (= c0 c1))\n(define-fun @Fail!0 () Bool\n  (= c0 c1))\n(define-fun q ((x!0 Int)) Bool\n  (= x!0 c0))\n)\n\n",
	// AUDIT.md muz_fp_01-F6: check_relation tr_bitvector publishes bitvector_table order.
	"fp_datalog_check_relation_tr_bitvector.smt2": "sat\n(or (= (:var 0) #b01) (= (:var 0) #b10))\nsat\n(or (and (= (:var 0) #x3) (= (:var 1) #x1))\n    (and (= (:var 0) #x7) (= (:var 1) #x1))\n    (and (= (:var 0) #x9) (= (:var 1) #x1))\n    (and (= (:var 0) #x9) (= (:var 1) #x3))\n    (and (= (:var 0) #x3) (= (:var 1) #x7))\n    (and (= (:var 0) #x9) (= (:var 1) #x7)))\n",
	// AUDIT.md muz_fp_01-F6: check_relation tr_bitvector over a hashtable default.
	"fp_datalog_check_relation_tr_bitvector_hashtable.smt2": "sat\n(or (= (:var 0) #b01) (= (:var 0) #b10))\nsat\n(or (and (= (:var 0) #x3) (= (:var 1) #x1))\n    (and (= (:var 0) #x7) (= (:var 1) #x1))\n    (and (= (:var 0) #x9) (= (:var 1) #x1))\n    (and (= (:var 0) #x9) (= (:var 1) #x3))\n    (and (= (:var 0) #x3) (= (:var 1) #x7))\n    (and (= (:var 0) #x9) (= (:var 1) #x7)))\n",
	// AUDIT.md muz_fp_01-F6: default_table_checked with bitvector primary and sparse checker.
	"datalog_default_table_checked_bitvector_sparse.smt2": "sat\n(or (= (:var 0) #b01) (= (:var 0) #b10))\nsat\n(or (and (= (:var 0) #x3) (= (:var 1) #x1))\n    (and (= (:var 0) #x7) (= (:var 1) #x1))\n    (and (= (:var 0) #x9) (= (:var 1) #x1))\n    (and (= (:var 0) #x9) (= (:var 1) #x3))\n    (and (= (:var 0) #x3) (= (:var 1) #x7))\n    (and (= (:var 0) #x9) (= (:var 1) #x7)))\n",
	// AUDIT.md muz_fp_01-F6: sparse primary with a bitvector default_table_checker.
	"datalog_default_table_checker_bitvector.smt2": "sat\n(or (= (:var 0) #b01) (= (:var 0) #b10))\nsat\n(or (and (= (:var 0) #x9) (= (:var 1) #x3))\n    (and (= (:var 0) #x3) (= (:var 1) #x7))\n    (and (= (:var 0) #x7) (= (:var 1) #x1))\n    (and (= (:var 0) #x9) (= (:var 1) #x7))\n    (and (= (:var 0) #x3) (= (:var 1) #x1))\n    (and (= (:var 0) #x9) (= (:var 1) #x1)))\n",
	// AUDIT.md muz_fp_01-F6: check_relation check over the bitvector/sparse default_table_checked pair.
	"datalog_check_relation_check_bitvector_pair.smt2": "sat\n(or (= (:var 0) #b01) (= (:var 0) #b10))\nsat\n(or (and (= (:var 0) #x3) (= (:var 1) #x1))\n    (and (= (:var 0) #x7) (= (:var 1) #x1))\n    (and (= (:var 0) #x9) (= (:var 1) #x1))\n    (and (= (:var 0) #x9) (= (:var 1) #x3))\n    (and (= (:var 0) #x3) (= (:var 1) #x7))\n    (and (= (:var 0) #x9) (= (:var 1) #x7)))\n",
	// AUDIT.md muz_fp_03-F5: default_table_join_fn of two bitvector tables whose 36-bit result goes to sparse.
	"datalog_default_table_bitvector_sparse_join.smt2": "sat\n(or (and (= (:var 0) #x07)\n         (= (:var 1) #x01)\n         (= (:var 2) #x07)\n         (= (:var 3) #x01))\n    (and (= (:var 0) #x05)\n         (= (:var 1) #x03)\n         (= (:var 2) #x07)\n         (= (:var 3) #x01))\n    (and (= (:var 0) #x03)\n         (= (:var 1) #x07)\n         (= (:var 2) #x07)\n         (= (:var 3) #x01))\n    (and (= (:var 0) #x07)\n         (= (:var 1) #x01)\n         (= (:var 2) #x05)\n         (= (:var 3) #x03))\n    (and (= (:var 0) #x05)\n         (= (:var 1) #x03)\n         (= (:var 2) #x05)\n         (= (:var 3) #x03))\n    (and (= (:var 0) #x03)\n         (= (:var 1) #x07)\n         (= (:var 2) #x05)\n         (= (:var 3) #x03))\n    (and (= (:var 0) #x07)\n         (= (:var 1) #x01)\n         (= (:var 2) #x03)\n         (= (:var 3) #x07))\n    (and (= (:var 0) #x05)\n         (= (:var 1) #x03)\n         (= (:var 2) #x03)\n         (= (:var 3) #x07))\n    (and (= (:var 0) #x03)\n         (= (:var 1) #x07)\n         (= (:var 2) #x03)\n         (= (:var 3) #x07)))\n",
	// AUDIT.md muz_fp_03-F5: bitvector_table iterates by encoded offset (last column most significant).
	"datalog_default_table_bitvector.smt2": "sat\n(or (and (= (:var 0) #x3) (= (:var 1) #x1))\n    (and (= (:var 0) #x7) (= (:var 1) #x1))\n    (and (= (:var 0) #x9) (= (:var 1) #x1))\n    (and (= (:var 0) #x9) (= (:var 1) #x3))\n    (and (= (:var 0) #x1) (= (:var 1) #x5))\n    (and (= (:var 0) #x3) (= (:var 1) #x5))\n    (and (= (:var 0) #x7) (= (:var 1) #x5))\n    (and (= (:var 0) #x9) (= (:var 1) #x5))\n    (and (= (:var 0) #xc) (= (:var 1) #x5))\n    (and (= (:var 0) #x3) (= (:var 1) #x7))\n    (and (= (:var 0) #x9) (= (:var 1) #x7))\n    (and (= (:var 0) #x1) (= (:var 1) #xc))\n    (and (= (:var 0) #x3) (= (:var 1) #xc))\n    (and (= (:var 0) #x7) (= (:var 1) #xc))\n    (and (= (:var 0) #x9) (= (:var 1) #xc)))\n",
	// AUDIT.md muz_fp_03-F5: a nullary bitvector_table in rule bodies.
	"datalog_default_table_bitvector_nullary_body.smt2": "sat\n(or (and (= (:var 0) #b011) (= (:var 1) #b001))\n    (and (= (:var 0) #b101) (= (:var 1) #b001))\n    (and (= (:var 0) #b111) (= (:var 1) #b001))\n    (and (= (:var 0) #b101) (= (:var 1) #b011))\n    (and (= (:var 0) #b001) (= (:var 1) #b110))\n    (and (= (:var 0) #b011) (= (:var 1) #b110))\n    (and (= (:var 0) #b101) (= (:var 1) #b110))\n    (and (= (:var 0) #b111) (= (:var 1) #b110))\n    (and (= (:var 0) #b011) (= (:var 1) #b111))\n    (and (= (:var 0) #b101) (= (:var 1) #b111)))\n",
	// AUDIT.md muz_fp_03-F5: negation and an interpreted filter over bitvector tables.
	"datalog_default_table_bitvector_negation.smt2": "sat\n(or (and (= (:var 0) #x5) (= (:var 1) #x1))\n    (and (= (:var 0) #xc) (= (:var 1) #x1))\n    (and (= (:var 0) #x5) (= (:var 1) #x3))\n    (and (= (:var 0) #xc) (= (:var 1) #x3))\n    (and (= (:var 0) #xc) (= (:var 1) #x7))\n    (and (= (:var 0) #xc) (= (:var 1) #x9)))\n",
	// AUDIT.md muz_fp_03-F5: a BV16 x BV4 bitvector_table (22 bits).
	"datalog_default_table_bitvector_bv16.smt2": "sat\n(or (and (= (:var 0) #x1) (= (:var 1) #x0007))\n    (and (= (:var 0) #x3) (= (:var 1) #x0009))\n    (and (= (:var 0) #x7) (= (:var 1) #x0103))\n    (and (= (:var 0) #xc) (= (:var 1) #xf001)))\n",
	// AUDIT.md muz_fp_03-F5: BV16 pairs need 34 bits; the bitvector favourite falls through to sparse.
	"datalog_default_table_bitvector_wide.smt2": "sat\n(or (and (= (:var 0) #x0009) (= (:var 1) #x0003))\n    (and (= (:var 0) #x0003) (= (:var 1) #x0107))\n    (and (= (:var 0) #x0107) (= (:var 1) #x0001))\n    (and (= (:var 0) #x0001) (= (:var 1) #x000c))\n    (and (= (:var 0) #x0009) (= (:var 1) #x0107))\n    (and (= (:var 0) #x0003) (= (:var 1) #x0001))\n    (and (= (:var 0) #x0107) (= (:var 1) #x000c))\n    (and (= (:var 0) #x0009) (= (:var 1) #x0001))\n    (and (= (:var 0) #x0003) (= (:var 1) #x000c))\n    (and (= (:var 0) #x0009) (= (:var 1) #x000c)))\n",
	// AUDIT.md muz_fp_03-F5: Bool and BV3 columns in one bitvector_table.
	"datalog_default_table_bitvector_bool.smt2": "sat\n(or (and (= (:var 0) #b011) (= (:var 1) false))\n    (and (= (:var 0) #b101) (= (:var 1) true)))\n",
	// AUDIT.md muz_fp_03-F5: tr_sparse interval_relation on an all-finite signature falls through to the bitvector favourite.
	"datalog_sparse_interval_finite_only_bitvector.smt2": "sat\n(or (and (= (:var 0) #b001) (= (:var 1) #b001))\n    (and (= (:var 0) #b010) (= (:var 1) #b001))\n    (and (= (:var 0) #b011) (= (:var 1) #b001))\n    (and (= (:var 0) #b001) (= (:var 1) #b010))\n    (and (= (:var 0) #b010) (= (:var 1) #b010))\n    (and (= (:var 0) #b011) (= (:var 1) #b010))\n    (and (= (:var 0) #b001) (= (:var 1) #b011))\n    (and (= (:var 0) #b010) (= (:var 1) #b011))\n    (and (= (:var 0) #b011) (= (:var 1) #b011)))\n",
	// A parametric define-sort body is a psort_app: (List T) over the formal
	// T declares no functions; each use declares its instance's (zbug_crashes
	// round 3, pdecl_manager::instantiate_datatype / notify_new_dt).
	"define_sort_parametric_datatype_alias.smt2": "sat\n(model \n  (define-fun w () (List Real)\n    (insert (/ 5.0 2.0) (as nil (List Real))))\n  (define-fun z () (List (Array Int Bool))\n    (insert (_ as-array k!0) (as nil (List (Array Int Bool)))))\n  (define-fun k!0 ((x!0 Int)) Bool\n    (ite (= x!0 1) true\n      true))\n)\nsat\n(model \n  (define-fun z () (List (List Int))\n    (as nil (List (List Int))))\n)\n",
	// muz_small_01-F5 reproduction: work input horn3.smt2 (HORN logic, nonlinear
	// BMC); same bug as z3_bug_bmc_nonlinear_head_vars (fork fix #B).
	"z3_bug_bmc_nonlinear_horn.smt2": "unsat\n",
	// muz_pdr_02-F2 (fork fix 50): with the boogie_proof debug prints removed
	// (fork fix #C, upstream 73a24ca0a), z3 prints the certificate as g3 does.
	"z3_bug_pdr_boogie_without_proof_trace.smt2": "sat\n(derivation\n(step\n s!0 (inv 0)\n null\n (subst)\n (labels)\n (ref)\n)\n(step\n s!1 (inv 1)\n null\n (subst\n  (= B 0)\n  (= A 1))\n (labels)\n (ref s!0)\n)\n(step\n s!2 (inv 2)\n null\n (subst\n  (= B 0)\n  (= A 1))\n (labels)\n (ref s!1)\n)\n(step\n s!3 query!0\n null\n (subst\n  (= B 0)\n  (= A 1))\n (labels)\n (ref s!2)\n)\n)\n\n",
	// muz_small_01-F9 (fork fix 17): the DDNF rule dump goes to the shell's
	// stdout, as dump_rules writes to std::cout.
	"z3_bug_ddnf_extract_width.smt2": "(declare-rel q ())\n(declare-rel p ((_ BitVec 2)))\n(declare-var A (_ BitVec 2))\n(rule (=> (= A #b01) (p A)))\n(rule (=> (and (p A) (or (= A #b01) (= A #b10))) q))\n(query q)\nunknown\ndone\n",
	// muz_small_01-F5 reproduction, muz_fp_01 notes: nonlinear BMC binds head
	// variables and asserts unproved rules (fork fix #B; z3 4.7.1 segfaults).
	"z3_bug_bmc_nonlinear_head_vars.smt2":       "sat\n(let ((a!1 (forall ((A Int) (B Int))\n             (=> (and (p A) (p B) (= A (+ 1 B))) (query!0 B))))\n      (a!2 (forall ((A Int) (B Int))\n             (=> (and (p B) (not (<= 3 B)) (= A (+ 1 B))) (p A)))))\n  (hyper-res (asserted a!1)\n             (hyper-res (asserted a!2) (asserted (p 0)) (p 1))\n             (asserted (p 0))\n             (query!0 0)))\n",
	"z3_bug_bmc_nonlinear_quantified_tail.smt2": "sat\n(let ((a!1 (forall ((A Int)) (=> (p A) (query!0 A)))))\n  ((_ hyper-res 1 0)\n    (hyper-res (asserted a!1) a!1)\n    (asserted (p 0))\n    (query!0 0)))\n\nsat\n(let ((a!1 (asserted (forall ((A Int)) (=> (r A) (query!43 A)))))\n      (a!2 (forall ((A Int) (B Int))\n             (let ((a!1 (forall ((z Int)) (=> (> z 0) (> (+ z B) 0)))))\n               (=> (and (p B) (p A) (= A (+ B 1)) (= a!1 true)) (r B)))))\n      (a!3 (forall ((A Int) (B Int))\n             (=> (and (p B) (not (<= 3 B)) (= A (+ 1 B))) (p A)))))\n(let ((a!4 (hyper-res (asserted a!2)\n                      (asserted (p 0))\n                      (hyper-res (asserted a!3) (asserted (p 0)) (p 1))\n                      (r 0))))\n  (hyper-res a!1 a!4 (query!43 0))))\n",
	// muz_small_01-F8 follow-up: QBMC hyper-resolution positions (1,0),
	// upstream 784b613b5 and fork fix #A; z3 4.7.1 prints (0,1).
	"z3_bug_qbmc_hyper_res_positions.smt2": "sat\n(let ((a!1 (forall ((A Int)) (=> (p A) (query!0 A)))))\n  ((_ hyper-res 1 0)\n    (hyper-res (asserted a!1) a!1)\n    (asserted (p 0))\n    (query!0 0)))\n\n",
	// AUDIT.md tactic_top_01-F1: the subgoals of split-clause are an OR-decomposition;
	// a decided-sat branch decides the goal (fork fix of and_then_tactical and
	// repeat_tactical: result.reset() before pushing the sat goal).
	"and_then_sat_branch_decides_goal.smt2": "(goals\n(goal\n  :precision precise :depth 2)\n)\nsat\n(model \n  (define-fun y () Int\n    3)\n)\ntrue\nsat\n(model \n  (define-fun y () Int\n    3)\n)\ntrue\n",
	"repeat_sat_branch_decides_goal.smt2":   "(goals\n(goal\n  :precision precise :depth 2)\n)\nsat\n(model \n  (define-fun y () Int\n    3)\n)\ntrue\n",
	// AUDIT.md ast_05-F2: no one-Real to_fp (upstream z3; fork fixed).
	"fpa_to_fp_one_real.smt2": "(error \"line 5 column 31: Unexpected argument combination for (_ to_fp eb sb). Supported argument combinations are: ((_ BitVec 1) (_ BitVec eb) (_ BitVec sb-1)), (_ BitVec (eb+sb)), (RoundingMode (_ BitVec (eb+sb))), (RoundingMode (_ FloatingPoint eb' sb')), (RoundingMode Int Real), (RoundingMode Real Int), (RoundingMode Int), and (RoundingMode Real).\")\n(error \"line 6 column 29: Unexpected argument combination for (_ to_fp eb sb). Supported argument combinations are: ((_ BitVec 1) (_ BitVec eb) (_ BitVec sb-1)), (_ BitVec (eb+sb)), (RoundingMode (_ BitVec (eb+sb))), (RoundingMode (_ FloatingPoint eb' sb')), (RoundingMode Int Real), (RoundingMode Real Int), (RoundingMode Int), and (RoundingMode Real).\")\nunknown\n(error \"line 9 column 28: Unexpected argument combination for (_ to_fp eb sb). Supported argument combinations are: ((_ BitVec 1) (_ BitVec eb) (_ BitVec sb-1)), (_ BitVec (eb+sb)), (RoundingMode (_ BitVec (eb+sb))), (RoundingMode (_ FloatingPoint eb' sb')), (RoundingMode Int Real), (RoundingMode Real Int), (RoundingMode Int), and (RoundingMode Real).\")\n(fp #b0 #b011 #b10)\n",
	// find_mutexes reads binary watch literals only (statistics in
	// lemma_gc_statistics_vectors_test.go).
	"opt_find_mutexes_no_binary_opt.smt2": "sat\n(objectives\n ( 3)\n)\n(model \n  (define-fun b () Bool\n    false)\n  (define-fun a () Bool\n    true)\n  (define-fun c () Bool\n    false)\n)\n",
	// z3 4.7.1 bugs fixed in the C++ fork (FORK_BUGFIXES.md): build/z3 is rebuilt
	// from the fork, so these are checked against it like any other vector.
	// qe-sat VERIFY on a canceled projection check (gaps_misc2; fork fix 95).
	"z3_bug_qe_sat_projection_canceled.smt2":            "unknown\n(:reason-unknown \"max. resource limit exceeded\")\n",
	"z3_bug_sortmax_uninit_cmp.smt2":                    "sat\n(objectives\n ( 5)\n)\n(model \n  (define-fun d () Bool\n    true)\n  (define-fun b () Bool\n    true)\n  (define-fun a () Bool\n    false)\n  (define-fun c () Bool\n    false)\n)\n", // opt_01 sortmax psort_nw m_t (fork fix #A)
	"z3_bug_datatype_inst_after_pop.smt2":               "sat\nsat\n",
	"z3_bug_define_sort_alias_after_pop.smt2":           "sat\nsat\n",
	"z3_bug_get_value_max_steps.smt2":                   "sat\n((error \"line 7 column 38: max. steps exceeded\")\n((x 1))\n(((+ x y 1 (* 2 x) (* 3 y)) 0))\n",
	"z3_bug_bvarray2uf_quantifier.smt2":                 "(error \"line 5 column 17: not handled by bvarray2uf\")\n(error \"tactic failed: not handled by bvarray2uf\")\n(error \"line 9 column 17: not handled by bvarray2uf\")\n",
	"z3_bug_symmetry_reduce_quantified.smt2":            "(error \"tactic failed: symmetry_reduce does not apply to quantified goals\")\nsat\nunknown\n",
	"z3_bug_sine_filter_component.smt2":                 "(goals\n(goal\n  :precision over :depth 1)\n)\n(goals\n(goal\n  (> x 0)\n  :precision over :depth 1)\n)\n",
	"z3_bug_elim_small_bv.smt2":                         "(goals\n(goal\n  (forall ((z Int)) (<= x z))\n  :precision precise :depth 1)\n)\n(goals\n(goal\n  false\n  :precision precise :depth 1)\n)\nunsat\n(goals\n(goal\n  (forall ((y (_ BitVec 2))) (q y))\n  :precision precise :depth 1)\n)\n(goals\n(goal\n  (q #b00)\n  (q #b01)\n  (q #b10)\n  (q #b11)\n  :precision precise :depth 1)\n)\n",
	"elim_small_bv_max_steps_simplifier.smt2":           "(goals\n(goal\n  (forall ((x (_ BitVec 2)) (y (_ BitVec 2)) (z (_ BitVec 2))) (p x y z))\n  (forall ((x (_ BitVec 2))) (q x))\n  :precision precise :depth 1)\n)\n",
	"z3_bug_rec_fun_model_eval.smt2":                    "sat\n(((even 0) true)\n ((even 5) false)\n ((odd 5) true))\n",
	"z3_bug_datatype_param_size_subst.smt2":             "unsat\n",
	"z3_bug_goal_update_flattened_false.smt2":           "(goals\n(goal\n  false\n  :precision precise :depth 1)\n)\n",
	"z3_bug_automaton_product.smt2":                     "sat\n(model \n  (define-fun x () String\n    \"\")\n)\n",
	"z3_bug_qe_nested_store.smt2":                       "sat\n",
	"z3_bug_opt_stale_objective_term.smt2":              "sat\n(objectives\n (x 7)\n (y oo)\n (q (- 3))\n)\n",
	"z3_bug_duality_certificate_eliminated_var.smt2":    "sat\n(derivation\n(step s!4 (q0 2)\n rule!1  (subst\n    (= x 2)\n  )\n  (labels  )\n  (ref   ))\n(step s!3 (q0 5)\n rule!2  (subst\n    (= x 2)\n    (= x1 5)\n  )\n  (labels  )\n  (ref  s!4  ))\n(step s!2 (err)\n rule!3  (subst\n    (= x 5)\n  )\n  (labels  )\n  (ref  s!3  ))\n(step s!1 (@Fail!0)\n rule!4  (subst\n  )\n  (labels  )\n  (ref  s!2  ))\n)\n(model \n\"@under2 -> false\n@under4 -> false\n@b_2 -> true\n@b_3 -> true\n@b_1 -> true\n@under3 -> false\n@b_4 -> true\n\")\n\n",
	"z3_bug_pb_eq_no_args.smt2":                         "unsat\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   // z3 4.7.1 pb equality with no arguments left (fork fix)
	"z3_bug_pb_simplex_pop.smt2":                        "sat\nsat\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                // smtcore_12-F4 follow-up: pb simplex bound on a slack reused after pop
	"z3_bug_pb_simplex_nested.smt2":                     "sat\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     // smtcore_12-F4 follow-up: pb simplex over a nested pb atom
	"z3_bug_pb_simplex_nested_crash.smt2":               "sat\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     // smtcore_12-F4 follow-up: pb simplex over a nested pb atom
	"z3_bug_proto_eval_max_steps.smt2":                  "sat\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     // smtcore_14-F3
	"z3_bug_lia2card_empty_equation.smt2":               "(goals\n(goal\n  false\n  :precision precise :depth 1)\n)\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               // tactic_arith_02 lia2card
	"z3_bug_pb2bv_fractional_coefficients.smt2":         "(goals\n(goal\n  (<= (+ (ite a (/ 1.0 2.0) 0.0) (ite b (/ 1.0 2.0) 0.0)) (/ 7.0 10.0))\n  :precision precise :depth 1)\n)\nunsat\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        // ast_rewriter_04-F3
	"z3_bug_distribute_forall_proof.smt2":               "(goals\n(goal\n  (forall ((x Int)) (p x))\n  (forall ((y Int)) (q y))\n  :precision precise :depth 1)\n)\nsat\nunsat\n((proof\n(let (($x470 (forall ((x Int) )(! (p x) :pattern ( (p x) ) :qid k!13))\n ))\n (let (($x489 (not $x470)))\n (let ((@x494 (monotonicity (iff-false (asserted (not (p 3))) (= (p 3) false)) (= (or $x489 (p 3)) (or $x489 false)))))\n (let ((@x498 (trans @x494 (rewrite (= (or $x489 false) $x489)) (= (or $x489 (p 3)) $x489))))\n (let (($x36 (forall ((x Int) )(! (p x) :qid k!13))\n ))\n (let (($x37 (forall ((y Int) )(! (q y) :qid k!13))\n ))\n (let (($x28 (forall ((x Int) (y Int) )(! (and (p x) (q y)) :qid k!13))\n ))\n (let ((@x40 (mp (asserted $x28) (push-quant (= $x28 (and $x36 $x37))) (and $x36 $x37))))\n (let ((@x47 (mp~ (and-elim @x40 $x36) (nnf-pos (refl (~ (p ?0) (p ?0))) (~ $x36 $x36)) $x36)))\n (let ((@x475 (mp @x47 (quant-intro (refl (= (p ?0) (p ?0))) (= $x36 $x470)) $x470)))\n (unit-resolution @x475 (mp ((_ quant-inst 3) (or $x489 (p 3))) @x498 $x489) false)))))))))))))\n\n", // tactic_core_01-F5
	"z3_bug_recover01_inconsistent_update.smt2":         "(goals\n(goal\n  false\n  :precision precise :depth 1)\n)\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               // tactic_arith_03-F9
	"z3_bug_ufbv_demod_identical_subterm_var.smt2":      "unsat\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   // tactic_sls_ufbv_01-F1
	"z3_bug_forward_trig_unsafe_after_purify.smt2":      "unknown\n((x 10.0)\n (y 10.0))\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          // tactic_arith_02-F2
	"z3_bug_eq2bv_stale_rewriter_cache.smt2":            "unsat\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   // tactic_arith_01-F3
	"z3_bug_pb2bv_numeral_lhs.smt2":                     "unsat\nunsat\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            // tactic_arith_03-F1
	"z3_bug_dom_simplify_root_resimplify.smt2":          "sat\nsat\n(goals\n(goal\n  (= true (ite p1 p0 false))\n  :precision precise :depth 1)\n)\n",
	"z3_bug_dom_simplify_oscillation.smt2":              "unsat\nunsat\n(goals\n(goal\n  (not p3)\n  (not (and p1 true false))\n  (not true)\n  :precision precise :depth 1)\n)\n",
	"z3_bug_elim_term_ite_stale_cache.smt2":             "sat\nunsat\n",
	"z3_bug_macro_finder_disabled_stale_macro.smt2":     "sat\nunsat\n",
	"pb_preprocess_proofs.smt2":                         "(error \"tactic failed: pb-preprocess does not support proofs\")\nunknown\n",
	"z3_bug_pb_preprocess_ge_index.smt2":                "unsat\nunsat\n(goals\n(goal\n  false\n  :precision precise :depth 1)\n)\n",
	"z3_bug_pb_preprocess_resolve_min_index.smt2":       "unsat\nunsat\n",
	"z3_bug_pb_preprocess_resolve_no_complement.smt2":   "unsat\nunsat\n",
	"z3_bug_update_field_constructor.smt2":              "unsat\n(mkp j red)\n", // smtcore_10-F15
	"z3_bug_dt_recognizer_relevancy1.smt2":              "sat\n((b false))\n",   // smtcore_10-F3
	"z3_bug_pdr_nullary_cache.smt2":                     "unsat\n",
	"z3_bug_pdr_nullary_cache_sat.smt2":                 "sat\n(and G B (D 3) (D 2) (D 1) (D 0) A (C 3) (C 2) (C 1) (C 0))\n",
	"z3_bug_pdr_proof_merged_tails.smt2":                "sat\n(let ((a!1 (forall ((x Int) (y Int)) (=> (and (P x) (Q x) (Q 0) (R y)) G)))\n      (a!2 (forall ((A Int) (B Int)) (=> (and (R B) (P A) (Q A) (Q 0)) G)))\n      (a!4 (forall ((y Int)) (R y)))\n      (a!5 (forall ((A Int)) (R A))))\n(let ((a!3 (mp (asserted a!1) (symm (der (= a!2 a!1)) (= a!1 a!2)) a!2))\n      (a!6 (mp (asserted a!4) (symm (der (= a!5 a!4)) (= a!4 a!5)) a!5)))\n  ((_ hyper-res 1 0)\n    (asserted (=> G query!0))\n    (hyper-res a!3 a!6 (asserted (P 0)) (asserted (Q 0)) G)\n    query!0)))\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           // muz_pdr_02-F2
	"z3_bug_pdr_proof_nullary_root.smt2":                "sat\n(let ((a!1 (forall ((x Int)) (=> (P x) Goal)))\n      (a!2 (forall ((A Int)) (=> (P A) Goal)))\n      (a!4 (forall ((x Int)) (P x)))\n      (a!5 (forall ((A Int)) (P A))))\n(let ((a!3 (mp (asserted a!1) (symm (der (= a!2 a!1)) (= a!1 a!2)) a!2))\n      (a!6 (mp (asserted a!4) (symm (der (= a!5 a!4)) (= a!4 a!5)) a!5)))\n  ((_ hyper-res 1 0)\n    (asserted (=> Goal query!0))\n    (hyper-res a!3 a!6 Goal)\n    query!0)))\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 // muz_pdr_02-F2
	"z3_bug_pdr_proof_duplicate_leaf.smt2":              "sat\n(let ((a!1 (asserted (=> (and (q true) (r true)) goal)))\n      (a!2 (= (=> (and (q true) (r true)) goal)\n              (=> (and (r true) (q true)) goal)))\n      (a!4 (forall ((v Bool)) (=> (p v) (r v))))\n      (a!5 (forall ((A Bool)) (=> (p A) (r A))))\n      (a!7 (forall ((v Bool)) (=> (a v) (p v))))\n      (a!8 (forall ((A Bool)) (=> (a A) (p A))))\n      (a!10 (forall ((v Bool)) (=> (= v true) (a v))))\n      (a!11 (forall ((A Bool)) (=> (= A true) (a A))))\n      (a!14 (forall ((v Bool)) (=> (p v) (q v))))\n      (a!15 (forall ((A Bool)) (=> (p A) (q A)))))\n(let ((a!3 (mp a!1 (rewrite a!2) (=> (and (r true) (q true)) goal)))\n      (a!6 (mp (asserted a!4) (symm (der (= a!5 a!4)) (= a!4 a!5)) a!5))\n      (a!9 (mp (asserted a!7) (symm (der (= a!8 a!7)) (= a!7 a!8)) a!8))\n      (a!12 (mp (asserted a!10) (symm (der (= a!11 a!10)) (= a!10 a!11)) a!11))\n      (a!16 (mp (asserted a!14) (symm (der (= a!15 a!14)) (= a!14 a!15)) a!15)))\n(let ((a!13 (mp a!12 (rewrite (= a!11 (a true))) (a true))))\n(let ((a!17 ((_ hyper-res 1 0 2 0)\n              a!3\n              (hyper-res a!6 (hyper-res a!9 a!13 (p true)) (r true))\n              (hyper-res a!16 (hyper-res a!9 a!13 (p true)) (q true))\n              goal)))\n  ((_ hyper-res 1 0) (asserted (=> goal query!0)) a!17 query!0)))))\n", // muz_pdr_02-F2
	"z3_bug_duality_unhoist_repeated_child.smt2":        "sat\n",
	"z3_bug_duality_quantify_arrays_requery.smt2":       "sat\nunsat\nsat\n",
	"z3_bug_duality_quantify_arrays_requery_scale.smt2": "sat\n(error \"query failed: bad_ineq_inference\")\nunknown\nsat\n",
	"z3_bug_duality_underapprox_stale_proof.smt2":       "sat\n",
	"z3_bug_duality_underapprox_flag_literals.smt2":     "sat\n",
	"z3_bug_duality_failed_query_requery.smt2":          "(error \"query failed: bad_ineq_inference\")\nunknown\nsat\n",
	"z3_bug_lazy_sparse_nullary_union.smt2":             "sat\ntrue\n",
	"z3_bug_check_table_nullary_empty.smt2":             "sat\n",
	"z3_bug_qbmc_eval_level.smt2":                       "sat\n(let ((a!1 (forall ((A Int)) (=> (and (p A) (not (<= A 2))) q)))\n      (a!2 (forall ((A Int) (B Int)) (=> (and (p A) (= B (+ 1 A))) (p B)))))\n(let ((a!3 (hyper-res (hyper-res (asserted (=> q query!0))\n                                 (asserted a!1)\n                                 (=> (p 4) query!0))\n                      (asserted a!2)\n                      (=> (p 3) query!0))))\n(let ((a!4 (hyper-res (hyper-res a!3 (asserted a!2) (=> (p 2) query!0))\n                      (asserted a!2)\n                      (=> (p 1) query!0))))\n  ((_ hyper-res 1 0)\n    (hyper-res a!4 (asserted a!2) (=> (p 0) query!0))\n    (asserted (p 0))\n    query!0))))\n",
	"z3_bug_spacer_min_cut_shared_node.smt2":            "sat\n\n",
	"z3_bug_spacer_min_cut_shared_node_unsat.smt2":      "unsat\n\n",
	"z3_bug_qi_weakening_proof.smt2":                    "sat\ntrue\n",
	"z3_bug_nlsat_signed_infinity_sign.smt2":            "unsat\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                // nlsat_01-F1
	"z3_bug_nlsat_eval_sign_overflow.smt2":              "sat\n(model \n  (define-fun x () Real\n    50000.0)\n  (define-fun y () Real\n    50000.0)\n  (define-fun z () Real\n    (- 2.0))\n)\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 // nlsat_01-F2
	"z3_bug_nlsat_normalize_sign.smt2":                  "unsat\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                // nlsat_01-F4
	"z3_bug_nlsat_inline_zero_factor.smt2":              "unsat\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                // nlsat_02-F2
	"z3_bug_nlsat_inline_constant_atom.smt2":            "sat\n((z (- 2.0)))\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   // nlsat_02-F2
	"z3_bug_nlsat_inline_reorder.smt2":                  "sat\n(model \n  (define-fun y () Real\n    (/ 1.0 8.0))\n  (define-fun x () Real\n    7.0)\n  (define-fun z () Real\n    (/ 1.0 2.0))\n)\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             // nlsat_03-F8
	"z3_bug_qe_sat_project_real_direction.smt2":         "sat\n(model \n  (define-fun c () Real\n    1.0)\n  (define-fun a () Real\n    (- 1.0))\n  (define-fun b () Real\n    0.0)\n)\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         // qe_01-F2; qe_01-F6 atom table order
	"z3_bug_qe_mod_zero_divisor.smt2":                   "(goals\n(goal\n  (exists ((x!0 Int))\n    (and (<= (mod (+ x!0 a) 0) 0)\n         (>= (mod (+ x!0 a) 0) 0)\n         (<= (+ x!0 (* (- 1) b)) (- 1))))\n  :precision precise :depth 1)\n)\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             // qe_01-F3
	"z3_bug_qe_mod_negative_divisor.smt2":               "(goals\n(goal\n  (let ((a!1 (= 0 (mod (+ 2 (mod a 3)) 3)))\n        (a!3 (and (= 0 (mod a 3)) (<= (+ a (* (- 1) b)) (- 3))))\n        (a!6 (and (= 0 (mod a 3)) (<= (+ a (* (- 1) b)) (- 2))))\n        (a!7 (= 0 (mod (+ 1 (mod a 3)) 3))))\n  (let ((a!2 (and a!1 (<= (+ a (* (- 1) b)) (- 2))))\n        (a!8 (and a!7 (<= (+ a (* (- 1) b)) (- 3))))\n        (a!11 (and a!7 (<= (+ a (* (- 1) b)) (- 2))))\n        (a!12 (and a!1 (<= (+ a (* (- 1) b)) (- 3)))))\n  (let ((a!4 (and (<= (+ a (* (- 1) b)) (- 2)) (or a!2 a!3)))\n        (a!9 (and (<= (+ a (* (- 1) b)) (- 2)) (or a!6 a!8)))\n        (a!13 (and (<= (+ a (* (- 1) b)) (- 2)) (or a!11 a!12))))\n  (let ((a!5 (or (<= (+ a (* (- 1) b)) (- 4)) a!4))\n        (a!10 (or (<= (+ a (* (- 1) b)) (- 4)) a!9))\n        (a!14 (or (<= (+ a (* (- 1) b)) (- 4)) a!13)))\n    (or (and a!5 a!1) (and a!10 a!7) (and a!14 (= 0 (mod a 3))))))))\n  :precision precise :depth 1)\n)\n", // qe_01-F3
	"z3_bug_qe_mod_negative_nested.smt2":                "(goals\n(goal\n  (exists ((x!0 Int))\n    (and (<= (mod (+ x!0 a) (- 3)) 1)\n         (>= (mod (+ x!0 a) (- 3)) 1)\n         (<= (+ x!0 (* (- 1) b)) (- 1))\n         (<= (+ a (* (- 1) x!0)) (- 1))))\n  :precision precise :depth 1)\n)\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            // qe_01-F3
	"z3_bug_qe_dt_recursive_eq_recognizer.smt2":         "(goals\n(goal\n  (or ((_ is nil) y) ((_ is nil) z))\n  :precision precise :depth 1)\n)\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               // qe_02-F4
	"z3_bug_qe_dt_recursive_eq_recognizer_cons.smt2":    "(goals\n(goal\n  ((_ is cons) (tl y))\n  ((_ is cons) y)\n  (= (cons 1 (tl y)) y)\n  :precision precise :depth 1)\n)\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 // qe_02-F4
	"z3_bug_qe_lite_fm_stale_bvar.smt2":                 "(goals\n(goal\n  (exists ((z Int)) (and (g z) (or b a)))\n  (exists ((z Int)) (and (g z) (or b c (<= z (- 2))) (or b a)))\n  :precision precise :depth 1)\n)\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         // qe_02-F5
	"z3_bug_maxres_upper_bound_block.smt2":              "sat\n(objectives\n ( 3)\n)\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           // opt_01-F4
	"z3_bug_probe_nary_fold.smt2":                       "sat\nsat\nunknown\nunknown\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           // parsers_shell_01-F10
	"z3_bug_get_user_tactics_symbol.smt2":               "((declare-tactic t1 simplify))\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       // cmd_context_02
	"z3_bug_bitvector_table_nullary.smt2":               "sat\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  // bitvector_table nullary (no AUDIT.md ID)
	"z3_bug_case_split6_phase.smt2":                     "sat\n((a false)\n (b false)\n (c true))\n",                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              // smtcore_02-F9

	// AUDIT.md FUZZ-F8: resource_limits_exceeded records CANCELED for an exhausted
	// rlimit too (the limit fires in search; the value depends on rlimit counts).
	"smt_rlimit_reason_canceled.smt2": "unknown\n(:reason-unknown \"canceled\")\n",
	// AUDIT.md FUZZ-F8: the limit is reached in add_rec_funs_to_model after a sat
	// search; check_finalize turns l_true into l_undef and records no failure, so
	// qsat reports "unknown" (g3's steps equal z3's through this limit).
	"qe2_rlimit_check_finalize.smt2": "(error \"tactic failed: unknown\")\n",
	// AUDIT.md FUZZ-F7 follow-up: help_cmd::execute writes the escaped
	// display_cmd entries between quotes without re-escaping or trimming the
	// body (release command list).
	"help_command_listing.smt2": "\" (apply <tactic> (<keyword> <value>)*)\n    apply the given tactic to the current context, and print the resultant set of goals.\n    The following options are available:\n      max_memory (unsigned int) (default: infty) maximum amount of memory in megabytes.\n      print (bool) (default: true) print resultant goals.\n      print_benchmark (bool) (default: false) display resultant goals as a SMT2 benchmark.\n      print_dependencies (bool) (default: false) print dependencies when displaying the resultant set of goals.\n      print_model_converter (bool) (default: false) print model converter.\n      print_statistics (bool) (default: false) print statistics.\n      timeout (unsigned int) (default: infty) timeout in milliseconds.\n (assert <term>)\n    assert term.\n (assert-soft <formula> [:weight <rational-weight>] [:id <symbol>])\n    assert soft constraint with optional weight and identifier\n    The following options are available:\n      id (symbol) (default: null) partition identifier for soft constraints.\n      weight (rational) (default: 1) penalty of not satisfying constraint.\n (check-sat <boolean-constants>*)\n    check if the current context is satisfiable. If a list of boolean constants B is provided, then check if the current context is consistent with assigning every constant in B to true.\n (check-sat-assuming ( hprop_literali* ))\n    check sat assuming a collection of literals\n (check-sat-using <tactic> (<keyword> <value>)*)\n    check if the current context is satisfiable using the given tactic, use (help-tactic) for the tactic language syntax.\n    The following options are available:\n      max_memory (unsigned int) (default: infty) maximum amount of memory in megabytes.\n      print_model (bool) (default: false) print model.\n      print_proof (bool) (default: false) print proof.\n      print_statistics (bool) (default: false) print statistics.\n      print_unsat_core (bool) (default: false) print unsatisfiable core.\n      timeout (unsigned int) (default: infty) timeout in milliseconds.\n (compute-interpolant <fmla>+)\n    get interpolant for formulas\n    The following options are available:\n (dbg-bool-flat-rewriter <term>)\n    apply the Boolean (flattening) rewriter to the given term\n (dbg-bool-rewriter <term>)\n    apply the Boolean rewriter to the given term\n (dbg-elim-and <term>)\n    apply the Boolean rewriter (eliminating AND operator and flattening) to the given term\n (dbg-elim-unused-vars <expr>)\n    eliminate unused vars from a quantifier\n (dbg-get-qbody <symbol> <quantifier>)\n    store the body of the quantifier in the global variable <symbol>\n (dbg-instantiate <quantifier> (<symbol>*))\n    instantiate the quantifier using the given expressions.\n (dbg-instantiate-nested <quantifier> (<symbol>*))\n    instantiate the quantifier nested in the outermost quantifier, this command is used to test the instantiation procedure with quantifiers that contain free variables.\n (dbg-lt <term> <term>)\n    return true if the first term is smaller than the second one in the internal Z3 total order on terms.\n (dbg-num-shared <term>)\n    return the number of shared subterms\n (dbg-params)\n    test parameters\n (dbg-pp-shared <term>)\n    display shared subterms of the given term\n (dbg-pp-var <symbol>)\n    pretty print a global variable that references an AST\n (dbg-set <symbol> <term>)\n    store <term> in the global variable <symbol>\n (dbg-set-next-id <unsigned>)\n    set the next expression id to be at least the given value\n (dbg-sexpr <sexpr>)\n    display an s-expr\n (dbg-shift-vars <symbol> <uint>)\n    shift the free variables by <uint> in the term referenced by the global variable <symbol>, the result is stored in <symbol>\n (dbg-size <term>)\n    return the size of the given term\n (dbg-some-value <sort>)\n    retrieve some value of the given sort\n (dbg-subst <symbol> (<symbol>*) <symbol>)\n    substitute the free variables in the AST referenced by <symbol> using the ASTs referenced by <symbol>*\n (dbg-th-rewriter <term> (<keyword> <value>)*)\n    simplify the given term using builtin theory simplification rules.\n    The following options are available:\n      algebraic_number_evaluator (bool) simplify/evaluate expressions containing (algebraic) irrational numbers. (default: true)\n      arith_ineq_lhs (bool) rewrite inequalities so that right-hand-side is a constant. (default: false)\n      arith_lhs (bool) all monomials are moved to the left-hand-side, and the right-hand-side is just a constant. (default: false)\n      bit2bool (bool) try to convert bit-vector terms of size 1 into Boolean terms (default: true)\n      blast_distinct (bool) expand a distinct predicate into a quadratic number of disequalities (default: false)\n      blast_distinct_threshold (unsigned int) when blast_distinct is true, only distinct expressions with less than this number of arguments are blasted (default: 4294967295)\n      blast_eq_value (bool) blast (some) Bit-vector equalities into bits (default: false)\n      bv_extract_prop (bool) attempt to partially propagate extraction inwards (default: false)\n      bv_ineq_consistency_test_max (unsigned int) max size of conjunctions on which to perform consistency test based on inequalities on bitvectors. (default: 0)\n      bv_ite2id (bool) rewrite ite that can be simplified to identity (default: false)\n      bv_le_extra (bool) additional bu_(u/s)le simplifications (default: false)\n      bv_not_simpl (bool) apply simplifications for bvnot (default: false)\n      bv_sort_ac (bool) sort the arguments of all AC operators (default: false)\n      bv_trailing (bool) lean removal of trailing zeros (default: false)\n      bv_urem_simpl (bool) additional simplification for bvurem (default: false)\n      bvnot2arith (bool) replace (bvnot x) with (bvsub -1 x) (default: false)\n      cache_all (bool) cache all intermediate results. (default: false)\n      elim_and (bool) conjunctions are rewritten using negation and disjunctions (default: false)\n      elim_rem (bool) replace (rem x y) with (ite (>= y 0) (mod x y) (- (mod x y))). (default: false)\n      elim_sign_ext (bool) expand sign-ext operator using concat and extract (default: true)\n      elim_to_real (bool) eliminate to_real from arithmetic predicates that contain only integers. (default: false)\n      eq2ineq (bool) expand equalities into two inequalities (default: false)\n      expand_power (bool) expand (^ t k) into (* t ... t) if  1 < k <= max_degree. (default: false)\n      expand_select_store (bool) replace a (select (store ...) ...) term by an if-then-else term (default: false)\n      expand_store_eq (bool) reduce (store ...) = (store ...) with a common base into selects (default: false)\n      expand_tan (bool) replace (tan x) with (/ (sin x) (cos x)). (default: false)\n      flat (bool) create nary applications for and,or,+,*,bvadd,bvmul,bvand,bvor,bvxor (default: true)\n      gcd_rounding (bool) use gcd rounding on integer arithmetic atoms. (default: false)\n      hi_div0 (bool) use the 'hardware interpretation' for division by zero (for bit-vector terms) (default: true)\n      hoist_cmul (bool) hoist constant multiplication over summation to minimize number of multiplications (default: false)\n      hoist_mul (bool) hoist multiplication over summation to minimize number of multiplications (default: false)\n      ignore_patterns_on_ground_qbody (bool) ignores patterns on quantifiers that don't mention their bound variables. (default: true)\n      ite_extra_rules (bool) extra ite simplifications, these additional simplifications may reduce size locally but increase globally (default: false)\n      local_ctx (bool) perform local (i.e., cheap) context simplifications (default: false)\n      local_ctx_limit (unsigned int) limit for applying local context simplifier (default: 4294967295)\n      max_degree (unsigned int) max degree of algebraic numbers (and power operators) processed by simplifier. (default: 64)\n      max_memory (unsigned int) maximum amount of memory in megabytes (default: 4294967295)\n      max_steps (unsigned int) maximum number of steps (default: 4294967295)\n      mul2concat (bool) replace multiplication by a power of two into a concatenation (default: false)\n      mul_to_power (bool) collpase (* t ... t) into (^ t k), it is ignored if expand_power is true. (default: false)\n      print (bool) (default: true)  print the simplified term.\n      print_proofs (bool) (default: false) print a proof showing the original term is equal to the resultant one.\n      print_statistics (bool) (default: false) print statistics.\n      pull_cheap_ite (bool) pull if-then-else terms when cheap. (default: false)\n      push_ite_arith (bool) push if-then-else over arithmetic terms. (default: false)\n      push_ite_bv (bool) push if-then-else over bit-vector terms. (default: false)\n      push_to_real (bool) distribute to_real over * and +. (default: true)\n      rewrite_patterns (bool) rewrite patterns. (default: false)\n      som (bool) put polynomials in som-of-monomials form (default: false)\n      som_blowup (unsigned int) maximum number of monomials generated when putting a polynomial in sum-of-monomials normal form (default: 4294967295)\n      sort_store (bool) sort nested stores when the indices are known to be different (default: false)\n      sort_sums (bool) sort the arguments of + application. (default: false)\n      split_concat_eq (bool) split equalities of the form (= (concat t1 t2) t3) (default: false)\n      timeout (unsigned int) (default: infty) timeout in milliseconds.\n      udiv2mul (bool) convert constant udiv to mul (default: false)\n (dbg-translator <term>)\n    test AST translator\n (dbg-used-vars <expr>)\n    test used_vars functor\n (declare-const <symbol> <sort>)\n    declare a new constant.\n (declare-datatypes (<symbol>*) (<datatype-declaration>+))\n    declare mutually recursive datatypes.\n    <datatype-declaration> ::= (<symbol> <constructor-decl>+)\n    <constructor-decl> ::= (<symbol> <accessor-decl>*)\n    <accessor-decl> ::= (<symbol> <sort>)\n    example: (declare-datatypes (T) ((BinTree (leaf (value T)) (node (left BinTree) (right BinTree)))))\n (declare-fun <symbol> (<sort>*) <sort>)\n    declare a new function/constant.\n (declare-map <symbol> (<sort>+) <func-decl-ref>)\n    declare a new array map operator with name <symbol> using the given function declaration.\n    <func-decl-ref> ::= <symbol>\n                      | (<symbol> (<sort>*) <sort>)\n                      | ((_ <symbol> <numeral>+) (<sort>*) <sort>)\n    The last two cases are used to disumbiguate between declarations with the same name and/or select (indexed) builtin declarations.\n    For more details about the array map operator, see 'Generalized and Efficient Array Decision Procedures' (FMCAD 2009).\n    Example: (declare-map set-union (Int) (or (Bool Bool) Bool))\n    Declares a new function (declare-fun set-union ((Array Int Bool) (Array Int Bool)) (Array Int Bool)).\n    The instance of the map axiom for this new declaration is:\n    (forall ((a1 (Array Int Bool)) (a2 (Array Int Bool)) (i Int)) (= (select (set-union a1 a2) i) (or (select a1 i) (select a2 i))))\n (declare-rel <symbol> (<arg1 sort> ...) <representation>*)\n    declare new relation\n (declare-sort <symbol> <numeral>?)\n    declare a new uninterpreted sort of arity <numeral>, if arity is not provided, then it is assumed to be 0.\n (declare-tactic <symbol> <tactic>)\n    declare a new tactic, use (help-tactic) for the tactic language syntax.\n (declare-var <symbol> <sort>)\n    declare constant as variable\n (define-sort <symbol> (<symbol>*) <sort>)\n    define a new sort.\n (display <term>)\n    display the given term.\n (display-dimacs )\n    print benchmark in DIMACS format\n (echo <string>)\n    display the given string\n (eval <term> (<keyword> <value>)*)\n    evaluate the given term in the current model.\n    The following options are available:\n      array_equalities (bool) evaluate array equalities (default: true)\n      cache (bool) cache intermediate results in the model evaluator (default: true)\n      completion (bool) assigns an interptetation to symbols that do not have one in the current model, when evaluating expressions in the current model (default: false)\n      max_memory (unsigned int) maximum amount of memory in megabytes (default: 4294967295)\n      max_steps (unsigned int) maximum number of steps (default: 4294967295)\n      model_index (unsigned int) (default: 0) index of model from box optimization objective\n      timeout (unsigned int) (default: infty) timeout in milliseconds.\n (exit)\n    exit.\n (fixedpoint-pop )\n    pop the fixedpoint context\n (fixedpoint-push )\n    push the fixedpoint context\n (get-assertions)\n    retrieve asserted terms when in interactive mode\n (get-assignment)\n    retrieve assignment\n (get-consequences (<boolean-variable>*) (<variable>*))\n    retrieve consequences that fix values for supplied variables\n (get-info <keyword>)\n    get information.\n (get-interpolant <fmla>+)\n    get interpolant for formulas\n    The following options are available:\n (get-model [<index of box objective>])\n    retrieve model for the last check-sat command.\n    Supply optional index if retrieving a model corresponding to a box optimization objective\n (get-objectives (get-objectives))\n    retrieve the objective values (after optimization)\n (get-option <keyword>)\n    get configuration option.\n (get-proof)\n    retrieve proof\n (get-proof-graph)\n    retrieve proof and print it in graphviz\n (get-unsat-assumptions)\n    retrieve subset of assumptions sufficient for unsatisfiability\n (get-unsat-core)\n    retrieve unsat core\n (get-user-tactics)\n    display tactics defined using the declare-tactic command.\n (get-value (<term>+))\n    evaluate the given terms in the current model.\n (help <symbol>*)\n    print this help.\n (help-tactic)\n    display the tactic combinators and primitives.\n (include <string>)\n    include a file\n (labels)\n    retrieve Simplify-like labels\n (maximize <term>)\n    check sat modulo objective function\n (minimize <term>)\n    check sat modulo objective function\n (pop <number>?)\n    pop 1 (or <number>) scopes.\n (push <number>?)\n    push 1 (or <number>) scopes.\n (query predicate)\n    pose a query to a predicate based on the Horn rules.\n    The following options are available:\n      bmc.linear_unrolling_depth (unsigned int) Maximal level to explore (default: 4294967295)\n      datalog.all_or_nothing_deltas (bool) compile rules so that it is enough for the delta relation in union and widening operations to determine only whether the updated relation was modified or not (default: false)\n      datalog.check_relation (symbol) name of default relation to check. operations on the default relation will be verified using SMT solving (default: null)\n      datalog.compile_with_widening (bool) widening will be used to compile recursive rules (default: false)\n      datalog.dbg_fpr_nonempty_relation_signature (bool) if true, finite_product_relation will attempt to avoid creating inner relation with empty signature by putting in half of the table columns, if it would have been empty otherwise (default: false)\n      datalog.default_relation (symbol) default relation implementation: external_relation, pentagon (default: pentagon)\n      datalog.default_table (symbol) default table implementation: sparse, hashtable, bitvector, interval (default: sparse)\n      datalog.default_table_checked (bool) if true, the default table will be default_table inside a wrapper that checks that its results are the same as of default_table_checker table (default: false)\n      datalog.default_table_checker (symbol) see default_table_checked (default: null)\n      datalog.explanations_on_relation_level (bool) if true, explanations are generated as history of each relation, rather than per fact (generate_explanations must be set to true for this option to have any effect) (default: false)\n      datalog.generate_explanations (bool) produce explanations for produced facts when using the datalog engine (default: false)\n      datalog.initial_restart_timeout (unsigned int) length of saturation run before the first restart (in ms), zero means no restarts (default: 0)\n      datalog.magic_sets_for_queries (bool) magic set transformation will be used for queries (default: false)\n      datalog.output_profile (bool) determines whether profile information should be output when outputting Datalog rules or instructions (default: false)\n      datalog.print.tuples (bool) determines whether tuples for output predicates should be output (default: true)\n      datalog.profile_timeout_milliseconds (unsigned int) instructions and rules that took less than the threshold will not be printed when printed the instruction/rule list (default: 0)\n      datalog.similarity_compressor (bool) rules that differ only in values of constants will be merged into a single rule (default: true)\n      datalog.similarity_compressor_threshold (unsigned int) if similarity_compressor is on, this value determines how many similar rules there must be in order for them to be merged (default: 11)\n      datalog.subsumption (bool) if true, removes/filters predicates with total transitions (default: true)\n      datalog.unbound_compressor (bool) auxiliary relations will be introduced to avoid unbound variables in rule heads (default: true)\n      datalog.use_map_names (bool) use names from map files when displaying tuples (default: true)\n      duality.batch_expand (bool) use batch expansion (default: false)\n      duality.conjecture_file (string) save conjectures to file (default: )\n      duality.enable_restarts (bool) DUALITY: enable restarts (default: false)\n      duality.feasible_edges (bool) Don't expand definitely infeasible edges (default: true)\n      duality.full_expand (bool) Fully expand derivation trees (default: false)\n      duality.mbqi (bool) use model-based quantifier instantiation (default: true)\n      duality.no_conj (bool) No forced covering (conjectures) (default: false)\n      duality.profile (bool) profile run time (default: false)\n      duality.recursion_bound (unsigned int) Recursion bound for stratified inlining (default: 4294967295)\n      duality.stratified_inlining (bool) Use stratified inlining (default: false)\n      duality.use_underapprox (bool) Use underapproximations (default: false)\n      engine (symbol) Select: auto-config, datalog, duality, pdr, bmc, spacer (default: auto-config)\n      generate_proof_trace (bool) trace for 'sat' answer as proof object (default: false)\n      pdr.bfs_model_search (bool) use BFS strategy for expanding model search (default: true)\n      pdr.cache_mode (unsigned int) use no (0), symbolic (1) or explicit cache (2) for model search (default: 0)\n      pdr.farkas (bool) use lemma generator based on Farkas (for linear real arithmetic) (default: true)\n      pdr.flexible_trace (bool) allow PDR generate long counter-examples by extending candidate trace within search area (default: false)\n      pdr.flexible_trace_depth (unsigned int) Controls the depth (below the current level) at which flexible trace can be applied (default: 4294967295)\n      pdr.inductive_reachability_check (bool) assume negation of the cube on the previous level when checking for reachability (not only during cube weakening) (default: false)\n      pdr.max_num_contexts (unsigned int) maximal number of contexts to create (default: 500)\n      pdr.simplify_formulas_post (bool) simplify derived formulas after inductive propagation (default: false)\n      pdr.simplify_formulas_pre (bool) simplify derived formulas before inductive propagation (default: false)\n      pdr.try_minimize_core (bool) try to reduce core size (before inductive minimization) (default: false)\n      pdr.use_arith_inductive_generalizer (bool) generalize lemmas using arithmetic heuristics for induction strengthening (default: false)\n      pdr.use_convex_closure_generalizer (bool) generalize using convex closures of lemmas (default: false)\n      pdr.use_convex_interior_generalizer (bool) generalize using convex interiors of lemmas (default: false)\n      pdr.use_inductive_generalizer (bool) generalize lemmas using induction strengthening (default: true)\n      pdr.use_model_generalizer (bool) use model for backwards propagation (instead of symbolic simulation) (default: false)\n      pdr.use_multicore_generalizer (bool) extract multiple cores for blocking states (default: false)\n      pdr.utvpi (bool) Enable UTVPI strategy (default: true)\n      pdr.validate_result (bool) validate result (by proof checking or model checking) (default: false)\n      print_aig (symbol) Dump clauses in AIG text format (AAG) to the given file name (default: )\n      print_answer (bool) print answer instance(s) to query (default: false)\n      print_boogie_certificate (bool) print certificate for reachability or non-reachability using a format understood by Boogie (default: false)\n      print_certificate (bool) print certificate for reachability or non-reachability (default: false)\n      print_fixedpoint_extensions (bool) use SMT-LIB2 fixedpoint extensions, instead of pure SMT2, when printing rules (default: true)\n      print_low_level_smt2 (bool) use (faster) low-level SMT2 printer (the printer is scalable but the result may not be as readable) (default: false)\n      print_statistics (bool) print statistics (default: false)\n      print_with_variable_declarations (bool) use variable declarations when displaying rules (instead of attempting to use original names) (default: true)\n      spacer.blast_term_ite (bool) Expand non-Boolean ite-terms (default: true)\n      spacer.eager_reach_check (bool) SPACER: eagerly check if a query is reachable using reachability facts of predecessors (default: true)\n      spacer.elim_aux (bool) Eliminate auxiliary variables in reachability facts (default: true)\n      spacer.eq_prop (bool) Enable equality and bound propagation in arithmetic (default: true)\n      spacer.farkas_a_const (bool) if the unoptimized farkas plugin is used, use the constants from A while constructing unsat_cores (default: true)\n      spacer.farkas_optimized (bool) use the optimized farkas plugin, which performs gaussian elimination (default: true)\n      spacer.ground_cti (bool) Require CTI to be ground (default: true)\n      spacer.init_reach_facts (bool) SPACER: initialize reachability facts with false (default: true)\n      spacer.instantiate (bool) instantiate quantified lemmas (default: true)\n      spacer.keep_proxy (bool) keep proxy variables (internal parameter) (default: true)\n      spacer.lemma_sanity_check (bool) check during generalization whether lemma is actually correct (default: false)\n      spacer.max_level (unsigned int) Maximum level to explore (default: 4294967295)\n      spacer.mbqi (bool) use model-based quantifier instantiation (default: true)\n      spacer.minimize_unsat_core (bool) compute unsat-core by min-cut (default: false)\n      spacer.native_mbp (bool) Use native mbp of Z3 (default: false)\n      spacer.new_unsat_core (bool) use the new implementation of unsat-core-generation (default: true)\n      spacer.nondet_tie_break (bool) Break ties in obligation queue non-deterministically (default: false)\n      spacer.order_children (unsigned int) SPACER: order of enqueuing children in non-linear rules : 0 (original), 1 (reverse) (default: 0)\n      spacer.qlemmas (bool) allow quantified lemmas in frames (default: true)\n      spacer.random_seed (unsigned int) Random seed to be used by SMT solver (default: 0)\n      spacer.reach_as_init (bool) Extend initial rules with computed reachability facts (default: true)\n      spacer.reach_dnf (bool) Restrict reachability facts to DNF (default: true)\n      spacer.reset_obligation_queue (bool) SPACER: reset obligation queue when entering a new level (default: true)\n      spacer.restart_initial_threshold (unsigned int) Intial threshold for restarts (default: 10)\n      spacer.restarts (bool) Enable reseting obligation queue (default: false)\n      spacer.reuse_pobs (bool) reuse POBs (default: true)\n      spacer.simplify_pob (bool) simplify POBs by removing redundant constraints (default: false)\n      spacer.skip_propagate (bool) Skip propagate/pushing phase. Turns PDR into a BMC that returns either reachable or unknown (default: false)\n      spacer.split_farkas_literals (bool) Split Farkas literals (default: false)\n      spacer.use_array_eq_generalizer (bool) SPACER: attempt to generalize lemmas with array equalities (default: true)\n      spacer.use_derivations (bool) SPACER: using derivation mechanism to cache intermediate results for non-linear rules (default: true)\n      spacer.use_eqclass (bool) Generalizes equalities to equivalence classes (default: false)\n      spacer.use_lemma_as_cti (bool) SPACER: use a lemma instead of a CTI in flexible_trace (default: false)\n      spacer.vs.dump_benchmarks (bool) dump benchmarks in virtual solver (default: false)\n      spacer.vs.dump_min_time (double) min time to dump benchmark (default: 5.0)\n      spacer.vs.recheck (bool) re-check locally during benchmark dumping (default: false)\n      spacer.weak_abs (bool) Weak abstraction (default: true)\n      tab.selection (symbol) selection method for tabular strategy: weight (default), first, var-use (default: weight)\n      timeout (unsigned int) set timeout (default: 4294967295)\n      xform.array_blast (bool) try to eliminate local array terms using Ackermannization -- some array terms may remain (default: false)\n      xform.array_blast_full (bool) eliminate all local array variables by QE (default: false)\n      xform.bit_blast (bool) bit-blast bit-vectors (default: false)\n      xform.coalesce_rules (bool) coalesce rules (default: false)\n      xform.coi (bool) use cone of influence simplification (default: true)\n      xform.compress_unbound (bool) compress tails with unbound variables (default: true)\n      xform.fix_unbound_vars (bool) fix unbound variables in tail (default: false)\n      xform.inline_eager (bool) try eager inlining of rules (default: true)\n      xform.inline_linear (bool) try linear inlining method (default: true)\n      xform.inline_linear_branch (bool) try linear inlining method with potential expansion (default: false)\n      xform.instantiate_arrays (bool) Transforms P(a) into P(i, a[i] a) (default: false)\n      xform.instantiate_arrays.enforce (bool) Transforms P(a) into P(i, a[i]), discards a from predicate (default: false)\n      xform.instantiate_arrays.nb_quantifier (unsigned int) Gives the number of quantifiers per array (default: 1)\n      xform.instantiate_arrays.slice_technique (symbol) <no-slicing>=> GetId(i) = i, <smash> => GetId(i) = true (default: no-slicing)\n      xform.instantiate_quantifiers (bool) instantiate quantified Horn clauses using E-matching heuristic (default: false)\n      xform.karr (bool) Add linear invariants to clauses using Karr's method (default: false)\n      xform.magic (bool) perform symbolic magic set transformation (default: false)\n      xform.quantify_arrays (bool) create quantified Horn clauses from clauses with arrays (default: false)\n      xform.scale (bool) add scaling variable to linear real arithmetic clauses (default: false)\n      xform.slice (bool) simplify clause set using slicing (default: true)\n      xform.subsumption_checker (bool) Enable subsumption checker (no support for model conversion) (default: true)\n      xform.tail_simplifier_pve (bool) propagate_variable_equivalences (default: true)\n      xform.transform_arrays (bool) Rewrites arrays equalities and applies select over store (default: false)\n      xform.unfold_rules (unsigned int) unfold rules statically using iterative squarring (default: 0)\n (reset)\n    reset the shell (all declarations and assertions will be erased)\n (reset-assertions)\n    reset all asserted formulas (but retain definitions and declarations)\n (rule (forall (q) (=> (and body) head)) :optional-name :optional-recursion-bound)\n    add a Horn rule.\n (set-info <keyword> <value>)\n    set information.\n (set-logic <symbol>)\n    set the background logic.\n (set-option <keyword> <value>)\n    set configuration option.\n (simplify <term> (<keyword> <value>)*)\n    simplify the given term using builtin theory simplification rules.\n    The following options are available:\n      algebraic_number_evaluator (bool) simplify/evaluate expressions containing (algebraic) irrational numbers. (default: true)\n      arith_ineq_lhs (bool) rewrite inequalities so that right-hand-side is a constant. (default: false)\n      arith_lhs (bool) all monomials are moved to the left-hand-side, and the right-hand-side is just a constant. (default: false)\n      bit2bool (bool) try to convert bit-vector terms of size 1 into Boolean terms (default: true)\n      blast_distinct (bool) expand a distinct predicate into a quadratic number of disequalities (default: false)\n      blast_distinct_threshold (unsigned int) when blast_distinct is true, only distinct expressions with less than this number of arguments are blasted (default: 4294967295)\n      blast_eq_value (bool) blast (some) Bit-vector equalities into bits (default: false)\n      bv_extract_prop (bool) attempt to partially propagate extraction inwards (default: false)\n      bv_ineq_consistency_test_max (unsigned int) max size of conjunctions on which to perform consistency test based on inequalities on bitvectors. (default: 0)\n      bv_ite2id (bool) rewrite ite that can be simplified to identity (default: false)\n      bv_le_extra (bool) additional bu_(u/s)le simplifications (default: false)\n      bv_not_simpl (bool) apply simplifications for bvnot (default: false)\n      bv_sort_ac (bool) sort the arguments of all AC operators (default: false)\n      bv_trailing (bool) lean removal of trailing zeros (default: false)\n      bv_urem_simpl (bool) additional simplification for bvurem (default: false)\n      bvnot2arith (bool) replace (bvnot x) with (bvsub -1 x) (default: false)\n      cache_all (bool) cache all intermediate results. (default: false)\n      elim_and (bool) conjunctions are rewritten using negation and disjunctions (default: false)\n      elim_rem (bool) replace (rem x y) with (ite (>= y 0) (mod x y) (- (mod x y))). (default: false)\n      elim_sign_ext (bool) expand sign-ext operator using concat and extract (default: true)\n      elim_to_real (bool) eliminate to_real from arithmetic predicates that contain only integers. (default: false)\n      eq2ineq (bool) expand equalities into two inequalities (default: false)\n      expand_power (bool) expand (^ t k) into (* t ... t) if  1 < k <= max_degree. (default: false)\n      expand_select_store (bool) replace a (select (store ...) ...) term by an if-then-else term (default: false)\n      expand_store_eq (bool) reduce (store ...) = (store ...) with a common base into selects (default: false)\n      expand_tan (bool) replace (tan x) with (/ (sin x) (cos x)). (default: false)\n      flat (bool) create nary applications for and,or,+,*,bvadd,bvmul,bvand,bvor,bvxor (default: true)\n      gcd_rounding (bool) use gcd rounding on integer arithmetic atoms. (default: false)\n      hi_div0 (bool) use the 'hardware interpretation' for division by zero (for bit-vector terms) (default: true)\n      hoist_cmul (bool) hoist constant multiplication over summation to minimize number of multiplications (default: false)\n      hoist_mul (bool) hoist multiplication over summation to minimize number of multiplications (default: false)\n      ignore_patterns_on_ground_qbody (bool) ignores patterns on quantifiers that don't mention their bound variables. (default: true)\n      ite_extra_rules (bool) extra ite simplifications, these additional simplifications may reduce size locally but increase globally (default: false)\n      local_ctx (bool) perform local (i.e., cheap) context simplifications (default: false)\n      local_ctx_limit (unsigned int) limit for applying local context simplifier (default: 4294967295)\n      max_degree (unsigned int) max degree of algebraic numbers (and power operators) processed by simplifier. (default: 64)\n      max_memory (unsigned int) maximum amount of memory in megabytes (default: 4294967295)\n      max_steps (unsigned int) maximum number of steps (default: 4294967295)\n      mul2concat (bool) replace multiplication by a power of two into a concatenation (default: false)\n      mul_to_power (bool) collpase (* t ... t) into (^ t k), it is ignored if expand_power is true. (default: false)\n      print (bool) (default: true)  print the simplified term.\n      print_proofs (bool) (default: false) print a proof showing the original term is equal to the resultant one.\n      print_statistics (bool) (default: false) print statistics.\n      pull_cheap_ite (bool) pull if-then-else terms when cheap. (default: false)\n      push_ite_arith (bool) push if-then-else over arithmetic terms. (default: false)\n      push_ite_bv (bool) push if-then-else over bit-vector terms. (default: false)\n      push_to_real (bool) distribute to_real over * and +. (default: true)\n      rewrite_patterns (bool) rewrite patterns. (default: false)\n      som (bool) put polynomials in som-of-monomials form (default: false)\n      som_blowup (unsigned int) maximum number of monomials generated when putting a polynomial in sum-of-monomials normal form (default: 4294967295)\n      sort_store (bool) sort nested stores when the indices are known to be different (default: false)\n      sort_sums (bool) sort the arguments of + application. (default: false)\n      split_concat_eq (bool) split equalities of the form (= (concat t1 t2) t3) (default: false)\n      timeout (unsigned int) (default: infty) timeout in milliseconds.\n      udiv2mul (bool) convert constant udiv to mul (default: false)\n\"\n\" (simplify <term> (<keyword> <value>)*)\n    simplify the given term using builtin theory simplification rules.\n    The following options are available:\n      algebraic_number_evaluator (bool) simplify/evaluate expressions containing (algebraic) irrational numbers. (default: true)\n      arith_ineq_lhs (bool) rewrite inequalities so that right-hand-side is a constant. (default: false)\n      arith_lhs (bool) all monomials are moved to the left-hand-side, and the right-hand-side is just a constant. (default: false)\n      bit2bool (bool) try to convert bit-vector terms of size 1 into Boolean terms (default: true)\n      blast_distinct (bool) expand a distinct predicate into a quadratic number of disequalities (default: false)\n      blast_distinct_threshold (unsigned int) when blast_distinct is true, only distinct expressions with less than this number of arguments are blasted (default: 4294967295)\n      blast_eq_value (bool) blast (some) Bit-vector equalities into bits (default: false)\n      bv_extract_prop (bool) attempt to partially propagate extraction inwards (default: false)\n      bv_ineq_consistency_test_max (unsigned int) max size of conjunctions on which to perform consistency test based on inequalities on bitvectors. (default: 0)\n      bv_ite2id (bool) rewrite ite that can be simplified to identity (default: false)\n      bv_le_extra (bool) additional bu_(u/s)le simplifications (default: false)\n      bv_not_simpl (bool) apply simplifications for bvnot (default: false)\n      bv_sort_ac (bool) sort the arguments of all AC operators (default: false)\n      bv_trailing (bool) lean removal of trailing zeros (default: false)\n      bv_urem_simpl (bool) additional simplification for bvurem (default: false)\n      bvnot2arith (bool) replace (bvnot x) with (bvsub -1 x) (default: false)\n      cache_all (bool) cache all intermediate results. (default: false)\n      elim_and (bool) conjunctions are rewritten using negation and disjunctions (default: false)\n      elim_rem (bool) replace (rem x y) with (ite (>= y 0) (mod x y) (- (mod x y))). (default: false)\n      elim_sign_ext (bool) expand sign-ext operator using concat and extract (default: true)\n      elim_to_real (bool) eliminate to_real from arithmetic predicates that contain only integers. (default: false)\n      eq2ineq (bool) expand equalities into two inequalities (default: false)\n      expand_power (bool) expand (^ t k) into (* t ... t) if  1 < k <= max_degree. (default: false)\n      expand_select_store (bool) replace a (select (store ...) ...) term by an if-then-else term (default: false)\n      expand_store_eq (bool) reduce (store ...) = (store ...) with a common base into selects (default: false)\n      expand_tan (bool) replace (tan x) with (/ (sin x) (cos x)). (default: false)\n      flat (bool) create nary applications for and,or,+,*,bvadd,bvmul,bvand,bvor,bvxor (default: true)\n      gcd_rounding (bool) use gcd rounding on integer arithmetic atoms. (default: false)\n      hi_div0 (bool) use the 'hardware interpretation' for division by zero (for bit-vector terms) (default: true)\n      hoist_cmul (bool) hoist constant multiplication over summation to minimize number of multiplications (default: false)\n      hoist_mul (bool) hoist multiplication over summation to minimize number of multiplications (default: false)\n      ignore_patterns_on_ground_qbody (bool) ignores patterns on quantifiers that don't mention their bound variables. (default: true)\n      ite_extra_rules (bool) extra ite simplifications, these additional simplifications may reduce size locally but increase globally (default: false)\n      local_ctx (bool) perform local (i.e., cheap) context simplifications (default: false)\n      local_ctx_limit (unsigned int) limit for applying local context simplifier (default: 4294967295)\n      max_degree (unsigned int) max degree of algebraic numbers (and power operators) processed by simplifier. (default: 64)\n      max_memory (unsigned int) maximum amount of memory in megabytes (default: 4294967295)\n      max_steps (unsigned int) maximum number of steps (default: 4294967295)\n      mul2concat (bool) replace multiplication by a power of two into a concatenation (default: false)\n      mul_to_power (bool) collpase (* t ... t) into (^ t k), it is ignored if expand_power is true. (default: false)\n      print (bool) (default: true)  print the simplified term.\n      print_proofs (bool) (default: false) print a proof showing the original term is equal to the resultant one.\n      print_statistics (bool) (default: false) print statistics.\n      pull_cheap_ite (bool) pull if-then-else terms when cheap. (default: false)\n      push_ite_arith (bool) push if-then-else over arithmetic terms. (default: false)\n      push_ite_bv (bool) push if-then-else over bit-vector terms. (default: false)\n      push_to_real (bool) distribute to_real over * and +. (default: true)\n      rewrite_patterns (bool) rewrite patterns. (default: false)\n      som (bool) put polynomials in som-of-monomials form (default: false)\n      som_blowup (unsigned int) maximum number of monomials generated when putting a polynomial in sum-of-monomials normal form (default: 4294967295)\n      sort_store (bool) sort nested stores when the indices are known to be different (default: false)\n      sort_sums (bool) sort the arguments of + application. (default: false)\n      split_concat_eq (bool) split equalities of the form (= (concat t1 t2) t3) (default: false)\n      timeout (unsigned int) (default: infty) timeout in milliseconds.\n      udiv2mul (bool) convert constant udiv to mul (default: false)\n\"\n\" (eval <term> (<keyword> <value>)*)\n    evaluate the given term in the current model.\n    The following options are available:\n      array_equalities (bool) evaluate array equalities (default: true)\n      cache (bool) cache intermediate results in the model evaluator (default: true)\n      completion (bool) assigns an interptetation to symbols that do not have one in the current model, when evaluating expressions in the current model (default: false)\n      max_memory (unsigned int) maximum amount of memory in megabytes (default: 4294967295)\n      max_steps (unsigned int) maximum number of steps (default: 4294967295)\n      model_index (unsigned int) (default: 0) index of model from box optimization objective\n      timeout (unsigned int) (default: infty) timeout in milliseconds.\n\"\n\" (apply <tactic> (<keyword> <value>)*)\n    apply the given tactic to the current context, and print the resultant set of goals.\n    The following options are available:\n      max_memory (unsigned int) (default: infty) maximum amount of memory in megabytes.\n      print (bool) (default: true) print resultant goals.\n      print_benchmark (bool) (default: false) display resultant goals as a SMT2 benchmark.\n      print_dependencies (bool) (default: false) print dependencies when displaying the resultant set of goals.\n      print_model_converter (bool) (default: false) print model converter.\n      print_statistics (bool) (default: false) print statistics.\n      timeout (unsigned int) (default: infty) timeout in milliseconds.\n\"\n\" (declare-map <symbol> (<sort>+) <func-decl-ref>)\n    declare a new array map operator with name <symbol> using the given function declaration.\n    <func-decl-ref> ::= <symbol>\n                      | (<symbol> (<sort>*) <sort>)\n                      | ((_ <symbol> <numeral>+) (<sort>*) <sort>)\n    The last two cases are used to disumbiguate between declarations with the same name and/or select (indexed) builtin declarations.\n    For more details about the array map operator, see 'Generalized and Efficient Array Decision Procedures' (FMCAD 2009).\n    Example: (declare-map set-union (Int) (or (Bool Bool) Bool))\n    Declares a new function (declare-fun set-union ((Array Int Bool) (Array Int Bool)) (Array Int Bool)).\n    The instance of the map axiom for this new declaration is:\n    (forall ((a1 (Array Int Bool)) (a2 (Array Int Bool)) (i Int)) (= (select (set-union a1 a2) i) (or (select a1 i) (select a2 i))))\n (get-model [<index of box objective>])\n    retrieve model for the last check-sat command.\n    Supply optional index if retrieving a model corresponding to a box optimization objective\n (check-sat-using <tactic> (<keyword> <value>)*)\n    check if the current context is satisfiable using the given tactic, use (help-tactic) for the tactic language syntax.\n    The following options are available:\n      max_memory (unsigned int) (default: infty) maximum amount of memory in megabytes.\n      print_model (bool) (default: false) print model.\n      print_proof (bool) (default: false) print proof.\n      print_statistics (bool) (default: false) print statistics.\n      print_unsat_core (bool) (default: false) print unsatisfiable core.\n      timeout (unsigned int) (default: infty) timeout in milliseconds.\n\"\n",
	// AUDIT.md FUZZ-F7: nlsat factorization without the internal-profile
	// :distinct-factors verbose line (release_profile_verbose_test.go).
	"release_profile_factor_verbose.smt2": "sat\n",
	// AUDIT.md FUZZ-F7: the SAT model check is internal-profile only
	// (release_profile_verbose_test.go checks the -v:10 log).
	"release_profile_sat_model.smt2": "sat\n",
	// AUDIT.md FUZZ-F7: the _EXTERNAL_RELEASE profile installs no polynomial or
	// subpaving extra commands and no apply :print_proof parameter.
	"release_profile_extra_commands.smt2": "unsupported\nunsupported\nunsupported\nunsupported\ndone\n",
	// AUDIT.md smtcore_02-F10: m_lemmas stays in activity order after a
	// collection; statistics in lemma_gc_statistics_vectors_test.go.
	"lemma_gc_half_sorted_order.smt2": "unknown\n",
	// AUDIT.md smtcore_02-F10 (follow-up): dense QF_UFIDL lemma GC halves;
	// statistics in lemma_gc_statistics_vectors_test.go.
	"lemma_gc_half_dense_setup.smt2": "unknown\n",
	// AUDIT.md smtcore_03-F10 follow-up: smt_solver builds its model whatever the
	// produce-models flag; cmd_context alone decides whether it is shown.
	"smt_solver_models_push.smt2": "sat\n(model \n  (define-fun y () Int\n    8)\n  (define-fun x () Int\n    7)\n)\n((x 7)\n ((+ x 1) 8))\nsat\nsat\n((x 1))\nsat\n(model \n  (define-fun x () Int\n    1)\n)\n",
	// gaps_misc (AUDIT.md smtcore F3 follow-up): reason-unknown and (error ...)
	// print the source exception's msg(), not the Go wrapping context.
	"rlimit_error_line_source_message.smt2":                "(error \"line 11 column 5: max. resource limit exceeded\")\nunknown\n",
	"rlimit_reason_unknown_source_message.smt2":            "unknown\n(:reason-unknown \"max. resource limit exceeded\")\nunknown\n(:reason-unknown \"max. resource limit exceeded\")\n",
	"reason_unknown_default_exception_source_message.smt2": "unknown\n(:reason-unknown \"invalid parameter for smt.string_solver, valid options are 'z3str3', 'seq', 'auto'\")\n",
	// AUDIT.md parsers_shell_01-F17: stderr checked by TestSimpleParserWarningPrefixMatchesReference.
	"qi_cost_parser_error_warning.smt2": "unsat\n",
	// smtcore_12-F4 follow-up: pb simplex columns are bool vars, reused after pop.
	"pb_simplex_pop_reuse_stats.smt2": "unsat\nsat\nsat\n",
	// AUDIT.md smtcore_13-F8, smtcore_13-F10: theory_wmaxsat blocks the heaviest costs first
	// and keeps its cost on the trail.
	"wmax_block_heaviest_first.smt2": "sat\n(objectives\n ( 7)\n)\n(model \n  (define-fun b6 () Bool\n    true)\n  (define-fun x () Int\n    (- 1))\n  (define-fun b5 () Bool\n    true)\n  (define-fun y () Int\n    7)\n  (define-fun b2 () Bool\n    true)\n  (define-fun b1 () Bool\n    false)\n  (define-fun b3 () Bool\n    true)\n  (define-fun b0 () Bool\n    true)\n  (define-fun b7 () Bool\n    false)\n  (define-fun b8 () Bool\n    true)\n  (define-fun b4 () Bool\n    false)\n)\n",
	// AUDIT.md FUZZ_J-F5: execute_min_max takes optsmt::m_model (the model update_lower
	// read before maximizing), not the per-objective box model.
	"opt_symba_lex_model.smt2": "sat\n(objectives\n (x 10)\n)\n(model \n  (define-fun x () Real\n    0.0)\n)\n",
	// AUDIT.md FUZZ_F-F3, FUZZ_F-F5: pdr walks m_tag2rule in obj_map order and
	// get_lemmas finishes the last proof parent first.
	"pdr_tag_order_certificate.smt2": "sat\n(and (q0 (:var 5) 9)\n     (= (:var 5) (+ (- 3) (:var 8)))\n     (q0 10 (:var 8))\n     (= (:var 8) (* 2 (:var 13)))\n     (q0 (:var 13) 5)\n     (= (:var 13) (+ (- 3) (:var 16)))\n     (q0 6 (:var 16))\n     (= (:var 16) (* 2 (:var 21)))\n     (q0 (:var 21) 3)\n     (= (:var 21) (+ (- 3) (:var 24)))\n     (q0 4 (:var 24))\n     (= (:var 24) (- 4))\n     (q0 (- 2) 2)\n     (q0 3 1))\n",
	// AUDIT.md FUZZ_F-F6: duality print_proof prints (name args...) for each step.
	"duality_nullary_step.smt2": "sat\n(derivation\n(step s!3 (q0 0 3)\n rule!1  (subst\n    (= x 0)\n    (= y 3)\n  )\n  (labels  )\n  (ref   ))\n(step s!2 (err)\n rule!3  (subst\n    (= x 0)\n    (= y 3)\n  )\n  (labels  )\n  (ref  s!3  ))\n(step s!1 (@Fail!4)\n rule!4  (subst\n  )\n  (labels  )\n  (ref  s!2  ))\n)\n(model \n\"@under2 -> false\n@b_2 -> true\n@b_3 -> true\n@b_1 -> true\n@under3 -> false\n\")\n\n",
	// labels_cmd prints label symbols unquoted (operator<<).
	"labels_unquoted.smt2": "sat\n(labels a b)\n",
	// AUDIT.md sat_04-F1, sat_05-F1: sat.dimacs.display prints the atom
	// comment lines in atom2bool_var obj_map table order, not sorted.
	"sat_dimacs_display_atom_order.smt2": "p cnf 24 57\n1 2 3 0\n1 -2 -3 0\n1 4 5 6 0\n1 -7 9 0\n1 8 9 0\n1 7 -8 -9 0\n1 -10 12 0\n1 11 12 0\n1 10 -11 -12 0\n1 3 13 0\n1 -2 13 0\n1 2 -3 -13 0\n1 -10 14 0\n1 13 14 0\n1 10 -13 -14 0\n1 11 15 0\n1 13 15 0\n1 -11 -13 -15 0\n1 12 16 0\n1 14 16 0\n1 15 16 0\n1 -12 -14 -15 -16 0\n1 -7 17 0\n1 16 17 0\n1 7 -16 -17 0\n1 8 18 0\n1 16 18 0\n1 -8 -16 -18 0\n1 9 19 0\n1 17 19 0\n1 18 19 0\n1 -9 -17 -18 -19 0\n1 -4 -19 0\n1 5 -6 0\n1 3 10 -20 0\n1 -3 -10 -20 0\n1 3 -10 20 0\n1 -3 10 20 0\n1 3 -20 -21 0\n1 -3 20 -21 0\n1 3 20 21 0\n1 -3 -20 21 0\n1 -11 21 0\n1 11 -21 0\n1 -10 22 0\n1 -3 22 0\n1 3 10 -22 0\n1 7 22 -23 0\n1 -7 -22 -23 0\n1 -7 22 23 0\n1 7 -22 23 0\n1 22 -23 -24 0\n1 -22 23 -24 0\n1 22 23 24 0\n1 -22 -23 24 0\n1 -8 24 0\n1 8 -24 0\nc 1 k!0\nc 3 p\nc 4 q\nc 6 k!5\nc 9 k!4\nc 2 k!3\nc 7 k!2\nc 10 k!1\nc 5 r\np cnf 17 41\n1 -2 0\n-3 -17 0\n-4 6 0\n-4 12 0\n-5 6 0\n6 13 0\n-7 15 0\n-7 16 0\n-9 14 0\n-9 15 0\n-11 12 0\n12 13 0\n13 14 0\n13 16 0\n14 17 0\n15 17 0\n16 17 0\n4 5 -6 0\n6 -7 -8 0\n-6 7 -8 0\n6 7 8 0\n-6 -7 8 0\n6 -8 -9 0\n-6 8 -9 0\n-6 -8 9 0\n6 8 9 0\n-4 5 -10 0\n4 -5 -10 0\n4 5 10 0\n-4 -5 10 0\n-5 10 -11 0\n5 -10 -11 0\n5 10 11 0\n-5 -10 11 0\n4 11 -12 0\n-6 -12 -13 0\n9 -13 -14 0\n7 9 -15 0\n7 -13 -16 0\n-14 -15 -16 -17 0\n1 2 3 0\nc 6 k!8\nc 0 q\nc 2 p\nc 3 k!7\nc 4 k!6\nc 1 r\nunknown\n",
	"sat_dimacs_display_atoms.smt2":      "p cnf 7 15\n-1 3 0\n-1 4 0\n1 2 0\n1 6 0\n1 -7 0\n2 -4 0\n2 -7 0\n-3 6 0\n3 -4 0\n-5 6 0\n-5 7 0\n5 -7 0\n-2 -3 4 0\n3 5 -6 0\n-1 -2 7 0\nc 1 b\nc 0 a\nc 2 c\nc 4 d\nunknown\n(model \n)\n",
	// AUDIT.md util_lp_03-F1: prepare_solver_x_with_signature walks the
	// signature in libstdc++ unordered_map order (LU mode, boxed columns).
	"lra_lu_signature_order.smt2":    "sat\n((x0 (- 1.0))\n (x1 (- (/ 7.0 2.0)))\n (x2 (- (/ 7.0 10.0))))\n",
	"lra_lu_signature_order_1.smt2":  "sat\n((x0 (- (/ 25.0 12.0)))\n (x1 (- 9.0))\n (x2 7.0)\n (x3 (/ 5.0 12.0))\n (x4 (/ 17.0 4.0))\n (x5 (- (/ 53.0 12.0)))\n (x6 (- (/ 59.0 24.0)))\n (x7 (- 4.0))\n (x8 (- 1.0))\n (x9 (- 3.0))\n (x10 (- (/ 24.0 5.0)))\n (x11 2.0))\n",
	"lra_lu_signature_order_5.smt2":  "sat\n((x0 (- 1.0))\n (x1 (- (/ 387.0 100.0)))\n (x2 (- (/ 69.0 50.0)))\n (x3 (- 7.0))\n (x4 (- (/ 49.0 10.0)))\n (x5 (/ 93.0 50.0))\n (x6 (- 7.0))\n (x7 2.0)\n (x8 (- 1.0))\n (x9 (- 10.0))\n (x10 (- 4.0))\n (x11 5.0))\n",
	"lra_lu_signature_order_12.smt2": "sat\n((x0 (/ 773.0 200.0))\n (x1 0.0)\n (x2 (/ 337.0 125.0))\n (x3 (/ 38.0 25.0))\n (x4 (- (/ 13.0 2.0)))\n (x5 6.0)\n (x6 0.0)\n (x7 (/ 25.0 6.0))\n (x8 (- 2.0))\n (x9 20.0)\n (x10 (- (/ 49.0 10.0)))\n (x11 1.0))\n",
	"lra_lu_signature_order_19.smt2": "sat\n((x0 2.0)\n (x1 (- (/ 4.0 119.0)))\n (x2 5.0)\n (x3 (/ 139.0 119.0))\n (x4 (- 2.0))\n (x5 4.0)\n (x6 (- (/ 1219.0 7616.0)))\n (x7 (- (/ 925.0 476.0)))\n (x8 (- (/ 741.0 476.0)))\n (x9 (- 2.0))\n (x10 (- (/ 3541.0 5712.0)))\n (x11 (/ 6929.0 1428.0)))\n",
	"lra_lu_signature_order_20.smt2": "sat\n((x0 0.0)\n (x1 (- (/ 10.0 3.0)))\n (x2 (/ 16.0 3.0))\n (x3 (- 7.0))\n (x4 10.0)\n (x5 (- 9.0))\n (x6 3.0)\n (x7 1.0)\n (x8 (- 3.0))\n (x9 0.0)\n (x10 (- (/ 16.0 5.0)))\n (x11 (- 5.0)))\n",
	// AUDIT.md sat_03-F2: check_par reports the owner lane's model (compare
	// with OMP_NUM_THREADS=1 so the C++ reference is deterministic).
	"sat_parallel_owner_model.smt2": "sat\n((p0 false)\n (p1 false)\n (p2 true)\n (p3 true)\n (p4 false)\n (p5 false))\n",
	// AUDIT.md sat_04-F2: parse_assumptions accepts only (negated) constants.
	"check_sat_assuming_non_literal.smt2": "(error \"line 7 column 22: invalid check-sat command, 'not' expected, assumptions must be Boolean literals\")\n(error \"line 8 column 10: model is not available\")\n(error \"line 9 column 26: invalid check-sat command, literal expected\")\n(error \"line 10 column 25: invalid check-sat command, argument must be a Boolean literal\")\n(error \"line 11 column 22: invalid check-sat command, argument must be a Boolean literal\")\n(error \"line 12 column 28: invalid check-sat command, argument must be a Boolean literal\")\nsat\n(error \"line 14 column 12: invalid check-sat command, 'not' expected, assumptions must be Boolean literals\")\nsat\n(error \"line 16 column 22: unsat assumptions construction is not enabled, use command (set-option :produce-unsat-assumptions true)\")\n",
	// AUDIT.md solver_misc_01-F1: tactic2solver::get_labels returns no labels.
	"tactic_solver_labels.smt2": "sat\n(labels)\n",
	// AUDIT.md smtcore_02-F7: get-consequences reuses m_var2val and its capacity
	"get_consequences_table_reuse.smt2": "sat\n\nsat\n\n(=> true v0)\n(=> true v2)\n(=> true v3)\n(=> true v4)\n(=> true v1)\n(=> true v5)\n(=> true v6)\n(=> true v7)\n",
	// AUDIT.md smtcore_05-F5: model_checker::check sets the mbqi iteration-limit reason
	"mbqi_max_iterations_reason_unknown.smt2": "unknown\n(:reason-unknown \"(incomplete quantifiers)\")\nsat\n(:reason-unknown \"max mbqi instantiations reached\")\n",
	// AUDIT.md smtcore_02-F8: eq-propagate proof fact uses mk_eq_atom order
	"proof_eq_propagate_atom_order.smt2": "unsat\n((set-logic QF_UFLIA)\n(proof\n(let ((?x41 (f y)))\n (let ((?x40 (f x)))\n (let (($x42 (= ?x40 ?x41)))\n (let (($x53 (<= x 6)))\n (let (($x24 (not p)))\n (let (($x50 (>= y 6)))\n (let (($x34 (<= x 5)))\n (let (($x51 (or p $x50)))\n (let ((@x52 (asserted $x51)))\n (let ((@x93 (unit-resolution @x52 (hypothesis (not $x50)) p)))\n (let (($x35 (or $x24 $x34)))\n (let ((@x36 (asserted $x35)))\n (let (($x30 (>= y 5)))\n (let (($x31 (or $x24 $x30)))\n (let ((@x32 (asserted $x31)))\n (let (($x86 (not $x50)))\n (let ((@x89 (unit-resolution ((_ th-lemma arith farkas 1 1) (or $x30 $x86)) (hypothesis (not $x30)) $x86)))\n (let ((@x90 (unit-resolution @x52 @x89 (unit-resolution @x32 (hypothesis (not $x30)) $x24) false)))\n (let (($x37 (>= x 5)))\n (let (($x38 (or $x24 $x37)))\n (let ((@x39 (asserted $x38)))\n (let ((@x97 ((_ th-lemma arith eq-propagate 0 0 0 0) (unit-resolution @x39 @x93 $x37) (hypothesis $x86) (lemma @x90 $x30) (unit-resolution @x36 @x93 $x34) (= y x))))\n (let ((@x102 (unit-resolution (unit-resolution (asserted (or $x24 (not $x42))) @x93 (not $x42)) (monotonicity (symm @x97 (= x y)) $x42) false)))\n (let ((@x103 (lemma @x102 $x50)))\n (let ((@x107 (unit-resolution ((_ th-lemma arith farkas 1 1) (or (not (<= y 5)) $x86)) @x103 (not (<= y 5)))))\n (let (($x27 (<= y 5)))\n (let (($x28 (or $x24 $x27)))\n (let ((@x29 (asserted $x28)))\n (let ((@x108 (unit-resolution @x29 @x107 $x24)))\n (let (($x54 (or p $x53)))\n (let ((@x55 (asserted $x54)))\n (let (($x47 (<= y 6)))\n (let (($x48 (or p $x47)))\n (let ((@x49 (asserted $x48)))\n (let (($x56 (>= x 6)))\n (let (($x57 (or p $x56)))\n (let ((@x58 (asserted $x57)))\n (let ((@x112 ((_ th-lemma arith eq-propagate 0 0 0 0) (unit-resolution @x58 @x108 $x56) (unit-resolution @x49 @x108 $x47) @x103 (unit-resolution @x55 @x108 $x53) (= y x))))\n (let (($x43 (not $x42)))\n (let ((@x119 (monotonicity (commutativity (= (= ?x41 ?x40) $x42)) (= (not (= ?x41 ?x40)) $x43))))\n (let (($x59 (= ?x41 ?x40)))\n (let (($x60 (not $x59)))\n (let (($x61 (or p $x60)))\n (let ((@x62 (asserted $x61)))\n (unit-resolution (mp (unit-resolution @x62 @x108 $x60) @x119 $x43) (monotonicity (symm @x112 (= x y)) $x42) false)))))))))))))))))))))))))))))))))))))))))))))))\n\n",
	// smtcore_01-F5: tactic smt params do not reach ctx-solver-simplify's kernel.
	"ctx_solver_simplify_ignores_tactic_smt_params.smt2": "(goals\n(goal\n  a\n  (or c d)\n  (or (not a) c)\n  (or (not a) q)\n  :precision precise :depth 1)\n)\n(goals\n(goal\n  a\n  (or c d)\n  (or (not a) c)\n  (or (not a) q)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md smtcore_12-F4 / math_misc_02-F3: PB simplex pivot tie-break and
	// sparse_matrix slot reuse; TestPBSimplexStatisticsMatchSource checks -st.
	"pb_simplex_pivot_stats.smt2":    "sat\n",
	"pb_simplex_add_rows_stats.smt2": "unsat\n",
	"pb_simplex_tie_stats.smt2":      "unsat\n",
	"pb_simplex_scopes_stats.smt2":   "sat\nsat\nsat\nsat\nsat\n",
	// AUDIT.md math_polynomial_10-F1: DRS root isolation traces its
	// upolynomial records (G3_GOLDEN_TAGS=upolynomial).
	"nra_cube_root_two.smt2": "sat\n(model \n  (define-fun x () Real\n    (root-obj (+ (^ x 3) (- 2)) 1))\n)\n",
	// AUDIT.md math_polynomial_11-F1: translate_q traces after step 1 and
	// after the special translation (G3_GOLDEN_TAGS=upolynomial).
	"nra_translate_q_trace.smt2": "sat\n",
	// AUDIT.md math_polynomial_08-F1: core_manager::rem traces rem_bug on every
	// call (compare with G3_GOLDEN_TAGS=rem_bug G3_GOLDEN_VECTORS=nra_rem_bug_trace).
	"nra_rem_bug_trace.smt2": "sat\n(model \n  (define-fun y () Real\n    (root-obj (+ (^ x 6) (* (- 3) (^ x 4)) (* 3 (^ x 2)) (- 3)) 2))\n  (define-fun x () Real\n    (root-obj (+ (^ x 3) (- 2)) 1))\n)\n",
	// AUDIT.md math_subpaving_04-F3 (mpfx twin).
	"subpaving_unsupported_atom_mpfx.smt2": "(error \"tactic failed: unsupported atom\")\n",
	// AUDIT.md math_subpaving_04-F3: non-MPQ engines raise unsupported atom
	// as a tactic exception.
	"subpaving_unsupported_atom_hwf.smt2": "(error \"tactic failed: unsupported atom\")\n",
	// AUDIT.md math_subpaving_01-F3: relevant_new_bound catches the mpf
	// non-regular exception on a fixed variable.
	"subpaving_mpf_fixed_var.smt2": "(goals\n(goal\n  (>= a 2.0)\n  (<= a 2.0)\n  (>= b 1.0)\n  (<= b 3.0)\n  (<= (* a b) 100.0)\n  (>= (* a b) 1.0)\n  :precision precise :depth 2)\n)\n",
	// AUDIT.md math_misc_02-F1: resolve normalizes row_dst after the
	// opposite-sign integer mul_add.
	"qe2_int_resolve_normalize.smt2": "(goals\n(goal\n  (<= (+ z (* (- 1) y)) 0)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md muz_rel_05-F1: 5-cycle closure; a union that adds nothing must
	// not grow the table.
	"datalog_hashtable_cycle_order.smt2": "sat\n(or (and (= (:var 0) #x2) (= (:var 1) #x2))\n    (and (= (:var 0) #x4) (= (:var 1) #x2))\n    (and (= (:var 0) #x5) (= (:var 1) #x4))\n    (and (= (:var 0) #x2) (= (:var 1) #x1))\n    (and (= (:var 0) #x1) (= (:var 1) #x3))\n    (and (= (:var 0) #x2) (= (:var 1) #x4))\n    (and (= (:var 0) #x3) (= (:var 1) #x3))\n    (and (= (:var 0) #x5) (= (:var 1) #x5))\n    (and (= (:var 0) #x1) (= (:var 1) #x4))\n    (and (= (:var 0) #x5) (= (:var 1) #x1))\n    (and (= (:var 0) #x2) (= (:var 1) #x3))\n    (and (= (:var 0) #x3) (= (:var 1) #x5))\n    (and (= (:var 0) #x2) (= (:var 1) #x5))\n    (and (= (:var 0) #x1) (= (:var 1) #x5))\n    (and (= (:var 0) #x3) (= (:var 1) #x1))\n    (and (= (:var 0) #x1) (= (:var 1) #x2))\n    (and (= (:var 0) #x3) (= (:var 1) #x2))\n    (and (= (:var 0) #x4) (= (:var 1) #x4))\n    (and (= (:var 0) #x5) (= (:var 1) #x3))\n    (and (= (:var 0) #x4) (= (:var 1) #x1))\n    (and (= (:var 0) #x4) (= (:var 1) #x3))\n    (and (= (:var 0) #x5) (= (:var 1) #x2))\n    (and (= (:var 0) #x1) (= (:var 1) #x1))\n    (and (= (:var 0) #x3) (= (:var 1) #x4))\n    (and (= (:var 0) #x4) (= (:var 1) #x5)))\n",
	// AUDIT.md muz_rel_05-F1: transitive closure over tr_hashtable (slot order,
	// union with delta tests contains_fact before inserting).
	"datalog_hashtable_closure_order.smt2": "sat\n(or (and (= (:var 0) #x2) (= (:var 1) #x2))\n    (and (= (:var 0) #x4) (= (:var 1) #x2))\n    (and (= (:var 0) #x4) (= (:var 1) #x7))\n    (and (= (:var 0) #x2) (= (:var 1) #x1))\n    (and (= (:var 0) #x3) (= (:var 1) #x7))\n    (and (= (:var 0) #x5) (= (:var 1) #x5))\n    (and (= (:var 0) #x7) (= (:var 1) #x2))\n    (and (= (:var 0) #x5) (= (:var 1) #x1))\n    (and (= (:var 0) #x2) (= (:var 1) #x3))\n    (and (= (:var 0) #x2) (= (:var 1) #x5))\n    (and (= (:var 0) #x1) (= (:var 1) #x5))\n    (and (= (:var 0) #x3) (= (:var 1) #x2))\n    (and (= (:var 0) #x3) (= (:var 1) #x1))\n    (and (= (:var 0) #x9) (= (:var 1) #x2))\n    (and (= (:var 0) #x1) (= (:var 1) #x2))\n    (and (= (:var 0) #x9) (= (:var 1) #x5))\n    (and (= (:var 0) #x1) (= (:var 1) #x9))\n    (and (= (:var 0) #x5) (= (:var 1) #x3))\n    (and (= (:var 0) #x1) (= (:var 1) #x7))\n    (and (= (:var 0) #x7) (= (:var 1) #x5))\n    (and (= (:var 0) #x5) (= (:var 1) #x9))\n    (and (= (:var 0) #x3) (= (:var 1) #x4))\n    (and (= (:var 0) #x9) (= (:var 1) #x1))\n    (and (= (:var 0) #x7) (= (:var 1) #x4))\n    (and (= (:var 0) #x7) (= (:var 1) #x7))\n    (and (= (:var 0) #x5) (= (:var 1) #x4))\n    (and (= (:var 0) #x9) (= (:var 1) #x3))\n    (and (= (:var 0) #x3) (= (:var 1) #x3))\n    (and (= (:var 0) #x1) (= (:var 1) #x3))\n    (and (= (:var 0) #x2) (= (:var 1) #x4))\n    (and (= (:var 0) #x9) (= (:var 1) #x9))\n    (and (= (:var 0) #x1) (= (:var 1) #x4))\n    (and (= (:var 0) #x5) (= (:var 1) #x7))\n    (and (= (:var 0) #x2) (= (:var 1) #x9))\n    (and (= (:var 0) #x3) (= (:var 1) #x5))\n    (and (= (:var 0) #x7) (= (:var 1) #x3))\n    (and (= (:var 0) #x9) (= (:var 1) #x4))\n    (and (= (:var 0) #x3) (= (:var 1) #x9))\n    (and (= (:var 0) #x9) (= (:var 1) #x7))\n    (and (= (:var 0) #x4) (= (:var 1) #x4))\n    (and (= (:var 0) #x2) (= (:var 1) #x7))\n    (and (= (:var 0) #x7) (= (:var 1) #x9))\n    (and (= (:var 0) #x4) (= (:var 1) #x9))\n    (and (= (:var 0) #x4) (= (:var 1) #x1))\n    (and (= (:var 0) #x4) (= (:var 1) #x3))\n    (and (= (:var 0) #x5) (= (:var 1) #x2))\n    (and (= (:var 0) #x7) (= (:var 1) #x1))\n    (and (= (:var 0) #x4) (= (:var 1) #x5))\n    (and (= (:var 0) #x1) (= (:var 1) #x1)))\n",
	// AUDIT.md muz_rel_05-F1: hashtable_table rows print in core_hashtable slot order.
	"datalog_hashtable_answer_order.smt2": "sat\n(or (= (:var 0) #x4)\n    (= (:var 0) #x2)\n    (= (:var 0) #x1)\n    (= (:var 0) #x3)\n    (= (:var 0) #x5))\n",
	// AUDIT.md muz_rel_02-F1: check_table IF_VERBOSE(1) lines are compared by
	// TestCheckTableVerboseTrace.
	"check_table_verbose.smt2": "sat\n",
	// AUDIT.md muz_rel_01-F1: rel_context::saturate exits after fixedpoint.print_aig
	// (no answer, no later commands).
	"datalog_print_aig_exit.smt2": "before\n",
	// AUDIT.md muz_rel_03-F1: dl.* statistics are checked by a Go test.
	"rel_load_empty_stats.smt2": "sat\n(or (= (:var 0) #b000) (= (:var 0) #b001) (= (:var 0) #b010))\n",
	// AUDIT.md muz_rel_03-F2: dl.* statistics are checked by a Go test.
	"rel_filter_empty_sparse_stats.smt2": "sat\n(or (= (:var 0) #b000) (= (:var 0) #b001) (= (:var 0) #b010))\n",
	// AUDIT.md muz_rel_05-F3: mk_total over a 2^19 domain (stderr also gets
	// "WARNING: creating large table of size 524288 for relation z2").
	"datalog_large_table_warning.smt2": "sat\n(or (= (:var 0) #b0000000000000000000)\n    (= (:var 0) #b0000000000000000001)\n    (= (:var 0) #b0000000000000000010))\n",
	// AUDIT.md muz_rel_05-F2: same, kinds in the reverse order.
	"datalog_sparse_interval_finite_only_rev.smt2": "sat\n(or (and (= (:var 0) #b001) (= (:var 1) #b010))\n    (and (= (:var 0) #b010) (= (:var 1) #b011))\n    (and (= (:var 0) #b011) (= (:var 1) #b001))\n    (and (= (:var 0) #b011) (= (:var 1) #b010))\n    (and (= (:var 0) #b001) (= (:var 1) #b011))\n    (and (= (:var 0) #b010) (= (:var 1) #b001))\n    (and (= (:var 0) #b010) (= (:var 1) #b010))\n    (and (= (:var 0) #b011) (= (:var 1) #b011))\n    (and (= (:var 0) #b001) (= (:var 1) #b001)))\n",
	// AUDIT.md muz_rel_05-F2: tr_sparse interval_relation on a purely finite
	// signature is accepted (no spurious error line).
	"datalog_sparse_interval_finite_only.smt2": "sat\n(or (and (= (:var 0) #b001) (= (:var 1) #b010))\n    (and (= (:var 0) #b010) (= (:var 1) #b011))\n    (and (= (:var 0) #b011) (= (:var 1) #b001))\n    (and (= (:var 0) #b011) (= (:var 1) #b010))\n    (and (= (:var 0) #b001) (= (:var 1) #b011))\n    (and (= (:var 0) #b010) (= (:var 1) #b001))\n    (and (= (:var 0) #b010) (= (:var 1) #b010))\n    (and (= (:var 0) #b011) (= (:var 1) #b011))\n    (and (= (:var 0) #b001) (= (:var 1) #b001)))\n",
	// AUDIT.md ast_04-F1: pp() with an empty params_ref still follows the
	// global pp.* settings.
	"pp_single_line_sort_mismatch.smt2": "(error \"line 6 column 12: Sort mismatch at argument #1 for function (declare-fun f ((Array LongSortNameNumberOneForTesting (Array LongSortNameNumberTwoForTesting LongSortNameNumberOneForTesting))) Bool) supplied sort is (Array LongSortNameNumberTwoForTesting (Array LongSortNameNumberOneForTesting LongSortNameNumberTwoForTesting))\")\n(error \"line 9 column 12: Sort mismatch at argument #1 for function (declare-fun f\n             ((Array LongSortNameNumberOneForTesting\n                     (Array LongSortNameNumberTwoForTesting\n                            LongSortNameNumberOneForTesting)))\n             Bool) supplied sort is (Array LongSortNameNumberTwoForTesting\n       (Array LongSortNameNumberOneForTesting\n              LongSortNameNumberTwoForTesting))\")\n",
	// AUDIT.md ast_07-F2: m_soccs is computed once for the root, so a term
	// shared with a quantifier body is aliased inside the body.
	"smt2_pp_quantifier_global_sharing.smt2": "(let ((a!1 (+ a b a b a b a b a b a b a b)))\n  (and (P a!1)\n       (forall ((x Int))\n         (let ((a!1 (+ a b a b a b a b a b a b a b)))\n           (Q a!1 x)))))\n",
	// AUDIT.md ast_07-F3: the base sort printer prints an instantiated user sort
	// as its name, as smt2_pp_environment::pp_sort does.
	"smt2_pp_user_sort_param_error.smt2": "(error \"line 4 column 14: Sorts L and L are incompatible\")\n(error \"line 6 column 16: Sorts (Array L Int) and L are incompatible\")\n",
	// AUDIT.md ast_05-F2: fpa_decl_plugin rejections print the C++ exception
	// text.
	"fpa_decl_error_messages.smt2": "(error \"line 5 column 31: Unexpected argument combination for (_ to_fp eb sb). Supported argument combinations are: ((_ BitVec 1) (_ BitVec eb) (_ BitVec sb-1)), (_ BitVec (eb+sb)), (RoundingMode (_ BitVec (eb+sb))), (RoundingMode (_ FloatingPoint eb' sb')), (RoundingMode Int Real), (RoundingMode Real Int), (RoundingMode Int), and (RoundingMode Real).\")\n(error \"line 6 column 29: Unexpected argument combination for (_ to_fp eb sb). Supported argument combinations are: ((_ BitVec 1) (_ BitVec eb) (_ BitVec sb-1)), (_ BitVec (eb+sb)), (RoundingMode (_ BitVec (eb+sb))), (RoundingMode (_ FloatingPoint eb' sb')), (RoundingMode Int Real), (RoundingMode Real Int), (RoundingMode Int), and (RoundingMode Real).\")\n(error \"line 7 column 35: Unexpected argument combination for (_ to_fp eb sb). Supported argument combinations are: ((_ BitVec 1) (_ BitVec eb) (_ BitVec sb-1)), (_ BitVec (eb+sb)), (RoundingMode (_ BitVec (eb+sb))), (RoundingMode (_ FloatingPoint eb' sb')), (RoundingMode Int Real), (RoundingMode Real Int), (RoundingMode Int), and (RoundingMode Real).\")\n(error \"line 8 column 20: sort mismatch, expected three bit-vectors, the first one of size 1.\")\n(error \"line 9 column 20: invalid number of arguments to fp\")\n(error \"line 10 column 29: Unexpected argument combination for (_ to_fp eb sb). Supported argument combinations are: ((_ BitVec 1) (_ BitVec eb) (_ BitVec sb-1)), (_ BitVec (eb+sb)), (RoundingMode (_ BitVec (eb+sb))), (RoundingMode (_ FloatingPoint eb' sb')), (RoundingMode Int Real), (RoundingMode Real Int), (RoundingMode Int), and (RoundingMode Real).\")\n(error \"line 11 column 34: Unexpected argument combination for (_ to_fp eb sb). Supported argument combinations are: ((_ BitVec 1) (_ BitVec eb) (_ BitVec sb-1)), (_ BitVec (eb+sb)), (RoundingMode (_ BitVec (eb+sb))), (RoundingMode (_ FloatingPoint eb' sb')), (RoundingMode Int Real), (RoundingMode Real Int), (RoundingMode Int), and (RoundingMode Real).\")\n(error \"line 12 column 33: Unexpected argument combination for (_ to_fp eb sb). Supported argument combinations are: ((_ BitVec 1) (_ BitVec eb) (_ BitVec sb-1)), (_ BitVec (eb+sb)), (RoundingMode (_ BitVec (eb+sb))), (RoundingMode (_ FloatingPoint eb' sb')), (RoundingMode Int Real), (RoundingMode Real Int), (RoundingMode Int), and (RoundingMode Real).\")\n(error \"line 15 column 35: expecting two integer parameters to floating point sort (ebits, sbits)\")\nsat\n",
	// AUDIT.md ast_03-F5: mk_quantifier's ast_exception for patterns with
	// no-patterns, reported at the quantifier's ')'.
	"quantifier_pattern_nopattern_error.smt2": "(error \"line 3 column 70: simultaneous patterns and no-patterns not supported\")\nsat\n",
	// AUDIT.md ast_03-F4: datatype decl errors carry the VALIDATE_PARAM predicate
	// text and the mk_update_field messages.
	"datatype_decl_errors.smt2": "(error \"line 5 column 22: invalid parameter to datatype function u().is_datatype(domain[0])\")\n(error \"line 6 column 37: second argument to field update should be Int instead of Bool\")\n(error \"line 7 column 39: invalid number of arguments for datatype field update\")\n(error \"line 8 column 37: first argument to field update should be a data-type\")\n(error \"line 9 column 37: second argument to field update should be L instead of Int\")\n(error \"line 10 column 28: invalid parameter to datatype function arity == 1 && num_parameters == 1 && parameters[0].is_ast() && is_func_decl(parameters[0].get_ast())\")\n(error \"line 12 column 38: Sorts Int and L are incompatible\")\nsat\n",
	// AUDIT.md ast_02-F2: (_ BitVec 0) reports bv_decl_plugin::mk_sort's message
	// at the ')' token.
	"bv_zero_width_sort.smt2": "(error \"line 1 column 29: bit-vector size must be greater than zero\")\n(error \"line 2 column 37: minimum number of exponent bits is 2\")\nsat\n",
	// AUDIT.md ast_02-F1: bv_decl_plugin prints the mismatching argument and the
	// declaration.
	"bv_argument_sort_mismatch_message.smt2": "(error \"line 3 column 21: Argument y at position 1 does not match declaration (declare-fun bvadd ((_ BitVec 8) (_ BitVec 8)) (_ BitVec 8))\")\n(error \"line 4 column 21: declared arity mismatches supplied arity\")\n(error \"line 5 column 18: Argument y at position 1 does not match declaration (declare-fun bvule ((_ BitVec 8) (_ BitVec 8)) Bool)\")\n(error \"line 6 column 23: declared sorts do not match supplied sorts\")\n(error \"line 7 column 26: Argument x at position 1 does not match declaration (declare-fun bvult ((_ BitVec 4) (_ BitVec 4)) Bool)\")\nsat\n",
	// AUDIT.md ast_01-F1: array decl plugin rejections print the
	// array_decl_plugin raise_exception text.
	"array_decl_error_messages.smt2": "(error \"line 2 column 45: invalid const array definition, sort mismatch between array range and argument\")\n(error \"line 4 column 23: parameter mismatch. There should be more than one parameter to defaults\")\n(error \"line 5 column 25: invalid default array definition, invalid domain size\")\n(error \"line 6 column 27: map expects the argument at position 0 to have the array range the same as the function\")\n(error \"line 7 column 21: expecting boolean range\")\n(error \"line 8 column 21: argument 1 is not of array sort\")\n(error \"line 11 column 28: set complement takes one argument\")\n(error \"line 12 column 22: subset takes two arguments\")\n(error \"line 13 column 26: set difference takes precisely two arguments\")\n(error \"line 14 column 23: invalid function application, arguments missing\")\n(error \"line 17 column 27: as-array takes one parameter, a function declaration with arity greater than zero\")\n(error \"line 18 column 27: map expects to take as many arguments as the function being mapped, it was given 2 but expects 1\")\n(error \"line 19 column 27: invalid array sort definition, invalid number of parameters\")\nsat\n",
	// AUDIT.md ast_07-F6: a clashing quoted binder is renamed to |x y|!1 and
	// printed quoted again, instead of failing.
	"smt2_pp_quoted_binder_rename.smt2": "(forall ((|x y| Int)) (forall ((|\\|x y\\|!1| Int)) (Q |\\|x y\\|!1| 1)))\n(forall ((|x y| Int))\n  (forall ((|\\|x y\\|!1| Int)) (forall ((|\\|x y\\|!2| Int)) (R |\\|x y\\|!2| 1 2))))\n(forall ((|x y| Int) (|\\|x y\\|!1| Int)) (Q |\\|x y\\|!1| 1))\n",
	// AUDIT.md ast_06-F3: is_pattern requires application arguments, so a
	// rewritten pattern that became a variable keeps the original.
	"rewrite_patterns_var_trigger.smt2": "(forall ((x Int)) (! (not (<= (f x) 0)) :pattern ((+ x 0) (f x))))\n(forall ((x (_ BitVec 8))) (! (= x #x01) :pattern ((bvadd x #x00))))\n(forall ((x Int) (y Int))\n  (! (not (<= (f x) y)) :pattern ((select (store a x y) x) (f x))))\n",
	// AUDIT.md ast_06-F2: seq_decl_plugin ignores declaration parameters
	// outside re.loop, string constants and skolems.
	"seq_indexed_ignored_params.smt2": "sat\n",
	// AUDIT.md ast_06-F1: re.all/re.allchar/re.empty accept any range; the
	// `as` sort reaches the builtin's mk_func_decl as range.
	"seq_regex_const_foreign_range.smt2": "sat\n",
	// AUDIT.md muz_spacer_01-F5: spacer.eq_prop=false configures only the
	// first context family (checked by TestSpacerEqPropOnlyConfiguresFirstFamily).
	"fp_spacer_eq_prop_off.smt2": "sat\n(and bad (P 6 12) (P 5 10) (P 4 8) (P 3 6) (P 2 4) (P 1 2) (P 0 0))\n",
	// AUDIT.md muz_spacer_01-F2: the array-equality generalizer orders the
	// array constants by func_decl_set order (the order itself is checked by
	// TestArrayGeneralizerUsesFuncDeclSetOrder).
	"fp_spacer_array_eq_order.smt2": "unsat\n",
	// AUDIT.md muz_spacer_01-F1: derivations build m_trans with the spacer
	// manager's bool_rewriter mk_and (the search order is checked by
	// TestSpacerDerivationPreImageUsesBoolRewriterAnd).
	"fp_spacer_nonlinear_derivation_order.smt2": "sat\n(and bad\n     (P 6 12)\n     (Q 4 13)\n     (P 5 10)\n     (Q 3 10)\n     (P 4 8)\n     (Q 2 7)\n     (P 3 6)\n     (Q 1 4)\n     (P 2 4)\n     (Q 0 1)\n     (P 1 2)\n     (P 0 0))\n",
	// AUDIT.md muz_small_01-F3: an unknown CLP solver check throws
	// default_exception("undef"), reported as "query failed".
	"fp_clp_solver_undef.smt2": "(error \"query failed: undef\")\nunknown\ndone\n",
	// AUDIT.md muz_small_01-F10: a DDNF compile sort error is an
	// ast_exception, caught by dl_query_cmd as "query failed".
	"fp_ddnf_compile_sort_mismatch.smt2": "(error \"query failed: Sort mismatch at argument #1 for function (declare-fun p ((_ BitVec 3)) Bool) supplied sort is (_ BitVec 4)\")\nunknown\ndone\n",
	// AUDIT.md smtcore_10-F12: difference-logic TRACE records (golden trace vector).
	"diff_logic_trace_records.smt2": "unsat\n",
	// AUDIT.md smtcore_10-F12: difference-logic TRACE records (golden trace vector).
	"dense_real_trace_records.smt2": "sat\n(model \n  (define-fun z () Real\n    0.0)\n  (define-fun y () Real\n    5.0)\n  (define-fun x () Real\n    6.0)\n)\n",
	// AUDIT.md smtcore_10-F6: dense final_check_eh runs theory::assume_eqs over all shared variables.
	"dense_assume_eqs_all.smt2": "sat\n(model \n  (define-fun b () Int\n    0)\n  (define-fun a () Int\n    0)\n  (define-fun d () Int\n    0)\n  (define-fun c () Int\n    0)\n  (define-fun f ((x!0 Int)) Int\n    (ite (= x!0 0) 0\n      0))\n)\n",
	// AUDIT.md smtcore_10-F7: dense found_non_diff_logic_expr (stderr line checked by hand).
	"dense_non_diff_logic_term.smt2": "unknown\n",
	// AUDIT.md smtcore_10-F5: dense equality axioms come from arith_eq_adapter::mk_axioms.
	"dense_equality_axiom_order.smt2": "unsat\n",
	// AUDIT.md smtcore_12-F5: no pb-clauses statistic (checked in TestSMTCoreStatisticsVectors).
	"pb_statistics_no_clause_key.smt2": "sat\n",
	// AUDIT.md smtcore_10-F4: datatype final check visits all roots after a split conflict.
	"datatype_final_check_split_conflict.smt2": "sat\n",
	// AUDIT.md cmd_context_01-F2
	"decl_error_texts_missing_arguments.smt2": "(error \"line 1 column 37: invalid function application, missing arguments f\")\nsat\n",
	// AUDIT.md cmd_context_01-F2
	"decl_error_texts_duplicate.smt2": "(error \"line 1 column 42: invalid declaration, constant 'f' (with the given signature) already declared\")\n(error \"line 2 column 49: invalid declaration, function 'g' (with the given signature) already declared\")\n",
	// AUDIT.md parsers_shell_01-F5
	"set_option_expand_definitions.smt2": "unsupported\n",
	// AUDIT.md parsers_shell_01-F5
	"set_option_print_warning.smt2": "ok\n",
	// AUDIT.md parsers_shell_01-F6
	"error_behavior_immediate_exit.smt2": "(error \"line 1 column 54: invalid assert command, term is not Boolean\")\n",
	// AUDIT.md cmd_context_01-F7
	"fixedpoint_global_timeout_ignored.smt2": "sat\n",
	// AUDIT.md cmd_context_02-F5
	"get_option_underscore.smt2": "unsupported\nunsupported\n",
	// AUDIT.md cmd_context_01-F8
	"echo_compliant_quote.smt2": "success\n\"a\"b\"\n",
	// AUDIT.md cmd_context_02-F6
	"check_sat_using_print_core_sat.smt2": "sat\n(unsat-core)\n",
	// AUDIT.md cmd_context_02-F4
	"define_fun_rec_var_body_pop_declare.smt2": "(error \"line 1 column 70: invalid declaration, named expression already defined with this name f\")\nunsat\n",
	// AUDIT.md cmd_context_02-F4
	"define_fun_rec_var_body_pop.smt2": "unsat\n",
	// AUDIT.md cmd_context_02-F3
	"get_assignment_order.smt2": "sat\n((omega1 true) (beta true) (zeta true) (alpha true) (mid true))\n",
	// AUDIT.md smtcore_09-F7
	"array_bool_term_bool_var_order.smt2": "sat\n",
	// AUDIT.md smtcore_09-F6
	"array_map_delayed_order.smt2": "sat\n",
	// AUDIT.md smtcore_09-F5
	"array_skolem_release_order.smt2": "sat\nsat\n(model \n  (define-fun x () Int\n    0)\n  (define-fun f ((x!0 Int)) Int\n    (ite (= x!0 0) 3\n    (ite (= x!0 3) 4\n    (ite (= x!0 1) 5\n    (ite (= x!0 2) 7\n      3)))))\n  (define-fun g ((x!0 Int)) Int\n    (ite (= x!0 0) 3\n    (ite (= x!0 3) 4\n    (ite (= x!0 1) 6\n    (ite (= x!0 2) 8\n      3)))))\n)\n",
	// AUDIT.md smtcore_09-F4
	"array_interface_eq_var_owner.smt2": "sat\n(model \n  (define-fun c () Bool\n    true)\n  (define-fun a () (Array Int Int)\n    (_ as-array k!0))\n  (define-fun b () (Array Int Int)\n    (_ as-array k!1))\n  (define-fun d () (Array Int Int)\n    (_ as-array k!2))\n  (define-fun k!0 ((x!0 Int)) Int\n    (ite (= x!0 5) 6\n    (ite (= x!0 0) 3\n      6)))\n  (define-fun k!1 ((x!0 Int)) Int\n    (ite (= x!0 0) 4\n      4))\n  (define-fun f ((x!0 (Array Int Int))) Int\n    (ite (= x!0 (_ as-array k!0)) 1\n    (ite (= x!0 (_ as-array k!2)) 2\n      1)))\n  (define-fun k!2 ((x!0 Int)) Int\n    (ite (= x!0 5) 7\n      7))\n)\n",
	// AUDIT.md smtcore_09-F3
	"array_default_store_epsilon_order.smt2": "sat\n",
	// AUDIT.md smtcore_06-F8
	"unsat_core_extend_patterns_module_param.smt2": "unsat\n(q1 n1 n5 n6 n2 n4 n3)\n",
	"unsat_core_extend_patterns_scoped_order.smt2": "unsat\n(q1 n1 m1 m2)\nunsat\n(q1 n1 m1 m2)\n",
	// AUDIT.md smtcore_06-F7
	"relevancy0_new_enode_scan_order.smt2": "unknown\n",
	// AUDIT.md smtcore_06-F4
	"lemma_gc_at_restart.smt2": "unsat\n",
	// AUDIT.md smtcore_06-F3
	"restart_assumption_base_level.smt2": "unsat\n",
	// AUDIT.md qe_02-F6: add_constraint calls during subst assert at once.
	"qe_subst_div_constraints.smt2": "(goals\n(goal\n  :precision precise :depth 1)\n)\n(goals\n(goal\n  (let ((a!1 (= 0 (mod (+ 3 (mod z 5)) 5)))\n        (a!3 (= 0 (mod (+ 1 (mod z 5)) 5)))\n        (a!5 (= 0 (mod (+ 4 (mod z 5)) 5)))\n        (a!7 (and (= 0 (mod z 5)) (<= (+ (* (- 3) z) y) (- 7)))))\n  (let ((a!2 (and a!1 (<= (+ (* (- 3) z) y) (- 13))))\n        (a!4 (and a!3 (<= (+ (* (- 3) z) y) (- 4))))\n        (a!6 (and a!5 (<= (+ (* (- 3) z) y) (- 10)))))\n  (let ((a!8 (and (<= (+ y (* (- 3) z)) (- 4)) (or a!2 a!4 a!6 a!7))))\n    (or (<= (+ y (* (- 3) z)) (- 16)) a!8))))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md qe_03-F3: nlqsat in proof mode fails inside tseitin-cnf.
	"nlqsat_proof_mode.smt2": "unknown\n(:reason-unknown \"tseitin-cnf does not support proof production\")\n",
	// AUDIT.md qe_05-F3: the QE simplify rewriter negates forall bodies with ast_util mk_not.
	"qe_sat_forall_mk_not.smt2": "sat\n",
	// AUDIT.md qe_02-F3: process_partition blocks the assignment from m_current.
	"qe_sat_nested_simplify.smt2":    "(goals\n(goal\n  :precision precise :depth 1)\n)\n",
	"qe_sat_trace_search.smt2":       "(goals\n(goal\n  :precision precise :depth 1)\n)\n",
	"qe_partition_block_parent.smt2": "(goals\n(goal\n  (let ((a!1 (= 0 (mod (+ 1 (mod a 2)) 2))))\n    (or (<= a 7) (and (<= a 9) a!1)))\n  (let ((a!1 (= 0 (mod (+ 2 (mod b 3)) 3))) (a!2 (= 0 (mod (+ 1 (mod b 3)) 3))))\n  (let ((a!3 (and (>= b (- 2)) (or (and a!1 (>= b (- 2))) (and a!2 (>= b 1))))))\n    (or (>= b 2) a!3)))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md qe_02-F1: eq::der reduce_var_set uses m.mk_and (trace site qe_lite flatten_definitions).
	"qe_lite_der_singleton.smt2": "(goals\n(goal\n  (exists ((z Int)) (not (<= z y)))\n  :precision precise :depth 1)\n)\n",
	"nlsat_complement_propagation.smt2": "sat\n(((= (* x0 x0) t) true)\n ((= (* x1 x1) t) true))\nunsat\nsat\n",
	// AUDIT.md nlsat_03-F5: nlsat accepts the algebraic params.
	"nlsat_algebraic_params.smt2": "unsat\n",
	// AUDIT.md nlsat_03-F5: the solver's own algebraic manager, irrational model value.
	"nlsat_algebraic_params_model.smt2": "sat\n(model \n  (define-fun x () Real\n    (root-obj (+ (^ x 3) (- 2)) 1))\n  (define-fun y () Real\n    1.0)\n)\n",
	// AUDIT.md nlsat_03-F4: shuffle_vars reorders by the shuffled vector itself.
	"nlsat_shuffle_perm.smt2": "sat\n(model \n  (define-fun a () Real\n    9.0)\n  (define-fun b () Real\n    (/ 1.0 8.0))\n  (define-fun c () Real\n    (- 21.0))\n  (define-fun d () Real\n    (/ 1.0 2.0))\n)\n",
	// AUDIT.md nlsat_03-F3: the nlsat seed reaches the interval-set manager.
	"nlsat_seed_witness.smt2": "sat\n(model \n  (define-fun a () Real\n    (- (/ 1.0 8.0)))\n  (define-fun b () Real\n    (- 9.0))\n  (define-fun c () Real\n    2.0)\n  (define-fun d () Real\n    3.0)\n)\n",
	// AUDIT.md muz_fp_01-F5: the bit-blast answer is the Boolean relation's formula.
	"fp_datalog_bit_blast_answer.smt2": "sat\n(or (and (= (:var 0) false) (= (:var 1) true))\n    (and (= (:var 0) true) (= (:var 1) false)))\n",
	// AUDIT.md muz_fp_02-F4: Karr favourite with similarity threshold 1.
	"datalog_karr_similarity_threshold_one.smt2": "unknown\napproximated relations\nunsat\n",
	// AUDIT.md muz_fp_02-F4: rel_query does not run mk_explanations (bound favourite).
	"datalog_bound_explanations_rel_query.smt2": "unknown\napproximated relations\nunsat\n",
	// AUDIT.md muz_fp_02-F4: rel_query does not run mk_explanations (Karr favourite).
	"datalog_karr_explanations_rel_query.smt2": "unknown\napproximated relations\nunsat\n",
	// AUDIT.md muz_fp_02-F4: rel_query does not run mk_explanations (interval favourite).
	"datalog_interval_explanations_rel_query.smt2": "unknown\napproximated relations\nunsat\n",
	// AUDIT.md muz_fp_02-F4: rel_query does not run mk_magic_sets (bound favourite).
	"datalog_bound_magic_sets_rel_query.smt2": "unknown\napproximated relations\nunsat\n",
	// AUDIT.md muz_fp_02-F4: rel_query does not run mk_magic_sets (interval favourite).
	"datalog_interval_magic_sets_rel_query.smt2": "unknown\napproximated relations\nunsat\n",
	// AUDIT.md muz_transforms_01-F3: coi model converter walks func_decl_set table order.
	"horn_coi_model_order.smt2": "sat\n(model \n  (define-fun inv ((x!0 Int)) Bool\n    (<= x!0 10))\n  (define-fun a4 ((x!0 Int)) Bool\n    true)\n  (define-fun a3 ((x!0 Int)) Bool\n    true)\n  (define-fun a2 ((x!0 Int)) Bool\n    true)\n  (define-fun a1 ((x!0 Int)) Bool\n    true)\n  (define-fun a5 ((x!0 Int)) Bool\n    true)\n)\n",
	// AUDIT.md muz_transforms_02-F3: mk_slice declares !slice!N predicates in m_sliceable obj_map order.
	"slice_fresh_name_order.smt2": "unsat\n(define-fun G () Bool\n  false)\n(define-fun P!slice!3 ((x!0 Int)) Bool\n  (<= x!0 10))\n(define-fun R!slice!1 ((x!0 Int)) Bool\n  true)\n(define-fun Q!slice!2 ((x!0 Int)) Bool\n  (<= x!0 10))\n\n",
	// AUDIT.md muz_fp_03-F6: udoc apply_guard failure_case is a query default_exception.
	"datalog_doc_unhandled_guard.smt2": "(error \"query failed: Guard expression is not handled(bvule (:var 0) (:var 1))\")\nunknown\n",
	// AUDIT.md muz_fp_03-F5: tr_lazy_sparse is not a table plugin name (sparse fallback).
	"datalog_default_table_tr_lazy_sparse.smt2": "sat\n(or (and (= (:var 0) #x9) (= (:var 1) #x3))\n    (and (= (:var 0) #x3) (= (:var 1) #x7))\n    (and (= (:var 0) #x7) (= (:var 1) #x1))\n    (and (= (:var 0) #x1) (= (:var 1) #xc))\n    (and (= (:var 0) #xc) (= (:var 1) #x5))\n    (and (= (:var 0) #x9) (= (:var 1) #x7))\n    (and (= (:var 0) #x3) (= (:var 1) #x1))\n    (and (= (:var 0) #x7) (= (:var 1) #xc))\n    (and (= (:var 0) #x1) (= (:var 1) #x5))\n    (and (= (:var 0) #x9) (= (:var 1) #x1))\n    (and (= (:var 0) #x3) (= (:var 1) #xc))\n    (and (= (:var 0) #x7) (= (:var 1) #x5))\n    (and (= (:var 0) #x9) (= (:var 1) #xc))\n    (and (= (:var 0) #x3) (= (:var 1) #x5))\n    (and (= (:var 0) #x9) (= (:var 1) #x5)))\n",
	// AUDIT.md muz_fp_03-F5: an unknown default_table name falls back to sparse.
	"datalog_default_table_unknown.smt2": "sat\n(or (and (= (:var 0) #x9) (= (:var 1) #x3))\n    (and (= (:var 0) #x3) (= (:var 1) #x7))\n    (and (= (:var 0) #x7) (= (:var 1) #x1))\n    (and (= (:var 0) #x1) (= (:var 1) #xc))\n    (and (= (:var 0) #xc) (= (:var 1) #x5))\n    (and (= (:var 0) #x9) (= (:var 1) #x7))\n    (and (= (:var 0) #x3) (= (:var 1) #x1))\n    (and (= (:var 0) #x7) (= (:var 1) #xc))\n    (and (= (:var 0) #x1) (= (:var 1) #x5))\n    (and (= (:var 0) #x9) (= (:var 1) #x1))\n    (and (= (:var 0) #x3) (= (:var 1) #xc))\n    (and (= (:var 0) #x7) (= (:var 1) #x5))\n    (and (= (:var 0) #x9) (= (:var 1) #xc))\n    (and (= (:var 0) #x3) (= (:var 1) #x5))\n    (and (= (:var 0) #x9) (= (:var 1) #x5)))\n",
	// AUDIT.md muz_fp_02-F7: threshold 1 merges a two-rule class.
	"datalog_similarity_threshold_one_merge.smt2": "sat\n(or (= (:var 0) #b10) (= (:var 0) #b01))\n",
	// AUDIT.md muz_fp_02-F7: similarity threshold 0 runs the compressor.
	"datalog_similarity_threshold_zero.smt2": "sat\n(= (:var 0) #b01)\n",
	// AUDIT.md muz_fp_02-F7: similarity threshold 1 runs the compressor.
	"datalog_similarity_threshold_one.smt2": "sat\n(= (:var 0) #b01)\n",
	// AUDIT.md interp_02-F4: the unsupported-rule diagnostic goes to stderr.
	"interp_unsupported_rule_message.smt2": "(error \"line 5 column 131: theory not supported by interpolation or bad proof\")\n",
	// AUDIT.md tactic_sls_ufbv_01-F2: SLS initialize/reset trace vector (TestTraceGolden).
	"sls_trace_initialize_reset.smt2": "sat\n",
	// AUDIT.md tactic_sls_ufbv_01-F2: SLS reset/randomize/mk_random_move trace vector (TestTraceGolden).
	"sls_trace_random_moves.smt2": "unknown\n",
	// AUDIT.md tactic_small_02-F1: QF_BV uses the SMT solver incrementally when rewriter.hi_div0 is false.
	"qfbv_hi_div0_false_incremental.smt2": "sat\n(model \n  (define-fun y () (_ BitVec 8)\n    #x00)\n  (define-fun x () (_ BitVec 8)\n    #x00)\n  (define-fun bvudiv0 ((x!0 (_ BitVec 8))) (_ BitVec 8)\n    (ite (= x!0 #x00) #x05\n      #x05))\n)\n",
	// AUDIT.md tactic_small_01-F3: fpa2bv applies max_steps and reports a tactic failure.
	"fpa2bv_max_steps.smt2": "(error \"tactic failed: max. steps exceeded\")\n",
	// AUDIT.md tactic_small_01-F1: mk_ite dec_refs n1 before n2.
	"aig_ite_same_branches.smt2": "(goals\n(goal\n  (or p x (not (or (not y) (not z))))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md tactic_core_02-F3: the declassifier visits quantifier patterns.
	"pb_preprocess_pattern_declassify.smt2": "(goals\n(goal\n  a\n  (forall ((x Int)) (! (> x 0) :pattern ((f x a))))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md tactic_core_02-F2: pure_args accepts (not false).
	"pb_preprocess_not_false.smt2": "(goals\n(goal\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md tactic_core_01-F2: injectivity keeps m_eq's rewriter cache across applications.
	"injectivity_cache_across_goals.smt2": "(goals\n(goal\n  p\n  (or (= (f a) (f b)) q)\n  (or (= (f a) (f b)) r)\n  :precision precise :depth 1)\n(goal\n  (forall ((x Int)) (= (g (f x)) x))\n  (or (= (f a) (f b)) q)\n  (or (= (f a) (f b)) r)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md tactic_core_01-F1: cofactor_elim_term_ite::cleanup restores the constructor params.
	"cofactor_params_after_cleanup.smt2": "(goals\n(goal\n  a\n  (ite (= x 1) (not (<= (+ x y) 0)) (not (<= y 0)))\n  :precision precise :depth 2)\n(goal\n  b\n  (ite (= x 1) (not (<= y (- 1))) (not (<= y 0)))\n  :precision precise :depth 2)\n)\n",
	// AUDIT.md tactic_top_01-F6: and_then keeps t2's model converter when models are off.
	"and_then_mc_models_off.smt2": "(goals\n(goal\n  (r b)\n  :precision over :depth 2)\n)\n(filter-model-converter)\n",
	// AUDIT.md tactic_top_01-F4: has_patterns counts no-patterns, so the body is not connected.
	"sine_no_pattern_only.smt2": "(goals\n(goal\n  (r b)\n  :precision over :depth 1)\n)\n",
	// AUDIT.md tactic_top_01-F3: num_consts_probe ignores patterns.
	"probe_num_consts_pattern.smt2": "(goals\n(goal\n  (forall ((x Int)) (! (> x d) :pattern ((f x c))))\n  :precision precise :depth 0)\n)\n",
	// AUDIT.md tactic_arith_03-F8: purify-arith keeps a null proof for an
	// unchanged quantifier (mk_quant_intro with a null premise).
	"purify_arith_unchanged_quantifier_proof.smt2": "unsat\n((proof\n(let ((?x38 (f 1)))\n (let (($x493 (<= ?x38 0)))\n (let (($x47 (>= ?x38 0)))\n (let (($x48 (not $x47)))\n (let ((@x50 (monotonicity (rewrite (= (<= 0 ?x38) $x47)) (= (not (<= 0 ?x38)) $x48))))\n (let (($x42 (not (<= 0 ?x38))))\n (let ((@x60 (mp (asserted (< ?x38 0)) (rewrite (= (< ?x38 0) $x42)) $x42)))\n (let (($x483 (forall ((x Int) )(! (not (<= (f x) 0)) :pattern ( (f x) ) :qid k!3))\n ))\n (let (($x33 (forall ((x Int) )(! (not (<= (f x) 0)) :qid k!3))\n ))\n (let ((@x487 (quant-intro (refl (= (not (<= (f ?0) 0)) (not (<= (f ?0) 0)))) (= $x33 $x483))))\n (let ((@x65 (nnf-pos (refl (~ (not (<= (f ?0) 0)) (not (<= (f ?0) 0)))) (~ $x33 $x33))))\n (let (($x27 (forall ((x Int) )(! (let ((?x24 (f x)))\n (> ?x24 0)) :qid k!3))\n ))\n (let ((@x35 (quant-intro (rewrite (= (> (f ?0) 0) (not (<= (f ?0) 0)))) (= $x27 $x33))))\n (let ((@x57 (nnf-pos (refl (~ (> (f ?0) 0) (> (f ?0) 0))) (~ $x27 $x27))))\n (let ((@x488 (mp (mp~ (mp (mp~ (asserted $x27) @x57 $x27) @x35 $x33) @x65 $x33) @x487 $x483)))\n (unit-resolution ((_ quant-inst 1) (or (not $x483) (not $x493))) @x488 (unit-resolution ((_ th-lemma arith farkas 1 1) (or $x493 $x47)) (mp @x60 @x50 $x48) $x493) false))))))))))))))))))\n\n",
	// AUDIT.md tactic_arith_03-F3: purify-arith's extension model converter
	// walks m_sin_cos in obj_map order.
	"purify_arith_many_angles_mc.smt2": "(goals\n(goal\n  (not (<= (+ k!0 k!2 k!4 k!6 k!8 k!10 k!12 k!14 k!16 k!18) (/ 1.0 2.0)))\n  (= 1.0 (+ (* k!0 k!0) (* k!1 k!1)))\n  (= 1.0 (+ (* k!2 k!2) (* k!3 k!3)))\n  (= 1.0 (+ (* k!4 k!4) (* k!5 k!5)))\n  (= 1.0 (+ (* k!6 k!6) (* k!7 k!7)))\n  (= 1.0 (+ (* k!8 k!8) (* k!9 k!9)))\n  (= 1.0 (+ (* k!10 k!10) (* k!11 k!11)))\n  (= 1.0 (+ (* k!12 k!12) (* k!13 k!13)))\n  (= 1.0 (+ (* k!14 k!14) (* k!15 k!15)))\n  (= 1.0 (+ (* k!16 k!16) (* k!17 k!17)))\n  (= 1.0 (+ (* k!18 k!18) (* k!19 k!19)))\n  :precision precise :depth 4)\n)\n(concat-model-converter\n(filter-model-converter k!0 k!10 k!18 k!8 k!12 k!6 k!14 k!16 k!4 k!2)\n(extension-model-converter\n  (t0 (ite (>= k!0 0.0) (acos k!1) (+ (acos (- k!1)) pi)))\n  (t2 (ite (>= k!4 0.0) (acos k!5) (+ (acos (- k!5)) pi)))\n  (t5 (ite (>= k!10 0.0) (acos k!11) (+ (acos (- k!11)) pi)))\n  (t4 (ite (>= k!8 0.0) (acos k!9) (+ (acos (- k!9)) pi)))\n  (t7 (ite (>= k!14 0.0) (acos k!15) (+ (acos (- k!15)) pi)))\n  (t9 (ite (>= k!18 0.0) (acos k!19) (+ (acos (- k!19)) pi)))\n  (t8 (ite (>= k!16 0.0) (acos k!17) (+ (acos (- k!17)) pi)))\n  (t6 (ite (>= k!12 0.0) (acos k!13) (+ (acos (- k!13)) pi)))\n  (t1 (ite (>= k!2 0.0) (acos k!3) (+ (acos (- k!3)) pi)))\n  (t3 (ite (>= k!6 0.0) (acos k!7) (+ (acos (- k!7)) pi))))\n)\n",
	// AUDIT.md tactic_arith_03-F7: recover-01 model order (get-model).
	"recover01_two_vars_model.smt2": "sat\n(model \n  (define-fun x () Int\n    3)\n  (define-fun q () Bool\n    false)\n  (define-fun p () Bool\n    true)\n  (define-fun y () Int\n    7)\n  (define-fun r () Bool\n    true)\n)\n",
	// AUDIT.md tactic_arith_03-F7: recover-01 interleaves the Boolean
	// definitions with each recovered variable in its model converter.
	"recover01_two_vars_mc.smt2": "(goals\n(goal\n  (not (<= (+ (* 3 k!1) (* 5 k!2) (* 7 k!0)) 9))\n  (<= 0 k!0)\n  (<= k!0 1)\n  (<= 0 k!1)\n  (<= k!1 1)\n  (<= 0 k!2)\n  (<= k!2 1)\n  :precision precise :depth 1)\n)\n(concat-model-converter\n(filter-model-converter k!0 k!1 k!2)\n(extension-model-converter\n  (r (= k!0 1))\n  (y (* 7 k!0))\n  (p (= k!1 1))\n  (q (= k!2 1))\n  (x (+ (* 3 k!1) (* 5 k!2))))\n)\n",
	// AUDIT.md tactic_arith_03-F4: the printed pb2bv model converter in
	// m_const2bit obj_map order.
	"pb2bv_model_converter_order.smt2": "(goals\n(goal\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  (bvule #b0010100\n         (bvadd (ite k!0 #b0001100 #b0000000)\n                (ite k!1 #b0001011 #b0000000)\n                (ite k!2 #b0001010 #b0000000)\n                (ite k!3 #b0001001 #b0000000)\n                (ite k!4 #b0001000 #b0000000)\n                (ite k!5 #b0000111 #b0000000)\n                (ite k!6 #b0000110 #b0000000)\n                (ite k!7 #b0000101 #b0000000)\n                (ite k!8 #b0000100 #b0000000)\n                (ite k!9 #b0000011 #b0000000)\n                (ite k!10 #b0000010 #b0000000)\n                (ite k!11 #b0000001 #b0000000)))\n  (let ((a!1 (ite k!9 (and (not k!10) (not k!11)) (or (not k!10) (not k!11)))))\n  (let ((a!2 (ite k!8 (and (not k!9) (not k!10) (not k!11)) a!1))\n        (a!8 (ite k!8 a!1 (or (not k!9) (not k!10) (not k!11)))))\n  (let ((a!3 (ite k!7 (and (not k!8) (not k!9) (not k!10) (not k!11)) a!2))\n        (a!12 (ite k!6\n                   (ite k!7 a!2 a!8)\n                   (ite k!7 a!8 (or (not k!8) (not k!9) (not k!10) (not k!11))))))\n  (let ((a!4 (ite k!6\n                  (and (not k!7) (not k!8) (not k!9) (not k!10) (not k!11))\n                  a!3)))\n  (let ((a!5 (ite k!5\n                  (and (not k!6)\n                       (not k!7)\n                       (not k!8)\n                       (not k!9)\n                       (not k!10)\n                       (not k!11))\n                  a!4))\n        (a!9 (ite k!5 a!4 (ite k!6 a!3 (ite k!7 a!2 a!8)))))\n  (let ((a!6 (ite k!4\n                  (and (not k!5)\n                       (not k!6)\n                       (not k!7)\n                       (not k!8)\n                       (not k!9)\n                       (not k!10)\n                       (not k!11))\n                  a!5))\n        (a!13 (ite k!4 a!9 (ite k!5 (ite k!6 a!3 (ite k!7 a!2 a!8)) a!12))))\n  (let ((a!7 (ite k!3\n                  (and (not k!4)\n                       (not k!5)\n                       (not k!6)\n                       (not k!7)\n                       (not k!8)\n                       (not k!9)\n                       (not k!10)\n                       (not k!11))\n                  a!6)))\n  (let ((a!10 (ite k!2 a!7 (ite k!3 a!6 (ite k!4 a!5 a!9)))))\n  (let ((a!11 (ite k!1\n                   (ite k!2\n                        (and (not k!3)\n                             (not k!4)\n                             (not k!5)\n                             (not k!6)\n                             (not k!7)\n                             (not k!8)\n                             (not k!9)\n                             (not k!10)\n                             (not k!11))\n                        a!7)\n                   a!10))\n        (a!14 (ite k!1\n                   a!10\n                   (ite k!2\n                        (ite k!3 a!6 (ite k!4 a!5 a!9))\n                        (ite k!3 (ite k!4 a!5 a!9) a!13)))))\n    (ite k!0 a!11 a!14))))))))))\n  :precision precise :depth 1)\n)\n(concat-model-converter\n(filter-model-converter k!0 k!10 k!11 k!2 k!3 k!8 k!9 k!1 k!5 k!6 k!7 k!4)\n(pb2bv-model-converter\n  (x11 k!0)\n  (x1 k!10)\n  (x0 k!11)\n  (x9 k!2)\n  (x8 k!3)\n  (x3 k!8)\n  (x2 k!9)\n  (x10 k!1)\n  (x6 k!5)\n  (x5 k!6)\n  (x4 k!7)\n  (x7 k!4))\n)\n",
	// AUDIT.md tactic_arith_03-F4: pb2bv's filter and model converter walk
	// m_const2bit in obj_map order.
	"pb2bv_model_order.smt2": "sat\n(model \n  (define-fun x11 () Int\n    1)\n  (define-fun x1 () Int\n    0)\n  (define-fun x0 () Int\n    0)\n  (define-fun x9 () Int\n    0)\n  (define-fun x8 () Int\n    0)\n  (define-fun x3 () Int\n    1)\n  (define-fun x2 () Int\n    0)\n  (define-fun x10 () Int\n    0)\n  (define-fun x6 () Int\n    0)\n  (define-fun x5 () Int\n    0)\n  (define-fun x4 () Int\n    1)\n  (define-fun x7 () Int\n    0)\n)\n",
	// AUDIT.md tactic_arith_01-F2: eq2bv add_fd re-inserts a known variable
	// with a larger value, which can expand m_max and reorder z!N.
	"eq2bv_reinsert_expand.smt2": "(goals\n(goal\n  (or (= z!4 #b01)\n      (= z!2 #b01)\n      (= z!6 #b01)\n      (= z!3 #b01)\n      (= z!5 #b01)\n      (= z!0 #b01)\n      (= z!1 #b01))\n  (or (= z!4 #b10) (= z!2 #b00))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md tactic_arith_01-F1: degree-shift save_degree re-inserts a known
	// constant, which can expand m_var2degree and reorder k!N.
	"degree_shift_reinsert_expand.smt2": "(goals\n(goal\n  (not (<= (+ k!4 k!2 k!6 k!3 k!5 k!0 k!1) 1.0))\n  (not (<= 5.0 (^ k!4 2.0)))\n  (>= k!0 0.0)\n  (>= k!1 0.0)\n  (>= k!2 0.0)\n  (>= k!3 0.0)\n  (>= k!4 0.0)\n  (>= k!5 0.0)\n  (>= k!6 0.0)\n  :precision precise :depth 2)\n)\n",
	// AUDIT.md tactic_arith_03-F5: pb2bv names the atom, not the monomial, as the
	// offending expression.
	"pb2bv_offending_atom.smt2": "(error \"tactic failed: goal is in a fragment unsupported by pb2bv. Offending expression: (>= (+ x y 1) 2)\")\n",
	// AUDIT.md tactic_arith_03-F6: arith-max-bw/arith-max-deg walk quantifier
	// bodies (for_each_expr_at).
	"probe_arith_quantified_stats.smt2": "(error \"tactic failed: fail-if tactic\")\n(error \"tactic failed: fail-if tactic\")\n",
	// AUDIT.md tactic_bv_01-F3: bv1-blast's model converter walks
	// m_const2bits in obj_map order.
	"bv1_blast_model_order.smt2": "sat\n(model \n  (define-fun e () (_ BitVec 4)\n    #x2)\n  (define-fun c () (_ BitVec 4)\n    #xc)\n  (define-fun d () (_ BitVec 4)\n    #x1)\n  (define-fun b () (_ BitVec 4)\n    #x4)\n  (define-fun a () (_ BitVec 4)\n    #x4)\n)\n",
	// AUDIT.md tactic_bv_01-F2: elim-small-bv's th_rewriter ignores the tactic's
	// max_steps; the outer rewriter stops expanding instead.
	// elim_small_bv_max_steps_simplifier: excluded, g3 fixes z3 4.7.1's partial
	// elim-small-bv expansion (test_vectors/z3_bug_exclusions.txt).
	// "elim_small_bv_max_steps_simplifier.smt2": "(goals\n(goal\n  (forall ((x (_ BitVec 2)))\n    (and (p x #b00 #b00) (p x #b00 #b01) (p x #b01 #b00) (p x #b01 #b01)))\n  (q #b00)\n  (q #b01)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md tactic_bv_01-F4: bv-bounds is_bound rejects (= numeral numeral).
	"bv_bounds_numeral_equality.smt2": "(goals\n(goal\n  (or p (ite (= #x01 #x02) (= #x03 #x02) q))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md tactic_bv_01-F5: bvarray2uf declares produce_models, so
	// using-params accepts it.
	"bvarray2uf_produce_models_param.smt2": "(goals\n(goal\n  (= (f_t!!0 #x1) #x2)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md ast_sub_02-F4: nnf/snf collect_param_descrs is
	// nnf::get_param_descrs; a bad mode throws "invalid NNF mode".
	"nnf_tactic_params.smt2": "(error \"line 3 column 35: invalid NNF mode\")\n(goals\n(goal\n  (exists ((x Int)) (not (p x)))\n  :precision precise :depth 1)\n)\n(goals\n(goal\n  (not (p x!0))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md ast_sub_01-F1: quasi_macros::apply_macros th-rewrites every
	// expanded formula with its member m_rewriter.
	"quasi_macros_rewrites_unchanged.smt2": "(goals\n(goal\n  (not (<= a 1))\n  (not (<= (g 2) (+ 1 a)))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md ast_sub_01-F2: expand_macros' th_rewriter(m) reads the global
	// rewriter module (rewriter.som).
	"macro_finder_rewriter_som.smt2": "(goals\n(goal\n  (not (<= (+ a (* a a)) 3))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md ast_rewriter_06-F1: blaster's bool_rewriter reads the global
	// rewriter module (ite_extra_rules) before set_flat/set_elim_and.
	"bit_blast_ite_extra_rules.smt2": "(goals\n(goal\n  (let ((a!1 (not (ite (or k!6 k!7)\n                       k!3\n                       (ite k!5 (ite k!4 k!3 k!2) (ite k!4 k!1 k!0))))))\n    (not (= a!1 k!8)))\n  (let ((a!1 (= (not (ite (or k!6 k!7 k!5) k!3 (ite k!4 k!2 k!1))) k!9)))\n    (not a!1))\n  (let ((a!1 (= (not (ite (or k!6 k!7 k!5 k!4) k!3 k!2)) k!10)))\n    (not a!1))\n  (not (= (not k!3) k!11))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md ast_rewriter_05-F3: th_rewriter passes an empty params_ref to
	// elim_unused_vars, so a ground body drops its quantifier.
	"th_rewriter_ground_qbody_param.smt2": "(not (<= (f a) 0))\n",
	// AUDIT.md ast_rewriter_05-F2: mk_seq_at bounds only a single atom
	// (min_length(1, &a, len)); a concat of units is left alone.
	"seq_at_concat_out_of_range.smt2": "(seq.at (seq.++ (seq.unit x) (seq.unit y)) 5)\n",
	// AUDIT.md ast_rewriter_05-F1: mk_app_core returns the sole argument of a
	// unary re.++ / re.union.
	"regex_single_arg_concat_union.smt2": "(str.to.re \"a\")\n(str.to.re \"a\")\n(= x \"a\")\n(= x \"a\")\n",
	// AUDIT.md opt_02-F2: sortmax evaluates soft terms without model completion.
	"opt_sortmax_negated_soft.smt2": "sat\n(model \n  (define-fun x3 () Bool\n    false)\n  (define-fun x2 () Bool\n    false)\n)\n",
	// AUDIT.md model_01-F3: mk_array_eq_core iterates table1 in core_hashtable order.
	"eval_array_eq_table_order.smt2": "sat\n(and (= w 0) (= s 0) (= u 0) (= t 0) (= v 0))\n",
	// AUDIT.md model_01-F1: model_evaluator forces flat arith/bv rewriters.
	"eval_flat_false.smt2": "sat\n(+ 1 b c)\n(* 2 b c)\n(bvadd #x01 x y)\n",
	// AUDIT.md muz_fp_03-F2: the doc backend runs rel_context::transform_rules
	// (coi filter, inliner, interp tail simplifier, filter/simple joins).
	"datalog_doc_coi_filter.smt2":           "sat\n(or (and (= (:var 0) #b000) (= (:var 1) #b001))\n    (and (= (:var 0) #b001) (= (:var 1) #b010)))\n",
	"datalog_doc_inline_order.smt2":         "sat\n(or (and (= (:var 0) #b011) (= (:var 1) #b011))\n    (and (= (:var 0) #b001) (= (:var 1) #b010))\n    (and (= (:var 0) #b000) (= (:var 1) #b001)))\n",
	"datalog_doc_inlined_guard.smt2":        "sat\n(or (and (= (:var 0) #b011) (= (:var 1) #b011))\n    (and (= (:var 0) #b001) (= (:var 1) #b010))\n    (and (= (:var 0) #b000) (= (:var 1) #b001)))\n",
	"datalog_doc_checked_inline_order.smt2": "sat\n(or (and (= (:var 0) #b011) (= (:var 1) #b011))\n    (and (= (:var 0) #b001) (= (:var 1) #b010))\n    (and (= (:var 0) #b000) (= (:var 1) #b001)))\n",
	// AUDIT.md muz_pdr_02-F2: model_search::get_proof_trace instantiates each
	// node's rule, hyper-resolves all children at once, and keeps the rules'
	// transformation proofs (mp/der/rewrite, the inliner's query!0 hyper-res).
	"pdr_proof_trace_certificate.smt2": "sat\n(let ((a!1 (forall ((x Int)) (=> (and (inv x) (= x 2)) err)))\n      (a!2 (forall ((A Int)) (=> (and (inv A) (= A 2)) err)))\n      (a!6 (forall ((x Int)) (=> (and (inv x) (< x 3)) (inv (+ x 1)))))\n      (a!7 (forall ((A Int) (B Int))\n             (=> (and (inv B) (= A (+ B 1)) (< B 3)) (inv A))))\n      (a!9 (forall ((A Int) (B Int))\n             (=> (and (inv B) (not (<= 3 B)) (= A (+ 1 B))) (inv A))))\n      (a!11 (forall ((x Int)) (=> (= x 0) (inv x))))\n      (a!12 (forall ((A Int)) (=> (= A 0) (inv A)))))\n(let ((a!3 (mp (asserted a!1) (symm (der (= a!2 a!1)) (= a!1 a!2)) a!2))\n      (a!4 (rewrite (= a!2 (=> (inv 2) err))))\n      (a!8 (mp (asserted a!6) (symm (der (= a!7 a!6)) (= a!6 a!7)) a!7))\n      (a!13 (mp (asserted a!11) (symm (der (= a!12 a!11)) (= a!11 a!12)) a!12)))\n(let ((a!5 ((_ hyper-res 1 0)\n             (asserted (=> err query!0))\n             (mp a!3 a!4 (=> (inv 2) err))\n             (=> (inv 2) query!0)))\n      (a!10 (mp (mp a!8 (rewrite (= a!7 a!9)) a!9) (rewrite (= a!9 a!9)) a!9))\n      (a!14 (mp a!13 (rewrite (= a!12 (inv 0))) (inv 0))))\n(let ((a!15 (hyper-res (mp a!10 (rewrite (= a!9 a!9)) a!9) a!14 (inv 1))))\n(let ((a!16 (hyper-res (mp a!10 (rewrite (= a!9 a!9)) a!9) a!15 (inv 2))))\n  ((_ hyper-res 1 0) a!5 a!16 query!0))))))\n",
	// AUDIT.md qe_03-F4: spacer array_project_eqs_util (trace checked by
	// TestTraceGolden with G3_GOLDEN_TAGS=qe,model_evaluator).
	"fp_spacer_array_project_eqs.smt2": "sat\n\n",
	// AUDIT.md math_polynomial_01-F1: sort_roots uses libstdc++ std::sort
	// (compare trace checked by TestTraceGolden with G3_GOLDEN_TAGS=algebraic).
	"nra_root_sort_order.smt2":         "sat\n",
	"nra_root_sort_order_quartic.smt2": "sat\n",
	// AUDIT.md opt_01-F3: maxres sort_assumptions uses libstdc++ std::sort
	// on 17 tied-weight assumptions, so the model order matches z3.
	"maxres_hill_climb_tie_order.smt2": "sat\n(objectives\n ( 0)\n)\n(model \n  (define-fun p7 () Bool\n    true)\n  (define-fun p14 () Bool\n    true)\n  (define-fun p10 () Bool\n    false)\n  (define-fun p17 () Bool\n    true)\n  (define-fun p16 () Bool\n    true)\n  (define-fun p6 () Bool\n    true)\n  (define-fun p18 () Bool\n    false)\n  (define-fun p20 () Bool\n    false)\n  (define-fun p13 () Bool\n    true)\n  (define-fun p4 () Bool\n    true)\n  (define-fun p2 () Bool\n    true)\n  (define-fun p11 () Bool\n    true)\n  (define-fun p9 () Bool\n    true)\n  (define-fun p12 () Bool\n    true)\n  (define-fun p19 () Bool\n    true)\n  (define-fun p15 () Bool\n    true)\n  (define-fun p21 () Bool\n    true)\n)\n",
	// AUDIT.md util_lp_05-F1: sort_non_basis_rational uses libstdc++
	// std::sort, so the LRA optimum's model matches z3.
	"lra_sort_non_basis_introsort.smt2": "sat\n(objectives\n ((+ x3 x9 x5 x17 x19 x20 x22 x2 x21 x23 x0 x12) 45)\n)\n(model \n  (define-fun x20 () Real\n    4.0)\n  (define-fun x0 () Real\n    1.0)\n  (define-fun x22 () Real\n    2.0)\n  (define-fun x9 () Real\n    4.0)\n  (define-fun x17 () Real\n    4.0)\n  (define-fun x23 () Real\n    2.0)\n  (define-fun x13 () Real\n    0.0)\n  (define-fun x8 () Real\n    0.0)\n  (define-fun x14 () Real\n    0.0)\n  (define-fun x2 () Real\n    2.0)\n  (define-fun x7 () Real\n    0.0)\n  (define-fun x1 () Real\n    0.0)\n  (define-fun x6 () Real\n    0.0)\n  (define-fun x10 () Real\n    0.0)\n  (define-fun x21 () Real\n    10.0)\n  (define-fun x18 () Real\n    0.0)\n  (define-fun x3 () Real\n    7.0)\n  (define-fun x12 () Real\n    1.0)\n  (define-fun x19 () Real\n    7.0)\n  (define-fun x15 () Real\n    (- 1.0))\n  (define-fun x5 () Real\n    1.0)\n  (define-fun x4 () Real\n    0.0)\n  (define-fun x11 () Real\n    0.0)\n)\n",
	// AUDIT.md math_misc_01-F1: grobner merge_monomials charges
	// limit().inc(sz); model_finder::fix_model has no entry checkpoint.
	"grobner_rlimit_unknown.smt2": "unknown\n",
	// AUDIT.md util_numeral_02-F1: f2n floor/ceil only SASSERT regularity,
	// so an mpf integer bound that rounds to zero is accepted.
	"subpaving_mpf_int_bound_floor_zero.smt2": "(goals\n(goal\n  (<= (to_real x) (/ 1.0 2.0))\n  (>= (to_real x) (- 3.0))\n  :precision precise :depth 2)\n)\n",
	"subpaving_mpf_int_bound_ceil_zero.smt2":  "(goals\n(goal\n  (>= (to_real x) (- (/ 1.0 2.0)))\n  (<= (to_real x) 3.0)\n  :precision precise :depth 2)\n)\n",
	// AUDIT.md math_subpaving_04-F1: the :numeral mpff subpaving tactic
	// constructs without a process owner (command-line AST manager).
	"subpaving_mpff_basic.smt2":        "unknown\n",
	"subpaving_div_zero_den_mpff.smt2": "(goals\n(goal\n  (>= y (- 2.0))\n  (<= y 2.0)\n  (>= a 1.0)\n  (<= a 2.0)\n  (<= (* a (^ y 2.0)) 10.0)\n  (>= (* a (^ y 2.0)) 1.0)\n  :precision precise :depth 2)\n)\n",
	// AUDIT.md math_subpaving_01-F1: interval div only SASSERTs a zero-free
	// denominator; a closed zero endpoint takes the P1 branches. Before the
	// fix all three failed with "interval: undefined extended rational
	// operation" (print_nodes output goes to os.Stdout, so it is omitted).
	"subpaving_div_zero_den.smt2":      "(goals\n(goal\n  (>= y (- 2.0))\n  (<= y 2.0)\n  (>= a 1.0)\n  (<= a 2.0)\n  (<= (* a (^ y 2.0)) 10.0)\n  (>= (* a (^ y 2.0)) 1.0)\n  :precision precise :depth 2)\n)\n",
	"subpaving_div_zero_den_hwf.smt2":  "(goals\n(goal\n  (>= y (- 2.0))\n  (<= y 2.0)\n  (>= a 1.0)\n  (<= a 2.0)\n  (<= (* a (^ y 2.0)) 10.0)\n  (>= (* a (^ y 2.0)) 1.0)\n  :precision precise :depth 2)\n)\n",
	"subpaving_div_zero_den_mpfx.smt2": "(goals\n(goal\n  (>= y (- 2.0))\n  (<= y 2.0)\n  (>= a 1.0)\n  (<= a 2.0)\n  (<= (* a (^ y 2.0)) 10.0)\n  (>= (* a (^ y 2.0)) 1.0)\n  :precision precise :depth 2)\n)\n",
	// AUDIT.md duality_01-F3 follow-up (TestDualityScaleRealQueries): with
	// xform.scale, q2's body becomes p(v, s) with v = 2.0*s and, without
	// eq2ineq, iZ3 cannot interpolate the proof: since the duality_iz3 fork
	// fix takes its mixed rewrite, chain_ineqs throws bad_ineq_inference.
	"duality_scale_interpolation_refusal.smt2": "(error \"query failed: bad_ineq_inference\")\nunknown\n",
	// AUDIT.md muz_fp_02-F5: rel_context keeps engine_base::get_model, an empty model.
	"datalog_horn_empty_model.smt2": "sat\n(model \n)\n(P #b01)\n(Q #b01)\n",
	// AUDIT.md muz_fp_01-F4: (query r) is rel_context::query(num_rels, rels), which ignores generate_explanations.
	"fp_datalog_relation_query_ignores_explanations.smt2": "sat\n(or (= (:var 0) #b10) (= (:var 0) #b01))\n",
	// AUDIT.md muz_fp_02-F3: without xform.karr the karr_relation favourite names no plugin.
	"datalog_karr_favourite_disabled.smt2":    "sat\ntrue\nunsat\n",
	"datalog_karr_favourite_disabled_bv.smt2": "sat\n(= (:var 0) #b01)\n",
	// AUDIT.md muz_fp_02-F2: arithmetic default_relation favourites fall back to tables for finite signatures.
	"datalog_arith_favourite_finite_fallback.smt2":      "sat\n(= (:var 0) #b01)\n",
	"datalog_bound_favourite_finite_fallback.smt2":      "sat\n(= (:var 0) #b01)\n",
	"datalog_interval_favourite_nullary_imprecise.smt2": "unknown\napproximated relations\nsat\n(= (:var 0) #b01)\n",
	// AUDIT.md muz_fp_01-F3: the default favourite falls back to tables per signature; unused Int relations stay empty.
	"fp_datalog_unused_int_relation.smt2":     "sat\n(or (= (:var 0) #b00) (= (:var 0) #b01) (= (:var 0) #b10))\n",
	"fp_datalog_empty_mixed_int_nullary.smt2": "unsat\nunsat\n",
	// AUDIT.md muz_fp_03-F4: horn resolves fixedpoint.engine / :engine instead of forcing auto-config.
	"horn_tactic_engine_param.smt2":        "(error \"tactic failed: Rule contains infinite sorts in rule <null>:\np(#0) :- \n (= (:var 0) 0).\n\")\n",
	"horn_tactic_using_params_engine.smt2": "(error \"tactic failed: Rule contains infinite sorts in rule <null>:\np(#0) :- \n (= (:var 0) 0).\n\")\n",
	// AUDIT.md muz_fp_01-F2: check_rules rejects Datalog rules over infinite sorts before any relation plugin.
	"fp_datalog_int_rules_infinite_sorts.smt2":      "(error \"query failed: Rule contains infinite sorts in rule <null>:\np(0).\n\")\nunknown\n",
	"fp_datalog_bound_relation_infinite_sorts.smt2": "(error \"query failed: Rule contains infinite sorts in rule <null>:\np(0).\n\")\nunknown\n",
	// AUDIT.md muz_fp_04 (needs verification): xform.scale builds compound head arguments; release rule_manager::mk does not check them.
	"fp_clp_scale_head_args.smt2": "sat\n",
	"fp_bmc_scale_head_args.smt2": "sat\n",
	// AUDIT.md muz_fp_03-F3: horn classifies a Boolean variable disjunct with m.is_not / is_predicate.
	"horn_bool_var_disjunct.smt2": "sat\n",
	// AUDIT.md muz_fp_01-F1: nonlinear BMC inherits the m_mbqi a linear query left.
	"fp_bmc_nonlinear_inherits_linear_mbqi.smt2": "sat\nunknown\n",
	// AUDIT.md qe_04-F1: nlarith_plugin assign/subst apply factor_rewriter and th_rewriter.
	"qe_nlarith_exists_square.smt2": "(goals\n(goal\n  (exists ((x!0 Real)) (= (* x!0 x!0) y))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md qe_04-F1: nlarith_plugin assign/subst apply factor_rewriter and th_rewriter.
	"qe_nlarith_factor.smt2": "(goals\n(goal\n  (let ((a!1 (not (or (= (- 2.0) z) (not (<= (- 2.0) z)))))\n        (a!2 (+ (* (+ (- 2.0) (* (- 1.0) z)) (+ (- 2.0) (* (- 1.0) z)))\n                (* (- 1.0) (* z z))\n                (* (- 4.0) y))))\n  (let ((a!3 (not (or (= 0.0 a!2) (not (<= 0.0 a!2))))))\n  (let ((a!4 (and (>= (+ (* z z) (* 4.0 y)) 0.0) a!1 a!3))\n        (a!5 (and (>= (+ (* z z) (* 4.0 y)) 0.0)\n                  (or (and a!1 a!3) a!1 (not (<= 0.0 a!2))))))\n    (or a!4 a!5))))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md qe_03-F1: nlarith branches are built through arith_rewriter/bool_rewriter as in nlarith_util.cpp.
	"nlarith_qe_exists_bounds.smt2": "(goals\n(goal\n  (let ((a!1 (not (or (= 0.0 a) (not (<= 0.0 a)))))\n        (a!2 (not (or (= 0.0 b) (not (<= b 0.0)))))\n        (a!3 (not (<= 0.0 (+ (* (- 1.0) a) (* b b))))))\n  (let ((a!4 (and (= (+ (* (- 1.0) a) (* b b)) 0.0) a!2)))\n    (or (and a!1 a!2) a!3 a!4)))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md qe_03-F1: nlarith branches are built through arith_rewriter/bool_rewriter as in nlarith_util.cpp.
	"nlarith_qe_three_literals.smt2": "(goals\n(goal\n  (let ((a!1 (exists ((x!0 Real))\n               (not (or (> (* x!0 x!0) a) (< x!0 b) (> x!0 c))))))\n    (not a!1))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md qe_03-F1: nlarith branches are built through arith_rewriter/bool_rewriter as in nlarith_util.cpp.
	"nlarith_qe_branch_shape_eq.smt2": "(goals\n(goal\n  (<= 0.0 (+ (* (- 1.0) a) (* b b)))\n  (let ((a!1 (not (or (= 0.0 b) (not (<= b 0.0))))))\n  (let ((a!2 (and (= (+ (* (- 1.0) a) (* b b)) 0.0) a!1)))\n    (not a!2)))\n  (let ((a!1 (not (or (= 0.0 a) (not (<= 0.0 a))))))\n    (not (and a!1 (not (= b 0.0)))))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md qe_03-F1: nlarith branches are built through arith_rewriter/bool_rewriter as in nlarith_util.cpp.
	"nlarith_qe_branch_shape.smt2": "(goals\n(goal\n  (let ((a!1 (and (or (= (- 1.0) a) (not (<= a (- 1.0)))) (<= b 0.0))))\n    (not a!1))\n  (not (<= (+ (* (- 1.0) a) (* b b)) 1.0))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md qe_05-F2: qe-sat solver_context::blast_or runs expr_quant_elim.
	"qe_sat_partial_blast_or_mod.smt2": "unsat\n",
	// AUDIT.md qe_05-F2: qe-sat solver_context::blast_or runs expr_quant_elim.
	"qe_sat_partial_blast_or.smt2": "unsat\n",
	// AUDIT.md qe_01-F1: constrain_assignment keeps the b <= k-1 literal alive across add_constraint.
	"qe_branch_limit_literal_lifetime.smt2": "(goals\n(goal\n  (or (not (<= 7.0 b)) (not (= a b)))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md nlsat_03-F1: nlqsat's nlsat params fall back to the global nlsat module.
	"nlqsat_global_max_conflicts.smt2": "unknown\n",
	// AUDIT.md nlsat_03-F1: nlsat params fall back to the global nlsat module.
	"nlsat_global_max_conflicts.smt2": "unknown\n",
	// AUDIT.md nlsat_02-F1: max_conflicts=0 is not remapped to unlimited.
	"nlsat_max_conflicts_zero.smt2": "unknown\n",
	// AUDIT.md qe_01 Needs verification: constrain_free_vars must stop when internalizing a bound compresses the row (was index out of range).
	// rlimit_agree2: g3's resource steps equal z3's through the whole run (trace comparison), so the limit stops both at the same point.
	"qe2_constrain_free_vars_compress.smt2": "(error \"tactic failed: (resource limits reached)\")\n",
	// AUDIT.md qe_05-F1: qe-sat has no proof/unsat-core fail_if checks.
	"qe_sat_unsat_cores.smt2": "sat\n(:reason-unknown \"\")\n",
	// AUDIT.md qe_05-F1: qe-sat has no proof/unsat-core fail_if checks.
	"qe_sat_proofs.smt2": "sat\n(:reason-unknown \"\")\n",
	// AUDIT.md model_01-F2: failed theory reduction falls back to evaluate_partial_theory_func.
	"eval_partial_bvudiv0.smt2": "sat\n(model \n  (define-fun x () (_ BitVec 4)\n    #x1)\n  (define-fun y () (_ BitVec 4)\n    #x0)\n  (define-fun bvudiv0 ((x!1 (_ BitVec 4))) (_ BitVec 4)\n    (ite (= x!1 #x1) #x3\n      #unspecified))\n)\n#x3\n#x0\n(ite (= z #x1) #x3 #x0)\n(model \n  (define-fun x () (_ BitVec 4)\n    #x1)\n  (define-fun y () (_ BitVec 4)\n    #x0)\n  (define-fun bvudiv0 ((x!0 (_ BitVec 4))) (_ BitVec 4)\n    (ite (= x!0 #x1) #x3\n      #x0))\n)\n",
	// AUDIT.md ast_sub_02-F1: nnf unary and/or with proofs.
	"nnf_unary_and_or_proofs.smt2": "(goals\n(goal\n  (or (and (forall ((x Int)) (p x))) q)\n  (let ((a!1 (and (forall ((x Int)) (not (p x))))))\n    (or a!1 q))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md ast_sub_02-F1: nnf keeps unary and/or (raw mk_and/mk_or).
	"nnf_unary_and_or.smt2": "(goals\n(goal\n  (or (and (forall ((x Int)) (p x))) q)\n  (let ((a!1 (and (forall ((x Int)) (not (p x))))))\n    (or a!1 q))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md ast_rewriter_04-F2: 4.7.1 pb2bv mk_le_ge has no gcd reduction.
	"card2bv_pb_no_gcd_reduction.smt2": "(goals\n(goal\n  (let ((a!1 ((_ extract 2 2)\n               (bvadd ((_ zero_extend 1) (ite a #b10 #b00))\n                      ((_ zero_extend 1) (ite b #b10 #b00))))))\n    (= a!1 #b0))\n  sn!0\n  true\n  (or (not sn!0) (not a) (not b))\n  (or (not sn!0) (not a) (not c))\n  (or (not sn!0) (not b) (not c))\n  (or sn!1 b c)\n  (or sn!1 a c)\n  (or sn!1 a b)\n  (or sn!0 (not sn!1))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md ast_rewriter_04-F1: factor_rewriter m_powers walks obj_map order.
	"qe_nonlinear_factor_power_order.smt2": "(goals\n(goal\n  (let ((a!1 (or (and (not (<= a 0.0)) (not (<= b 0.0)))\n                 (and (not (<= 0.0 a)) (not (<= 0.0 b)))))\n        (a!2 (or (and (not (<= 0.0 a)) (not (<= b 0.0)))\n                 (and (not (<= a 0.0)) (not (<= 0.0 b))))))\n  (let ((a!3 (or (and (not (<= c 0.0)) a!1) (and (not (<= 0.0 c)) a!2)))\n        (a!4 (or (and (not (<= 0.0 c)) a!1) (and (not (<= c 0.0)) a!2))))\n    (or (= 0.0 b)\n        (= 0.0 a)\n        (= 0.0 c)\n        (= 0.0 d)\n        (and (not (<= 0.0 d)) a!3)\n        (and (not (<= d 0.0)) a!4))))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md ast_rewriter_03-F2: dt2bv model converters walk obj_map order.
	"dt2bv_model_order.smt2": "sat\n(model \n  (define-fun e () Color\n    green)\n  (define-fun d () Color\n    red)\n  (define-fun c () Color\n    red)\n  (define-fun a () Color\n    blue)\n  (define-fun b () Color\n    green)\n  (define-fun f () Color\n    blue)\n)\n",
	// AUDIT.md ast_rewriter_03-F2: enum2bv model extension walks obj_map order.
	"enum2bv_model_order.smt2": "sat\n(model \n  (define-fun e () Color\n    green)\n  (define-fun d () Color\n    red)\n  (define-fun c () Color\n    green)\n  (define-fun a () Color\n    blue)\n  (define-fun b () Color\n    red)\n  (define-fun f () Color\n    blue)\n)\n",
	// AUDIT.md ast_rewriter_03-F1: der follows 4.7.1 der::reduce1.
	"der_all_literals_eliminated.smt2": "(goals\n(goal\n  or\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md ast_rewriter_03-F1: der follows 4.7.1 der::reduce1.
	"der_unit_quantified_definition.smt2": "(goals\n(goal\n  false\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md ast_rewriter_03-F1: der follows 4.7.1 der::reduce1.
	"der_literal_order.smt2": "(goals\n(goal\n  (forall ((y Int)) (or (p y) (q a)))\n  (or (q (+ a 1)) (p a))\n  (forall ((x Int)) (not (= x (f x))))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md ast_rewriter_03-F1: der follows 4.7.1 der::reduce1.
	"der_nested_or_untouched.smt2": "(goals\n(goal\n  (forall ((x Int) (y Int)) (or (p y) (not (= x a)) (q x)))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md ast_rewriter_03-F1: der follows 4.7.1 der::reduce1.
	"der_exists_untouched.smt2": "(goals\n(goal\n  (exists ((x Int)) (and (= x a) (p x)))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md ast_07-F1: model define-fun argument names skip declared x!k.
	"smt2_model_var_names_env_uses.smt2": "sat\n(model \n  (define-fun x!1 () Int\n    0)\n  (define-fun x!0 () Int\n    3)\n  (define-fun f ((x!2 Int) (x!3 Int)) Int\n    (ite (and (= x!2 1) (= x!3 2)) 3\n    (ite (and (= x!2 2) (= x!3 2)) 4\n      3)))\n)\n",
	// AUDIT.md ast_07-F1: aliases and binder names skip pp_env::uses symbols.
	"smt2_pp_alias_env_uses.smt2": "(let ((a!2 (+ a!1 b a b a b a b a b a b a)))\n  (and (P a!2) (Q a!2 a!1)))\n(forall ((a!1!1 Int) (x Int)) (Q a!1!1 x))\n(forall ((P!1 Int) (x Int)) (Q P!1 x))\n(forall ((and!1 Bool) (x Int)) (and (Q x x) and!1))\n",
	// AUDIT.md ast_05-F1: unary fp.sub is fp.neg.
	"fpa_unary_sub_is_neg.smt2": "unsat\n(fp.neg f)\n",
	// AUDIT.md ast_03-F3: param_size eval for parametric and array fields.
	"datatype_param_array_sort_size.smt2": "sat\nunsat\nunsat\nunsat\n",
	// AUDIT.md ast_03-F3: a same-block datatype field contributes the default infinite size.
	"datatype_block_sort_size.smt2": "sat\n(model \n  (define-fun z () A\n    (mkA b2))\n  (define-fun y () A\n    (mkA b1))\n  (define-fun x () A\n    nilA)\n)\n",
	// AUDIT.md ast_03-F2: mk_datatypes resets datatype::util for a redeclared datatype.
	"datatype_redeclare_some_value.smt2": "sat\nb\nsat\nd\n",
	// AUDIT.md ast_03-F1: the accessor index follows the current datatype definition.
	"datatype_redeclare_accessor_order.smt2": "1\n2\nunsat\n",
	// AUDIT.md parsers_shell_01-F3: SMT-LIB 2.6 match expressions
	// (push_match_frame, compile_patterns, check_patterns).
	"match_list_head.smt2":      "sat\n(((hd l) 3))\n",
	"match_expressions.smt2":    "(ite ((_ is nil) l) 0 1)\n(let ((a!1 (ite ((_ is leaf) (left tr)) (+ 3 (val (left tr))) 3)))\n  (ite ((_ is leaf) tr) (+ 3 (val tr)) a!1))\n(ite (snd pp) (fst pp) 0)\n(forall ((q L))\n  (let ((a!1 (ite ((_ is nil) (tl (tl q))) 0 1)))\n  (let ((a!2 (ite ((_ is nil) (tl q)) (hd q) (+ (hd q) (hd (tl q)) a!1))))\n    (or (not (= q l)) (= 0 (ite ((_ is nil) q) 0 a!2))))))\n(ite ((_ is cons) l) (+ 1 (hd l)) 1)\n(ite ((_ is nil) l) (f 0) (f (hd l)))\n(ite ((_ is node) tr) 1 (val tr))\nsat\n(((left tr) (leaf 4)))\n1\n(ite ((_ is cons) l) (hd l) 9)\n(forall ((z Int)) (= z (ite ((_ is cons) l) (+ (hd l) z y) z)))\n",
	"match_non_datatype.smt2":   "(error \"line 1 column 27: pattern matching is only supported for algebraic datatypes\")\n(error \"line 2 column 29: pattern matching is only supported for algebraic datatypes\")\n",
	"match_pattern_errors.smt2": "(error \"line 3 column 36: a constructor is missing from pattern match\")\n(error \"line 4 column 28: non-exhaustive pattern match\")\n(error \"line 5 column 30: unexpected repeated variable in pattern expression\")\n(error \"line 6 column 31: invalid function declaration reference, unknown function foo\")\n(error \"line 7 column 30: mismatching number of variables supplied to constructor\")\n(error \"line 9 column 25: expecting a constructor\")\n(ite ((_ is nil) l) 1 (hd l))\n",
	// AUDIT.md opt_01-F2: opt.enable_sls is inert in z3 4.7.1 (nothing
	// calls enable_sls; pb_sls is dead), so MaxRes runs unchanged.
	"maxres_enable_sls_inert.smt2": "sat\n(objectives\n ( 6)\n)\n(model \n  (define-fun p7 () Bool\n    true)\n  (define-fun y () Int\n    16)\n  (define-fun p1 () Bool\n    true)\n  (define-fun p4 () Bool\n    true)\n  (define-fun p2 () Bool\n    false)\n  (define-fun p3 () Bool\n    true)\n  (define-fun p5 () Bool\n    false)\n  (define-fun x () Int\n    0)\n  (define-fun p6 () Bool\n    true)\n  (define-fun p0 () Bool\n    false)\n)\n",
	// AUDIT.md opt_01-F1: sortmax throws for a weight that is not
	// unsigned after find_mutexes, and maxsmt answers unknown.
	"sortmax_fractional_weight.smt2":              "unknown\n(objectives\n ( (/ 3.0 2.0))\n)\n(model \n  (define-fun b () Bool\n    false)\n  (define-fun a () Bool\n    false)\n)\n",
	"sortmax_fractional_weight_mutex.smt2":        "unknown\n(objectives\n ( (/ 3.0 2.0))\n)\n(model \n  (define-fun b () Bool\n    false)\n  (define-fun a () Bool\n    false)\n)\n",
	"sortmax_fractional_weight_second_group.smt2": "unknown\n(objectives\n ( 2)\n (g2 0)\n)\n(model \n  (define-fun b () Bool\n    false)\n  (define-fun a () Bool\n    true)\n  (define-fun c () Bool\n    true)\n)\n",
	// AUDIT.md cmd_context_01-F3: opt::context never runs check_logic on
	// objectives or soft constraints; its sort errors use the C++ texts.
	"opt_objective_outside_logic.smt2": "sat\n(objectives\n ((* x y) 4)\n)\n",
	"opt_soft_outside_logic.smt2":      "sat\n(objectives\n ( 0)\n)\n",
	"opt_message_texts.smt2":           "(error \"line 1 column 36: Invalid type for expression. Expected Boolean type.\")\n(error \"line 1 column 70: Objective must be bit-vector, integer or real\")\nsat\n",
	// AUDIT.md cmd_context_02-F1: after get-consequences the solver is the
	// check-sat result, with its model and reason-unknown.
	"consequences_get_model.smt2":      "sat\n\n(=> true x)\n(model \n  (define-fun x () Bool\n    true)\n)\n",
	"consequences_reason_unknown.smt2": "sat\n\n(=> true x)\n(:reason-unknown \"unknown\")\n",
	"consequences_get_value.smt2":      "sat\n\n(=> b b)\n((x 4)\n (b true))\n5\n(:reason-unknown \"unknown\")\n",
	// AUDIT.md cmd_context_01-F4: optimize() warns about quantified hard
	// constraints (stderr) and solves a bounded objective as usual. The
	// unbounded case raises "unbounded objectives on quantified constraints
	// is not supported", which reaches the output only once
	// cmd_context_01-F5 turns optimize exceptions into command errors.
	"opt_quantified_bounded.smt2": "sat\n(objectives\n (x 4)\n)\n",
	// AUDIT.md cmd_context_01-F1: func_decls::find returns the first
	// func_decl_set entry that matches; overloads differing only in range
	// are not ambiguous.
	"overload_same_domain_range.smt2":       "sat\n(model \n  (define-fun g ((x!0 Int)) Int\n    (ite (= x!0 1) 2\n      2))\n)\n2\n",
	"overload_same_domain_range_order.smt2": "sat\n(model \n  (define-fun h ((x!0 Int)) Int\n    (ite (= x!0 1) 2\n      2))\n  (define-fun g ((x!0 Int)) Real\n    (ite (= x!0 1) 2.0\n      2.0))\n)\n2.0\n2\n((as h Real) 1)\n",
	// AUDIT.md parsers_shell_01-F2: the built-in parse_* commands and
	// parse_ext_cmd arguments take effect before the closing ')' is checked.
	"assert_effect_before_rparen.smt2":        "(error \"line 1 column 15: invalid assert command, ')' expected\")\nunsat\n",
	"declare_const_effect_before_rparen.smt2": "(error \"line 1 column 22: invalid constant declaration, ')' expected\")\nsat\n",
	"define_fun_effect_before_rparen.smt2":    "(error \"line 1 column 24: invalid function/constant definition, ')' expected\")\n3\n",
	"define_sort_effect_before_rparen.smt2":   "(error \"line 1 column 23: invalid sort definition, ')' expected\")\nsat\n",
	"set_option_effect_before_rparen.smt2":    "(error \"line 1 column 24: invalid command, too many arguments\")\n5\n",
	// AUDIT.md parsers_shell_01-F1: parse_assert rejects a non-Boolean term.
	"assert_non_boolean.smt2": "(error \"line 1 column 10: invalid assert command, term is not Boolean\")\nsat\n",
	// AUDIT.md parsers_shell_01-F4: an empty quantifier binder list is a
	// parser error and the assertion is dropped.
	"quantifier_empty_binders.smt2": "(error \"line 1 column 20: invalid quantifier, list of sorted variables is empty\")\nsat\n",
	// AUDIT.md tactic_arith_03-F2: purify-arith filters only m_app2fresh values;
	// the cosine constant of a sine-only angle stays in the model.
	"purify_arith_sin_model.smt2": "sat\n(model \n  (define-fun k!1 () Real\n    (root-obj (+ (* 16 (^ x 2)) (- 7)) 1))\n  (define-fun t () Real\n    (acos (root-obj (+ (* 16 (^ x 2)) (- 7)) 1)))\n)\n",
	// AUDIT.md tactic_arith_02-F4: lia2card re-asserts 0/1 bounds in m_01s
	// (obj_hashtable) table order.
	"lia2card_bound_order.smt2": "(goals\n(goal\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  true\n  ((_ pble 9 1 1 2 1 1 1 3 1 1 1)\n    (not (= j 1))\n    (not (= i 1))\n    (not (= h 1))\n    (not (= g 1))\n    (not (= f 1))\n    (not (= e 1))\n    (not (= d 1))\n    (not (= c 1))\n    (not (= b 1))\n    (not (= a 1)))\n  ((_ pble 6 1 2 1 3 1 1 1 1 1 1)\n    (= a 1)\n    (= b 1)\n    (= c 1)\n    (= d 1)\n    (= e 1)\n    (= f 1)\n    (= g 1)\n    (= h 1)\n    (= i 1)\n    (= j 1))\n  (<= i 1)\n  (<= 0 i)\n  (<= f 1)\n  (<= 0 f)\n  (<= b 1)\n  (<= 0 b)\n  (<= a 1)\n  (<= 0 a)\n  (<= d 1)\n  (<= 0 d)\n  (<= g 1)\n  (<= 0 g)\n  (<= h 1)\n  (<= 0 h)\n  (<= c 1)\n  (<= 0 c)\n  (<= e 1)\n  (<= 0 e)\n  (<= j 1)\n  (<= 0 j)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md tactic_arith_02-F1: factor sends an equality to expr2polynomial
	// only when a side is_arith_expr.
	"factor_eq_var_order.smt2": "(goals\n(goal\n  (= c b)\n  (> (* (+ c (- 3)) (+ b (- 2)) (+ a (- 1))) 0)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md tactic_top_01-F5: sine-filter re-asserts with null proofs under
	// produce-proofs; goal::assert_expr only SASSERTs proof presence.
	"sine_filter_proofs.smt2": "(goals\n(goal\n  (r b)\n  :precision over :depth 1)\n)\n",
	// AUDIT.md tactic_top_01-F2: probe > and < are not(le) in C++, true on NaN.
	"probe_nan_compare.smt2": "(error \"tactic failed: fail-if tactic\")\n",
	// AUDIT.md tactic_bv_01-F1: elim-small-bv num_steps is local to each
	// reduce_quantifier call; a later quantifier must not become true.
	"elim_small_bv_step_limit_per_quantifier.smt2": "unsat\n",
	// AUDIT.md tactic_top_01-F1: a decided-sat subgoal decides the goal; the
	// undecided subgoals before it are dropped (fork fix, upstream result.reset()).
	"and_then_sat_branch_keeps_goals.smt2": "(goals\n(goal\n  :precision precise :depth 2)\n)\nsat\n",
	// AUDIT.md tactic_core_02-F1: pb-preprocess normalize reads a negated pbge
	// directly, for any arguments.
	"pb_preprocess_negated_compound.smt2": "(goals\n(goal\n  ((_ pbge 1 1 1) (not (and a b)) (not c))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md tactic_arith_02 (Needs verification): with compile_equality an
	// empty lia2card equation stays a pbeq atom, as in z3.
	"lia2card_empty_equation_compiled.smt2": "(goals\n(goal\n  (_ pbeq 1)\n  :precision precise :depth 1)\n)\n(goals\n(goal\n  (_ pbeq 0)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md interp_01-F3: the dual-LP Farkas reconstruction holds its
	// constraints like the C++ ast_r vectors across the is_sat solver.
	"interp_dual_farkas_lifetime.smt2": "unsat\n(interpolants\n (let ((a!1 (>= (+ d (* (- 1) (f d))) 0)) (a!3 (<= (+ d (* (- 1) (f d))) 0)))\n(let ((a!2 (= a!1 (<= (+ c (* (- 1) d)) 0)))\n      (a!4 (= a!3 (>= (+ c (* (- 1) d)) 0))))\n  (and a!2 a!4)))\n (let ((a!1 (>= (+ d (* (- 1) (f d))) 0)) (a!3 (<= (+ d (* (- 1) (f d))) 0)))\n(let ((a!2 (= a!1 (<= (+ c (* (- 1) d)) 0)))\n      (a!4 (= a!3 (>= (+ c (* (- 1) d)) 0))))\n  (and a!2 a!4))))\n",
	// AUDIT.md duality_01-F3 (with duality_03-F1): the native Duality solver
	// does not set eq2ineq, so the learned invariant keeps its equalities.
	"duality_no_eq2ineq_interpolant.smt2": "unsat\n(fixedpoint \n(define-fun err () Bool\n  false)\n(define-fun @Fail!0 () Bool\n  false)\n(define-fun q0 ((x!0 Int) (x!1 Int)) Bool\n  (or (and (= x!1 1) (= x!0 3)) (and (<= x!0 0) (= x!1 4))))\n)\n",
	// AUDIT.md interp_02-F2: iZ3 simplifies with z3_simplify (no som or
	// sort_sums), so sums keep rewriter order.
	"interp_sum_order_get_interpolant.smt2": "unsat\n(interpolants\n (not (<= (+ (* (- 1) z) x) 1)))\n",
	"interp_sum_order_div.smt2":             "unsat\n(interpolants\n (let ((a!1 (+ (div (+ (- 1) (* (- 1) y)) 2) (div (+ 1 y) 2))))\n  (<= 0 a!1))\n (let ((a!1 (+ (div (+ (- 1) (* (- 1) y)) 2) (div (+ 1 y) 2))))\n  (<= 0 a!1)))\n",
	// AUDIT.md interp_02-F1 (with interp_02-F3): the mp(quant-inst, rewrite)
	// idiom tests get_locality_rec, and make_quant sets qid itp.
	"interp_quant_inst_rewrite_axiom.smt2": "unsat\n(interpolants\n (forall ((%0 U)) (! (p %0) :qid itp))\n (forall ((%0 U)) (! (p %0) :qid itp)))\n",
	// AUDIT.md interp_02-F3: iz3mgr::make_quant sets qid itp.
	"interp_quantified_qid.smt2": "unsat\n(interpolants\n (forall ((%0 Int)) (! (not (<= (f %0) 0)) :qid itp))\n (forall ((%0 Int)) (! (not (<= (f %0) 0)) :qid itp)))\n",
	// AUDIT.md muz_pdr_01-F1: get_trace keeps every popped predicate, with
	// no Go-only nonlinear/recursive-anchor abbreviation.
	"fixedpoint_pdr_two_recursive_trace.smt2":      "sat\n(and (Q 12) (Q 11) (Q 10) (P 3) (P 2) (P 1) (P 0))\n",
	"fixedpoint_pdr_two_recursive_join_trace.smt2": "sat\n(and (P 3) (P 2) (P 1) (P 0) (Q 12) (Q 11) (Q 10))\n",
	// AUDIT.md muz_spacer_02-F2: the unoptimized Farkas plugin combines with
	// a fresh farkas_util, which does not split without split literals.
	"fixedpoint_spacer_farkas_unoptimized.smt2": "unsat\n",
	// AUDIT.md muz_transforms_02-F1: the eager inliner records
	// del_rule(m_mc, r, true) entries, so eliminated predicates print false.
	"inline_unreachable_model.smt2": "sat\n(model \n  (define-fun R ((x!0 Int)) Bool\n    (not (<= x!0 3)))\n  (define-fun Q ((x!0 Int)) Bool\n    false)\n  (define-fun P ((x!0 Int)) Bool\n    false)\n  (define-fun A ((x!0 Int)) Bool\n    (= x!0 1))\n)\n",
	// AUDIT.md muz_pdr_02-F1: PDR default_exceptions become "query failed"
	// and the script continues.
	"pdr_nonground_tail.smt2": "(error \"query failed: PDR cannot solve non-ground tails: (let ((a!1 (forall ((y Int)) (or (> (* y y) p_0_0) (< y 0)))))\n  (= a!1 true))\")\nunknown\n(error \"query failed: PDR cannot solve non-ground tails: (let ((a!1 (forall ((y Int)) (or (> (* y y) p_0_0) (< y 0)))))\n  (= a!1 true))\")\nunknown\n",
	// AUDIT.md muz_spacer_02-F1: spacer.blast_term_ite runs the standalone
	// blast_term_ite rewriter, not elim_term_ite.
	"fixedpoint_spacer_blast_term_ite.smt2": "unsat\n",
	// AUDIT.md muz_small_02-F1: tab.selection=basic-weight keeps
	// BASIC_WEIGHT_SELECT (no score cache, no weight aging).
	"tab_basic_weight_selection.smt2": "unsat\n",
	// AUDIT.md muz_rel_06-F1: a var/var bit-vector equality in a doc guard
	// merges through a fresh union-find, so it cannot leak across conjuncts.
	"datalog_doc_guard_equality_scope.smt2": "sat\n(and (= (:var 0) #b00) (= (:var 1) #b01) (= (:var 2) #b01))\n",
	// AUDIT.md FUZZ_F-F1: the spacer l_undef branch creates children only for a
	// rule with an uninterpreted tail.
	"spacer_undef_fact_rule.smt2": "sat\n\n",
	// AUDIT.md sat_03-F1: index_set iterates in hashtable slot order.
	"get_consequences_fd_premise_order.smt2": "sat\n\n(=> (and b c d a e) x)\n(=> (and c a) y)\n(=> (and b c d a e) z)\n",
	// AUDIT.md FUZZ_D-F4: hoist_multiplication / merge_muls as in poly_rewriter
	// (diff_check_in_1158 reaches it through qfnia nla2bv).
	"hoist_mul.smt2":              "(* x (+ 2 (* 3 x)))\n(* x (+ 2 (* 3 y)))\n(+ (* y (+ x z)) (* x z))\n(+ 4 (* y z (+ 1 x)) (* x x))\n(let ((a!1 (* x (+ 2 (* y (+ 1 z))))))\n  (+ 1 a!1))\n(+ (* x y) (* x z))\n",
	"hoist_mul_nla2bv_model.smt2": "sat\n(model \n  (define-fun x0 () Int\n    (- 18))\n  (define-fun p0 () Bool\n    false)\n)\n",
	// AUDIT.md ast_rewriter_02-F1: sum of monomials blowup is a rewriter_exception.
	"som_blowup_simplify.smt2": "(error \"simplifier failed: sum of monomials blowup\")\n(bvmul (bvadd x y) (bvadd z #x01) (bvadd x #x02))\n(error \"simplifier failed: sum of monomials blowup\")\n(* (+ a b) (+ c 1) (+ a 2))\n(+ a b (* a c) (* b c))\n",
	// AUDIT.md ast_rewriter_01-F7: an even root of a negative irrational throws
	// the algebraic exception, which simplify reports as "simplifier failed".
	"arith_anum_even_root_negative.smt2": "(error \"simplifier failed: even root of negative number is not real\")\n(^ (- (^ 2.0 (/ 1.0 2.0))) (/ 1.0 2.0))\n(error \"simplifier failed: even root of negative number is not real\")\n(^ (- (^ 2.0 (/ 1.0 2.0))) (/ 3.0 2.0))\n(error \"simplifier failed: even root of negative number is not real\")\n(+ 1.0 (^ (- (^ 2.0 (/ 1.0 2.0))) (/ 1.0 2.0)))\n(root-obj (+ (^ x 6) (- 2)) 1)\nunknown\n(:reason-unknown \"even root of negative number is not real\")\n",
	// AUDIT.md ast_rewriter_01-F6: an unmatched pi offset falls through to
	// is_2_pi_integer_offset in mk_sin_core/mk_cos_core.
	"arith_trig_pi_offset_fallthrough.smt2": "(sin (+ x (* (/ 1.0 3.0) pi)))\n(cos (+ x (* (/ 1.0 3.0) pi)))\n(cos x)\n(* (- 1.0) (cos x))\n(sin (+ x (* (/ 1.0 3.0) pi)))\n(tan (+ x (* (/ 1.0 3.0) pi)))\n",
	// AUDIT.md ast_rewriter_01-F3: max_degree applies only to irrat/irrat
	// division, power and is_anum_simp_target.
	"arith_anum_max_degree.smt2": "true\n(root-obj (+ (* 4 (^ x 3)) (- 1)) 1)\n(root-obj (+ (^ x 3) (- 4)) 1)\n(/ (root-obj (+ (^ x 3) (- 2)) 1) (root-obj (+ (^ x 2) (- 2)) 2))\n(root-obj (+ (* 2 (^ x 6)) (- 1)) 2)\nfalse\n(/ (root-obj (+ (^ x 3) (- 2)) 1) 0.0)\nfalse\n",
	// AUDIT.md ast_rewriter_01-F2: algebraic +/* folding keeps non-numeral
	// arguments (is_anum_simp_target).
	"arith_anum_fold_mixed.smt2": "(+ x (root-obj (+ (^ x 2) (* (- 2) x) (- 1)) 2))\n(* (root-obj (+ (^ x 2) (- 18)) 2) x)\n(* 2.0 x)\n(+ x y (root-obj (+ (^ x 2) (- 8)) 2))\n(root-obj (+ (^ x 2) (* (- 2) x) (- 1)) 2)\n2.0\n(+ (root-obj (+ (^ x 4) (* (- 10) (^ x 2)) 1) 4)\n   x\n   (root-obj (+ (^ x 2) (- 5)) 2))\n(+ (root-obj (+ (^ x 2) (- 2)) 2) x)\n(* (root-obj (+ (^ x 2) (- 2)) 1) x y)\n(+ 1.0 (root-obj (+ (^ x 3) (- 2)) 1) x)\n(+ x (root-obj (+ (^ x 2) (* (- 2) x) (- 1)) 2))\n0.0\n",
	// AUDIT.md ast_rewriter_01-F1: mk_power_core rule order (unit base, zero
	// base and zero exponent for any numeral exponent).
	"arith_power_unit_zero.smt2": "1.0\n1\n0.0\n0\n0.0\n1.0\nx\n(/ 1.0 8.0)\n(^ 2 (- 3))\n2.0\n2.0\n(root-obj (+ (^ x 3) (- 2)) 1)\n(root-obj (+ (^ x 2) (- 2)) 2)\n(- 2.0)\n(^ (- 4.0) (/ 1.0 2.0))\n(root-obj (+ (^ x 2) (- 8)) 2)\n(root-obj (+ (* 2 (^ x 2)) (- 1)) 2)\n(root-obj (+ (^ x 2) (- 8)) 2)\n(root-obj (+ (^ x 6) (- 2)) 2)\n(/ 1.0 2.0)\n(^ x 6.0)\n(+ 1.0 (* 3.0 x) (* 3.0 x x) (* x x x))\n(* x x x)\n(^ 3.0 100.0)\n(^ 3.0 100.0)\n(^ 0 0)\n(^ 0.0 x)\n(^ 2 i)\n(^ 5 (- 2))\n",
	// AUDIT.md FUZZ_I-F6: random_initial_value is inf_numeral(int) except for
	// i_ext, where it is rational(unsigned).
	"arith_random_initial_value_mi.smt2":  "sat\n(model \n  (define-fun x2 () Int\n    (- 63))\n  (define-fun a0 () (Array Int Int)\n    (_ as-array k!0))\n  (define-fun x1 () Int\n    (- 7))\n  (define-fun p0 () Bool\n    false)\n  (define-fun x0 () Int\n    (- 4630))\n  (define-fun k!0 ((x!0 Int)) Int\n    (ite (= x!0 (- 63)) (- 4630)\n      1))\n  (define-fun k!1 ((x!0 Int)) Int\n    (ite (= x!0 (- 63)) (- 4630)\n      1))\n  (define-fun k!2 ((x!0 Int)) Int\n    (ite (= x!0 (- 63)) (- 4630)\n    (ite (= x!0 0) (- 70)\n      1)))\n)\n",
	"arith_random_initial_value_lia.smt2": "sat\n(model \n  (define-fun z () Int\n    4294966331)\n  (define-fun y () Int\n    (- 4294966324))\n  (define-fun x () Int\n    4294966334)\n)\n",
	// AUDIT.md FUZZ_I-F3/F4: dump_models after check-sat; model.v1/model.v2
	// display_model.
	"dump_models_option.smt2":   "sat\n(model \n  (define-fun x () Int\n    2)\n)\n",
	"dump_models_opt.smt2":      "sat\n(model \n  (define-fun y () Int\n    19)\n  (define-fun x () Int\n    9)\n)\nsat\n(model \n  (define-fun y () Int\n    19)\n  (define-fun x () Int\n    9)\n  (define-fun f ((x!0 Int)) Int\n    (ite (= x!0 19) 5\n    (ite (= x!0 3) 10\n      5)))\n)\n(model \n  (define-fun y () Int\n    19)\n  (define-fun x () Int\n    9)\n  (define-fun f ((x!0 Int)) Int\n    (ite (= x!0 19) 5\n    (ite (= x!0 3) 10\n      5)))\n)\nunsat\n",
	"model_v2_get_model.smt2":   "sat\n\"v -> #b10\nx -> 2\"\n",
	"model_v1_dump_models.smt2": "sat\n\"x -> 1\nf -> {\n  1 -> 2\n  2 -> 0\n  else -> 2\n}\"\n",
	// AUDIT.md FUZZ_I-F2: printers read the pp.* parameters.
	"pp_bv_literals_off.smt2":  "sat\n(model \n  (define-fun v () (_ BitVec 2)\n    (_ bv2 2))\n  (define-fun x () Int\n    2)\n)\n",
	"pp_bv_neg_on.smt2":        "sat\n(model \n  (define-fun v () (_ BitVec 2)\n    (bvneg #b10))\n  (define-fun x () Int\n    2)\n)\n",
	"pp_decimal_on.smt2":       "sat\n(model \n  (define-fun r () Real\n    0.3333333333?)\n)\n(((+ r 1.0) 1.3333333333?))\n0.6666666666?\n",
	"pp_flat_alias_depth.smt2": "(let ((a!1 (and b c)))\n  (and a a!1))\n(let ((a!1 (f i)))\n(let ((a!2 (f a!1)))\n(let ((a!3 (f a!2)))\n(let ((a!4 (f a!3)))\n  (f a!4)))))\n(let ((a!1 (f i)) (a!2 (+ i 1)) (a!4 (+ i 2)))\n(let ((a!3 (f a!2)) (a!5 (f a!4)))\n(let ((a!6 (+ a!1 a!3 a!5)))\n(let ((a!7 (> a!6 0)) (a!8 (< a!6 100)) (a!9 (f a!6)))\n(let ((a!10 (= a!9 a!6)))\n  (and a!7 a!8 a!10))))))\n",
	// AUDIT.md FUZZ_D-F6: (mod t t) builds abs, then (mod 0 0), then (= t 0) (trace).
	"arith_mod_self_build_order.smt2": "(goals\n(goal\n  (let ((a!1 (ite (= (+ x y) 0)\n                  (mod 0 0)\n                  (ite (>= (+ x y) 0) (+ x y) (- (+ x y))))))\n    (not (<= a!1 2)))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_H-F10: convert_min_max_specials tests pn != np by AST identity.
	"fp_max_special_model_entry.smt2": "sat\n(model \n  (define-fun w0 () (_ FloatingPoint 8 24)\n    (fp #b1 #x00 #b00000010110111000000000))\n  (define-fun p0 () Bool\n    false)\n  (define-fun fp.max ((x!0 (_ FloatingPoint 8 24)) (x!1 (_ FloatingPoint 8 24))) (_ FloatingPoint\n     8\n     24)\n    (ite (and (= x!0 (_ +zero 8 24)) (= x!1 (_ -zero 8 24))) (_ +zero 8 24)\n      (_ +zero 8 24)))\n)\n",
	// AUDIT.md FUZZ_H-F6: cofactor-term-ite m_has_term_ite gate and lifetimes (trace).
	"cofactor_term_ite_trace_ids.smt2": "(goals\n(goal\n  (let ((a!1 (ite (>= x0 0)\n                  (<= x1 (+ 10 (rem 2 x1)))\n                  (<= (+ (* (- 2) x0) x1) (+ 10 (rem 2 x1))))))\n    (not a!1))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_H-F8: apply prints goals through the cmd_context pp_env.
	"apply_simplify_recognizer_name.smt2": "(goals\n(goal\n  ((_ is cons) l0)\n  :precision precise :depth 1)\n)\n(goals\n(goal\n  |-\n  ((_ is cons) l0)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_H-F11: fix-dl-var breaks ties in obj_map table order.
	"qfidl_fix_dl_var_tie.smt2": "sat\n(model \n  (define-fun x1 () Int\n    1)\n  (define-fun x2 () Int\n    0)\n)\n",
	// AUDIT.md FUZZ_C-F4: qe2 MBP on an atom with division by zero.
	"qe2_div_by_zero_atom.smt2": "sat\n",
	// AUDIT.md FUZZ_C-F4: extract_bools negates a non-literal value (SASSERT compiled out).
	"qe2_apply_div_by_zero.smt2": "(goals\n(goal\n  (or (<= (div x0 0) (ite true 2 x0)) (not p0))\n  (or (<= (div x0 0) (ite false 2 x0)) p0)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_C-F7: division constraints build their last argument first (trace order).
	"purify_arith_div_constraint_order.smt2": "(goals\n(goal\n  (not (<= (sin y) (/ 1.0 2.0)))\n  (not (<= k!0 (/ 1.0 2.0)))\n  (or (= y 0.0) (= (* k!0 y) z))\n  (or (not (= y 0.0)) (= k!0 (/ z 0.0)))\n  :precision precise :depth 4)\n)\n(filter-model-converter k!0)\n",
	// AUDIT.md FUZZ_C-F7: zero-power constraints build EQ(k, one) first (trace order).
	"purify_arith_zero_power_order.smt2": "(goals\n(goal\n  (not (<= k!0 k!2))\n  (not (<= k!3 k!4))\n  (not (<= k!5 k!6))\n  (>= (+ z (* (- 1.0) (to_real k!0))) 0.0)\n  (let ((a!1 (>= (+ z (* (- 1.0) (to_real k!0))) 1.0)))\n    (not a!1))\n  (or (= y 0) (= x (+ (* k!1 y) k!2)))\n  (or (= y 0) (<= 0 k!2))\n  (or (<= y 0) (not (<= y k!2)))\n  (or (>= y 0) (not (<= (* (- 1) y) k!2)))\n  (or (not (= y 0)) (= k!1 (div x 0)))\n  (or (not (= y 0)) (= k!2 (mod x 0)))\n  (or (= w 0.0) (= (* k!3 w) z))\n  (or (not (= w 0.0)) (= k!3 (/ z 0.0)))\n  (or (= w 0.0) (= k!4 1.0))\n  (or (not (= w 0.0)) (= k!4 (^ 0.0 0.0)))\n  (or (= x 0) (= y (+ (* k!5 x) k!6)))\n  (or (= x 0) (<= 0 k!6))\n  (or (<= x 0) (not (<= x k!6)))\n  (or (>= x 0) (not (<= (* (- 1) x) k!6)))\n  (or (not (= x 0)) (= k!5 (div y 0)))\n  (or (not (= x 0)) (= k!6 (mod y 0)))\n  :precision precise :depth 4)\n)\n(filter-model-converter k!2 k!4 k!6 k!3 k!5 k!0)\n",
	// AUDIT.md FUZZ_C-F3: process_mod overwrites k1 with k2; filter in m_app2fresh order.
	"purify_arith_mod_div_shared.smt2": "(goals\n(goal\n  (= k!1 k!2)\n  (or (= y 0) (= x (+ (* k!0 y) k!1)))\n  (or (= y 0) (<= 0 k!1))\n  (or (<= y 0) (not (<= y k!1)))\n  (or (>= y 0) (not (<= (* (- 1) y) k!1)))\n  (or (not (= y 0)) (= k!0 (div x 0)))\n  (or (not (= y 0)) (= k!1 (mod x 0)))\n  (or (= y 0) (= x (+ (* k!2 y) k!3)))\n  (or (= y 0) (<= 0 k!3))\n  (or (<= y 0) (not (<= y k!3)))\n  (or (>= y 0) (not (<= (* (- 1) y) k!3)))\n  (or (not (= y 0)) (= k!2 (div x 0)))\n  (or (not (= y 0)) (= k!3 (mod x 0)))\n  :precision precise :depth 4)\n)\n(filter-model-converter k!2 k!3)\n",
	// AUDIT.md FUZZ_C-F3: (div x y) first caches the quotient and the remainder.
	"purify_arith_div_mod_shared.smt2": "(goals\n(goal\n  (= k!0 k!1)\n  (or (= y 0) (= x (+ (* k!0 y) k!1)))\n  (or (= y 0) (<= 0 k!1))\n  (or (<= y 0) (not (<= y k!1)))\n  (or (>= y 0) (not (<= (* (- 1) y) k!1)))\n  (or (not (= y 0)) (= k!0 (div x 0)))\n  (or (not (= y 0)) (= k!1 (mod x 0)))\n  :precision precise :depth 4)\n)\n(filter-model-converter k!0 k!1)\n",
	// AUDIT.md FUZZ_C-F3: the overwritten fresh constant of rem/mod is not filtered.
	"purify_arith_rem_model.smt2": "(goals\n(goal\n  (not (<= x0 (+ (- 107) k!1)))\n  (= k!0 (div x0 0))\n  (= k!1 (mod x0 0))\n  :precision precise :depth 4)\n)\nsat\n(model \n  (define-fun k!2 () Int\n    0)\n  (define-fun x0 () Int\n    (- 68))\n)\n",
	// AUDIT.md FUZZ_C-F1: bvarray2uf is a rewriter_tpl and folds a constant ite.
	"bvarray2uf_ite_fold.smt2": "(goals\n(goal\n  (not false)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_C-F1: one rewriter cache for the goal; fresh names f_t!!N.
	"bvarray2uf_shared_store.smt2": "(goals\n(goal\n  (forall ((x (_ BitVec 3))) (= (f_t!!1 x) (f_t!!2 x)))\n  (forall ((x (_ BitVec 3))) (= (f_t!!1 x) (f_t!!0 x)))\n  (forall ((x (_ BitVec 3))) (or (= x v) (= (f_t!!1 x) (f_t!!0 x))))\n  (= (f_t!!1 v) v)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_C-F1: distinct over arrays is BR_REWRITE1 (not (= as-array as-array)).
	"bvarray2uf_distinct.smt2": "(goals\n(goal\n  (not (= (_ as-array f_t!!0) (_ as-array f_t!!1)))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_B-F1: dom-simplify uses expr_substitution_simplifier (no folding).
	"dom_simplify_no_not_folding.smt2": "(goals\n(goal\n  (not (not true))\n  (not false)\n  p\n  :precision precise :depth 1)\n)\n(goals\n(goal\n  (not true)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_B-F2: the scoped substitution keeps the first binding.
	"dom_simplify_first_binding_wins.smt2": "(goals\n(goal\n  (= x a)\n  (= y (ite (= x b) (f a) z))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_B-F3: an unorientable equality is recorded as eq -> true.
	"dom_simplify_reflexive_equality_key.smt2": "(goals\n(goal\n  (= x x)\n  (h true)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_B-F4: simplify_ite result order and the rewritten condition.
	"dom_simplify_ite_result.smt2": "(goals\n(goal\n  (=> p (h (ite p x x)))\n  :precision precise :depth 1)\n)\n(goals\n(goal\n  (=> p (h (ite p x x)))\n  :precision precise :depth 1)\n)\n(goals\n(goal\n  (ite p q q)\n  :precision precise :depth 1)\n)\n(goals\n(goal\n  (= q p)\n  (h (ite p x y))\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_B-F5: simplify_and_or rebuilds with mk_and/mk_or.
	"dom_simplify_unary_and.smt2": "(goals\n(goal\n  (not p)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_B-F7: the dominator tree follows m_doms obj_map order.
	"dom_simplify_tree_hash_order.smt2": "(goals\n(goal\n  p3\n  (= (and (not true) p2) (not false))\n  (= true false)\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_B-F8: compute_post_order numbers the last argument first.
	"dom_simplify_post_order.smt2": "(goals\n(goal\n  (=> (and p1 (not p0)) (not true))\n  p0\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_B-F9: dom-simplify expr_ref lifetimes (see TestTraceLogCPPReference).
	"dom_simplify_trace_lifetimes.smt2": "(goals\n(goal\n  p\n  (h true)\n  q\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_D-F1: the QF_NIA nlsat route runs mk_qfnra_nlsat_tactic.
	"qfnia_nlsat_div_self.smt2": "sat\n(model \n  (define-fun x0 () Int\n    0)\n)\n",
	// AUDIT.md smtcore_12-F2: wrong unsat for (= i (str.to.int x)) (= i 12).
	"str_to_int_value.smt2": "sat\n",
	// AUDIT.md smtcore_12-F2: str.to.int target 35 (g3 timed out).
	"str_to_int_value_35.smt2": "sat\n",
	// AUDIT.md smtcore_13-F4: concat-equality atoms created lazily in C++ order (also a golden trace vector).
	"str_arrangement_order_2.smt2": "sat\n(model \n  (define-fun z () String\n    \"cBcab\")\n  (define-fun y () String\n    \"Bcab\")\n  (define-fun x () String\n    \"c\")\n  (define-fun m () String\n    \"cB\")\n)\n",
	// AUDIT.md smtcore_13-F4: concat-equality atoms created lazily in C++ order (also a golden trace vector).
	"str_arrangement_order_3.smt2": "sat\n(model \n  (define-fun y () String\n    \"bcaM\")\n  (define-fun x () String\n    \"a\")\n  (define-fun n () String\n    \"aM\")\n)\n",
	// AUDIT.md smtcore_13-F4: concat-equality atoms created lazily in C++ order (also a golden trace vector).
	"str_arrangement_order_6.smt2": "sat\n(model \n  (define-fun z () String\n    \"abcab\")\n  (define-fun y () String\n    \"ab\")\n  (define-fun m () String\n    \"ab\")\n)\n",
	// AUDIT.md smtcore_13-F4: concat-equality atoms created lazily in C++ order (also a golden trace vector).
	"str_concat_eq_cancel_order.smt2": "sat\n(model \n  (define-fun z () String\n    \"abcap\")\n  (define-fun y () String\n    \"ap\")\n  (define-fun x () String\n    \"abc\")\n)\n",
	// AUDIT.md smtcore_12-F1: empty/epsilon regex languages (was unknown). build/z3 answers unsat for the middle block after the pop.
	"str_regex_inter_empty.smt2": "unsat\nunsat\nunsat\n",
	// AUDIT.md smtcore_12-F1: language {""} takes the release UNREACHABLE arm (was unknown).
	"str_regex_inter_epsilon.smt2": "sat\n",
	// AUDIT.md smtcore_13-F3: re.inter under z3str3 (was unknown).
	"str_regex_inter_loop.smt2": "sat\n((x \"abab\"))\n",
	// AUDIT.md smtcore_13-F3: re.complement under z3str3 (was unknown).
	"str_regex_complement.smt2": "sat\n((x \"pA\"))\n",
	// AUDIT.md smtcore_13-F3: re.loop under z3str3 (was unknown).
	"str_regex_loop.smt2": "sat\n((x \"abab\"))\n",
	// AUDIT.md FUZZ_G-F8: simplify_concat implication (Boolean model value).
	"str_concat_simplify_bool.smt2": "sat\n(model \n  (define-fun x0 () Int\n    (- 149))\n  (define-fun p1 () Bool\n    true)\n  (define-fun s1 () String\n    \"\")\n  (define-fun p2 () Bool\n    false)\n  (define-fun x2 () Int\n    149)\n  (define-fun x1 () Int\n    (- 15))\n  (define-fun p0 () Bool\n    false)\n  (define-fun s0 () String\n    \"\")\n)\n",
	// AUDIT.md FUZZ_G-F8: simplify_concat asserts premise -> mk_eq_atom(node, result).
	"str_concat_simplify_implication.smt2": "sat\n(model \n  (define-fun s0 () String\n    \"aaaaaaaam\")\n  (define-fun s2 () String\n    \"aaa\")\n  (define-fun p1 () Bool\n    false)\n  (define-fun p0 () Bool\n    false)\n  (define-fun s1 () String\n    \"aaagE\")\n)\n",
	// AUDIT.md FUZZ_G-F6/F8: substr axiom order and simplify_concat implication.
	"str_substr_axiom.smt2": "sat\n(model \n  (define-fun s1 () String\n    \"aw\")\n  (define-fun x0 () Int\n    (- 100))\n  (define-fun p1 () Bool\n    true)\n  (define-fun p0 () Bool\n    true)\n  (define-fun s0 () String\n    \"f\")\n)\n",
	// AUDIT.md FUZZ_G-F7: str.replace axiom terms in GCC order with the C++ owners.
	"str_replace_axiom.smt2": "sat\n(model \n  (define-fun s0 () String\n    \"aaaaE\")\n  (define-fun s2 () String\n    \"aan\")\n  (define-fun p1 () Bool\n    true)\n  (define-fun p0 () Bool\n    true)\n  (define-fun s1 () String\n    \"aaaaa1\")\n)\n",
	// AUDIT.md smtcore_13-F2 / FUZZ_G-F6: substr axiom atoms in C++ order (also a golden trace vector).
	"str_substr_order.smt2": "sat\n(model \n  (define-fun x () String\n    \"uab\")\n)\n",
	// AUDIT.md FUZZ_G-F5: str.at axiom terms in GCC order with the C++ owners.
	"str_at_axiom.smt2": "sat\n(model \n  (define-fun s0 () String\n    \"abc\")\n  (define-fun x1 () Int\n    0)\n  (define-fun p1 () Bool\n    true)\n  (define-fun p0 () Bool\n    true)\n  (define-fun x0 () Int\n    1)\n)\n",
	// AUDIT.md FUZZ_G-F4: mk_nonempty_str_var asserts only the length axiom.
	"str_nonempty_var.smt2": "sat\n(model \n  (define-fun p1 () Bool\n    true)\n  (define-fun s1 () String\n    \"e\")\n  (define-fun s0 () String\n    \"ab\")\n)\n",
	// AUDIT.md FUZZ_G-F3/F4: prefixof axiom order; no extra (= $$_str "") axiom.
	"str_prefixof_order.smt2": "sat\n(model \n  (define-fun s1 () String\n    \"e\")\n  (define-fun s0 () String\n    \"ab\")\n)\n",
	// AUDIT.md FUZZ_G-F2: free-variable testers in obj_hashtable order.
	"str_contains_free_order.smt2": "sat\n(model \n  (define-fun s0 () String\n    \"ahabcaaaq\")\n)\n",
	// AUDIT.md FUZZ_J-F3: farkas lex without optsmt::m_model (see also
	// TestOptimizationFarkasLexLeavesNoModel).
	"opt_farkas_no_midpoint.smt2": "sat\n(objectives\n (x 3)\n (y 0)\n)\n",
	// AUDIT.md FUZZ_J-F3: farkas without a satisfiable midpoint leaves m_model null.
	"opt_farkas_unbounded_mid.smt2": "sat\n(objectives\n (x 0)\n)\n",
	// AUDIT.md FUZZ_J-F1: lia2card re-reads the goal size after an update to false.
	"lia2card_false_goal.smt2": "(goals\n(goal\n  false\n  :precision precise :depth 1)\n)\n",
	// AUDIT.md FUZZ_A-F13: get-objectives compares objective counts; pop resets optsmt.
	"opt_get_objectives_stale_state.smt2": "(objectives\n)\nsat\n(objectives\n (x 2)\n)\n(objectives\n (x 2)\n)\nsat\n(objectives\n (x (- 1))\n)\n(objectives\n (x 0)\n)\nsat\n(objectives\n (x 0)\n)\n(objectives\n)\n",
	// AUDIT.md FUZZ_A-F12: reason-unknown after a decided optimize is m_solver->reason_unknown().
	"opt_reason_unknown_after_decided.smt2": "sat\n(:reason-unknown \"unknown\")\nsat\n(:reason-unknown \"no reason given\")\nunsat\n(:reason-unknown \"unknown\")\n",
	// AUDIT.md FUZZ_A-F10: an exception inside the MaxSMT engine makes the answer unknown.
	"opt_maxsmt_exception_is_unknown.smt2": "unknown\n(:reason-unknown \"(incomplete (theory lra))\")\n(objectives\n (  (interval 0 5))\n)\n(model \n  (define-fun y0 () Real\n    (/ 39.0 50.0))\n  (define-fun y1 () Real\n    (/ 78.0 983.0))\n)\n",
	// AUDIT.md FUZZ_A-F11: maxres init does not complete the shared base model.
	"opt_maxsmt_unknown_keeps_base_model.smt2": "unknown\n(:reason-unknown \"(incomplete (theory lra))\")\n(objectives\n (  (interval 0 5))\n)\n(model \n  (define-fun y0 () Real\n    0.0)\n  (define-fun y1 () Real\n    0.0)\n)\n",
	// AUDIT.md FUZZ_A-F5: an undecided search shows converted objectives through m_adjust_value, unswapped.
	"opt_objectives_unknown_converted.smt2": "unknown\n(objectives\n ((ite p 3 1)  (interval 4 0))\n ((* y0 y1 y1)  (interval 0 oo))\n ((- y0 (+ y0 (/ 5.0 3.0))) (- (/ 5.0 3.0)))\n (v  (interval 15 8))\n (7 7)\n)\n",
	// AUDIT.md FUZZ_A-F3: converted objectives after an unbounded lex objective show their maxsmt interval.
	"opt_objectives_unexecuted_converted.smt2": "sat\n(objectives\n (v 6)\n (x1 oo)\n ((ite (= x0 726) 119 6)  (interval 125 119))\n ((ite p 3 0)  (interval 0 3))\n (v  (interval 0 6))\n ((+ (ite p 2 0) (ite q 5 1))  (interval 8 3))\n (  (interval 0 3))\n)\n",
	// AUDIT.md FUZZ_A-F4: an unknown initial check may leave no model.
	"opt_objectives_after_unknown_initial.smt2": "unknown\n(:reason-unknown \"interpreted atoms sent to SAT solver \n(= y2 y1)\")\n(objectives\n (  (interval 0 4))\n)\n",
	// AUDIT.md FUZZ_A-F1: an inconsistent goal leaves every maximize/minimize unconverted.
	"opt_objectives_after_inconsistent.smt2": "unsat\n(objectives\n (x  (interval (* (- 1) oo) oo))\n (v  (interval (* (- 1) oo) oo))\n ((ite q 1 0)  (interval (* (- 1) oo) oo))\n (  (interval 0 5))\n (g  (interval 0 (- 1)))\n (1  (interval (* (- 1) oo) oo))\n)\n",
	// AUDIT.md FUZZ_A-F1: get-objectives after an unsat initial check prints the internalize() bounds.
	"opt_objectives_after_unsat.smt2": "unsat\n(objectives\n (x  (interval (* (- 1) oo) oo))\n ((+ y (/ 3.0 2.0))  (interval (* (- 1) oo) oo))\n (a  (interval 0 (/ 7.0 2.0)))\n (b  (interval 0 3))\n (c 2)\n (d  (interval (- 2) 0))\n (v  (interval 15 0))\n (v  (interval 0 15))\n ((ite p 1 0)  (interval 1 0))\n ((+ (ite q 2 0) 7)  (interval 7 9))\n)\n",
	// AUDIT.md FUZZ_A-F2: lex objectives before an unbounded one keep their interval.
	"opt_objectives_interval_before_unbounded.smt2": "sat\n(objectives\n (y1  (interval (- 2) (+ (- 1.0) (* (- 1.0) epsilon))))\n (y2  (interval (+ 3.0 epsilon) 4))\n (y0 oo)\n)\n",
	// AUDIT.md FUZZ_A-F6: purify tests the head symbol (is_arith_expr), not the sort.
	"opt_purify_non_arith_objective.smt2": "sat\n(objectives\n ((bv2int v) oo)\n)\n(model \n  ;; universe for (_ BitVec 4):\n  ;;   bv!val!0 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun bv!val!0 () (_ BitVec 4))\n  ;; cardinality constraint:\n  (forall ((x (_ BitVec 4))) (= x bv!val!0))\n  ;; -----------\n  (define-fun v () (_ BitVec 4)\n    bv!val!0)\n  (define-fun bv2int ((x!0 (_ BitVec 4))) Int\n    (ite (= x!0 bv!val!0) 0\n      0))\n)\nsat\n(objectives\n ((f x) (* (- 1) oo))\n)\n(model \n  (define-fun x () Int\n    1)\n  (define-fun f ((x!0 Int)) Int\n    (ite (= x!0 1) 0\n      0))\n)\n",
	// AUDIT.md FUZZ_A-F7: fixed_var_eh keys an epsilon bound on its rational part.
	"opt_fixed_var_epsilon_bound.smt2": "sat\n(objectives\n (y  (interval (- 2) (+ (- 1.0) (* (- 1.0) epsilon))))\n (x 6)\n)\n",
	// AUDIT.md smtcore_03-F1: context::assert_distinct for more than 32
	// arguments (distinct-elems sort, distinct-aux-f function).
	"distinct_large_aux_function.smt2": "sat\n(model \n  ;; universe for distinct-elems!0:\n  ;;   distinct-elems!0!val!25 distinct-elems!0!val!29 distinct-elems!0!val!2 distinct-elems!0!val!18 distinct-elems!0!val!7 distinct-elems!0!val!15 distinct-elems!0!val!21 distinct-elems!0!val!8 distinct-elems!0!val!14 distinct-elems!0!val!17 distinct-elems!0!val!24 distinct-elems!0!val!0 distinct-elems!0!val!30 distinct-elems!0!val!1 distinct-elems!0!val!13 distinct-elems!0!val!16 distinct-elems!0!val!11 distinct-elems!0!val!32 distinct-elems!0!val!23 distinct-elems!0!val!6 distinct-elems!0!val!10 distinct-elems!0!val!22 distinct-elems!0!val!31 distinct-elems!0!val!19 distinct-elems!0!val!12 distinct-elems!0!val!28 distinct-elems!0!val!20 distinct-elems!0!val!26 distinct-elems!0!val!5 distinct-elems!0!val!4 distinct-elems!0!val!27 distinct-elems!0!val!3 distinct-elems!0!val!9 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun distinct-elems!0!val!25 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!29 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!2 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!18 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!7 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!15 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!21 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!8 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!14 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!17 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!24 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!0 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!30 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!1 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!13 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!16 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!11 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!32 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!23 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!6 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!10 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!22 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!31 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!19 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!12 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!28 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!20 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!26 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!5 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!4 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!27 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!3 () distinct-elems!0)\n  (declare-fun distinct-elems!0!val!9 () distinct-elems!0)\n  ;; cardinality constraint:\n  (forall ((x distinct-elems!0))\n          (or (= x distinct-elems!0!val!25)\n              (= x distinct-elems!0!val!29)\n              (= x distinct-elems!0!val!2)\n              (= x distinct-elems!0!val!18)\n              (= x distinct-elems!0!val!7)\n              (= x distinct-elems!0!val!15)\n              (= x distinct-elems!0!val!21)\n              (= x distinct-elems!0!val!8)\n              (= x distinct-elems!0!val!14)\n              (= x distinct-elems!0!val!17)\n              (= x distinct-elems!0!val!24)\n              (= x distinct-elems!0!val!0)\n              (= x distinct-elems!0!val!30)\n              (= x distinct-elems!0!val!1)\n              (= x distinct-elems!0!val!13)\n              (= x distinct-elems!0!val!16)\n              (= x distinct-elems!0!val!11)\n              (= x distinct-elems!0!val!32)\n              (= x distinct-elems!0!val!23)\n              (= x distinct-elems!0!val!6)\n              (= x distinct-elems!0!val!10)\n              (= x distinct-elems!0!val!22)\n              (= x distinct-elems!0!val!31)\n              (= x distinct-elems!0!val!19)\n              (= x distinct-elems!0!val!12)\n              (= x distinct-elems!0!val!28)\n              (= x distinct-elems!0!val!20)\n              (= x distinct-elems!0!val!26)\n              (= x distinct-elems!0!val!5)\n              (= x distinct-elems!0!val!4)\n              (= x distinct-elems!0!val!27)\n              (= x distinct-elems!0!val!3)\n              (= x distinct-elems!0!val!9)))\n  ;; -----------\n  ;; universe for U:\n  ;;   U!val!16 U!val!2 U!val!18 U!val!11 U!val!10 U!val!20 U!val!4 U!val!8 U!val!28 U!val!14 U!val!5 U!val!17 U!val!26 U!val!7 U!val!23 U!val!15 U!val!27 U!val!13 U!val!12 U!val!25 U!val!22 U!val!31 U!val!19 U!val!0 U!val!32 U!val!9 U!val!24 U!val!3 U!val!1 U!val!6 U!val!29 U!val!21 U!val!30 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun U!val!16 () U)\n  (declare-fun U!val!2 () U)\n  (declare-fun U!val!18 () U)\n  (declare-fun U!val!11 () U)\n  (declare-fun U!val!10 () U)\n  (declare-fun U!val!20 () U)\n  (declare-fun U!val!4 () U)\n  (declare-fun U!val!8 () U)\n  (declare-fun U!val!28 () U)\n  (declare-fun U!val!14 () U)\n  (declare-fun U!val!5 () U)\n  (declare-fun U!val!17 () U)\n  (declare-fun U!val!26 () U)\n  (declare-fun U!val!7 () U)\n  (declare-fun U!val!23 () U)\n  (declare-fun U!val!15 () U)\n  (declare-fun U!val!27 () U)\n  (declare-fun U!val!13 () U)\n  (declare-fun U!val!12 () U)\n  (declare-fun U!val!25 () U)\n  (declare-fun U!val!22 () U)\n  (declare-fun U!val!31 () U)\n  (declare-fun U!val!19 () U)\n  (declare-fun U!val!0 () U)\n  (declare-fun U!val!32 () U)\n  (declare-fun U!val!9 () U)\n  (declare-fun U!val!24 () U)\n  (declare-fun U!val!3 () U)\n  (declare-fun U!val!1 () U)\n  (declare-fun U!val!6 () U)\n  (declare-fun U!val!29 () U)\n  (declare-fun U!val!21 () U)\n  (declare-fun U!val!30 () U)\n  ;; cardinality constraint:\n  (forall ((x U))\n          (or (= x U!val!16)\n              (= x U!val!2)\n              (= x U!val!18)\n              (= x U!val!11)\n              (= x U!val!10)\n              (= x U!val!20)\n              (= x U!val!4)\n              (= x U!val!8)\n              (= x U!val!28)\n              (= x U!val!14)\n              (= x U!val!5)\n              (= x U!val!17)\n              (= x U!val!26)\n              (= x U!val!7)\n              (= x U!val!23)\n              (= x U!val!15)\n              (= x U!val!27)\n              (= x U!val!13)\n              (= x U!val!12)\n              (= x U!val!25)\n              (= x U!val!22)\n              (= x U!val!31)\n              (= x U!val!19)\n              (= x U!val!0)\n              (= x U!val!32)\n              (= x U!val!9)\n              (= x U!val!24)\n              (= x U!val!3)\n              (= x U!val!1)\n              (= x U!val!6)\n              (= x U!val!29)\n              (= x U!val!21)\n              (= x U!val!30)))\n  ;; -----------\n  (define-fun x20 () U\n    U!val!20)\n  (define-fun x7 () U\n    U!val!7)\n  (define-fun x17 () U\n    U!val!17)\n  (define-fun x24 () U\n    U!val!24)\n  (define-fun unique-value!7 () distinct-elems!0\n    distinct-elems!0!val!5)\n  (define-fun unique-value!21 () distinct-elems!0\n    distinct-elems!0!val!19)\n  (define-fun unique-value!28 () distinct-elems!0\n    distinct-elems!0!val!26)\n  (define-fun unique-value!30 () distinct-elems!0\n    distinct-elems!0!val!28)\n  (define-fun x21 () U\n    U!val!21)\n  (define-fun unique-value!34 () distinct-elems!0\n    distinct-elems!0!val!32)\n  (define-fun unique-value!9 () distinct-elems!0\n    distinct-elems!0!val!7)\n  (define-fun unique-value!14 () distinct-elems!0\n    distinct-elems!0!val!12)\n  (define-fun x19 () U\n    U!val!19)\n  (define-fun unique-value!32 () distinct-elems!0\n    distinct-elems!0!val!30)\n  (define-fun x15 () U\n    U!val!15)\n  (define-fun unique-value!24 () distinct-elems!0\n    distinct-elems!0!val!22)\n  (define-fun x32 () U\n    U!val!32)\n  (define-fun unique-value!20 () distinct-elems!0\n    distinct-elems!0!val!18)\n  (define-fun unique-value!10 () distinct-elems!0\n    distinct-elems!0!val!8)\n  (define-fun x13 () U\n    U!val!13)\n  (define-fun x16 () U\n    U!val!16)\n  (define-fun x23 () U\n    U!val!23)\n  (define-fun x8 () U\n    U!val!8)\n  (define-fun x14 () U\n    U!val!14)\n  (define-fun unique-value!18 () distinct-elems!0\n    distinct-elems!0!val!16)\n  (define-fun unique-value!13 () distinct-elems!0\n    distinct-elems!0!val!11)\n  (define-fun unique-value!2 () distinct-elems!0\n    distinct-elems!0!val!0)\n  (define-fun x1 () U\n    U!val!1)\n  (define-fun x6 () U\n    U!val!6)\n  (define-fun x26 () U\n    U!val!26)\n  (define-fun unique-value!29 () distinct-elems!0\n    distinct-elems!0!val!27)\n  (define-fun unique-value!15 () distinct-elems!0\n    distinct-elems!0!val!13)\n  (define-fun x31 () U\n    U!val!31)\n  (define-fun unique-value!26 () distinct-elems!0\n    distinct-elems!0!val!24)\n  (define-fun x3 () U\n    U!val!3)\n  (define-fun x29 () U\n    U!val!29)\n  (define-fun x4 () U\n    U!val!4)\n  (define-fun x11 () U\n    U!val!11)\n  (define-fun x0 () U\n    U!val!0)\n  (define-fun x9 () U\n    U!val!9)\n  (define-fun unique-value!3 () distinct-elems!0\n    distinct-elems!0!val!1)\n  (define-fun x2 () U\n    U!val!2)\n  (define-fun unique-value!5 () distinct-elems!0\n    distinct-elems!0!val!3)\n  (define-fun unique-value!6 () distinct-elems!0\n    distinct-elems!0!val!4)\n  (define-fun unique-value!12 () distinct-elems!0\n    distinct-elems!0!val!10)\n  (define-fun unique-value!22 () distinct-elems!0\n    distinct-elems!0!val!20)\n  (define-fun unique-value!17 () distinct-elems!0\n    distinct-elems!0!val!15)\n  (define-fun unique-value!16 () distinct-elems!0\n    distinct-elems!0!val!14)\n  (define-fun x18 () U\n    U!val!18)\n  (define-fun unique-value!23 () distinct-elems!0\n    distinct-elems!0!val!21)\n  (define-fun unique-value!4 () distinct-elems!0\n    distinct-elems!0!val!2)\n  (define-fun x12 () U\n    U!val!12)\n  (define-fun x30 () U\n    U!val!30)\n  (define-fun x27 () U\n    U!val!27)\n  (define-fun unique-value!33 () distinct-elems!0\n    distinct-elems!0!val!31)\n  (define-fun unique-value!25 () distinct-elems!0\n    distinct-elems!0!val!23)\n  (define-fun x25 () U\n    U!val!25)\n  (define-fun x28 () U\n    U!val!28)\n  (define-fun x10 () U\n    U!val!10)\n  (define-fun unique-value!8 () distinct-elems!0\n    distinct-elems!0!val!6)\n  (define-fun unique-value!19 () distinct-elems!0\n    distinct-elems!0!val!17)\n  (define-fun unique-value!11 () distinct-elems!0\n    distinct-elems!0!val!9)\n  (define-fun unique-value!31 () distinct-elems!0\n    distinct-elems!0!val!29)\n  (define-fun unique-value!27 () distinct-elems!0\n    distinct-elems!0!val!25)\n  (define-fun x5 () U\n    U!val!5)\n  (define-fun x22 () U\n    U!val!22)\n  (define-fun distinct-aux-f!!1 ((x!0 U)) distinct-elems!0\n    (ite (= x!0 U!val!0) distinct-elems!0!val!0\n    (ite (= x!0 U!val!1) distinct-elems!0!val!1\n    (ite (= x!0 U!val!2) distinct-elems!0!val!2\n    (ite (= x!0 U!val!3) distinct-elems!0!val!3\n    (ite (= x!0 U!val!4) distinct-elems!0!val!4\n    (ite (= x!0 U!val!5) distinct-elems!0!val!5\n    (ite (= x!0 U!val!6) distinct-elems!0!val!6\n    (ite (= x!0 U!val!7) distinct-elems!0!val!7\n    (ite (= x!0 U!val!8) distinct-elems!0!val!8\n    (ite (= x!0 U!val!9) distinct-elems!0!val!9\n    (ite (= x!0 U!val!10) distinct-elems!0!val!10\n    (ite (= x!0 U!val!11) distinct-elems!0!val!11\n    (ite (= x!0 U!val!12) distinct-elems!0!val!12\n    (ite (= x!0 U!val!13) distinct-elems!0!val!13\n    (ite (= x!0 U!val!14) distinct-elems!0!val!14\n    (ite (= x!0 U!val!15) distinct-elems!0!val!15\n    (ite (= x!0 U!val!16) distinct-elems!0!val!16\n    (ite (= x!0 U!val!17) distinct-elems!0!val!17\n    (ite (= x!0 U!val!18) distinct-elems!0!val!18\n    (ite (= x!0 U!val!19) distinct-elems!0!val!19\n    (ite (= x!0 U!val!20) distinct-elems!0!val!20\n    (ite (= x!0 U!val!21) distinct-elems!0!val!21\n    (ite (= x!0 U!val!22) distinct-elems!0!val!22\n    (ite (= x!0 U!val!23) distinct-elems!0!val!23\n    (ite (= x!0 U!val!24) distinct-elems!0!val!24\n    (ite (= x!0 U!val!25) distinct-elems!0!val!25\n    (ite (= x!0 U!val!26) distinct-elems!0!val!26\n    (ite (= x!0 U!val!27) distinct-elems!0!val!27\n    (ite (= x!0 U!val!28) distinct-elems!0!val!28\n    (ite (= x!0 U!val!29) distinct-elems!0!val!29\n    (ite (= x!0 U!val!30) distinct-elems!0!val!30\n    (ite (= x!0 U!val!31) distinct-elems!0!val!31\n    (ite (= x!0 U!val!32) distinct-elems!0!val!32\n      distinct-elems!0!val!0))))))))))))))))))))))))))))))))))\n)\n",
	// AUDIT.md smtcore_14-F1: check-sat runs under scoped_rlimit; pop pops
	// the limit that push pushed.
	"check_sat_rlimit.smt2":          "unknown\n(:reason-unknown \"max. resource limit exceeded\")\n",
	"check_sat_rlimit_push_pop.smt2": "sat\n(:reason-unknown \"unknown\")\n",
	// AUDIT.md smtcore_07-F1: no candidate model (converter) after a
	// conflict-limit stop.
	"smt_tactic_candidate_models_conflict_limit.smt2": "(goals\n(goal\n  (or a b)\n  (or a (not b))\n  (or c (not a))\n  :precision precise :depth 0)\n)\n",
	// AUDIT.md smtcore_04-F2: a model after an unknown check (theory,
	// quantifiers without MBQI, MBQI-rejected candidate).
	"unknown_model_theory.smt2":              "unknown\n(:reason-unknown \"(incomplete (theory arithmetic))\")\n(model \n  (define-fun a () Bool\n    true)\n  (define-fun y () Real\n    (/ 1.0 2.0))\n  (define-fun x () Real\n    (/ 3.0 2.0))\n)\n",
	"unknown_model_quantifiers_no_mbqi.smt2": "unknown\n(model \n  ;; universe for S:\n  ;;   S!val!0 S!val!2 S!val!1 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun S!val!0 () S)\n  (declare-fun S!val!2 () S)\n  (declare-fun S!val!1 () S)\n  ;; cardinality constraint:\n  (forall ((x S)) (or (= x S!val!0) (= x S!val!2) (= x S!val!1)))\n  ;; -----------\n  (define-fun c () S\n    S!val!0)\n  (define-fun f ((x!0 S)) S\n    (ite (= x!0 S!val!0) S!val!1\n    (ite (= x!0 S!val!1) S!val!2\n      S!val!1)))\n  (define-fun g ((x!0 S)) S\n    (ite (= x!0 S!val!0) S!val!1\n    (ite (= x!0 S!val!1) S!val!2\n      S!val!1)))\n)\n",
	"unknown_model_mbqi_rejected.smt2":       "unknown\n(model \n  (define-fun k!3 ((x!0 Int)) Int\n    (ite (= x!0 (- 1)) (- 1)\n    (ite (= x!0 0) 0\n      (- 1))))\n  (define-fun f!4 ((x!0 Int)) Int\n    (ite (= x!0 0) 6\n    (ite (= x!0 (- 1)) 0\n      6)))\n  (define-fun f ((x!0 Int)) Int\n    (f!4 (k!3 x!0)))\n)\n",
	// smtcore_04-F2: an m_proto_model an MBQI RESTART round left is published
	// after a later NUM_CONFLICTS stop (~scoped_mk_model).
	"unknown_model_stale_mbqi_conflict_limit.smt2": "unknown\n(:reason-unknown \"max-conflicts-reached\")\n(model \n  (define-fun g () Bool\n    false)\n  (define-fun a () Int\n    0)\n  (define-fun x1_0 () Bool\n    false)\n  (define-fun x3_2 () Bool\n    false)\n  (define-fun x3_1 () Bool\n    false)\n  (define-fun p ((x!0 Int)) Bool\n    true)\n)\n",
	// AUDIT.md FUZZ_I-F1: the proof-mode smt_solver keeps model generation.
	"proof_mode_get_model.smt2": "sat\n(model \n  (define-fun x () Int\n    2)\n)\n(((+ x 1) 3))\n",
	// AUDIT.md smtcore_08-F2: theory_seq get_th_arith rejects theory_inf_arith.
	"seq_inf_arith_no_length_values.smt2": "sat\n(model \n  (define-fun s () String\n    \"\\x10\\x00\")\n  (define-fun t () String\n    \"\\x00\")\n)\n",
	// AUDIT.md smtcore_11-F3: mark_as_relevant(true_literal) marks true
	// (BV numeral bits, FPA and datalog assert_cnstr).
	"fpa_relevancy_true_literal.smt2": "sat\n(model \n  (define-fun x2 () (_ FloatingPoint 2 2)\n    (_ -oo 2 2))\n  (define-fun x1 () (_ FloatingPoint 2 2)\n    (fp #b1 #b00 #b1))\n  (define-fun x0 () (_ FloatingPoint 2 2)\n    (fp #b0 #b00 #b1))\n)\n",
	// AUDIT.md smtcore_11-F2: theory_fpa::mk_value returns the owner only for
	// is_rm_numeral/is_numeral, so an (fp ...) root is canonicalized.
	"fpa_fp_triple_model_value.smt2": "sat\n((z (fp #b0 #x7e #b00000000000000000000000)))\nfalse\n(fp #b0 #x7f #b00000000000000000000000)\nsat\n((z (_ +zero 8 24)))\ntrue\n",
	// AUDIT.md smtcore_11-F1: LRA internalize_eq_eh accepts inherited root
	// variables and passes the equality's own enodes to mk_axioms.
	"lra_inherited_eq_adapter.smt2": "sat\nsat\nsat\n(model \n  (define-fun c () Real\n    (/ 25019.0 25000.0))\n  (define-fun y () Real\n    1.0)\n  (define-fun x () Real\n    (/ 25019.0 25000.0))\n  (define-fun h ((x!0 Real)) Bool\n    (ite (= x!0 (/ 25019.0 25000.0)) true\n      true))\n  (define-fun g ((x!0 Real)) Real\n    (ite (= x!0 1.0) (/ 25019.0 25000.0)\n      (/ 25019.0 25000.0)))\n)\n",
	// AUDIT.md smtcore_10-F2: dense internalize_atom matches the four C++
	// shapes, so offset terms from arith_eq_adapter are accepted.
	"dense_offset_equality_adapter.smt2": "unsat\n",
	"dense_offset_difference_sat.smt2":   "sat\n",
	// AUDIT.md smtcore_10-F1: internalize_concat adds each argument's bits
	// before the next argument's variable is created.
	"bv_concat_ite_static_diseq_order.smt2": "sat\n(model \n  (define-fun v3 () (_ BitVec 4)\n    #xc)\n  (define-fun v2 () (_ BitVec 4)\n    #xf)\n  (define-fun v0 () (_ BitVec 4)\n    #xf)\n  (define-fun p2 () Bool\n    true)\n  (define-fun p0 () Bool\n    false)\n  (define-fun v1 () (_ BitVec 4)\n    #x3)\n  (define-fun f ((x!0 (_ BitVec 4))) (_ BitVec 4)\n    (ite (= x!0 #xf) #x0\n      #x0))\n)\n",
	// AUDIT.md smtcore_13-F6/F7: UTVPI has no apply_sort_cnstr, mk_value
	// uses the arith factory, and a two-term sum still gets its variables.
	"utvpi_uf_fresh_values.smt2":   "sat\n((k 1)\n (x 0))\n",
	"utvpi_two_term_sum_vars.smt2": "sat\n((p 0.0)\n (q 0.0))\n",
	// AUDIT.md smtcore_13-F5: UTVPI mk_term internalizes the arguments
	// before mk_enode (was unknown).
	"utvpi_term_under_uf.smt2": "sat\n((x 0))\n",
	// AUDIT.md smtcore_09-F2: UTVPI parity checks on fractional Int
	// vertices are debug-only in C++ (was unknown).
	"utvpi_fractional_int_bounds.smt2": "unsat\n",
	"utvpi_mixed_parity_sat.smt2":      "sat\n(model \n  (define-fun x2 () Real\n    2.0)\n  (define-fun x1 () Real\n    (/ 1.0 2.0))\n  (define-fun x4 () Int\n    1)\n  (define-fun x3 () Real\n    4.0)\n  (define-fun x0 () Real\n    (- 2.0))\n)\n",
	// AUDIT.md smtcore_03-F7: smt.dack.gc_inv_decay above 1 is accepted (was an error on every later command).
	"dack_gc_inv_decay_above_one.smt2": "sat\n",
	// AUDIT.md smtcore_03-F5: dyn-ack equality atoms come from mk_eq_atom (descending argument ids).
	"dack_eq_atom_order_proof.smt2": "unsat\n((proof\n(let (($x25 (= x1 c1)))\n (let (($x27 (= x1 c2)))\n (let (($x90 (not $x27)))\n (let (($x37 (= x3 c2)))\n (let (($x40 (= x1 x2)))\n (let (($x110 (not $x25)))\n (let ((@x167 (monotonicity (monotonicity (hypothesis (= x3 c1)) (= (= x1 x3) $x25)) (= (not (= x1 x3)) $x110))))\n (let (($x44 (= x1 x3)))\n (let (($x87 (not $x44)))\n (let ((?x55 (f x1)))\n (let ((?x50 (f x3)))\n (let (($x56 (= ?x50 ?x55)))\n (let (($x57 (not $x56)))\n (let ((@x58 (asserted $x57)))\n (let ((@x160 (unit-resolution (monotonicity (symm (hypothesis $x44) (= x3 x1)) $x56) (hypothesis $x57) false)))\n (let ((@x168 (mp (unit-resolution (lemma @x160 (or $x87 $x56)) @x58 $x87) @x167 $x110)))\n (let (($x28 (or $x25 $x27)))\n (let ((@x29 (asserted $x28)))\n (let ((@x172 (monotonicity (unit-resolution @x29 @x168 $x27) (= $x40 (= c2 x2)))))\n (let ((@x176 (trans @x172 (commutativity (= (= c2 x2) (= x2 c2))) (= $x40 (= x2 c2)))))\n (let (($x32 (= x2 c2)))\n (let (($x31 (= x2 c1)))\n (let (($x109 (not $x31)))\n (let ((@x152 (monotonicity (monotonicity (hypothesis (= x3 c1)) (= (= x2 x3) $x31)) (= (not (= x2 x3)) $x109))))\n (let (($x47 (= x2 x3)))\n (let (($x119 (not $x47)))\n (let ((?x51 (f x2)))\n (let (($x52 (= ?x50 ?x51)))\n (let (($x53 (not $x52)))\n (let ((@x54 (asserted $x53)))\n (let ((@x146 (unit-resolution @x54 (symm (monotonicity (hypothesis $x47) (= ?x51 ?x50)) $x52) false)))\n (let ((@x147 (lemma @x146 $x119)))\n (let (($x33 (or $x31 $x32)))\n (let ((@x34 (asserted $x33)))\n (let ((@x179 (mp (unit-resolution @x34 (mp @x147 @x152 $x109) $x32) (symm @x176 (= $x32 $x40)) $x40)))\n (let (($x106 (not $x40)))\n (let (($x59 (= ?x51 ?x55)))\n (let (($x60 (not $x59)))\n (let ((@x61 (asserted $x60)))\n (let ((@x185 (unit-resolution (monotonicity (symm (hypothesis $x40) (= x2 x1)) $x59) (hypothesis $x60) false)))\n (let ((@x189 (unit-resolution (unit-resolution (lemma @x185 (or $x106 $x59)) @x61 $x106) @x179 false)))\n (let (($x36 (= x3 c1)))\n (let (($x38 (or $x36 $x37)))\n (let ((@x39 (asserted $x38)))\n (let ((@x137 (monotonicity (trans* (hypothesis $x27) (symm (hypothesis $x37) (= c2 x3)) $x44) (= ?x55 ?x50))))\n (let ((@x141 (lemma (unit-resolution @x58 (symm @x137 $x56) false) (or $x90 (not $x37)))))\n (let ((@x193 (unit-resolution @x141 (unit-resolution @x39 (lemma @x189 (not $x36)) $x37) $x90)))\n (let (($x122 (not $x32)))\n (let ((@x117 (symm (monotonicity (hypothesis $x37) (= $x47 $x32)) (= $x32 $x47))))\n (let ((@x121 (unit-resolution (hypothesis $x119) (mp (hypothesis $x32) @x117 $x47) false)))\n (let ((@x196 (unit-resolution (lemma @x121 (or $x122 $x47 (not $x37))) @x147 (or $x122 (not $x37)))))\n (let ((@x197 (unit-resolution @x196 (unit-resolution @x39 (lemma @x189 (not $x36)) $x37) $x122)))\n (let ((@x102 (trans (monotonicity (hypothesis $x25) (= $x40 (= c1 x2))) (commutativity (= (= c1 x2) $x31)) (= $x40 $x31))))\n (let ((@x108 (unit-resolution (hypothesis $x106) (mp (hypothesis $x31) (symm @x102 (= $x31 $x40)) $x40) false)))\n (let ((@x200 (unit-resolution (lemma @x108 (or $x109 $x40 $x110)) (unit-resolution (lemma @x185 (or $x106 $x59)) @x61 $x106) (or $x109 $x110))))\n (unit-resolution @x200 (unit-resolution @x34 @x197 $x31) (unit-resolution @x29 @x193 $x25) false))))))))))))))))))))))))))))))))))))))))))))))))))))))))))\n\n",
	// AUDIT.md smtcore_03-F4: the dyn-ack triple lemma's proof (congruence with no premises).
	"dack_eq_triple_proofs_get_proof.smt2": "unsat\n((proof\n(let (($x25 (= x1 c1)))\n (let (($x27 (= x1 c2)))\n (let (($x90 (not $x27)))\n (let (($x37 (= x3 c2)))\n (let (($x40 (= x1 x2)))\n (let (($x110 (not $x25)))\n (let ((@x159 (monotonicity (monotonicity (hypothesis (= x3 c1)) (= (= x1 x3) $x25)) (= (not (= x1 x3)) $x110))))\n (let (($x44 (= x1 x3)))\n (let (($x87 (not $x44)))\n (let ((?x55 (f x3)))\n (let ((?x50 (f x1)))\n (let (($x56 (= ?x50 ?x55)))\n (let (($x57 (not $x56)))\n (let ((@x58 (asserted $x57)))\n (let ((@x152 (unit-resolution (monotonicity (hypothesis $x44) $x56) (hypothesis $x57) false)))\n (let ((@x160 (mp (unit-resolution (lemma @x152 (or $x87 $x56)) @x58 $x87) @x159 $x110)))\n (let (($x28 (or $x25 $x27)))\n (let ((@x29 (asserted $x28)))\n (let ((@x164 (monotonicity (unit-resolution @x29 @x160 $x27) (= $x40 (= c2 x2)))))\n (let ((@x168 (trans @x164 (commutativity (= (= c2 x2) (= x2 c2))) (= $x40 (= x2 c2)))))\n (let (($x32 (= x2 c2)))\n (let (($x31 (= x2 c1)))\n (let (($x109 (not $x31)))\n (let ((@x146 (monotonicity (monotonicity (hypothesis (= x3 c1)) (= (= x2 x3) $x31)) (= (not (= x2 x3)) $x109))))\n (let (($x47 (= x2 x3)))\n (let (($x119 (not $x47)))\n (let ((?x51 (f x2)))\n (let (($x59 (= ?x51 ?x55)))\n (let (($x60 (not $x59)))\n (let ((@x61 (asserted $x60)))\n (let ((@x141 (lemma (unit-resolution @x61 (monotonicity (hypothesis $x47) $x59) false) $x119)))\n (let (($x33 (or $x31 $x32)))\n (let ((@x34 (asserted $x33)))\n (let ((@x171 (mp (unit-resolution @x34 (mp @x141 @x146 $x109) $x32) (symm @x168 (= $x32 $x40)) $x40)))\n (let (($x106 (not $x40)))\n (let (($x52 (= ?x50 ?x51)))\n (let (($x53 (not $x52)))\n (let ((@x54 (asserted $x53)))\n (let ((@x175 (unit-resolution (monotonicity (hypothesis $x40) $x52) (hypothesis $x53) false)))\n (let ((@x179 (unit-resolution (unit-resolution (lemma @x175 (or $x106 $x52)) @x54 $x106) @x171 false)))\n (let (($x36 (= x3 c1)))\n (let (($x38 (or $x36 $x37)))\n (let ((@x39 (asserted $x38)))\n (let ((@x134 (monotonicity (trans* (hypothesis $x27) (symm (hypothesis $x37) (= c2 x3)) $x44) $x56)))\n (let ((@x183 (unit-resolution (lemma (unit-resolution @x58 @x134 false) (or $x90 (not $x37))) (unit-resolution @x39 (lemma @x179 (not $x36)) $x37) $x90)))\n (let (($x122 (not $x32)))\n (let ((@x117 (symm (monotonicity (hypothesis $x37) (= $x47 $x32)) (= $x32 $x47))))\n (let ((@x121 (unit-resolution (hypothesis $x119) (mp (hypothesis $x32) @x117 $x47) false)))\n (let ((@x186 (unit-resolution (lemma @x121 (or $x122 $x47 (not $x37))) @x141 (or $x122 (not $x37)))))\n (let ((@x187 (unit-resolution @x186 (unit-resolution @x39 (lemma @x179 (not $x36)) $x37) $x122)))\n (let ((@x102 (trans (monotonicity (hypothesis $x25) (= $x40 (= c1 x2))) (commutativity (= (= c1 x2) $x31)) (= $x40 $x31))))\n (let ((@x108 (unit-resolution (hypothesis $x106) (mp (hypothesis $x31) (symm @x102 (= $x31 $x40)) $x40) false)))\n (let ((@x190 (unit-resolution (lemma @x108 (or $x109 $x40 $x110)) (unit-resolution (lemma @x175 (or $x106 $x52)) @x54 $x106) (or $x109 $x110))))\n (unit-resolution @x190 (unit-resolution @x34 @x187 $x31) (unit-resolution @x29 @x183 $x25) false))))))))))))))))))))))))))))))))))))))))))))))))))))))))\n\n",
	// AUDIT.md smtcore_03-F4: dyn-ack triple instantiation with proofs enabled (was an AST precondition error).
	"dack_eq_triple_proofs.smt2": "unsat\n",
	// AUDIT.md smtcore_05-F3: is_auf_select checks the array argument; a nested select with two bound variables is not AUF.
	"mbqi_nested_select_not_auf.smt2": "sat\n(model \n  (define-fun A () (Array Int (Array Int Int))\n    (_ as-array k!7))\n  (define-fun k!7 ((x!0 Int)) (Array Int Int)\n    (_ as-array k!6))\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (ite (and (= x!0 1) (= x!1 5)) 3\n    (ite (and (= x!0 1) (= x!1 1)) 2\n      (select (k!7 x!0) x!1))))\n  (define-fun h ((x!0 Int)) Int\n    0)\n  (define-fun k!6 ((x!0 Int)) Int\n    (ite (= x!0 1) 2\n      3))\n)\n",
	// AUDIT.md smtcore_05-F2/F10: m_is_auf comes from the analyzer; x <= y as a term argument is analyzed with negative polarity only.
	"mbqi_auf_bool_term_polarity.smt2": "sat\n(model \n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    0)\n  (define-fun f ((x!0 Bool)) Int\n    0)\n  (define-fun h ((x!0 Int)) Int\n    0)\n)\n",
	// AUDIT.md smtcore_05-F1: full macros follow obj_map table order.
	"mbqi_nonauf_full_macro_table_order.smt2": "sat\n(model \n  (define-fun h ((x!0 Int) (x!1 Int)) Int\n    0)\n  (define-fun g ((x!0 Int)) Int\n    0)\n  (define-fun f ((x!0 Int)) Int\n    (+ (* (- 1) x!0) (g x!0)))\n)\n",
	// AUDIT.md smtcore_02-F5: PS_OCCURRENCE counts m_lit_occs, which holds
	// clause objects only (watch-only binary clauses are not counted).
	"phase_selection_occurrence_binary.smt2": "sat\n(((P 1) false)\n ((P 3) false)\n ((P 4) true)\n ((P 5) false)\n ((P 6) false))\n",
	// AUDIT.md smtcore_02-F2: cg_table gives flat-associative binary
	// declarations (+) the positional n-ary table, not comm_table (old g3: unsat).
	"cg_table_flat_assoc_commutative.smt2": "unknown\n",
	// AUDIT.md smtcore_02-F1: context::decide assigns a quantifier false even
	// when the relevancy case-split queue prefers true (old g3 instantiated forever).
	"case_split_relevancy_quantifier_phase.smt2": "sat\n((p true))\n",
	// AUDIT.md smtcore_02-F1: case_split 4.
	"case_split_relevancy_quantifier_phase_4.smt2": "sat\n((p true))\n",
	// AUDIT.md smtcore_02-F1: case_split 5.
	"case_split_relevancy_quantifier_phase_5.smt2": "sat\n((p true))\n",
	// AUDIT.md smtcore_04-F1: is_semi_compatible(check*) is false for an
	// unhashed CHECK enode (release get_lbl_hash() == 255), not an error.
	"mam_multipattern_unhashed_check.smt2": "unsat\n(:reason-unknown \"\")\n",
	// AUDIT.md smtcore_03-F3: context::is_diseq is never true for Boolean
	// terms (the iff probe is not in the congruence table), so array
	// extensionality over a Boolean range is instantiated.
	"array_bool_range_extensionality.smt2": "sat\n(model \n  (define-fun i () Int\n    2)\n  (define-fun b () (Array Int Bool)\n    (_ as-array k!1))\n  (define-fun a () (Array Int Bool)\n    (_ as-array k!0))\n  (define-fun q2 () Bool\n    true)\n  (define-fun k!0 ((x!0 Int)) Bool\n    (ite (= x!0 2) false\n    (ite (= x!0 3) false\n      false)))\n  (define-fun k!1 ((x!0 Int)) Bool\n    (ite (= x!0 2) true\n    (ite (= x!0 3) true\n      true)))\n  (define-fun g ((x!0 Bool)) Int\n    (ite (= x!0 false) 0\n    (ite (= x!0 true) 1\n      0)))\n)\n",
	// AUDIT.md smtcore_03-F2: three-argument bvadd at depth > 1024 (old g3:
	// "pre-internalize deep expression" error).
	"deep_bvadd3_topsort.smt2": "sat\n",
	// AUDIT.md smtcore_03-F2: deep-expression top-sort must not treat bvadd
	// (kind 4 of the bv family) as a term ite.
	"deep_bvadd_topsort.smt2": "sat\n",
	// AUDIT.md smtcore_06-F2: setup_unknown calls the featureless setup_QF_AX()
	// for a pure array problem (relevancy and phase left alone).
	"unknown_setup_pure_array_units.smt2": "sat\n(model \n  ;; universe for V:\n  ;;   V!val!1 V!val!0 V!val!2 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun V!val!1 () V)\n  (declare-fun V!val!0 () V)\n  (declare-fun V!val!2 () V)\n  ;; cardinality constraint:\n  (forall ((x V)) (or (= x V!val!1) (= x V!val!0) (= x V!val!2)))\n  ;; -----------\n  ;; universe for U:\n  ;;   U!val!0 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun U!val!0 () U)\n  ;; cardinality constraint:\n  (forall ((x U)) (= x U!val!0))\n  ;; -----------\n  (define-fun i () U\n    U!val!0)\n  (define-fun p () Bool\n    false)\n  (define-fun b () (Array U V)\n    (_ as-array k!1))\n  (define-fun a () (Array U V)\n    (_ as-array k!0))\n  (define-fun v () V\n    V!val!0)\n  (define-fun k () U\n    U!val!0)\n  (define-fun k!0 ((x!0 U)) V\n    (ite (= x!0 U!val!0) V!val!1\n      V!val!2))\n  (define-fun k!1 ((x!0 U)) V\n    (ite (= x!0 U!val!0) V!val!0\n      V!val!2))\n)\n",
	// AUDIT.md smtcore_08-F1: an equality atom that is a bv bit must not
	// reach theory_bv::assign_eh (propagate_atoms if/else-if chain).
	"eq_atom_as_bv_bit_model.smt2": "sat\n(model \n  (define-fun p () Bool\n    true)\n  (define-fun q () Bool\n    false)\n  (define-fun a () (_ BitVec 4)\n    #x2)\n  (define-fun y () Int\n    0)\n  (define-fun b () (_ BitVec 4)\n    #xa)\n  (define-fun z () Int\n    (- 1))\n  (define-fun c () (_ BitVec 4)\n    #x4)\n  (define-fun x () Int\n    (- 1))\n  (define-fun f ((x!0 (_ BitVec 4))) Int\n    (ite (= x!0 #x2) (- 1)\n    (ite (= x!0 #xa) 2\n    (ite (= x!0 #x4) (- 2)\n      (- 1)))))\n)\n",
	// AUDIT.md ast_rewriter_02-F2: mon_lt ties above 16 arguments follow
	// libstdc++ std::sort (approved port in pkg/util/sorting).
	"bvmul_mon_lt_ties.smt2": "(bvmul a5\n       #x03\n       a5\n       #x03\n       a2\n       a2\n       #x03\n       a8\n       a8\n       #x03\n       a4\n       a4\n       a0\n       #x03\n       a0\n       #x03\n       a7\n       a7\n       #x03\n       a1\n       a1\n       a3\n       #x03\n       a3\n       #x03\n       a6\n       a6)\n",
	// AUDIT.md smtcore_09-F1: the array argument of select/store/default
	// over an ite must get a theory variable (was sat / unknown).
	"array_ite_select_axiom2.smt2": "unsat\n",
	"array_default_over_ite.smt2":  "sat\n",
	// AUDIT.md FUZZ-F1/F2: rem axioms with a true antecedent and C++ ownership.
	"arith_rem_numeral_divisor_axioms.smt2": "sat\n(model \n  (define-fun x () Int\n    1)\n)\nsat\n(model \n  (define-fun x () Int\n    0)\n)\nsat\n(model \n  (define-fun y () Int\n    0)\n  (define-fun x () Int\n    0)\n)\nsat\n(model \n  (define-fun y () Int\n    0)\n  (define-fun x () Int\n    0)\n)\n",
	// AUDIT.md FUZZ-F3: the PDR answer is pm.mk_and (bool_rewriter).
	"pdr_certificate_single_constraint.smt2": "sat\n(q0 2)\n",
	// AUDIT.md FUZZ-F4: an unsupported logic prints unsupported and continues.
	"set_logic_unsupported_continues.smt2": "unsupported\nsat\nsuccess\nsuccess\nunsupported\nsuccess\n",
	// AUDIT.md FUZZ-F6: the "; key line: L position: P" note goes to the
	// diagnostic stream, after unsupported.
	"unsupported_info_option_keys.smt2": "unsupported\nunsupported\n",
	// AUDIT.md sat_01-F1: no scc.tr transitive reduction in this C++ version.
	"sat_scc_no_transitive_reduction.smt2": "sat\n(model \n  (define-fun x3 () Bool\n    false)\n  (define-fun x1 () Bool\n    false)\n  (define-fun x5 () Bool\n    false)\n  (define-fun x4 () Bool\n    true)\n  (define-fun x7 () Bool\n    false)\n)\n",
	"sat_scc_tr_unknown_param.smt2":        "(error \"line 3 column 43: invalid using-params combinator, unknown parameter scc.tr\")\n",
	// AUDIT.md FUZZ_K-F1: iz3interp.cpp defines BINARY_INTERPOLATION, one
	// two-frame translation per interpolant.
	"interp_binary_three_frames.smt2": "unsat\n(interpolants\n p\n p\n q\n (= p q))\n",
	"interp_binary_tree_uf.smt2":      "unsat\n(interpolants\n (= (f a) 1)\n (= (f a) 1)\n (= a b)\n (= 1 (f b)))\n",
	// flush_bound_axioms_introsort_*: quantifier fuzz seeds whose bound-axiom
	// order depends on libstdc++ std::sort tie order (> 16 atoms); see the
	// user-approved STL port in smtcore/libstdcxx_sort.go. They diverged (and
	// q3110 never finished) with sort.SliceStable. Keep them green.
	"flush_bound_axioms_introsort_q2119.smt2":       "sat\n(model \n  (define-fun b () Int\n    (- 8))\n  (define-fun a () Int\n    4)\n  (define-fun g!328 ((x!0 Int) (x!1 Int)) Int\n    (ite (and (= x!0 (- 8)) (= x!1 0)) 8\n    (ite (and (= x!0 0) (= x!1 2)) (- 13)\n    (ite (and (= x!0 1) (= x!1 4)) (- 3)\n    (ite (and (= x!0 7) (= x!1 4)) (- 3)\n    (ite (and (= x!0 0) (= x!1 4)) (- 3)\n    (ite (and (= x!0 (- 11)) (= x!1 4)) (- 2)\n    (ite (and (= x!0 (- 32)) (= x!1 4)) (- 4)\n    (ite (and (= x!0 (- 17766)) (= x!1 4)) (- 13)\n    (ite (and (= x!0 (- 25415)) (= x!1 4)) (- 1)\n      (- 12)))))))))))\n  (define-fun p!329 ((x!0 Int)) Bool\n    (ite (= x!0 1) true\n    (ite (= x!0 7) true\n    (ite (= x!0 0) true\n      false))))\n  (define-fun k!326 ((x!0 Int)) Int\n    (ite (= x!0 (- 33490)) (- 33490)\n    (ite (= x!0 (- 17766)) (- 17766)\n    (ite (= x!0 0) 0\n    (ite (= x!0 1) 1\n    (ite (= x!0 7) 7\n    (ite (= x!0 (- 32515)) (- 32515)\n    (ite (= x!0 (- 92)) (- 92)\n    (ite (= x!0 (- 32152)) (- 32152)\n    (ite (= x!0 8) 8\n    (ite (= x!0 (- 2544)) (- 2544)\n    (ite (= x!0 (- 18)) (- 18)\n    (ite (= x!0 (- 1337)) (- 1337)\n    (ite (= x!0 (- 25697)) (- 25697)\n    (ite (= x!0 (- 106)) (- 106)\n    (ite (= x!0 (- 26231)) (- 26231)\n    (ite (= x!0 (- 32)) (- 32)\n    (ite (= x!0 (- 19)) (- 19)\n    (ite (= x!0 (- 25415)) (- 25415)\n    (ite (= x!0 (- 85)) (- 85)\n    (ite (= x!0 (- 11)) (- 11)\n    (ite (= x!0 (- 23164)) (- 23164)\n    (ite (= x!0 (- 8)) (- 8)\n    (ite (= x!0 4) 4\n    (ite (= x!0 9) 9\n    (ite (= x!0 (- 8956)) (- 8956)\n    (ite (= x!0 (- 17920)) (- 17920)\n    (ite (= x!0 (- 78)) (- 78)\n    (ite (= x!0 (- 25)) (- 25)\n    (ite (= x!0 (- 104)) (- 104)\n    (ite (= x!0 (- 17316)) (- 17316)\n      (- 99))))))))))))))))))))))))))))))))\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (g!328 (k!326 x!0) x!1))\n  (define-fun p ((x!0 Int)) Bool\n    (p!329 (k!326 x!0)))\n  (define-fun f ((x!0 Int)) Int\n    (- 12))\n)\n",
	"flush_bound_axioms_introsort_q3063.smt2":       "sat\n(model \n  (define-fun b () Int\n    0)\n  (define-fun a () Int\n    (- 1091))\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (ite (and (= x!0 1) (= x!1 0)) 5\n    (ite (and (= x!0 3828) (= x!1 0)) 4\n    (ite (and (= x!0 14) (= x!1 (- 3))) 6\n    (ite (and (= x!0 18) (= x!1 2)) (- 2)\n    (ite (and (= x!0 20) (= x!1 (- 2))) 12\n    (ite (and (= x!0 22) (= x!1 (- 5853))) 3\n    (ite (and (= x!0 24) (= x!1 (- 5854))) 9\n    (ite (and (= x!0 26) (= x!1 (- 5855))) 0\n    (ite (and (= x!0 29) (= x!1 (- 5856))) (- 1650)\n    (ite (and (= x!0 31) (= x!1 (- 5857))) 0\n    (ite (and (= x!0 37) (= x!1 (- 5858))) (- 2442)\n    (ite (and (= x!0 39) (= x!1 (- 5859))) (- 8024)\n    (ite (and (= x!0 43) (= x!1 (- 5860))) (- 3571)\n    (ite (and (= x!0 45) (= x!1 (- 5861))) (- 3180)\n    (ite (and (= x!0 47) (= x!1 (- 5862))) (- 1477)\n    (ite (and (= x!0 50) (= x!1 (- 5863))) (- 2922)\n    (ite (and (= x!0 55) (= x!1 (- 5864))) (- 1376)\n    (ite (and (= x!0 57) (= x!1 (- 5865))) 0\n    (ite (and (= x!0 59) (= x!1 (- 5866))) 0\n    (ite (and (= x!0 61) (= x!1 (- 5867))) (- 48)\n    (ite (and (= x!0 63) (= x!1 (- 5868))) (- 31)\n    (ite (and (= x!0 69) (= x!1 (- 5870))) 0\n    (ite (and (= x!0 71) (= x!1 (- 5871))) (- 28)\n    (ite (and (= x!0 74) (= x!1 (- 5872))) (- 36)\n    (ite (and (= x!0 76) (= x!1 (- 5873))) (- 7)\n    (ite (and (= x!0 78) (= x!1 (- 5874))) 0\n    (ite (and (= x!0 80) (= x!1 (- 5875))) (- 6)\n    (ite (and (= x!0 82) (= x!1 (- 5876))) (- 11)\n    (ite (and (= x!0 84) (= x!1 (- 5877))) 2\n    (ite (and (= x!0 88) (= x!1 (- 5879))) 0\n    (ite (and (= x!0 92) (= x!1 (- 5881))) 3\n    (ite (and (= x!0 94) (= x!1 (- 5882))) 3\n    (ite (and (= x!0 96) (= x!1 (- 5883))) 3\n    (ite (and (= x!0 98) (= x!1 (- 5884))) 3\n    (ite (and (= x!0 102) (= x!1 (- 5886))) 4\n    (ite (and (= x!0 106) (= x!1 (- 5888))) 3\n    (ite (and (= x!0 108) (= x!1 (- 5889))) 5\n    (ite (and (= x!0 110) (= x!1 (- 5890))) 3\n    (ite (and (= x!0 116) (= x!1 (- 5893))) 3\n    (ite (and (= x!0 128) (= x!1 (- 5899))) 2\n    (ite (and (= x!0 130) (= x!1 (- 5900))) 2\n    (ite (and (= x!0 132) (= x!1 (- 5901))) 2\n    (ite (and (= x!0 134) (= x!1 (- 5902))) 3\n    (ite (and (= x!0 138) (= x!1 (- 5904))) 3\n    (ite (and (= x!0 142) (= x!1 (- 5906))) 2\n    (ite (and (= x!0 144) (= x!1 (- 5907))) 2\n    (ite (and (= x!0 150) (= x!1 (- 5910))) 0\n    (ite (and (= x!0 152) (= x!1 (- 5911))) 0\n    (ite (and (= x!0 154) (= x!1 (- 5912))) 2\n    (ite (and (= x!0 156) (= x!1 (- 5913))) 2\n    (ite (and (= x!0 158) (= x!1 (- 5914))) 3\n    (ite (and (= x!0 160) (= x!1 (- 5915))) 0\n    (ite (and (= x!0 162) (= x!1 (- 5916))) 2\n    (ite (and (= x!0 164) (= x!1 (- 5917))) 0\n    (ite (and (= x!0 166) (= x!1 (- 5918))) 0\n    (ite (and (= x!0 168) (= x!1 (- 5919))) 2\n    (ite (and (= x!0 170) (= x!1 (- 5920))) 2\n    (ite (and (= x!0 172) (= x!1 (- 5921))) 2\n    (ite (and (= x!0 174) (= x!1 (- 5922))) 0\n    (ite (and (= x!0 176) (= x!1 (- 5923))) 0\n      1)))))))))))))))))))))))))))))))))))))))))))))))))))))))))))))\n  (define-fun f ((x!0 Int)) Int\n    (ite (= x!0 5) 14\n    (ite (= x!0 0) 18\n    (ite (= x!0 4) 20\n    (ite (= x!0 5855) 22\n    (ite (= x!0 5856) 24\n    (ite (= x!0 5857) 26\n    (ite (= x!0 5858) 29\n    (ite (= x!0 5859) 31\n    (ite (= x!0 5860) 37\n    (ite (= x!0 5861) 39\n    (ite (= x!0 5862) 43\n    (ite (= x!0 5863) 45\n    (ite (= x!0 5864) 47\n    (ite (= x!0 5865) 50\n    (ite (= x!0 5866) 55\n    (ite (= x!0 5867) 57\n    (ite (= x!0 5868) 59\n    (ite (= x!0 5869) 61\n    (ite (= x!0 5870) 63\n    (ite (= x!0 5871) 65\n    (ite (= x!0 5872) 69\n    (ite (= x!0 5873) 71\n    (ite (= x!0 5874) 74\n    (ite (= x!0 5875) 76\n    (ite (= x!0 5876) 78\n    (ite (= x!0 5877) 80\n    (ite (= x!0 5878) 82\n    (ite (= x!0 5879) 84\n    (ite (= x!0 5880) 86\n    (ite (= x!0 5881) 88\n    (ite (= x!0 5882) 90\n    (ite (= x!0 5883) 92\n    (ite (= x!0 5884) 94\n    (ite (= x!0 5885) 96\n    (ite (= x!0 5886) 98\n    (ite (= x!0 5887) 100\n    (ite (= x!0 5888) 102\n    (ite (= x!0 5889) 104\n    (ite (= x!0 5890) 106\n    (ite (= x!0 5891) 108\n    (ite (= x!0 5892) 110\n    (ite (= x!0 5893) 112\n    (ite (= x!0 5894) 114\n    (ite (= x!0 5895) 116\n    (ite (= x!0 5896) 118\n    (ite (= x!0 5897) 120\n    (ite (= x!0 5898) 122\n    (ite (= x!0 5899) 124\n    (ite (= x!0 5900) 126\n    (ite (= x!0 5901) 128\n    (ite (= x!0 5902) 130\n    (ite (= x!0 5903) 132\n    (ite (= x!0 5904) 134\n    (ite (= x!0 5905) 136\n    (ite (= x!0 5906) 138\n    (ite (= x!0 5907) 140\n    (ite (= x!0 5908) 142\n    (ite (= x!0 5909) 144\n    (ite (= x!0 5910) 146\n    (ite (= x!0 5911) 148\n    (ite (= x!0 5912) 150\n    (ite (= x!0 5913) 152\n    (ite (= x!0 5914) 154\n    (ite (= x!0 5915) 156\n    (ite (= x!0 5916) 158\n    (ite (= x!0 5917) 160\n    (ite (= x!0 5918) 162\n    (ite (= x!0 5919) 164\n    (ite (= x!0 5920) 166\n    (ite (= x!0 5921) 168\n    (ite (= x!0 5922) 170\n    (ite (= x!0 5923) 172\n    (ite (= x!0 5924) 174\n    (ite (= x!0 5925) 176\n      3828)))))))))))))))))))))))))))))))))))))))))))))))))))))))))))))))))))))))))))\n  (define-fun p ((x!0 Int)) Bool\n    true)\n)\n",
	"flush_bound_axioms_introsort_q3110.smt2":       "sat\n(model \n  (define-fun b () Int\n    1236)\n  (define-fun a () Int\n    (- 5916))\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (- 5920))\n  (define-fun f!6 ((x!0 Int)) Int\n    (ite (= x!0 (- 5920)) (- 5920)\n    (ite (= x!0 (- 5919)) (- 5919)\n    (ite (= x!0 1239) 1239\n    (ite (= x!0 1240) 1240\n    (ite (= x!0 (- 5918)) (- 5918)\n    (ite (= x!0 1241) 1241\n    (ite (= x!0 (- 5917)) (- 5917)\n    (ite (= x!0 1242) 1242\n    (ite (= x!0 (- 5916)) (- 5916)\n    (ite (= x!0 1243) 1243\n    (ite (= x!0 (- 5915)) (- 5915)\n    (ite (= x!0 1244) 1244\n    (ite (= x!0 (- 5914)) (- 5914)\n    (ite (= x!0 1245) 1245\n    (ite (= x!0 (- 5913)) (- 5913)\n    (ite (= x!0 1246) 1246\n    (ite (= x!0 (- 5912)) (- 5912)\n    (ite (= x!0 1247) 1247\n    (ite (= x!0 (- 5911)) (- 5911)\n    (ite (= x!0 1248) 1248\n    (ite (= x!0 (- 5910)) (- 5910)\n    (ite (= x!0 1249) 1249\n    (ite (= x!0 1250) 1250\n    (ite (= x!0 1251) 1251\n    (ite (= x!0 1252) 1252\n    (ite (= x!0 1253) 1253\n    (ite (= x!0 1254) 1254\n    (ite (= x!0 1255) 1255\n    (ite (= x!0 1256) 1256\n    (ite (= x!0 1257) 1257\n    (ite (= x!0 1258) 1258\n      0))))))))))))))))))))))))))))))))\n  (define-fun k!5 ((x!0 Int)) Int\n    (ite (= x!0 (- 5906)) (- 5906)\n    (ite (= x!0 (- 5900)) (- 5900)\n    (ite (= x!0 1252) 1252\n    (ite (= x!0 (- 5918)) (- 5918)\n    (ite (= x!0 1258) 1258\n    (ite (= x!0 1240) 1240\n    (ite (= x!0 (- 5919)) (- 5919)\n    (ite (= x!0 1245) 1245\n    (ite (= x!0 1249) 1249\n    (ite (= x!0 1257) 1257\n    (ite (= x!0 (- 5913)) (- 5913)\n    (ite (= x!0 (- 5903)) (- 5903)\n    (ite (= x!0 (- 5902)) (- 5902)\n    (ite (= x!0 1246) 1246\n    (ite (= x!0 1255) 1255\n    (ite (= x!0 (- 5909)) (- 5909)\n    (ite (= x!0 (- 5910)) (- 5910)\n    (ite (= x!0 (- 5914)) (- 5914)\n    (ite (= x!0 1247) 1247\n    (ite (= x!0 (- 5901)) (- 5901)\n    (ite (= x!0 1256) 1256\n    (ite (= x!0 1253) 1253\n    (ite (= x!0 1254) 1254\n    (ite (= x!0 (- 5912)) (- 5912)\n    (ite (= x!0 (- 5911)) (- 5911)\n    (ite (= x!0 (- 5907)) (- 5907)\n    (ite (= x!0 (- 5904)) (- 5904)\n    (ite (= x!0 1251) 1251\n    (ite (= x!0 1248) 1248\n    (ite (= x!0 1244) 1244\n    (ite (= x!0 (- 5908)) (- 5908)\n    (ite (= x!0 (- 5915)) (- 5915)\n    (ite (= x!0 1238) 1238\n    (ite (= x!0 (- 5905)) (- 5905)\n    (ite (= x!0 (- 5917)) (- 5917)\n    (ite (= x!0 (- 5916)) (- 5916)\n    (ite (= x!0 1243) 1243\n    (ite (= x!0 1241) 1241\n    (ite (= x!0 (- 5920)) (- 5920)\n    (ite (= x!0 1239) 1239\n    (ite (= x!0 1250) 1250\n      1242))))))))))))))))))))))))))))))))))))))))))\n  (define-fun f ((x!0 Int)) Int\n    (f!6 (k!5 x!0)))\n  (define-fun p ((x!0 Int)) Bool\n    true)\n)\n",
	"flush_bound_axioms_introsort_old_q515.smt2":    "sat\n(model \n  (define-fun b () Int\n    5598)\n  (define-fun a () Int\n    (- 10369))\n  (define-fun k!71 ((x!0 Int)) Int\n    (ite (= x!0 (- 8367)) (- 8367)\n    (ite (= x!0 0) 0\n    (ite (= x!0 2) 2\n    (ite (= x!0 (- 4723)) (- 4723)\n    (ite (= x!0 (- 8373)) (- 8373)\n    (ite (= x!0 (- 8375)) (- 8375)\n    (ite (= x!0 (- 8372)) (- 8372)\n    (ite (= x!0 (- 8378)) (- 8378)\n    (ite (= x!0 (- 8381)) (- 8381)\n    (ite (= x!0 (- 8376)) (- 8376)\n    (ite (= x!0 (- 8374)) (- 8374)\n    (ite (= x!0 (- 8364)) (- 8364)\n    (ite (= x!0 (- 1)) (- 1)\n    (ite (= x!0 (- 8370)) (- 8370)\n    (ite (= x!0 (- 8369)) (- 8369)\n    (ite (= x!0 (- 1060)) (- 1060)\n    (ite (= x!0 (- 8365)) (- 8365)\n    (ite (= x!0 (- 8368)) (- 8368)\n    (ite (= x!0 (- 8371)) (- 8371)\n    (ite (= x!0 (- 4769)) (- 4769)\n    (ite (= x!0 (- 10369)) (- 10369)\n    (ite (= x!0 (- 8377)) (- 8377)\n    (ite (= x!0 (- 8380)) (- 8380)\n    (ite (= x!0 (- 4724)) (- 4724)\n    (ite (= x!0 (- 8366)) (- 8366)\n      (- 8379)))))))))))))))))))))))))))\n  (define-fun f!72 ((x!0 Int)) Int\n    (ite (= x!0 2) 5600\n    (ite (= x!0 0) 0\n    (ite (= x!0 (- 8365)) 2003\n    (ite (= x!0 (- 1060)) 9308\n    (ite (= x!0 (- 8367)) 2001\n    (ite (= x!0 (- 8368)) 2000\n    (ite (= x!0 (- 8364)) 2004\n    (ite (= x!0 (- 8375)) 1993\n    (ite (= x!0 (- 8377)) 1991\n    (ite (= x!0 (- 4724)) 5644\n    (ite (= x!0 (- 8380)) 1988\n      1503))))))))))))\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (ite (and (= x!0 (- 10369)) (= x!1 0)) 5\n    (ite (and (= x!0 1503) (= x!1 2)) 1504\n      4)))\n  (define-fun f ((x!0 Int)) Int\n    (f!72 (k!71 x!0)))\n  (define-fun p ((x!0 Int)) Bool\n    true)\n)\n",
	"list_predeclared_ambiguous_nil.smt2":           "(error \"line 5 column 30: ambiguous constant reference, more than one constant with the same sort, use a qualified expression (as <symbol> <sort>) to disumbiguate nil\")\nsat\n(model \n  (define-fun l () (List Int)\n    (insert 5 (as nil (List Int))))\n  (define-fun m () (List Bool)\n    (insert false (as nil (List Bool))))\n)\n(head (as nil (List Int)))\n",
	"list_predeclared_datatype.smt2":                "sat\n(model \n  (define-fun l () (List Int)\n    (insert 1 (insert 2 nil)))\n  (define-fun f ((x!0 (List Int))) Int\n    (ite (= x!0 (insert 2 nil)) 3\n      3))\n)\n(((tail l) (insert 2 nil))\n ((is-nil (tail (tail l))) true))\nsat\n(model \n  (define-fun k () (List (List Bool))\n    (as nil (List (List Bool))))\n)\n",
	"list_predeclared_legacy_field_error.smt2":      "(error \"line 1 column 54: sort constructor expects parameters\")\nsat\n",
	"list_predeclared_quantifier_reset.smt2":        "unknown\nsat\n(model \n  (define-fun m () (List Int)\n    nil)\n)\n",
	"list_predeclared_sort_redeclare_errors.smt2":   "(error \"line 1 column 20: sort already defined List\")\n(error \"line 2 column 13: invalid sort definition, sort already declared/defined\")\n(error \"line 3 column 55: sort constructor expects parameters\")\n(error \"line 4 column 57: sort constructor expects parameters\")\nsat\n",
	"model_func_decl_dependency_order.smt2":         "sat\n(model \n  (define-fun r ((x!0 Int)) Int\n    (ite (= x!0 4) (- 14)\n    (ite (= x!0 3) (- 6)\n      0)))\n  (define-fun k ((x!0 Int)) Int\n    (ite (= x!0 3) 6\n      0))\n  (define-fun g ((x!0 Int)) Int\n    (ite (= x!0 4) 7\n      0))\n  (define-fun p ((x!0 Int)) Int\n    (ite (= x!0 4) 5\n      0))\n  (define-fun h ((x!0 Int)) Int\n    (ite (= x!0 4) 4\n      0))\n  (define-fun q ((x!0 Int)) Int\n    (ite (= x!0 4) 2\n    (ite (= x!0 3) 0\n    (ite (= x!0 0) 0\n      (+ (h x!0) (k x!0) (g x!0) (p x!0) (r x!0))))))\n)\n",
	"overloaded_decl_as_print.smt2":                 "sat\n(model \n  (define-fun f () Bool\n    true)\n  (define-fun f () Int\n    3)\n  (define-fun a () (Array Int Int)\n    (_ as-array k!0))\n  (define-fun k!0 ((x!0 Int)) Int\n    (ite (= x!0 1) 4\n      4))\n  (define-fun g ((x!0 Bool)) Int\n    (ite (= x!0 true) 0\n      0))\n  (define-fun g ((x!0 Int)) Int\n    (ite (= x!0 1) 0\n      0))\n)\n(((as f Int) 3)\n ((g 1) 0)\n ((g (as f Bool)) 0))\n3\n(+ (as f Int) (g 2) (g (as f Bool)))\nx\n",
	"parametric_datatype_constructor_as_print.smt2": "(error \"line 6 column 29: ambiguous constant reference, more than one constant with the same sort, use a qualified expression (as <symbol> <sort>) to disumbiguate mnil\")\nsat\n(model \n  (define-fun l () (MyList Int)\n    (mins 5 (as mnil (MyList Int))))\n  (define-fun m () (MyList Bool)\n    (mins false (as mnil (MyList Bool))))\n)\n(mhead (as mnil (MyList Int)))\n",
	"qe_tactic_cleanup_lifetimes.smt2":              "(goals\n(goal\n  (<= (+ (* 2 a) (* (- 1) b)) (- 3))\n  :precision precise :depth 1)\n)\nsat\n",
	"qe_real_strict_bound_div_simplify.smt2":        "(goals\n(goal\n  (let ((a!1 (and (not (<= 7.0 (+ a b))) (not (<= b (/ 14.0 3.0)))))\n        (a!2 (not (<= 0.0 (+ a (* (- (/ 1.0 2.0)) b))))))\n  (let ((a!3 (and a!2 (or (not (<= b 10.0)) (<= b (/ 14.0 3.0))))))\n    (or a!1 a!3)))\n  :precision precise :depth 1)\n)\n",
	"qe_real_disequality_bounds.smt2":               "(goals\n(goal\n  (let ((a!1 (and (<= (+ a (* (- 1.0) b)) 0.0)\n                  (or (not (<= 3.0 b)) (not (<= b 3.0)))))\n        (a!2 (not (<= 0.0 (+ a (* (- 1.0) b))))))\n    (or (and (not (<= 3.0 a)) (>= b 3.0)) a!1 a!2))\n  :precision precise :depth 1)\n)\n",
	"qe_int_nested_mod_residues.smt2":               "(goals\n(goal\n  :precision precise :depth 1)\n)\n",
	"qe_rec_real_disjunction.smt2":                  "(goals\n(goal\n  (exists ((x Real))\n    (and (< a x) (< (* (to_real 2) x) b) (or (> x 5.0) (< (+ x b) 7.0))))\n  :precision precise :depth 1)\n)\n",
	"qe_rec_forall_exists_real.smt2":                "(goals\n(goal\n  :precision precise :depth 1)\n)\n",
	"qe_rec_nested_alternation.smt2":                "(goals\n(goal\n  (or (> a 3.0) true)\n  :precision precise :depth 1)\n)\n",
	"qe_rec_int_forall_implies.smt2":                "(goals\n(goal\n  false\n  :precision precise :depth 1)\n)\n",
	"qe_int_strict_bound_rewriter_cache.smt2":       "(goals\n(goal\n  (let ((a!1 (and (<= (+ (* 2 a) (* (- 1) b)) (- 3)) (or (>= b 13) (<= b 4)))))\n    (or (and (<= (+ a b) 5) (>= b 5)) a!1))\n  :precision precise :depth 1)\n)\nsat\n(model \n  (define-fun b () Int\n    13)\n  (define-fun a () Int\n    5)\n  (define-fun e () Int\n    22)\n)\n",
	"qe_int_forall_exists_atom_cache.smt2":          "(goals\n(goal\n  :precision precise :depth 1)\n)\n",
	"qe_int_mod2_cooper_check_sat.smt2":             "unknown\n",
	"qe_int_mod3_bit2int_check_sat.smt2":            "unknown\n",
	"qe_int_mod3_bit2int_apply.smt2":                "(goals\n(goal\n  (let ((a!1 (and (= 0 (mod a 3)) (<= (+ a (* (- 1) b)) (- 2))))\n        (a!2 (= 0 (mod (+ 1 (mod a 3)) 3))))\n  (let ((a!3 (and a!2 (<= (+ a (* (- 1) b)) (- 3)))))\n  (let ((a!4 (and (<= (+ a (* (- 1) b)) (- 2)) (or a!1 a!3))))\n    (or (<= (+ a (* (- 1) b)) (- 4)) a!4))))\n  :precision precise :depth 1)\n)\nsat\n",
	"qsat_exists_forall_real_pinned.smt2":           "sat\n",
	"qsat_exists_forall_int_pinned.smt2":            "sat\n",
	"qfuzz_pattern_missing_var_undo_cg.smt2":        "unknown\n",
	"qfuzz_push_app_ite_root_value_order.smt2":      "sat\n(model \n  (define-fun b () Int\n    7719)\n  (define-fun a () Int\n    7719)\n  (define-fun g!9 ((x!0 Int) (x!1 Int)) Int\n    (ite (and (= x!0 1) (= x!1 7719)) (- 1)\n      0))\n  (define-fun k!6 ((x!0 Int)) Int\n    (ite (<= 7719 x!0) 7719 (- 7719)))\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (g!9 x!0 (k!6 x!1)))\n  (define-fun p ((x!0 Int)) Bool\n    false)\n)\n",
	"qfuzz_mbqi_projection_witness_k.smt2":          "unknown\n",
	"qfuzz_rejected_pattern_release.smt2":           "sat\n(model \n  (define-fun b () Int\n    (- 5))\n  (define-fun a () Int\n    2)\n  (define-fun k!7 ((x!0 Int)) Int\n    (ite (= x!0 (- 5)) (- 5)\n    (ite (= x!0 1) 1\n      2)))\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (- 6))\n  (define-fun f!8 ((x!0 Int)) Int\n    (ite (= x!0 (- 5)) 1\n      2))\n  (define-fun f ((x!0 Int)) Int\n    (f!8 (k!7 x!0)))\n  (define-fun p ((x!0 Int)) Bool\n    false)\n)\n",
	"qfuzz_mbqi_complete_cex_release.smt2":          "sat\n(model \n  (define-fun b () Int\n    3)\n  (define-fun a () Int\n    1142)\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (ite (and (= x!0 0) (= x!1 1142)) 3\n    (ite (and (= x!0 609) (= x!1 3)) 5852\n    (ite (and (= x!0 (- 1142)) (= x!1 3)) 0\n      2))))\n  (define-fun f!6 ((x!0 Int)) Int\n    (ite (= x!0 (- 609)) 1\n    (ite (= x!0 1) 5853\n      (- 609))))\n  (define-fun k!5 ((x!0 Int)) Int\n    (ite (<= 1 x!0) (ite (<= 1142 x!0) 1142 1) (- 609)))\n  (define-fun f ((x!0 Int)) Int\n    (f!6 (k!5 x!0)))\n)\n",
	"qfuzz_pattern_missing_var_model.smt2":          "sat\n(model \n  (define-fun b () Int\n    3)\n  (define-fun a () Int\n    6479)\n  (define-fun f!12 ((x!0 Int)) Int\n    (ite (= x!0 2) 0\n      6483))\n  (define-fun k!9 ((x!0 Int)) Int\n    (ite (= x!0 1) 1\n      2))\n  (define-fun g!11 ((x!0 Int) (x!1 Int)) Int\n    (ite (and (= x!0 1) (= x!1 6479)) 5\n    (ite (and (= x!0 5) (= x!1 1)) 7719\n    (ite (and (= x!0 5) (= x!1 0)) 0\n      6482))))\n  (define-fun k!10 ((x!0 Int)) Int\n    (ite (= x!0 1) 1\n    (ite (= x!0 0) 0\n      6479)))\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (g!11 x!0 (k!10 x!1)))\n  (define-fun p ((x!0 Int)) Bool\n    (ite (= x!0 6483) false\n      true))\n  (define-fun f ((x!0 Int)) Int\n    (f!12 (k!9 x!0)))\n)\n",
	"qfuzz_auf_node_creation_order.smt2":            "sat\n(model \n  (define-fun b () Int\n    (- 1))\n  (define-fun a () Int\n    (- 1))\n  (define-fun k!1 ((x!0 Int)) Int\n    (let ((a!1 (ite (<= 0 x!0) (ite (<= 3 x!0) (ite (<= 4 x!0) 4 3) 0) (- 1))))\n      (ite (<= (- 1) x!0) a!1 (- 2))))\n  (define-fun g!3 ((x!0 Int) (x!1 Int)) Int\n    (ite (and (= x!0 0) (= x!1 2)) 4\n      0))\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (g!3 (k!1 x!0) x!1))\n  (define-fun p ((x!0 Int)) Bool\n    true)\n  (define-fun f ((x!0 Int)) Int\n    (ite (= x!0 (- 1)) 0\n      5))\n)\n",
	"qfuzz_cheap_eq_after_instance.smt2":            "sat\n(model \n  (define-fun b () Int\n    (- 40386))\n  (define-fun a () Int\n    (- 23352))\n  (define-fun p!472 ((x!0 Int)) Bool\n    (ite (= x!0 6531) true\n    (ite (= x!0 0) true\n      false)))\n  (define-fun k!468 ((x!0 Int)) Int\n    (ite (= x!0 (- 23352)) (- 23352)\n    (ite (= x!0 6531) 6531\n    (ite (= x!0 0) 0\n      2))))\n  (define-fun k!470 ((x!0 Int)) Int\n    (let ((a!1 (ite (<= 25667 x!0)\n                    (ite (<= 25668 x!0) (ite (<= 25669 x!0) 25669 25668) 25667)\n                    25226)))\n    (let ((a!2 (ite (<= 25224 x!0)\n                    (ite (<= 25225 x!0) (ite (<= 25226 x!0) a!1 25225) 25224)\n                    24763)))\n    (let ((a!3 (ite (<= 21873 x!0)\n                    (ite (<= 21874 x!0) (ite (<= 24763 x!0) a!2 21874) 21873)\n                    21872)))\n    (let ((a!4 (ite (<= 21305 x!0)\n                    (ite (<= 21306 x!0) (ite (<= 21872 x!0) a!3 21306) 21305)\n                    16913)))\n    (let ((a!5 (ite (<= 16910 x!0)\n                    (ite (<= 16911 x!0) (ite (<= 16913 x!0) a!4 16911) 16910)\n                    15752)))\n    (let ((a!6 (ite (<= 15234 x!0)\n                    (ite (<= 15751 x!0) (ite (<= 15752 x!0) a!5 15751) 15234)\n                    15233)))\n    (let ((a!7 (ite (<= 15231 x!0)\n                    (ite (<= 15232 x!0) (ite (<= 15233 x!0) a!6 15232) 15231)\n                    13972)))\n    (let ((a!8 (ite (<= 12680 x!0)\n                    (ite (<= 13209 x!0) (ite (<= 13972 x!0) a!7 13209) 12680)\n                    10660)))\n    (let ((a!9 (ite (<= 10658 x!0)\n                    (ite (<= 10659 x!0) (ite (<= 10660 x!0) a!8 10659) 10658)\n                    10657)))\n    (let ((a!10 (ite (<= 10655 x!0)\n                     (ite (<= 10656 x!0) (ite (<= 10657 x!0) a!9 10656) 10655)\n                     10654)))\n    (let ((a!11 (ite (<= 10652 x!0)\n                     (ite (<= 10653 x!0) (ite (<= 10654 x!0) a!10 10653) 10652)\n                     10651)))\n      (ite (<= 1 x!0)\n           (ite (<= 2439 x!0) (ite (<= 10651 x!0) a!11 2439) 1)\n           (- 23353))))))))))))))\n  (define-fun f!473 ((x!0 Int)) Int\n    (ite (= x!0 2) 17033\n    (ite (= x!0 (- 40386)) (- 23355)\n    (ite (= x!0 4) (- 12389)\n      0))))\n  (define-fun g!471 ((x!0 Int) (x!1 Int)) Int\n    (ite (and (= x!0 2439) (= x!1 1)) 2439\n    (ite (and (= x!0 10651) (= x!1 1)) 10651\n    (ite (and (= x!0 (- 23353)) (= x!1 1)) (- 7115)\n    (ite (and (= x!0 15231) (= x!1 1)) 15231\n    (ite (and (= x!0 15232) (= x!1 1)) 15232\n    (ite (and (= x!0 12680) (= x!1 1)) 12680\n    (ite (and (= x!0 15233) (= x!1 1)) 15233\n    (ite (and (= x!0 24763) (= x!1 1)) 24763\n    (ite (and (= x!0 15234) (= x!1 1)) 15234\n    (ite (and (= x!0 10652) (= x!1 1)) 10652\n    (ite (and (= x!0 10653) (= x!1 1)) 10653\n    (ite (and (= x!0 10654) (= x!1 1)) 10654\n    (ite (and (= x!0 10655) (= x!1 1)) 10655\n    (ite (and (= x!0 21872) (= x!1 1)) 21872\n    (ite (and (= x!0 10656) (= x!1 1)) 10656\n    (ite (and (= x!0 10657) (= x!1 1)) 10657\n    (ite (and (= x!0 10658) (= x!1 1)) 10658\n    (ite (and (= x!0 10659) (= x!1 1)) 10659\n    (ite (and (= x!0 21873) (= x!1 1)) 21873\n    (ite (and (= x!0 21874) (= x!1 1)) 21874\n    (ite (and (= x!0 10660) (= x!1 1)) 10660\n    (ite (and (= x!0 13209) (= x!1 1)) 13209\n    (ite (and (= x!0 16911) (= x!1 1)) 16911\n    (ite (and (= x!0 16913) (= x!1 1)) 16913\n    (ite (and (= x!0 16910) (= x!1 1)) 16910\n    (ite (and (= x!0 15752) (= x!1 1)) 15752\n    (ite (and (= x!0 13972) (= x!1 1)) 13972\n    (ite (and (= x!0 25667) (= x!1 1)) 25667\n    (ite (and (= x!0 21306) (= x!1 1)) 21306\n    (ite (and (= x!0 21305) (= x!1 1)) 21305\n    (ite (and (= x!0 25668) (= x!1 1)) 25668\n    (ite (and (= x!0 25669) (= x!1 1)) 25669\n    (ite (and (= x!0 25226) (= x!1 1)) 25226\n    (ite (and (= x!0 25225) (= x!1 1)) 25225\n    (ite (and (= x!0 25224) (= x!1 1)) 25224\n    (ite (and (= x!0 15751) (= x!1 1)) 15751\n      6531)))))))))))))))))))))))))))))))))))))\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (g!471 (k!470 x!0) x!1))\n  (define-fun k!469 ((x!0 Int)) Int\n    (ite (= x!0 (- 40386)) (- 40386)\n    (ite (= x!0 23355) 23355\n    (ite (= x!0 4) 4\n    (ite (= x!0 7115) 7115\n      2)))))\n  (define-fun f ((x!0 Int)) Int\n    (f!473 (k!469 x!0)))\n  (define-fun p ((x!0 Int)) Bool\n    (p!472 (k!468 x!0)))\n)\n",
	"qfuzz_k_diseq_restart_relevancy.smt2":          "sat\n(model \n  (define-fun b () Int\n    0)\n  (define-fun a () Int\n    38)\n  (define-fun k!0 () Int\n    2)\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (ite (and (= x!0 3) (= x!1 1)) 37\n      3))\n  (define-fun p ((x!0 Int)) Bool\n    (ite (= x!0 2) true\n      false))\n  (define-fun f ((x!0 Int)) Int\n    (ite (= x!0 0) 1\n    (ite (= x!0 2) 2\n      38)))\n)\n",
	"qfuzz_hint_candidates_last.smt2":               "sat\n(model \n  (define-fun b () Int\n    1142)\n  (define-fun a () Int\n    1424)\n  (define-fun k!17 ((x!0 Int)) Int\n    (ite (= x!0 5) 5\n    (ite (= x!0 1424) 1424\n    (ite (= x!0 0) 0\n      2))))\n  (define-fun g!18 ((x!0 Int) (x!1 Int)) Int\n    (ite (and (= x!0 0) (= x!1 2)) 1142\n    (ite (and (= x!0 1424) (= x!1 0)) 861\n    (ite (and (= x!0 2) (= x!1 1424)) 5\n    (ite (and (= x!0 5) (= x!1 6)) 2\n    (ite (and (= x!0 0) (= x!1 1424)) (- 2)\n    (ite (and (= x!0 5) (= x!1 535)) 1144\n      0)))))))\n  (define-fun k!16 ((x!0 Int)) Int\n    (ite (= x!0 8) 8\n    (ite (= x!0 535) 535\n    (ite (= x!0 1424) 1424\n    (ite (= x!0 0) 0\n    (ite (= x!0 6) 6\n      2))))))\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (g!18 (k!17 x!0) (k!16 x!1)))\n  (define-fun f!19 ((x!0 Int)) Int\n    (ite (= x!0 1424) 8\n    (ite (= x!0 2) 535\n      6)))\n  (define-fun p ((x!0 Int)) Bool\n    (ite (= x!0 1) false\n      true))\n  (define-fun f ((x!0 Int)) Int\n    (f!19 (k!16 x!0)))\n)\n",
	"qfuzz_analyzer_ng_decls.smt2":                  "sat\n(model \n  (define-fun b () Int\n    (- 8856))\n  (define-fun a () Int\n    (- 1237))\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (ite (and (= x!0 (- 8856)) (= x!1 (- 1237))) 0\n      1))\n  (define-fun f ((x!0 Int)) Int\n    (ite (= x!0 (- 1237)) (- 2436)\n    (ite (= x!0 (- 8817)) 3\n      (- 1))))\n  (define-fun p ((x!0 Int)) Bool\n    (ite (= x!0 (- 2437)) true\n      false))\n)\n",
	"qfuzz_cached_generation_reinit.smt2":           "sat\n(model \n  (define-fun b () Int\n    (- 8365))\n  (define-fun a () Int\n    (- 8364))\n  (define-fun g!23 ((x!0 Int) (x!1 Int)) Int\n    (ite (and (= x!0 2) (= x!1 1)) (- 8815)\n      0))\n  (define-fun k!20 ((x!0 Int)) Int\n    (ite (= x!0 1) 1\n    (ite (= x!0 0) 0\n    (ite (= x!0 451) 451\n      (- 8364)))))\n  (define-fun f!24 ((x!0 Int)) Int\n    (ite (= x!0 1) 1\n      (- 8366)))\n  (define-fun k!18 ((x!0 Int)) Int\n    (ite (<= (- 8364) x!0)\n         (ite (<= (- 8363) x!0) (ite (<= 1 x!0) 1 (- 8363)) (- 8364))\n         (- 8365)))\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (g!23 x!0 (k!18 x!1)))\n  (define-fun p ((x!0 Int)) Bool\n    true)\n  (define-fun f ((x!0 Int)) Int\n    (f!24 (k!20 x!0)))\n)\n",
	"qfuzz_reregister_keeps_cached_interp.smt2":     "unsat\n",
	"qfuzz_simplify_clauses_binary_only.smt2":       "sat\n(model \n  (define-fun b () Int\n    1239)\n  (define-fun a () Int\n    3)\n  (define-fun g!15 ((x!0 Int) (x!1 Int)) Int\n    (ite (and (= x!0 2) (= x!1 0)) 1\n    (ite (and (= x!0 1) (= x!1 3)) 6\n      0)))\n  (define-fun k!14 ((x!0 Int)) Int\n    (ite (= x!0 0) 0\n      3))\n  (define-fun g ((x!0 Int) (x!1 Int)) Int\n    (g!15 x!0 (k!14 x!1)))\n  (define-fun f ((x!0 Int)) Int\n    3)\n)\n",

	"factory_usort_completion_order.smt2":          "sat\n(model \n  ;; universe for U:\n  ;;   U!val!3 U!val!1 U!val!0 U!val!2 U!val!4 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun U!val!3 () U)\n  (declare-fun U!val!1 () U)\n  (declare-fun U!val!0 () U)\n  (declare-fun U!val!2 () U)\n  (declare-fun U!val!4 () U)\n  ;; cardinality constraint:\n  (forall ((x U))\n          (or (= x U!val!3)\n              (= x U!val!1)\n              (= x U!val!0)\n              (= x U!val!2)\n              (= x U!val!4)))\n  ;; -----------\n  (define-fun b () U\n    U!val!1)\n  (define-fun a () U\n    U!val!0)\n  (define-fun c () U\n    U!val!2)\n  (define-fun d () U\n    U!val!3)\n  (define-fun e () U\n    U!val!4)\n  (define-fun z () U\n    U!val!0)\n  (define-fun g ((x!0 U) (x!1 U)) Bool\n    (ite (and (= x!0 U!val!2) (= x!1 U!val!3)) true\n      true))\n  (define-fun f ((x!0 U)) U\n    (ite (= x!0 U!val!0) U!val!1\n    (ite (= x!0 U!val!1) U!val!2\n      U!val!1)))\n)\n((z U!val!0)\n ((f e) U!val!1)\n ((f z) U!val!1)\n ((g e a) true)\n ((g z z) true))\nU!val!1\nU!val!2\n",
	"factory_usort_quantified_universe.smt2":       "sat\n(model \n  ;; universe for U:\n  ;;   U!val!1 U!val!0 U!val!2 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun U!val!1 () U)\n  (declare-fun U!val!0 () U)\n  (declare-fun U!val!2 () U)\n  ;; cardinality constraint:\n  (forall ((x U)) (or (= x U!val!1) (= x U!val!0) (= x U!val!2)))\n  ;; -----------\n  ;; universe for V:\n  ;;   V!val!4 V!val!1 V!val!0 V!val!2 V!val!3 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun V!val!4 () V)\n  (declare-fun V!val!1 () V)\n  (declare-fun V!val!0 () V)\n  (declare-fun V!val!2 () V)\n  (declare-fun V!val!3 () V)\n  ;; cardinality constraint:\n  (forall ((x V))\n          (or (= x V!val!4)\n              (= x V!val!1)\n              (= x V!val!0)\n              (= x V!val!2)\n              (= x V!val!3)))\n  ;; -----------\n  (define-fun v2 () V\n    V!val!1)\n  (define-fun b () U\n    U!val!1)\n  (define-fun a () U\n    U!val!0)\n  (define-fun c () U\n    U!val!2)\n  (define-fun v3 () V\n    V!val!2)\n  (define-fun v1 () V\n    V!val!0)\n  (define-fun h ((x!0 U)) V\n    (ite (= x!0 U!val!1) V!val!4\n      V!val!3))\n)\n(((k v1) U!val!1)\n ((k v2) U!val!1)\n ((h c) V!val!3)\n ((k (h c)) U!val!1))\n",
	"factory_array_nested_completion.smt2":         "sat\n(model \n  (define-fun A () (Array Int (Array Int Int))\n    (_ as-array k!7))\n  (define-fun D () (Array Int Int)\n    (_ as-array k!3))\n  (define-fun i () Int\n    15)\n  (define-fun E () (Array Int Bool)\n    (_ as-array k!9))\n  (define-fun B () (Array Int (Array Int Int))\n    (_ as-array k!8))\n  (define-fun j () Int\n    10)\n  (define-fun F () (Array Bool Bool)\n    (_ as-array k!11))\n  (define-fun C () (Array Int Int)\n    (_ as-array k!4))\n  (define-fun k!7 ((x!0 Int)) (Array Int Int)\n    (ite (= x!0 20) (_ as-array k!1)\n    (ite (= x!0 1) (_ as-array k!2)\n      (_ as-array k!5))))\n  (define-fun k!11 ((x!0 Bool)) Bool\n    (ite (= x!0 false) false\n      false))\n  (define-fun k!4 ((x!0 Int)) Int\n    (ite (= x!0 12) 16\n    (ite (= x!0 15) 14\n      17)))\n  (define-fun k!1 ((x!0 Int)) Int\n    (ite (= x!0 4) 6\n      7))\n  (define-fun k!9 ((x!0 Int)) Bool\n    (ite (= x!0 21) true\n      false))\n  (define-fun k!6 ((x!0 Int)) Int\n    (ite (= x!0 5) 19\n      19))\n  (define-fun k!3 ((x!0 Int)) Int\n    (ite (= x!0 12) 11\n    (ite (= x!0 10) 9\n      13)))\n  (define-fun k!12 ((x!0 Bool)) Bool\n    (ite (= x!0 false) true\n      true))\n  (define-fun k!0 ((x!0 Int)) Int\n    (ite (= x!0 4) 0\n      5))\n  (define-fun k!8 ((x!0 Int)) (Array Int Int)\n    (ite (= x!0 20) (_ as-array k!0)\n      (_ as-array k!6)))\n  (define-fun k!5 ((x!0 Int)) Int\n    (ite (= x!0 5) 18\n      18))\n  (define-fun k!2 ((x!0 Int)) Int\n    (ite (= x!0 2) 3\n      8))\n  (define-fun k!10 ((x!0 Int)) Bool\n    (ite (= x!0 21) false\n      false))\n)\n((A (store (store ((as const (Array Int (Array Int Int))) (_ as-array k!5))\n              1\n              (_ as-array k!2))\n       20\n       (_ as-array k!1)))\n (B (store ((as const (Array Int (Array Int Int))) (_ as-array k!6))\n       20\n       (_ as-array k!0)))\n (C (store (store ((as const (Array Int Int)) 17) 15 14) 12 16))\n (D (store (store ((as const (Array Int Int)) 13) 10 9) 12 11))\n (E (store ((as const (Array Int Bool)) false) 21 true))\n (F ((as const (Array Bool Bool)) false))\n ((select B 7) ((as const (Array Int Int)) 19))\n ((select (select B 1) 1) 19))\n",
	"factory_array_usort_completion.smt2":          "sat\n(model \n  ;; universe for U:\n  ;;   U!val!7 U!val!3 U!val!1 U!val!2 U!val!6 U!val!5 U!val!0 U!val!4 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun U!val!7 () U)\n  (declare-fun U!val!3 () U)\n  (declare-fun U!val!1 () U)\n  (declare-fun U!val!2 () U)\n  (declare-fun U!val!6 () U)\n  (declare-fun U!val!5 () U)\n  (declare-fun U!val!0 () U)\n  (declare-fun U!val!4 () U)\n  ;; cardinality constraint:\n  (forall ((x U))\n          (or (= x U!val!7)\n              (= x U!val!3)\n              (= x U!val!1)\n              (= x U!val!2)\n              (= x U!val!6)\n              (= x U!val!5)\n              (= x U!val!0)\n              (= x U!val!4)))\n  ;; -----------\n  (define-fun b () (Array U U)\n    (_ as-array k!1))\n  (define-fun a () (Array U U)\n    (_ as-array k!0))\n  (define-fun y () U\n    U!val!1)\n  (define-fun x () U\n    U!val!0)\n  (define-fun c () (Array U (Array U U))\n    (_ as-array k!4))\n  (define-fun d () (Array Int (Array Bool U))\n    ((as const (Array Int (Array Bool U))) ((as const (Array Bool U)) U!val!0)))\n  (define-fun k!2 ((x!0 U)) U\n    (ite (= x!0 U!val!5) U!val!7\n      U!val!7))\n  (define-fun k!3 ((x!0 U)) U\n    (ite (= x!0 U!val!5) U!val!6\n      U!val!6))\n  (define-fun k!0 ((x!0 U)) U\n    (ite (= x!0 U!val!0) U!val!1\n    (ite (= x!0 U!val!2) U!val!3\n      U!val!1)))\n  (define-fun k!4 ((x!0 U)) (Array U U)\n    (ite (= x!0 U!val!0) (_ as-array k!3)\n    (ite (= x!0 U!val!1) (_ as-array k!2)\n      (_ as-array k!3))))\n  (define-fun k!1 ((x!0 U)) U\n    (ite (= x!0 U!val!2) U!val!4\n      U!val!4))\n)\n((a (store ((as const (Array U U)) U!val!1) U!val!2 U!val!3))\n (b ((as const (Array U U)) U!val!4))\n (c (store ((as const (Array U (Array U U))) (_ as-array k!3))\n       U!val!1\n       (_ as-array k!2)))\n (d ((as const (Array Int (Array Bool U))) ((as const (Array Bool U)) U!val!0)))\n ((select d 5) ((as const (Array Bool U)) U!val!0))\n ((select (select d 5) true) U!val!0)\n ((select (select c x) x) U!val!6))\nU!val!7\nU!val!0\n",
	"factory_datatype_completion_order.smt2":       "sat\n(model \n  (define-fun w () T\n    t0)\n  (define-fun p () T\n    (t2 (t1 2) (t1 1)))\n  (define-fun q () T\n    (t3 false (t1 0)))\n  (define-fun v () T\n    (t1 3))\n  (define-fun n () L\n    (cons 5 nil))\n  (define-fun o () L\n    (cons 6 (cons 5 nil)))\n  (define-fun m () L\n    (cons 4 nil))\n  (define-fun t0 () T\n    t0)\n  (define-fun nil () L\n    nil)\n  (define-fun u () T\n    t0)\n  (define-fun tl ((x!0 L)) L\n    nil)\n  (define-fun is-t2 ((x!0 T)) Bool\n    false)\n  (define-fun t3 ((x!0 Bool) (x!1 T)) T\n    t0)\n  (define-fun s ((x!0 T)) T\n    t0)\n  (define-fun is-t1 ((x!0 T)) Bool\n    false)\n  (define-fun is-t3 ((x!0 T)) Bool\n    false)\n  (define-fun cons ((x!0 Int) (x!1 L)) L\n    nil)\n  (define-fun is-nil ((x!0 L)) Bool\n    false)\n  (define-fun t1 ((x!0 Int)) T\n    t0)\n  (define-fun t2 ((x!0 T) (x!1 T)) T\n    t0)\n  (define-fun is-t0 ((x!0 T)) Bool\n    false)\n  (define-fun is-cons ((x!0 L)) Bool\n    false)\n  (define-fun hd ((x!0 L)) Int\n    0)\n  (define-fun b ((x!0 T)) Bool\n    false)\n  (define-fun l ((x!0 T)) T\n    t0)\n  (define-fun x ((x!0 T)) Int\n    0)\n  (define-fun r ((x!0 T)) T\n    t0)\n)\n((u t0)\n ((l p) (t1 2))\n ((r p) (t1 1))\n ((s q) (t1 0))\n ((x w) 0)\n ((tl m) nil)\n ((hd n) 5)\n ((l (l u)) t0))\n",
	"factory_datatype_mutual_completion.smt2":      "sat\n(model \n  (define-fun b () Tree\n    (leaf 1))\n  (define-fun a () Tree\n    (leaf 0))\n  (define-fun c () Tree\n    (leaf 2))\n  (define-fun d () Forest\n    (fcons (leaf 2) fnil))\n  (define-fun e () Forest\n    (fcons (leaf 3) fnil))\n  (define-fun f ((x!0 Tree)) C\n    (ite (= x!0 (leaf 0)) red\n    (ite (= x!0 (leaf 1)) green\n      red)))\n  (define-fun g ((x!0 C)) Tree\n    (ite (= x!0 red) (leaf 0)\n      (leaf 0)))\n)\n(((f c) red)\n ((g blue) (leaf 0))\n ((g green) (leaf 0))\n ((head d) (leaf 2))\n ((rest e) fnil))\n(leaf 0)\n",
	"factory_datatype_enum_completion.smt2":        "sat\n(model \n  (define-fun c2 () Color\n    Green)\n  (define-fun c3 () Color\n    Blue)\n  (define-fun n1 () Nat\n    Z)\n  (define-fun n2 () Nat\n    (S Z))\n  (define-fun c1 () Color\n    Red)\n  (define-fun n3 () Nat\n    (S (S (S Z))))\n  (define-fun f ((x!0 Color)) P\n    (ite (= x!0 Red) (mkP Green 0 false)\n      (mkP Green 0 false)))\n  (define-fun g ((x!0 Nat)) Nat\n    (ite (= x!0 Z) (let ((a!1 (S (S (S (S Z)))))) (S a!1))\n      (let ((a!1 (S (S (S (S Z))))))\n        (S a!1))))\n)\n(((f c3) (mkP Green 0 false))\n ((g n3) (let ((a!1 (S (S (S (S Z))))))\n  (S a!1)))\n ((pred n1) (pred Z))\n ((pred Z) (pred Z))\n ((fst (f Yellow)) Green))\n(mkP Green 0 false)\n(let ((a!1 (S (S (S (S Z))))))\n  (S a!1))\n",
	"factory_completion_scoped_decls.smt2":         "sat\n(model \n  ;; universe for B:\n  ;;   B!val!0 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun B!val!0 () B)\n  ;; cardinality constraint:\n  (forall ((x B)) (= x B!val!0))\n  ;; -----------\n  ;; universe for A:\n  ;;   A!val!0 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun A!val!0 () A)\n  ;; cardinality constraint:\n  (forall ((x A)) (= x A!val!0))\n  ;; -----------\n  (define-fun b1 () B\n    B!val!0)\n  (define-fun k () Int\n    0)\n  (define-fun a1 () A\n    A!val!0)\n  (define-fun h ((x!0 B)) Int\n    (ite (= x!0 B!val!0) 0\n      0))\n  (define-fun f ((x!0 Int)) Int\n    (ite (= x!0 3) (- 1)\n      (- 1)))\n  (define-fun f ((x!0 Bool)) Bool\n    false)\n  (define-fun g ((x!0 A)) A\n    A!val!0)\n)\nsat\n(model \n  ;; universe for A:\n  ;;   A!val!0 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun A!val!0 () A)\n  ;; cardinality constraint:\n  (forall ((x A)) (= x A!val!0))\n  ;; -----------\n  (define-fun k () Int\n    0)\n  (define-fun p1 () Int\n    0)\n  (define-fun p2 () Real\n    0.0)\n  (define-fun p4 () (Array Int Int)\n    ((as const (Array Int Int)) 0))\n  (define-fun p3 () Bool\n    false)\n  (define-fun p5 () (_ BitVec 4)\n    #x0)\n  (define-fun p6 () A\n    A!val!0)\n  (define-fun f ((x!0 Int)) Int\n    (ite (= x!0 0) 4\n      4))\n  (define-fun g ((x!0 A)) A\n    A!val!0)\n  (define-fun q2 ((x!0 Real)) Real\n    0.0)\n  (define-fun q3 ((x!0 A) (x!1 A)) Bool\n    false)\n  (define-fun q4 ((x!0 (_ BitVec 3))) (Array Int Bool)\n    ((as const (Array Int Bool)) false))\n  (define-fun q1 ((x!0 Int) (x!1 Int)) Int\n    0)\n)\n(((q1 1 2) 0)\n ((q4 #b001) ((as const (Array Int Bool)) false))\n (p4 ((as const (Array Int Int)) 0))\n (p6 A!val!0)\n ((g p6) A!val!0))\n",
	"factory_completion_define_sort_universe.smt2": "sat\n(model \n  ;; universe for V:\n  ;;   V!val!0 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun V!val!0 () V)\n  ;; cardinality constraint:\n  (forall ((x V)) (= x V!val!0))\n  ;; -----------\n  ;; universe for U:\n  ;;   U!val!0 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun U!val!0 () U)\n  ;; cardinality constraint:\n  (forall ((x U)) (= x U!val!0))\n  ;; -----------\n  ;; universe for Int:\n  ;;   Int \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun Int () Int)\n  ;; cardinality constraint:\n  (forall ((x Int)) (= x Int))\n  ;; -----------\n  ;; universe for W:\n  ;;   W!val!0 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun W!val!0 () W)\n  ;; cardinality constraint:\n  (forall ((x W)) (= x W!val!0))\n  ;; -----------\n  (define-fun x () Int\n    3)\n  (define-fun y () W\n    W!val!0)\n)\n",
	"factory_usort_quantified_nine.smt2":           "sat\n(model \n  ;; universe for U:\n  ;;   U!val!7 U!val!3 U!val!1 U!val!2 U!val!6 U!val!5 U!val!11 U!val!10 U!val!0 U!val!4 U!val!8 U!val!9 \n  ;; -----------\n  ;; definitions for universe elements:\n  (declare-fun U!val!7 () U)\n  (declare-fun U!val!3 () U)\n  (declare-fun U!val!1 () U)\n  (declare-fun U!val!2 () U)\n  (declare-fun U!val!6 () U)\n  (declare-fun U!val!5 () U)\n  (declare-fun U!val!11 () U)\n  (declare-fun U!val!10 () U)\n  (declare-fun U!val!0 () U)\n  (declare-fun U!val!4 () U)\n  (declare-fun U!val!8 () U)\n  (declare-fun U!val!9 () U)\n  ;; cardinality constraint:\n  (forall ((x U))\n          (or (= x U!val!7)\n              (= x U!val!3)\n              (= x U!val!1)\n              (= x U!val!2)\n              (= x U!val!6)\n              (= x U!val!5)\n              (= x U!val!11)\n              (= x U!val!10)\n              (= x U!val!0)\n              (= x U!val!4)\n              (= x U!val!8)\n              (= x U!val!9)))\n  ;; -----------\n  (define-fun i () U\n    U!val!8)\n  (define-fun f () U\n    U!val!5)\n  (define-fun b () U\n    U!val!1)\n  (define-fun a () U\n    U!val!0)\n  (define-fun d () U\n    U!val!3)\n  (define-fun g () U\n    U!val!6)\n  (define-fun elem!0 () U\n    U!val!9)\n  (define-fun h () U\n    U!val!7)\n  (define-fun c () U\n    U!val!2)\n  (define-fun e () U\n    U!val!4)\n  (define-fun m!10 ((x!0 U)) U\n    (ite (= x!0 U!val!10) U!val!11\n      U!val!10))\n  (define-fun k!9 ((x!0 U)) U\n    (ite (= x!0 U!val!10) U!val!10\n      U!val!9))\n  (define-fun m ((x!0 U)) U\n    (m!10 (k!9 x!0)))\n  (define-fun n ((x!0 U) (x!1 U)) U\n    (m x!1))\n)\n(((m a) U!val!10)\n ((n b c) U!val!10)\n ((m (m d)) U!val!11))\n",
	"datalog_query_sequence_negation.smt2":         "sat\ntrue\nsat\n(or (and (= (:var 0) #x4) (= (:var 1) #x1))\n    (and (= (:var 0) #x7) (= (:var 1) #x7))\n    (and (= (:var 0) #x4) (= (:var 1) #x4)))\n",
	"datalog_query_sequence_no_print.smt2":         "sat\nsat\n(or (and (= (:var 0) #x4) (= (:var 1) #x1))\n    (and (= (:var 0) #x7) (= (:var 1) #x7))\n    (and (= (:var 0) #x4) (= (:var 1) #x4)))\n",
	"datalog_query_sequence_three.smt2":            "sat\ntrue\nsat\n(or (= (:var 0) #x1) (= (:var 0) #x5) (= (:var 0) #x2) (= (:var 0) #x3))\nsat\n(or (and (= (:var 0) #x4) (= (:var 1) #x1))\n    (and (= (:var 0) #x7) (= (:var 1) #x7))\n    (and (= (:var 0) #x4) (= (:var 1) #x4)))\n",
	"datalog_query_sequence_repeat.smt2":           "sat\nsat\ntrue\nsat\n(or (and (= (:var 0) #x4) (= (:var 1) #x1))\n    (and (= (:var 0) #x7) (= (:var 1) #x7))\n    (and (= (:var 0) #x4) (= (:var 1) #x4)))\nsat\n(or (= (:var 0) #x1) (= (:var 0) #x5) (= (:var 0) #x2) (= (:var 0) #x3))\n",
	"array_model_entry_order.smt2":                 "sat\n(model \n  (define-fun A () (Array Int Real)\n    (_ as-array k!2))\n  (define-fun a () Bool\n    true)\n  (define-fun y () Int\n    2)\n  (define-fun x () Int\n    2)\n  (define-fun A2 () (Array Int Real)\n    (_ as-array k!0))\n  (define-fun r () Real\n    0.0)\n  (define-fun k!0 ((x!0 Int)) Real\n    1.0)\n  (define-fun k!1 ((x!0 Int)) Real\n    (ite (= x!0 2) 6.0\n      1.0))\n  (define-fun k!2 ((x!0 Int)) Real\n    (ite (= x!0 2) 6.0\n    (ite (= x!0 4) (/ 1.0 3.0)\n      1.0)))\n)\nsat\n",
	"final_check_propagate_model.smt2":             "sat\n(model \n  (define-fun A () (Array Int Real)\n    (_ as-array k!0))\n  (define-fun s () Real\n    (- 2.0))\n  (define-fun b () Bool\n    true)\n  (define-fun a () Bool\n    true)\n  (define-fun y () Int\n    (- 1))\n  (define-fun x () Int\n    (- 1))\n  (define-fun r () Real\n    0.0)\n  (define-fun k!0 ((x!0 Int)) Real\n    (ite (= x!0 3) 7.0\n    (ite (= x!0 (- 1)) 3.0\n    (ite (= x!0 1) 2.0\n    (ite (= x!0 (- 2)) 2.0\n      1.0)))))\n  (define-fun k!1 ((x!0 Int)) Real\n    (ite (= x!0 1) 2.0\n    (ite (= x!0 3) 7.0\n    (ite (= x!0 (- 1)) 3.0\n    (ite (= x!0 (- 2)) 2.0\n      1.0)))))\n  (define-fun k!2 ((x!0 Int)) Real\n    (ite (= x!0 (- 1)) 3.0\n    (ite (= x!0 3) 7.0\n    (ite (= x!0 1) 2.0\n    (ite (= x!0 (- 2)) 2.0\n      1.0)))))\n  (define-fun g ((x!0 Real)) Real\n    (ite (= x!0 (- 2.0)) 2.0\n    (ite (= x!0 (- 1.0)) (- (/ 2.0 3.0))\n      2.0)))\n)\nsat\nsat\n",
	"final_check_propagate_bounds.smt2":            "sat\n(model \n  (define-fun A () (Array Int Real)\n    (_ as-array k!3))\n  (define-fun a () Bool\n    true)\n  (define-fun y () Int\n    3)\n  (define-fun x () Int\n    0)\n  (define-fun A2 () (Array Int Real)\n    (_ as-array k!0))\n  (define-fun r () Real\n    2.0)\n  (define-fun k!3 ((x!0 Int)) Real\n    (ite (= x!0 3) 1.0\n    (ite (= x!0 5) 1.0\n    (ite (= x!0 0) (/ 1.0 4.0)\n      0.0))))\n  (define-fun k!0 ((x!0 Int)) Real\n    0.0)\n  (define-fun k!1 ((x!0 Int)) Real\n    (ite (= x!0 0) (/ 1.0 4.0)\n      0.0))\n  (define-fun k!2 ((x!0 Int)) Real\n    (ite (= x!0 5) 1.0\n    (ite (= x!0 0) (/ 1.0 4.0)\n      0.0)))\n  (define-fun g ((x!0 Real)) Real\n    (ite (= x!0 2.0) 3.0\n    (ite (= x!0 3.0) 1.0\n      3.0)))\n)\nsat\nsat\n",
	"array_store_class_upward.smt2":                "sat\n(model \n  (define-fun A () (Array Int Real)\n    (_ as-array k!1))\n  (define-fun s () Real\n    0.0)\n  (define-fun b () Bool\n    true)\n  (define-fun a () Bool\n    true)\n  (define-fun y () Int\n    1)\n  (define-fun x () Int\n    (- 3))\n  (define-fun A2 () (Array Int Real)\n    (_ as-array k!5))\n  (define-fun r () Real\n    7.0)\n  (define-fun k!3 ((x!0 Int)) Real\n    (ite (= x!0 1) 7.0\n    (ite (= x!0 0) 7721.0\n    (ite (= x!0 (- 3)) (- 2.0)\n      6.0))))\n  (define-fun k!0 ((x!0 Int)) Real\n    (ite (= x!0 2) 7.0\n    (ite (= x!0 1) 2.0\n    (ite (= x!0 0) 7721.0\n    (ite (= x!0 (- 3)) (/ 1.0 3.0)\n      6.0)))))\n  (define-fun k!4 ((x!0 Int)) Real\n    (ite (= x!0 2) 7.0\n    (ite (= x!0 1) 7722.0\n    (ite (= x!0 0) 7721.0\n      6.0))))\n  (define-fun k!1 ((x!0 Int)) Real\n    (ite (= x!0 1) 7722.0\n    (ite (= x!0 0) 7721.0\n      6.0)))\n  (define-fun k!5 ((x!0 Int)) Real\n    (ite (= x!0 2) 7.0\n    (ite (= x!0 1) 2.0\n    (ite (= x!0 0) 7721.0\n      6.0))))\n  (define-fun k!2 ((x!0 Int)) Real\n    (ite (= x!0 1) 7.0\n    (ite (= x!0 0) 7721.0\n      6.0)))\n  (define-fun g ((x!0 Real)) Real\n    (ite (= x!0 (- 4.0)) 4.0\n    (ite (= x!0 0.0) 0.0\n      4.0)))\n)\nsat\n",
	"array_model_some_value_order.smt2":            "sat\n(model \n  (define-fun A () (Array Int Real)\n    (_ as-array k!0))\n  (define-fun s () Real\n    (- 2.0))\n  (define-fun a () Bool\n    true)\n  (define-fun A2 () (Array Int Real)\n    (_ as-array k!0))\n  (define-fun r () Real\n    (- 2.0))\n  (define-fun k!0 ((x!0 Int)) Real\n    1.0)\n)\nsat\n",
	"fp_to_ubv_uf_model.smt2":                      "sat\n(model \n  (define-fun x () (_ FloatingPoint 3 5)\n    (_ +oo 3 5))\n  (define-fun fp.to_ubv ((x!0 RoundingMode) (x!1 (_ FloatingPoint 3 5))) (_ BitVec\n     4)\n    (ite (and (= x!0 roundNearestTiesToEven) (= x!1 (_ +oo 3 5))) #x3\n    (ite (and (= x!0 roundTowardZero) (= x!1 (_ +oo 3 5))) #x0\n      #x3)))\n  (define-fun g ((x!0 (_ BitVec 4))) Bool\n    (ite (= x!0 #x0) true\n      true))\n)\n",
	"fp_to_ubv_sort_print.smt2":                    "sat\n(model \n  (define-fun x () (_ FloatingPoint 3 5)\n    (fp #b1 #b110 #xf))\n  (define-fun fp.to_ubv ((x!0 RoundingMode) (x!1 (_ FloatingPoint 3 5))) (_ bv 4)\n    (ite (and (= x!0 roundNearestTiesToEven) (= x!1 (fp #b1 #b110 #xf))) #x3\n      #x0))\n)\n",
	"bv_uf_ite_argument_model.smt2":                "sat\n(:reason-unknown \"\")\n(model \n  (define-fun v () (_ BitVec 4)\n    #x8)\n  (define-fun a () Bool\n    true)\n  (define-fun h ((x!0 (_ BitVec 4))) (_ BitVec 4)\n    (ite (= x!0 #x8) #x0\n    (ite (= x!0 #x0) #x1\n      #x0)))\n)\n",
	"lia_bv_ite_distinct_model.smt2":               "sat\n(:reason-unknown \"\")\n(model \n  (define-fun v () (_ BitVec 4)\n    #x0)\n  (define-fun c () Bool\n    true)\n  (define-fun u () (_ BitVec 4)\n    #x0)\n  (define-fun y () Int\n    1)\n  (define-fun x () Int\n    0)\n)\n",
	"sort_info_model_printing.smt2":                "sat\n(model \n  (define-fun z () (_ FloatingPoint 3 5)\n    (_ NaN 3 5))\n  (define-fun b () (_ BitVec 4)\n    #x0)\n  (define-fun y () Float32\n    (_ NaN 8 24))\n  (define-fun x () Float32\n    (_ NaN 8 24))\n  (define-fun ma () (Array Real Real)\n    (_ as-array k!1))\n  (define-fun fp.to_sbv ((x!0 RoundingMode) (x!1 (_ FloatingPoint 3 5))) (_ bv 3)\n    (ite (and (= x!0 roundTowardZero) (= x!1 (_ NaN 3 5))) #b011\n      #b011))\n  (define-fun k!1 ((x!0 Real)) Real\n    (ite (= x!0 1.0) 2.0\n      2.0))\n  (define-fun g ((x!0 Int)) (_ BitVec 4)\n    (ite (= x!0 2) #x0\n      #x0))\n)\n((x (_ NaN 8 24))\n (b #x0)\n (ma ((as const (Array Real Real)) 2.0))\n (((_ fp.to_sbv 3) RTZ z) #b011))\n",
	"fixedpoint_spacer_bv_state.smt2":              "unsat\nsat\nunsat\n",
	"fixedpoint_spacer_datatype_state.smt2":        "unsat\nsat\nunsat\n",
	"qfnra_nlsat_named.smt2":                       "sat\nunsat\nsat\nsat\nunsat\n",
	"unit_subsumption_named.smt2":                  "sat\nunsat\n",
	"default_named_tactic.smt2":                    "sat\nunsat\nsat\n",
	"more_tactic_factories.smt2":                   "sat\nsat\nsat\nsat\n",
	"core_new_factories.smt2":                      "sat\nsat\nsat\n",
	"fm_one_sided_mixed_integer_model.smt2":        "sat\n((x 3)\n (y (/ 1.0 2.0)))\n",
	"fm_models_and_contradiction.smt2":             "sat\n((x 3.0))\nunsat\nsat\n((x 3.0))\n",
	"fixedpoint_propositional.smt2":                "unsat\nsat\ntrue\nunsat\n",
	"fixedpoint_relation_representations.smt2":     "sat\nsat\nsat\nsat\n",
	"fixedpoint_pdr_integer.smt2":                  "sat\nunsat\n",
	"fixedpoint_pdr_background.smt2":               "sat\nunsat\n",
	"fixedpoint_pdr_untransformed_nonlinear_recursive_trace.smt2": "sat\n(and Goal\n     (not (<= (:var 5) 5))\n     (P (:var 5))\n     (= (:var 5) (+ 4 (:var 14)))\n     (not (<= 3 (:var 14)))\n     (P 3)\n     (P 1)\n     (P 0)\n     (P (:var 14))\n     (= (:var 14) 2))\n",
	"pdr_cache_mode_out_of_range.smt2": "sat\nsat\n",
	"fixedpoint_pdr_recursive_trace.smt2":          "sat\n(and (P 2) (P 1) (P 0))\nunsat\n",
	"fixedpoint_pdr_nonlinear_trace.smt2":          "sat\ntrue\n",
	"fixedpoint_pdr_initial_trace.smt2":            "sat\n(and (P 2) (P 1))\n",
	"fixedpoint_pdr_arithmetic_invariant.smt2":     "unsat\n",
	"fixedpoint_pdr_convex_both.smt2":              "unsat\n",
	"fixedpoint_pdr_convex_closure.smt2":           "unsat\n",
	"fixedpoint_pdr_convex_interior.smt2":          "unsat\n",
	"fixedpoint_pdr_missing_tail.smt2":             "unsat\n",
	"fixedpoint_pdr_linear_trace.smt2":             "sat\ntrue\n",
	"fixedpoint_pdr_variable_trace.smt2":           "sat\ntrue\n",
	"fixedpoint_pdr_repeated_disequalities.smt2":   "sat\ntrue\n",
	"fixedpoint_pdr_model_generalizer.smt2":        "sat\ntrue\n",
	"fixedpoint_spacer_core.smt2":                  "sat\nunsat\n",
	"fixedpoint_spacer_acyclic_inlining.smt2":      "sat\ntrue\n",
	"fp_spacer_arith_inv.smt2":                     "unsat\n",
	"fp_spacer_level_guard_rewrite.smt2":           "unsat\n",
	"fp_pdr_level_formula.smt2":                    "unsat\n",
	"fp_bmc_nonlinear_two_preds.smt2":              "sat\n",
	"fp_spacer_linear_inv.smt2":                    "unsat\n",
	"fp_spacer_generalizers_inv.smt2":              "unsat\n",
	"fp_spacer_flexible_trace.smt2":                "unsat\n",
	"fp_spacer_skip_propagate.smt2":                "unsat\n",
	"fp_spacer_mincut_inv.smt2":                    "unsat\n",
	"fp_spacer_mutual_inv.smt2":                    "unsat\n",
	"fixedpoint_spacer_nonlinear_inlining.smt2":    "sat\ntrue\n",
	"fixedpoint_spacer_inliner_resolution.smt2":    "sat\ntrue\nunsat\n",
	"fixedpoint_spacer_unfold_rules.smt2":          "sat\n",
	"fixedpoint_spacer_coalesce_unfold.smt2":       "sat\n",
	"fixedpoint_spacer_slice_columns.smt2":         "sat\n",
	"fp_spacer_array_instantiation.smt2":           "sat\n",
	"fp_spacer_array_blast.smt2":                   "sat\n",
	"fp_spacer_bit_blast.smt2":                     "sat\n",
	"fp_spacer_scale.smt2":                         "sat\n",
	"fp_spacer_magic.smt2":                         "sat\n",
	"fp_spacer_karr.smt2":                          "unsat\n",
	"fixedpoint_spacer_recursive_trace.smt2":       "sat\n(and (P 1) (P 0))\nunsat\n",
	"horn_tactic_finite.smt2":                      "unsat\nsat\nunsat\nunsat\nsat\nunsat\nsat\nunsat\nsat\nunsat\nsat\n",
	"horn_solver_finite.smt2":                      "unsat\nsat\n",
	"fixedpoint_finite_relations.smt2":             "sat\n(and (= (:var 0) true) (= (:var 1) false))\nsat\n(= (:var 0) #b10)\nsat\nsat\n(= (:var 0) #b01)\nsat\n(= (:var 0) #b10)\nsat\nsat\nunsat\nsat\n(= (:var 0) #b10)\nsat\nsat\nunsat\nsat\nunsat\nsat\n(= (:var 0) false)\nsat\nunsat\n",
	"array_as_array_combined_fallback_gap.smt2":    "sat\nunsat\nsat\n",
	"default_strategy_fragments.smt2":              "unsat\nunsat\nunsat\nunsat\nunsat\nunsat\n",
	"qfnia_solver_bounded.smt2":                    "sat\n((x 2))\nunsat\nunsat\nunsat\n",
	"qfnia_cofactor_term_ite.smt2":                 "sat\n((p false)\n (x 2))\nunsat\n",
	"nlsat_direct.smt2":                            "sat\n((x (/ 1.0 2.0)))\nunsat\nsat\n",
	"nlsat_shuffle.smt2":                           "sat\n",
	"nlsat_inline.smt2":                            "sat\n((x 1.0)\n (y 1.0))\n",
	"qfnra_nlsat.smt2":                             "unsat\nsat\nunsat\nsat\nsat\nsat\nunsat\nsat\n",
	"qfufnra_to_int.smt2":                          "sat\nunsat\n",
	"qfufnra_integer_division.smt2":                "sat\nunsat\n",
	"qfufnra_inverse_trig.smt2":                    "unknown\nunknown\nunknown\n",
	"qfufnra_forward_trig.smt2":                    "sat\nunsat\n",
	"utvpi_mixed_sum_model.smt2":                   "sat\n",
	"nla2bv_bounded_scopes.smt2":                   "sat\n((x 7))\nunsat\nsat\n((x 7))\n",
	"nla2bv_under_unknown.smt2":                    "unknown\nsat\n(((= (* x x) 4) true))\n",
	"nla2bv_real_models.smt2":                      "sat\n(((= (* x x) 2.0) true))\nunknown\nsat\n(((= (* x x) 2.0) true))\n",
	"nla2bv_root_parameters.smt2":                  "sat\n(((= (* x x) 3.0) true))\n",
	"fd_weighted_pb.smt2":                          "sat\n((p true) (q true) (r false))\nunsat\nsat\n",
	"fd_unbounded_unknown.smt2":                    "unknown\n",
	"fd_wide_offset_model.smt2":                    "sat\n((x 36893488147419103233))\n",
	"fd_mixed_scopes_models.smt2":                  "sat\n((n 2) (colour green) (p true) (q true) (r false))\nunsat\n(too-small)\nsat\n((n 2) (colour green))\nsat\nunsat\nsat\n",
	"dt2bv_models_scopes.smt2":                     "sat\n((x green))\nunsat\n(chosen clash)\nsat\n((x green))\nsat\n((x amber))\n",
	"der_tactic.smt2":                              "unsat\n",
	"distribute_forall_tactic.smt2":                "unsat\nunsat\n",
	"ufbv_macro_tactics.smt2":                      "unsat\nunsat\n",
	"nnf_tactics.smt2":                             "unsat\nunsat\n",
	"ufbv_tactic.smt2":                             "unsat\n",
	"ufbv_solver.smt2":                             "unsat\n",
	"bv_quantified_strategy.smt2":                  "unsat\nunsat\n",
	"bv_quantified_mbqi.smt2":                      "unsat\n",
	"fpa_canonical_model_scopes.smt2":              "sat\n(((= (fp.to_ieee_bv x) #b1011001) true)\n ((fp.isNormal x) true)\n ((= rm RNA) true))\nunsat\nsat\n(((fp.isZero x) true)\n ((fp.isNegative x) true))\nsat\n(((fp.isNaN x) true)\n ((= rm RNA) true))\n",
	"fpa2bv_tactic.smt2":                           "sat\n",
	"qffp_solver_models_scopes.smt2":               "sat\n(((fp.isNaN x) true))\nunsat\nsat\nsat\n",
	"qffpbv_tactic.smt2":                           "sat\nsat\n",
	"qffp_default.smt2":                            "sat\n",
	"qffplra_solver.smt2":                          "sat\nsat\n",
	"qffplra_default.smt2":                         "sat\n",
	"nra_default_portfolio.smt2":                   "sat\nsat\nunsat\n",
	"quant_lra_lia_solver.smt2":                    "sat\nunsat\nsat\nunsat\nsat\nunsat\n",
	"qfnra_boolean.smt2":                           "sat\n",
	"user_universe_factory_scopes.smt2":            "sat\n(((distinct a b c) true)\n ((= (f a) b) true)\n ((= (f b) c) true)\n ((= (f c) a) true))\nunsat\nsat\n(((distinct a b c) true)\n ((= (f a) b) true))\n",
	"bv_smul_noovfl_fold.smt2":                     "false\ntrue\ntrue\nfalse\nfalse\nfalse\nfalse\nfalse\ntrue\ntrue\ntrue\nfalse\n",
	"bv_native_operator_models.smt2":               "sat\n((a #xa)\n ((bvadd a b c) #xe)\n ((bvsub a b) #x7)\n ((bvmul a b c) #xe)\n ((bvudiv a b) #x3)\n ((bvurem a b) #x1)\n ((bvsdiv a b) #xe)\n ((bvsrem a b) #x0)\n ((bvsmod a b) #x0)\n ((bvshl a b) #x0)\n ((bvlshr a b) #x1)\n ((bvashr a b) #xf)\n ((ext_rotate_left a b) #x5)\n ((ext_rotate_right a b) #x5)\n ((bvumul_noovfl a b) false)\n ((bvsmul_noovfl a b) true)\n ((bvsmul_noudfl a b) false)\n ((bvredor a) #b1)\n ((bvredand a) #b0))\nunsat\nsat\nunsat\nsat\n",
	"bv_blast_temporaries_model_values.smt2":       "sat\n(model \n  (define-fun v () (_ BitVec 4)\n    #xd)\n  (define-fun c () Bool\n    true)\n  (define-fun a () Bool\n    true)\n  (define-fun u () (_ BitVec 4)\n    #xc)\n  (define-fun x () Int\n    1)\n  (define-fun z () Int\n    0)\n  (define-fun y () Int\n    4)\n)\nsat\n",
	"bv_blast_temporaries_smod_order.smt2":         "sat\n(model \n  (define-fun z () Int\n    4)\n  (define-fun v () (_ BitVec 4)\n    #x0)\n  (define-fun y () Int\n    0)\n  (define-fun u () (_ BitVec 4)\n    #xf)\n  (define-fun x () Int\n    0)\n  (define-fun f ((x!0 Int)) Int\n    (ite (= x!0 0) 0\n      0))\n  (define-fun h ((x!0 (_ BitVec 4))) (_ BitVec 4)\n    (ite (= x!0 #x3) #x0\n      #x0))\n)\nsat\nsat\n",
	"bv_internalize_arg_bits_lifetime.smt2":        "sat\n(model \n  (define-fun v () (_ BitVec 4)\n    #x0)\n  (define-fun b () Bool\n    false)\n  (define-fun u () (_ BitVec 4)\n    #x0)\n  (define-fun y () Int\n    2)\n  (define-fun x () Int\n    0)\n  (define-fun f ((x!0 Int)) Int\n    (ite (= x!0 2) 1\n      1))\n)\nunsat\nsat\n",
	"bv_conflict_restore_relevancy.smt2":           "sat\n(model \n  (define-fun v () (_ BitVec 4)\n    #x1)\n  (define-fun u () (_ BitVec 4)\n    #x2)\n  (define-fun y () Int\n    (- 5))\n  (define-fun f ((x!0 Int)) Int\n    (ite (= x!0 3) 9\n      9))\n  (define-fun h ((x!0 (_ BitVec 4))) (_ BitVec 4)\n    (ite (= x!0 #x1) #x5\n      #x5))\n)\nsat\nsat\n",
	"bv_atom_arg_bits_release_order.smt2":          "sat\n(model \n  (define-fun z () Int\n    (- 1))\n  (define-fun c () Bool\n    false)\n  (define-fun y () Int\n    (- 2))\n  (define-fun u () (_ BitVec 4)\n    #x8)\n  (define-fun v () (_ BitVec 4)\n    #xa)\n  (define-fun f ((x!0 Int)) Int\n    (ite (= x!0 (- 1)) (- 8)\n      (- 8)))\n  (define-fun h ((x!0 (_ BitVec 4))) (_ BitVec 4)\n    (ite (= x!0 #x2) #x3\n      #x3))\n)\nsat\n",
	"bv_integer_conversion_scopes.smt2":            "sat\n(((= b #xf) true)\n ((= (bv2int b) 15) true)\n ((= (bv2int (bvnot b)) 0) true))\nunsat\nsat\nunsat\nsat\n",
	"bv_signed_function_model.smt2":                "sat\n(((f #x7) true)\n ((f #x5) false)\n ((= (mkbv p (not q) true false) #x7) true))\nunsat\nsat\n",
	"bv_fixed_cache_scopes.smt2":                   "sat\n(((= x #x9) true)\n ((= y #x9) true)\n ((= x y) true))\nunsat\nsat\nsat\n(((= x #x9) true)\n ((= y #xa) true)\n ((distinct x y) true)\n ((distinct (f x) (f y)) true))\nsat\n",
	"bv_private_propagation_scopes.smt2":           "sat\n((b0 true)\n (b1 true)\n (b2 true)\n (b3 true)\n (b4 true)\n ((= x #xf) true)\n ((= y #xf) true))\nunsat\nsat\nsat\n((b0 false)\n (b1 false)\n (b2 false)\n (b3 false)\n (b4 false)\n ((= x #x0) true)\n ((= y #x0) true))\nsat\n",
	"bv_bit_occurrences_scopes.smt2":               "sat\n(((= ((_ extract 0 0) x) #b1) true)\n ((= ((_ extract 2 2) x) #b1) true)\n ((= ((_ extract 3 3) x) (bvnot ((_ extract 1 1) x))) true))\nsat\n(((= x #x7) true)\n ((= y #x8) true))\nsat\n(((= x #xd) true)\n ((= y #x2) true))\nunsat\nsat\n",
	"basic_infinite_arithmetic.smt2":               "sat\n(((>= i 0) true)\n ((<= i 2) true)\n ((> r 0) true)\n ((< r (/ 1.0 3.0)) true)\n ((distinct (f r) (f (/ 1.0 2.0))) true))\nunsat\n(real_conflict)\nsat\nunsat\n(integer_conflict)\nsat\nsat\n(((= (* r r) (/ 1.0 16.0)) true))\nsat\n",
	"reset_assertions_default.smt2":                "success\nsuccess\nsuccess\nsuccess\nsuccess\nsuccess\nsuccess\nsuccess\nsat\nsuccess\nsuccess\nsat\n((x 3))\n",
	"reset_assertions_global.smt2":                 "sat\n((x 7)\n (y 5)\n ((twice x) 14))\n((x 7)\n (y 5)\n ((twice x) 14))\n((x 7))\nsat\n((x 0)\n (y 0)\n ((twice x) 0))\nsat\n((x 3)\n (y 4)\n ((twice x) 6))\nunsat\n(contradiction)\n(contradiction)\nsat\n((x 0)\n (y 0)\n ((twice x) 0))\n",
	"reset_session.smt2":                           "success\nsuccess\nsuccess\nsuccess\nsuccess\nsuccess\nsuccess\nsuccess\nsat\nsuccess\nsuccess\nsuccess\nsuccess\nsat\n(((> x 4) true))\nsuccess\nsuccess\nunsat\n(bound impossible)\nsuccess\nsat\nsuccess\nsuccess\nsuccess\nsat\nsuccess\nsuccess\nsuccess\nsat\n((answer 1))\n",
	"difference_shortcut_cores_real.smt2":          "sat\nsat\nunsat\n(full chain3 strict_close)\nsat\nunsat\n(weak_close near chain0 chain3)\nsat\n",
	"difference_shortcut_cores_int.smt2":           "sat\nsat\nunsat\n(full chain3 strict_close)\nsat\nunsat\n(weak_close near chain0 chain3)\nsat\n",
	"mbqi_trace_parameter_updates.smt2":            "sat\nsat\nsat\n",
	"mbqi_boolean_skolem_budget.smt2":              "unsat\n",
	"disabled_arithmetic_numeral_models.smt2":      "sat\n((p true))\nunknown\n(((f 3.0) (not (= 3.0 Real!val!1)))\n ((f 4.0) (not (= 4.0 Real!val!1))))\nunsat\nunknown\n(((f 3.0) (not (= 3.0 Real!val!1)))\n ((f 4.0) (not (= 4.0 Real!val!1))))\nsat\n((p true))\n",
	"integer_fractional_candidate.smt2":            "unknown\n((x 0)\n (y 0))\nunknown\n((x (- 1))\n (y (- 1)))\nsat\n((x 1)\n (y 1))\n",
	"real_interval_epsilon.smt2":                   "sat\n((x (/ 1.0 2.0)))\nsat\n((x (/ 1.0 4.0)))\nunsat\nsat\n((x (/ 1.0 4.0)))\nsat\n((x (/ 1.0 2.0)))\n",
	"incomplete_theory_candidate_model.smt2":       "unknown\n(((f a) true)\n ((f b) false)\n ((f 1.0) false))\nunsat\nunknown\n(((f a) true)\n ((f b) false)\n ((f 1.0) false))\n",
	"global_option_success_updates.smt2":           "success\nsuccess\nsuccess\nsuccess\nsuccess\nsat\nsuccess\nsat\n",
	"qfs_legacy_string_free_models.smt2":           "sat\n(((= s \"\") false))\nsat\n(((str.len s) 3))\nunsat\nsat\n((s \"abc\"))\nsat\n(((= s \"\") false))\n",
	"generic_string_z3str3_free_models.smt2":       "sat\n(((= s \"\") false))\nsat\n(((str.len s) 3))\nunsat\nsat\n((s \"abc\"))\nsat\n(((= s \"\") false))\n",
	"generic_string_auto_free_models.smt2":         "sat\n(((= s \"\") false))\nsat\n(((str.len s) 3))\nunsat\nsat\n((s \"abc\"))\nsat\n(((= s \"\") false))\n",
	"generic_auto_nonstring_sequence.smt2":         "sat\n(((= x (seq.unit 7)) true))\nunsat\nsat\n(((seq.len x) 1))\n",
	"seq_prefix_substr_variable_length.smt2":       "sat\n(:reason-unknown \"unknown\")\nsat\nsat\n",
	"seq_extract_constant_position_bounds.smt2":    "\"\"\n\"\"\n\"\"\n(str.substr \"abc\" 1 x)\n(str.substr \"abc\" 1 5000000000)\n\"bc\"\n\"bc\"\n\"b\"\n(seq.unit c)\n(seq.extract (seq.++ (seq.unit c) s) 1 1)\n(as seq.empty (Seq Int))\n",
	"seq_contains_symbolic_unit.smt2":              "sat\n",
	"seq_contains_variable_width.smt2":             "sat\n",
	"seq_itos_equality.smt2":                       "sat\nunsat\nunsat\nsat\n",
	"seq_contains_literal_overlap.smt2":            "sat\n",
	"seq_contains_extract_past_end.smt2":           "sat\nsat\n(((str.prefixof \"a\" t) true))\n",
	"seq_negative_symbolic_mixed.smt2":             "sat\n",
	"seq_binary_eq_negative_length_offset.smt2":    "sat\n",
	"seq_negative_contains_canonize_scopes.smt2":   "unknown\nunsat\nsat\n(((not (str.contains x \"a\")) true))\nunsat\nsat\n(((= x \"7\") true))\nunknown\n",
	"queue_factory_fallback_scopes.smt2":           "sat\n(((or a b) true)\n (c true))\nunsat\nsat\nsat\n((b true)\n (c true))\nunsat\nsat\n",
	"queue_parameter_lifetime_scopes.smt2":         "sat\n(((or a b) true)\n (c true))\nunsat\nsat\nsat\n((b true)\n (c true))\nunsat\nsat\n",
	"theory_aware_case_split_scopes.smt2":          "sat\n(((or a b) true)\n (c true))\nunsat\nsat\nsat\n((b true)\n (c true))\nunsat\nsat\n",
	"relevance_fifo_case_split_scopes.smt2":        "sat\n(((or a b) true)\n (c true))\nunsat\nsat\nsat\n((b true)\n (c true))\nunsat\nsat\n",
	"basic_activity_case_split_scopes.smt2":        "sat\n(((or a b) true)\n (c true))\nunsat\nsat\nsat\n((b true)\n (c true))\nunsat\nsat\n",
	"delayed_activity_case_split_scopes.smt2":      "sat\n(((or a b) true)\n (c true))\nunsat\nsat\nsat\n((b true)\n (c true))\nunsat\nsat\n",
	"cached_activity_case_split_scopes.smt2":       "sat\n(((or a b) true)\n (c true))\nunsat\nsat\nsat\n((b true)\n (c true))\nunsat\nsat\n",
	"relevance_goal_case_split_scopes.smt2":        "sat\n(((or a b) true)\n (c true))\nunsat\nsat\nsat\n((b true)\n (c true))\nunsat\nsat\n",
	"relevance_activity_case_split_scopes.smt2":    "sat\n(((or a b) true)\n (c true))\nunsat\nsat\nsat\n((b true)\n (c true))\nunsat\nsat\n",
	"quant_seq_symbolic_int_prefix.smt2":           "sat\n(((= x (str.++ (int.to.str n) \"a\")) true))\nunsat\nsat\n(((= x \"7a\") true))\nsat\n",
	"quant_seq_shared_boolean_scopes.smt2":         "unsat\nsat\n(((= x z) true) ((= x y) false) ((= (f x) (f z)) true) ((= (f x) (f y)) false))\nunsat\n",
	"quant_seq_explanation_scopes.smt2":            "unsat\n(associative_words)\nunsat\nsat\n",
	"quant_seq_unit_disequality_scopes.smt2":       "unsat\n(head words tail)\nsat\nsat\nunsat\n",
	"quant_seq_residual_evidence_scopes.smt2":      "unsat\n(tails words prefixes)\nsat\nunsat\nsat\n",
	"datatype_boolean_fields_scopes.smt2":          "sat\nsat\n((p true) ((field x) true) (((_ is box) x) true))\nunsat\nsat\nsat\n((p false) ((field x) false) (((_ is box) x) true))\nunsat\n",
	"parametric_datatype_scopes.smt2":              "unsat\nsat\n",
	"parametric_sort_definitions.smt2":             "unsat\nsat\n",
	"datatype_metadata_merge_scopes.smt2":          "sat\n((((_ is right) x) true) (((_ is right) y) true) ((= x y) true))\nunsat\n(rejected_survivor)\nsat\nsat\n(((not ((_ is left) x)) true) ((not ((_ is middle) y)) true))\nunsat\n(rejected_constructor)\nsat\nsat\n(((= u v) true) ((= (rf x) u) true) ((= (rf y) v) true))\nsat\n",
	"unsat_core_reverse_trail.smt2":                "unsat\n(c)\nsat\n((a true) (b true) (c false))\nunsat\n(blocked)\nsat\nunsat\n(h)\nsat\n((e true) (h false) ((= x y) true))\nunsat\n(blocked_eq)\nsat\n",
	"closest_theory_variables.smt2":                "unsat\n(close_chain)\nsat\n(((= x0 x3) true) ((< (f x2) (f x4)) true))\nsat\n(((f x0) 7) ((f x3) 7) ((f x4) 8))\nunsat\n(bad_bound)\nsat\nsat\n",
	"pb_native_watches_scopes.smt2":                "sat\n((b true))\nsat\n((b true) (d true) (e true))\nunsat\n(rejected_watch)\nsat\nsat\nunsat\n(rejected_complement)\nsat\n(((and a b) true) ((xor c d) true))\nunsat\n(rejected_proxy)\nsat\nsat\n((W true) (e true))\nsat\n",
	"pb_strengthening_scopes.smt2":                 "unsat\n(cut_A cut_B)\nsat\nsat\n((x true) (u true) (A true) (B false))\nunsat\n(rejected_cut)\nsat\nsat\n((A true) (B false))\nsat\n",
	"pb_compilation_pigeonhole_scopes.smt2":        "unsat\nsat\n",
	"php43_max_conflicts_repeated_assuming.smt2":   "unknown\nunknown\nunknown\nunknown\nunknown\nunknown\nunknown\nunknown\nunknown\nunknown\nunknown\nunknown\n(:reason-unknown \"max-conflicts-reached\")\nunknown\nunsat\nunsat\nunsat\nunsat\nunsat\nunknown\n",
	"pb_simplex_scopes.smt2":                       "unsat\n(pair_xy pair_yz pair_xz cap_one)\nsat\nunsat\n(below_two at_least_three)\nsat\nsat\n((x true) (y true) (z false) (Parent true) (Nested true))\nsat\n",
	"datatype_cycle_scopes.smt2":                   "unsat\n(x_edge y_edge z_edge)\nsat\n(((= (left x) (right x)) true) ((= (left (left x)) leaf) true))\nunsat\nsat\nsat\n",
	"datatype_constructor_conflict_cores.smt2":     "sat\n((((_ is left) x) true) ((= (lf x) u) true))\nunsat\n(left_fact not_left)\nsat\nunsat\n(left_fact right_fact)\nsat\n",
	"datatype_incremental_recognizers.smt2":        "sat\n((((_ is aa) x) false) ((= x y) true))\nsat\n((((_ is cc) x) true) (((_ is bb) y) false))\nunsat\nsat\nsat\n",
	"datatype_argument_lazy_scopes.smt2":           "sat\n((((_ is z) x) true) (((_ is s) y) true))\nsat\n((((_ is z) x) false) (((_ is s) y) true))\nunsat\nsat\nsat\n",
	"core_validation_scopes.smt2":                  "unsat\n((not p) (not q))\nsat\nunsat\n(blocked)\nsat\nsat\n",
	"recursive_mutual_boolean_model.smt2":          "sat\n(((even 0) true) ((even 5) false) ((odd 5) true) ((choose true 7) 7) ((choose false 7) (- 7)) (zero 0))\nunsat\nsat\n",
	"recursive_mutual_safe_get_value.smt2":         "sat\n(((choose true 7) 7) ((choose false 7) (- 7)) (zero 0) ((identity true) true) ((identity false) false))\nunsat\nsat\n",
	"recursive_mutual_and_arguments.smt2":          "sat\n(((even 0) 1) ((even 5) 0) ((odd 5) 1) ((choose true 7) 7) ((choose false 7) (- 7)) (zero 0))\nunsat\nsat\n",
	"recursive_sum_model_scopes.smt2":              "sat\n(((sum 0) 0) ((sum 3) 6) ((sum 5) 15))\nunsat\nsat\n(((sum 6) 21))\n",
	"lazy_multipattern_scopes.smt2":                "unsat\nsat\n(((p c) true))\nunsat\nsat\n",
	"mbqi_restart_cores_models_scopes.smt2":        "unsat\n(blocked_true)\nsat\n(((p true) true) ((p false) true))\nunsat\n(blocked_false)\nsat\n(((p true) true) ((p false) true))\n",
	"check_base_conflict_repeated.smt2":            "unsat\nunsat\n()\nsat\nunsat\n(p)\nsat\n",
	"setup_check_tactic_model_scopes.smt2":         "sat\n((x 7))\nunsat\nsat\n((x 7))\n",
	"quantifier_theory_roundtrip.smt2":             "sat\n(((p true) true) ((p false) true) ((select a 0) 7))\nunsat\nsat\n(((p true) true) ((p false) true) ((select a 0) 7))\n",
	"asserted_substitution_scopes.smt2":            "sat\n((x 7))\nunsat\nsat\n((x 7))\nsat\n((x 8))\n",
	"assertion_conflict_prefix_scopes.smt2":        "unsat\nunsat\nunsat\nsat\n",
	"asserted_driver_inconsistency_scopes.smt2":    "unsat\nsat\nunsat\nsat\n",
	"asserted_driver_quantifier_scopes.smt2":       "sat\nunsat\nsat\n",
	"quant_seq_boundary_equality_core.smt2":        "unsat\n(same words)\n",
	"quant_seq_boundary_length_core.smt2":          "unsat\n(length words)\n",
	"quant_seq_unit_character_core.smt2":           "unsat\n(character different)\n",
	"quant_seq_empty_backjump.smt2":                "unsat\n",
	"quant_seq_regex_backjump.smt2":                "unsat\n",
	"quant_seq_bounded_regex_backjump.smt2":        "unsat\n",
	"quant_auflia_core.smt2":                       "unsat\n(axiom negative)\nunsat\n(axiom negative)\nunsat\n(axiom negative)\n",
	"quant_ufnia_core.smt2":                        "unsat\n(axiom negative)\nunsat\n(axiom negative)\nunsat\n(axiom negative)\n",
	"quant_ufnia_models_scopes.smt2":               "sat\n(((>= x 9) true))\nsat\n(((>= x 9) true))\nunsat\nsat\n(((>= x 9) true))\n",
	"quant_uflra_proof.smt2":                       "unsat\nunsat\n",
	"quant_uflra_models_scopes.smt2":               "sat\n(((>= x 3) true))\nsat\n(((>= x 3) true))\nunsat\nsat\n(((>= x 3) true))\n",
	"quant_auflia_models_scopes.smt2":              "sat\n(((>= x 3) true))\nsat\n(((>= x 3) true))\nunsat\nsat\n(((>= x 3) true))\n",
	"quant_auflira_models_scopes.smt2":             "sat\n(((>= x 3) true) ((= i 4) true))\nsat\n(((>= x 3) true) ((= i 4) true))\nunsat\nsat\n(((>= x 3) true) ((= i 4) true))\n",
	"quant_aufnira_models_scopes.smt2":             "sat\n(((>= x 9) true))\nsat\n(((>= x 9) true))\nunsat\nsat\n(((>= x 9) true))\n",
	"qfufbv_ackr_proof_refusal.smt2":               "unknown\n(:reason-unknown \"qfufbv_ackr does not support proof production\")\nsat\n",
	"qfufbv_ackr_core_refusal.smt2":                "unknown\n(:reason-unknown \"qfufbv_ackr does not support unsat core production\")\nsat\n",
	"qfufbv_ackr_smt_fallback.smt2":                "sat\n((x 1))\n",
	"qfufbv_ackr_smt_eager.smt2":                   "sat\n(((bvult x y) true) ((bvult (f x) (f y)) true))\nunsat\nsat\n(((bvult x y) true) ((bvult (f x) (f y)) true))\n",
	"qfufbv_ackr_smt_lazy.smt2":                    "sat\n(((bvult x y) true) ((bvult (f x) (f y)) true))\nunsat\nsat\n(((bvult x y) true) ((bvult (f x) (f y)) true))\n",
	"qfufbv_ackr_sat_eager.smt2":                   "sat\n(((bvult x y) true) ((bvult (f x) (f y)) true))\nunsat\nsat\n(((bvult x y) true) ((bvult (f x) (f y)) true))\n",
	"qfufbv_ackr_sat_lazy.smt2":                    "sat\n(((bvult x y) true) ((bvult (f x) (f y)) true))\nunsat\nsat\n(((bvult x y) true) ((bvult (f x) (f y)) true))\n",
	"qfufbv_ackr_incsat_eager.smt2":                "sat\n(((bvult x y) true) ((bvult (f x) (f y)) true))\nunsat\nsat\n(((bvult x y) true) ((bvult (f x) (f y)) true))\n",
	"qfufbv_ackr_incsat_lazy.smt2":                 "sat\n(((bvult x y) true) ((bvult (f x) (f y)) true))\nunsat\nsat\n(((bvult x y) true) ((bvult (f x) (f y)) true))\n",
	"qfufbv_solver_assumptions.smt2":               "unsat\n(p)\nsat\n((p false))\nunsat\nsat\n((p false))\n",
	"qfufbv_core.smt2":                             "unsat\n(impossible)\n",
	"qfufbv_limits_recovery.smt2":                  "unknown\n(:reason-unknown \"max. steps exceeded\")\nsat\n(((bvult x y) true)\n ((bvult (f x) (f y)) true))\n",
	"qfufbv_proof.smt2":                            "unsat\n",
	"qfufbv_reduce_models_scopes.smt2":             "sat\n(((bvult x y) true)\n ((bvult (f #x1 x) (f #x1 y)) true))\nunsat\nsat\n(((bvult x y) true)\n ((bvult (f #x1 x) (f #x1 y)) true))\n",
	"qfufbv_sat_models_scopes.smt2":                "sat\n(((= (bvmul x y) #x6) true)\n ((bvult x y) true)\n ((= (f #x0) #x1) true))\nunsat\nsat\n(((= (bvmul x y) #x6) true)\n ((bvult x y) true)\n ((= (f #x0) #x1) true))\n",
	"qfufbv_smt_models_scopes.smt2":                "sat\n(((bvult x y) true)\n ((bvult (f x) (f y)) true))\nunsat\nsat\n(((bvult x y) true)\n ((bvult (f x) (f y)) true))\n",
	"qfufbv_solver_core.smt2":                      "unsat\n(impossible)\n",
	"qfufbv_solver_proof.smt2":                     "unsat\n",
	"qfufbv_solver_reduce_models_scopes.smt2":      "sat\n(((bvult x y) true)\n ((bvult (f #x1 x) (f #x1 y)) true))\nunsat\nsat\n(((bvult x y) true)\n ((bvult (f #x1 x) (f #x1 y)) true))\n",
	"qfufbv_solver_sat_models_scopes.smt2":         "sat\n(((= (bvmul x y) #x6) true)\n ((bvult x y) true)\n ((= (f #x0) #x1) true))\nunsat\nsat\n(((= (bvmul x y) #x6) true)\n ((bvult x y) true)\n ((= (f #x0) #x1) true))\n",
	"qfufbv_solver_smt_models_scopes.smt2":         "sat\n(((bvult x y) true)\n ((bvult (f x) (f y)) true))\nunsat\nsat\n(((bvult x y) true)\n ((bvult (f x) (f y)) true))\n",
	"bv_bound_core_refusal.smt2":                   "unknown\n(:reason-unknown \"bv-bound-chk does not support unsat core production\")\nunsat\n(yes no)\n",
	"bv_bound_proof_refusal.smt2":                  "unknown\n(:reason-unknown \"bv-bound-chk does not support proof production\")\nunsat\n",
	"bv_bound_models_scopes.smt2":                  "sat\n(((= x #x02) true))\nunsat\nsat\n(((= x #x02) true))\n",
	"bv_bound_inconsistent.smt2":                   "unsat\n",
	"card2bv_models_scopes.smt2":                   "sat\n((((_ at-most 2) p q r s v) true)\n (((_ at-least 2) p q r s v) true))\nunsat\nsat\n((((_ at-most 2) p q r s v) true)\n (((_ at-least 2) p q r s v) true))\n",
	"card2bv_core.smt2":                            "unsat\n(limit)\n",
	"card2bv_weighted_models.smt2":                 "sat\n((((_ pbeq 3 1 2 3) p q r) true))\nunsat\nsat\n((((_ pbeq 3 1 2 3) p q r) true))\n",
	"reduce_args_common_ground_model.smt2":         "sat\n(((f a x) true)\n ((f a y) false)\n ((distinct x y) true))\n",
	"reduce_args_core_refusal.smt2":                "unknown\n(:reason-unknown \"reduce-args does not support unsat core production\")\nunsat\n(yes no)\n",
	"reduce_args_mixed_sort_model.smt2":            "sat\n(((f 1 p x) #xa)\n ((f 2 q y) #xb))\n",
	"reduce_args_nested_model.smt2":                "sat\n(((f (g #x1) x) true)\n ((f (g #x1) y) false)\n ((distinct x y) true))\n",
	"reduce_args_offset_model.smt2":                "sat\n(((f (bvadd #x1 x) y) true)\n ((f (bvadd #x2 x) z) false))\n",
	"reduce_args_proof_refusal.smt2":               "unknown\n(:reason-unknown \"reduce-args does not support proof production\")\nunsat\n",
	"reduce_args_values_models_scopes.smt2":        "sat\n(((f #x0 x) #x11)\n ((f #x1 y) #x22))\nunsat\nsat\n(((f #x0 x) #x11)\n ((f #x1 y) #x22))\n",
	"qfaufbv_core.smt2":                            "unsat\n(impossible)\n",
	"qfaufbv_extensional_models.smt2":              "sat\n(((distinct a b) true)\n ((= (select a #b00) (select b #b00)) true))\n",
	"qfaufbv_limits_recovery.smt2":                 "unknown\n(:reason-unknown \"max. steps exceeded\")\nsat\n(((= (bvmul (select a i) (select a i)) #x9) true))\n",
	"qfaufbv_models_scopes.smt2":                   "sat\n(((= (select a i) #x23) true)\n ((= (select a j) #x45) true)\n ((bvult (f i) (f j)) true)\n ((bvult i j) true))\nunsat\nsat\n(((= (select a i) #x23) true)\n ((= (select a j) #x45) true)\n ((bvult (f i) (f j)) true))\n",
	"qfaufbv_proof.smt2":                           "unsat\n",
	"qfaufbv_solver_core.smt2":                     "unsat\n(impossible)\n",
	"qfaufbv_solver_extensional_models.smt2":       "sat\n(((distinct a b) true)\n ((= (select a #b00) (select b #b00)) true))\n",
	"qfaufbv_solver_models_scopes.smt2":            "sat\n(((= (select a i) #x23) true)\n ((= (select a j) #x45) true)\n ((bvult (f i) (f j)) true)\n ((bvult i j) true))\nunsat\nsat\n(((= (select a i) #x23) true)\n ((= (select a j) #x45) true)\n ((bvult (f i) (f j)) true))\n",
	"qfaufbv_solver_proof.smt2":                    "unsat\n",
	"qfaufbv_store_sort_models.smt2":               "sat\n(((= (select b i) #x01) true)\n ((= (select b j) #x02) true)\n ((bvult i j) true))\n",
	"qfbv_limits_recovery.smt2":                    "unknown\n(:reason-unknown \"max. steps exceeded\")\nsat\n(((= (bvmul x y) #x6) true)\n ((bvult x y) true))\n",
	"qfbv_core.smt2":                               "unsat\n(impossible)\n",
	"qfbv_div0_fallback.smt2":                      "sat\n(((bvult (bvudiv x #x0) (bvudiv y #x0)) false)\n ((distinct x y) true))\n",
	"qfbv_incremental_sat_backend.smt2":            "p cnf 3 1\n1 2 3 0\nc 1 p\nc 2 q\nsat\n",
	"qfbv_equality_models.smt2":                    "sat\n(((not (= ((_ extract 1 0) x) ((_ extract 1 0) y))) true))\n",
	"qfbv_proof.smt2":                              "unsat\n",
	"qfbv_sat_models_scopes.smt2":                  "sat\n(((= (bvmul x y) #x6) true)\n ((bvult x y) true))\nunsat\nsat\n(((= (bvmul x y) #x6) true)\n ((bvult x y) true))\n",
	"qfbv_solver_core.smt2":                        "unsat\n(impossible)\n",
	"qfbv_solver_equality_models.smt2":             "sat\n(((not (= ((_ extract 1 0) x) ((_ extract 1 0) y))) true))\n",
	"qfbv_solver_proof.smt2":                       "unsat\n",
	"qfbv_solver_sat_models_scopes.smt2":           "sat\n(((= (bvmul x y) #x6) true)\n ((bvult x y) true))\nunsat\nsat\n(((= (bvmul x y) #x6) true)\n ((bvult x y) true))\n",
	"qfbv_solver_signed_model.smt2":                "sat\n(((bvsle #xf8 x) true)\n ((bvsle x #xff) true)\n ((not (= x #xff)) true))\n",
	"qfbv_uf_models.smt2":                          "sat\n(((distinct x y) true)\n ((bvult (f x) (f y)) true))\n",
	"ackermann_models_scopes.smt2":                 "sat\n((x #x1)\n (y #x2)\n ((f x) #x3)\n ((f y) #x4))\nunsat\nsat\n(((f x) #x3)\n ((f y) #x4))\n",
	"ackermann_nested_model.smt2":                  "sat\n(((g x) #x2)\n ((f (g x)) #x7)\n ((f y) #x7)\n ((= (f (g x)) (f y)) true))\n",
	"ackermann_nested_unsat.smt2":                  "unsat\n",
	"ackermann_boolean_models.smt2":                "sat\n(((f true) true)\n ((f false) false))\n",
	"ackermann_usort_models.smt2":                  "sat\n(((distinct x y) true)\n ((= (f x) y) true)\n ((= (f y) x) true))\n",
	"ackermann_limit_fallback.smt2":                "unknown\n(:reason-unknown \"incomplete\")\nsat\n(((f #x0) #x1)\n ((f #x1) #x2)\n ((f #x2) #x3))\n",
	"ackermann_proof_refusal.smt2":                 "unknown\n(:reason-unknown \"ackermannize does not support proof production\")\nunsat\n",
	"ackermann_core_refusal.smt2":                  "unknown\n(:reason-unknown \"ackermannize does not support unsat core production\")\nunsat\n(eq conflict)\n",
	"ackermann_div0_congruence.smt2":               "unsat\n",
	"bv_size_signed_models_scopes.smt2":            "sat\n((x #xff))\nunsat\nsat\n((x #xff))\n",
	"bv_size_negative_model.smt2":                  "sat\n((x #xff)\n ((bvsle #xf8 x) true)\n ((bvsle x #xff) true))\n",
	"bv_size_positive_model.smt2":                  "sat\n((x #x03))\n",
	"bv_size_singleton_model.smt2":                 "sat\n((x #xfb))\n",
	"bv_size_unsigned_unchanged.smt2":              "unknown\n(:reason-unknown \"incomplete\")\nsat\n((x #x02))\n",
	"bv_size_proof_refusal.smt2":                   "unknown\n(:reason-unknown \"bv-size-reduction does not support proof production\")\nunsat\n",
	"bv_size_core_refusal.smt2":                    "unknown\n(:reason-unknown \"bv-size-reduction does not support unsat core production\")\nunsat\n(lo hi)\n",
	"bv1_blast_models_scopes.smt2":                 "sat\n((x #xa5))\nunsat\nsat\n((x #xa5))\n",
	"bv1_blast_uf_models.smt2":                     "sat\n((x #b101)\n ((f x) #b101)\n ((= (f x) x) true))\n",
	"bv1_blast_core_route.smt2":                    "unsat\n(five conflict)\n",
	"bv1_blast_proof_route.smt2":                   "unsat\n",
	"bv1_blast_refusal_fallback.smt2":              "unknown\n(:reason-unknown \"bv1 blaster cannot be applied to goal\")\nsat\n(((= (bvadd x x) #b0110) true))\n",
	"bv1_blast_step_memory_limits.smt2":            "(error \"tactic failed: max. steps exceeded\")\n(:reason-unknown \"max. steps exceeded\")\nunknown\n(:reason-unknown \"max. memory exceeded\")\nsat\n((x #xa))\n",
	"qflia_solver_pb_sat_pipeline.smt2":            "sat\n((a 1)\n (b 0)\n (c 1)\n (d 1)\n (e 0)\n (f 1)\n (g 0)\n (h 1)\n (i 0))\nunsat\nsat\n((a 1)\n (b 0)\n (c 1)\n (d 1)\n (e 0)\n (f 1)\n (g 0)\n (h 1)\n (i 0))\n",
	"qflia_solver_unbounded_ilp.smt2":              "sat\n(((>= (+ x y) 1) true)\n ((<= (+ (* 2 x) y) 3) true)\n ((>= (+ x (* 2 y)) 0) true))\n",
	"qflia_solver_pseudo_Boolean.smt2":             "sat\n(((>= (+ (* 2 x) (* 3 y) (* 5 z)) 7) true)\n ((not (= x y)) true))\n",
	"qflia_solver_quasi_pb.smt2":                   "sat\n((x 90)\n (y 1))\n",
	"qflia_solver_bounded.smt2":                    "sat\n(((not (= x y)) true)\n ((or (>= (+ x y) 219) (<= (+ x y) 201)) true))\n",
	"qflia_solver_unbounded_disjunction.smt2":      "sat\n(((not (= x y)) true)\n ((>= (+ (* 2 x) y) 2) true))\n",
	"qflia_solver_proof_guard.smt2":                "unsat\n",
	"qflia_solver_core_guard.smt2":                 "unsat\n",
	"qflia_solver_models_scopes.smt2":              "sat\n((x 7))\nunsat\nsat\n((x 7))\n",
	"add_bounds_default_models_scopes.smt2":        "sat\n((x 1))\nunknown\n(:reason-unknown \"under-approximated goal found to be unsat\")\nsat\n((x 1))\n",
	"add_bounds_existing_bounds.smt2":              "unknown\n(:reason-unknown \"under-approximated goal found to be unsat\")\nsat\n(((and (>= x 10) (<= x 20)) true))\n",
	"add_bounds_negative_params.smt2":              "sat\n(((and (>= x (- 16)) (<= x (- 1))) true))\n",
	"add_bounds_fractional_real.smt2":              "sat\n(((and (>= x 0.5) (<= x 1.5)) true))\n",
	"add_bounds_boolean_precise.smt2":              "sat\nunsat\n",
	"add_bounds_proof_under.smt2":                  "unknown\n(:reason-unknown \"under-approximated goal found to be unsat\")\n",
	"ctx_simplify_memory_refusal.smt2":             "unknown\n(:reason-unknown \"max. memory exceeded\")\nsat\nsat\n",
	"ctx_solver_simplify.smt2":                     "sat\n",
	"ctx_simplify_forward_backward.smt2":           "sat\n",
	"ctx_simplify_ite.smt2":                        "sat\n",
	"ctx_simplify_or.smt2":                         "sat\n",
	"ctx_simplify_cache.smt2":                      "sat\n",
	"ctx_simplify_cores.smt2":                      "unsat\nunsat\n(a b)\n",
	"ctx_simplify_proofs.smt2":                     "unsat\nunsat\n",
	"ctx_simplify_limits.smt2":                     "sat\nsat\nsat\nsat\nsat\n",
	"ctx_simplify_models_scopes.smt2":              "sat\n((x 3)\n (y 4))\nunsat\nsat\n((x 3)\n (y 4))\n",
	"qfidl_solver_bv_sat_pipeline.smt2":            "sat\n((a 0)\n (b 1)\n (c 1))\nunsat\nsat\n((a 0)\n (b 1)\n (c 1))\n",
	"qfidl_solver_core_route.smt2":                 "unsat\n(lo hi)\n",
	"qfidl_solver_disequality_models_scopes.smt2":  "sat\n((x 0)\n (y 1)\n (z 2))\nunsat\nsat\n((x 0)\n (y 1)\n (z 2))\n",
	"qfidl_solver_disequality_pigeonhole.smt2":     "unsat\n",
	"qfidl_solver_proof_route.smt2":                "unsat\n",
	"qfidl_solver_smt_fallback.smt2":               "sat\n(((and (= (- x y) 37) (>= x 0) (<= x 100) (>= y 0) (<= y 100)) true))\nunsat\nsat\n(((= (- x y) 37) true))\n",
	"qfidl_bv_sat_pipeline.smt2":                   "sat\n((a 1)\n (b 0)\n (c 1)\n (d 1)\n (e 0)\n (f 1)\n (g 0)\n (h 1)\n (i 0))\nunsat\nsat\n((a 1)\n (b 0)\n (c 1)\n (d 1)\n (e 0)\n (f 1)\n (g 0)\n (h 1)\n (i 0))\n",
	"qfidl_core_route.smt2":                        "unsat\n(lo hi)\n",
	"qfidl_disequality_models_scopes.smt2":         "sat\n((x 0)\n (y 1)\n (z 2))\nunsat\nsat\n((x 0)\n (y 1)\n (z 2))\n",
	"qfidl_disequality_pigeonhole.smt2":            "unsat\n",
	"qfidl_limits_fallback.smt2":                   "unknown\n(:reason-unknown \"max. steps exceeded\")\nsat\n((x 7))\n",
	"qfidl_parameter_scopes.smt2":                  "sat\n((x 7))\n",
	"qfidl_proof_route.smt2":                       "unsat\n",
	"qfidl_smt_fallback.smt2":                      "sat\n(((and (= (- x y) 37) (>= x 0) (<= x 100) (>= y 0) (<= y 100)) true))\nunsat\nsat\n(((= (- x y) 37) true))\n",
	"sat_global_options.smt2":                      "unknown\n(:reason-unknown \"incomplete\")\nsat\n((p false)\n (q true))\nsat\n((p false)\n (q true))\np cnf 2 2\n-1 0\n1 2 0\nc 0 p\nc 1 q\nunknown\n(:reason-unknown \"incomplete\")\nsat\n((p false)\n (q true))\nsat\n((p false)\n (q true))\n",
	"sat_boolean_models_scopes.smt2":               "sat\n((p false)\n (q true)\n (r false))\nunsat\nsat\n((p false)\n (q true)\n (r false))\n",
	"sat_cores.smt2":                               "unsat\n(choice nq np)\n",
	"sat_dimacs.smt2":                              "p cnf 4 5\n-1 3 0\n-2 3 0\n-3 4 0\n3 -4 0\n1 2 -3 0\nc 0 p\nc 1 q\nc 3 r\nunknown\n(:reason-unknown \"incomplete\")\n",
	"sat_interpreted_residual.smt2":                "unknown\n(:reason-unknown \"incomplete\")\nsat\n((x 2)\n (p false))\nunsat\nsat\n((x 2)\n (p false))\n",
	"sat_limit_recovery.smt2":                      "unknown\n(:reason-unknown \"incomplete\")\nsat\n((p false)\n (q true))\n",
	"sat_pb_bv_pipeline.smt2":                      "sat\n((x 1)\n (y 1)\n (z 1)\n (w 1))\nunsat\nsat\n((x 1)\n (y 1)\n (z 1)\n (w 1))\n",
	"sat_preprocess_pipeline.smt2":                 "sat\n((p true)\n (q false)\n (r true))\n",
	"sat_unsupported_guard.smt2":                   "unknown\n(:reason-unknown \"operator (xor p q) not supported, apply simplifier before invoking translator\")\nsat\n((p true)\n (q false))\n",
	"aig_models_scopes.smt2":                       "sat\n((p true) (q false) (r false))\nunsat\nsat\n((p true) (q false) (r false))\n",
	"aig_core_modes.smt2":                          "unknown\n(:reason-unknown \"aig does not support unsat core production\")\nunsat\n(nq choice np)\n",
	"aig_proof_guard.smt2":                         "unknown\n(:reason-unknown \"aig does not support proof production\")\nunsat\n",
	"aig_memory_recovery.smt2":                     "unknown\n(:reason-unknown \"max. memory exceeded\")\nsat\n(((or p q) true))\n",
	"aig_bit_blast_pipeline.smt2":                  "sat\n((x 1) (y 1) (z 1) (w 1))\n",
	"bit_blast_division_refusal.smt2":              "unknown\n(:reason-unknown \"operator is not supported, you must simplify the goal before applying bit-blasting\")\nsat\n((x #x6) (y #x3))\n",
	"bit_blast_disabled_arithmetic.smt2":           "sat\n((x #x1) (y #x2))\n",
	"bit_blast_full_uf.smt2":                       "sat\n((x #x2) ((= (f x) #x5) true))\n",
	"bit_blast_models_scopes.smt2":                 "sat\n((x #x0d) (y #x03) ((bvudiv x y) #x04) ((bvurem x y) #x01))\nunsat\nsat\n((x #x0d) (y #x03))\n",
	"bit_blast_cores.smt2":                         "unsat\n(yvalue sum xvalue)\n",
	"bit_blast_limits.smt2":                        "unknown\n(:reason-unknown \"max. steps exceeded\")\nsat\n((x #x2))\n",
	"bit_blast_proof_quant_guard.smt2":             "unknown\n(:reason-unknown \"quantified variable blasting does not support proof generation\")\nunsat\nunsat\n",
	"bit_blast_quantified.smt2":                    "sat\n",
	"bit_blast_pb_pipeline.smt2":                   "sat\n((x 1) (y 1) (z 1) (w 1))\n",
	"max_bv_sharing_atomic_limit.smt2":             "sat\n((p true))\n",
	"max_bv_sharing_model_scopes.smt2":             "sat\n((x #x01) (y #x02) (z #x03) (w #x04))\nunsat\nsat\n((x #x01) (y #x02) (z #x03) (w #x04))\n",
	"max_bv_sharing_limit_recovery.smt2":           "(error \"tactic failed: max. steps exceeded\")\n(:reason-unknown \"max. steps exceeded\")\n(error \"tactic failed: max. steps exceeded\")\n(:reason-unknown \"max. steps exceeded\")\nsat\n((p false))\n",
	"max_bv_sharing_proofs.smt2":                   "unsat\n",
	"max_bv_sharing_cores.smt2":                    "unsat\n(zero one)\n",
	"max_bv_sharing_pb_pipeline.smt2":              "sat\n((x 1) (y 1) (z 1) (w 1))\n",
	"propagate_ineqs_model_scopes.smt2":            "sat\n((x 2.0) (y 5.0))\nunsat\nsat\n((x 2.0) (y 5.0))\n",
	"propagate_ineqs_core_fallback.smt2":           "unknown\n(:reason-unknown \"propagate-ineqs does not support unsat core production\")\nunsat\n(lo hi)\n",
	"propagate_ineqs_pb_pipeline.smt2":             "sat\n((x 7) (y 7))\n",
	"propagate_ineqs_proof_fallback.smt2":          "unknown\n(:reason-unknown \"propagate-ineqs does not support proof production\")\nunsat\n",
	"pb2bv_equal_vector_model.smt2":                "sat\n((x 1) (y 1) (z 0) (w 0))\n",
	"pb2bv_refusal_fallback.smt2":                  "unknown\n(:reason-unknown \"goal is in a fragment unsupported by pb2bv. Offending expression: x\")\nsat\n(((> x 0) true))\n",
	"pb2bv_proof_fallback.smt2":                    "unsat\n",
	"pb2bv_clauses_model_scopes.smt2":              "sat\n((x 1)\n (y 1)\n (z 1))\nunsat\nsat\n((x 1)\n (y 1)\n (z 1))\n",
	"pb2bv_cardinality_model.smt2":                 "sat\n(((= (+ x y z w v) 3) true))\n",
	"pb2bv_bitvector_model.smt2":                   "sat\n((x 1)\n (y 1)\n (z 1)\n (w 1))\n",
	"pb2bv_split_model.smt2":                       "sat\n((x 0)\n (y 0)\n (z 1)\n (w 1))\n",
	"pb2bv_nested_model.smt2":                      "sat\n((x 1)\n (y 1)\n (z 1))\n",
	"pb2bv_shifted_lia_pipeline.smt2":              "sat\n((x 2)\n (y 7))\n",
	"pb2bv_core.smt2":                              "unsat\n(total yhi ylo xlo xhi)\n",
	"bv_weighted_ite_model.smt2":                   "sat\n((a true)\n (b true)\n (c true)\n (d true))\n",
	"arith_negated_weighted_branches.smt2":         "sat\n(((and (>= (+ a (* 2 b) (* 4 c)) 6) (<= (+ a (* 2 b) (* 4 c)) 7)) true))\nunsat\nsat\n(((and (>= (+ a (* 2 b) (* 4 c)) 6) (<= (+ a (* 2 b) (* 4 c)) 7)) true))\n",
	"lia2pb_model_scopes.smt2":                     "sat\n((x 5) (y 2))\nunsat\nsat\n((x 5) (y 2))\n",
	"lia2pb_core.smt2":                             "unsat\n(total yhi ylo xlo xhi)\n",
	"lia2pb_partial.smt2":                          "unknown\n(:reason-unknown \"goal is in a fragment unsupported by lia2pb\")\nsat\n((x 3) (y 2))\n",
	"lia2pb_budget_recovery.smt2":                  "unknown\n(:reason-unknown \"lia2pb failed, number of necessary bits exceeds specified threshold (use option :lia2pb-total-bits to increase threshold)\")\nsat\n(((and (>= x 6) (<= x 7)) true))\n",
	"lia2pb_proof_fallback.smt2":                   "unsat\n",
	"lia2pb_shifted_pipeline.smt2":                 "sat\n((x 2) (y 7))\n",
	"diff_logic_non_diff_offset_term.smt2":         "unknown\n(:reason-unknown \"smt tactic failed to show goal to be sat/unsat (incomplete (theory difference-logic))\")\nsat\nsat\n",
	"diff_neq_backtrack_model.smt2":                "sat\n((x 1) (y 0))\nsat\n((x 1) (y 0))\n",
	"diff_neq_core_fallback.smt2":                  "unsat\n(lower upper)\n",
	"diff_neq_dl_pipeline_scopes.smt2":             "sat\n((x 0) (y 0) (z 1))\nunsat\nsat\n((x 0) (y 0) (z 1))\n",
	"diff_neq_parameter_recovery.smt2":             "unknown\n(:reason-unknown \"goal is not diff neq\")\nsat\n((x 0))\n",
	"diff_neq_proof_fallback.smt2":                 "unsat\n",
	"diff_neq_real_refusal.smt2":                   "unknown\n(:reason-unknown \"goal is not diff neq\")\nsat\n(((and (>= x 0) (<= x 1)) true))\n",
	"diff_neq_refusal_fallback.smt2":               "unknown\n(:reason-unknown \"goal is not diff neq\")\nsat\n((x 1))\n",
	"diff_neq_shifted_model.smt2":                  "sat\n((x (- 2)) (y 5))\n",
	"diff_neq_signed_offsets.smt2":                 "sat\n((x 0) (y 2))\n",
	"diff_neq_triangle_unsat.smt2":                 "unsat\n",
	"normalize_bounds_core.smt2":                   "unsat\n(lower upper)\n",
	"normalize_bounds_disjunction.smt2":            "sat\n((x 2))\n",
	"normalize_bounds_fix_dl_pipeline.smt2":        "sat\n((x 0) ((<= (- x y) 2) true) ((<= (- x z) 3) true) ((<= (- x w) 4) true))\nunsat\nsat\n",
	"normalize_bounds_int_model_scopes.smt2":       "sat\n(model (define-fun x () Int 7)\n)\nunsat\nsat\n((x 7))\n",
	"normalize_bounds_negative_model.smt2":         "sat\n(model (define-fun x () Int (- 3))\n)\n",
	"normalize_bounds_proof.smt2":                  "unsat\n",
	"normalize_bounds_real_default.smt2":           "sat\n((x (/ 2.0 3.0)))\n",
	"normalize_bounds_real_opt_in.smt2":            "sat\n(((and (> x (/ 1 3)) (<= x (/ 2 3))) true))\nunsat\nsat\n",
	"fix_dl_absolute_refusal.smt2":                 "sat\n((x 5) ((<= (- x y) 2) true))\n",
	"fix_dl_core.smt2":                             "unsat\n(forward backward)\n",
	"fix_dl_foreign_offset.smt2":                   "sat\n((x 0) ((p (+ 2 x)) true))\n",
	"fix_dl_model_scopes.smt2":                     "sat\n((x 0) ((<= (- x y) 2) true))\nunsat\nsat\n((x 0))\n",
	"fix_dl_parameter_recovery.smt2":               "unknown\nsat\n((x 0))\n",
	"fix_dl_proof.smt2":                            "unsat\n",
	"fix_dl_real_models.smt2":                      "sat\n((x 0.0) ((< (- x y) (/ 1 3)) true) ((<= (- x z) (- (/ 1 7))) true))\n",
	"symmetry_ranges_scopes.smt2":                  "sat\n(((distinct x y) true))\nunsat\nsat\n",
	"symmetry_function_support.smt2":               "sat\n(((distinct (f a) (f b)) true))\nunsat\nsat\n",
	"symmetry_asymmetric.smt2":                     "sat\n(((R a b) true) ((R b a) false))\n",
	"symmetry_proof_guard.smt2":                    "unsat\n",
	"qfuf_ranges_scopes.smt2":                      "sat\n(((distinct x y) true))\nunsat\nsat\n",
	"qfuf_combined_ranges_scopes.smt2":             "sat\n(((distinct x y) true))\nunsat\nsat\n",
	"qfuf_core.smt2":                               "unsat\n(different equal)\n",
	"qfuf_combined_core.smt2":                      "unsat\n(equal different)\n",
	"qfuf_proof.smt2":                              "unsat\n",
	"qfuf_parameter_recovery.smt2":                 "unknown\nsat\n(((distinct (f a) (f b)) true))\nsat\n",
	"qflra_combined_assumptions.smt2":              "sat\nsat\nunsat\nsat\nunsat\nsat\n",
	"qflra_combined_core.smt2":                     "unsat\n(positive nonpositive)\n",
	"qflra_core.smt2":                              "unsat\n(positive nonpositive)\n",
	"qflra_proof.smt2":                             "unsat\n",
	"qflra_combined_model_scopes.smt2":             "sat\n(((and (> x 0) (< x (/ 1 3)) (= y (+ x (/ 1 7)))) true))\nunsat\nsat\n",
	"qflra_model_scopes.smt2":                      "sat\n(((and (> x 0) (< x (/ 1 3)) (= y (+ x (/ 1 7)))) true))\nunsat\nsat\n",
	"qflra_parameter_overrides.smt2":               "sat\nsat\n(((and (>= (+ x y) 1) (>= (+ x (* 2 y)) 3)) true))\nsat\n",
	"qfauflia_combined_model_scopes.smt2":          "sat\n((x 2) ((= (select a y) 9) true) ((and (>= y 2) (<= y 4)) true))\nunsat\nsat\n((x 2) ((= (select a y) 9) true) ((and (>= y 2) (<= y 4)) true))\n",
	"qfauflia_combined_assumptions.smt2":           "sat\nsat\nunsat\nsat\nunsat\nsat\n",
	"qfauflia_combined_core.smt2":                  "unsat\n(zero lower)\n",
	"qfauflia_combined_proof.smt2":                 "unsat\n",
	"qfauflia_model_scopes.smt2":                   "sat\n((x 2) ((= (select a y) 9) true) ((and (>= y 2) (<= y 4)) true))\nunsat\nsat\n((x 2) ((= (select a y) 9) true) ((and (>= y 2) (<= y 4)) true))\n",
	"qfauflia_as_array_scopes.smt2":                "sat\nunsat\nsat\n",
	"qfauflia_core.smt2":                           "unsat\n(lower zero)\n",
	"qfauflia_proof.smt2":                          "unsat\n",
	"qfauflia_parameter_recovery.smt2":             "unknown\nsat\n(((and (>= x 0) (<= x 3)) true))\nsat\n(((and (>= x 0) (<= x 3)) true))\n",
	"elim_uncnstr_signed_bounds.smt2":              "sat\n(((bvsle a #x8) true) ((bvsle #x7 b) true) ((bvule c #xf) true) ((bvule #xf d) true) ((<= 4 i) true) ((>= 8 j) true))\n",
	"elim_uncnstr_constructor_singleton.smt2":      "sat\n(((f (box i)) true))\nunsat\nsat\n",
	"elim_uncnstr_uninterpreted_guard.smt2":        "unsat\n",
	"elim_uncnstr_ite_models.smt2":                 "sat\n(((= (ite c1 x y) 4) true) ((= (ite c2 z 2) 5) true) ((= (ite c3 2 w) 6) true))\n",
	"elim_uncnstr_bv_division_models.smt2":         "sat\n(((= (bvudiv a b) #x17) true) ((= (bvsdiv c d) #xfd) true) ((= (bvmul (_ bv3 128) x) (_ bv12 128)) true) ((= (bvmul #x02 y) #x06) true))\n",
	"elim_uncnstr_datatype_scopes.smt2":            "sat\nsat\n(((is-on f) true))\nsat\n",
	"elim_uncnstr_boolean.smt2":                    "sat\n(((or (not a) (= b c)) true))\n",
	"elim_uncnstr_arithmetic.smt2":                 "sat\n(((= (+ (* 2.0 x) y) 17.0) true) (i 3) ((<= j 4) true) ((>= k 8) true))\n",
	"elim_uncnstr_bitvectors.smt2":                 "sat\n(((= (bvmul #x03 x) #x0c) true) ((= ((_ extract 5 2) y) #xa) true) ((= (bvnot z) #x12) true) ((= (concat a b) #xab) true) ((= (bvor c d) #xf) true) ((bvule e #x0) true))\n",
	"elim_uncnstr_arrays.smt2":                     "sat\n(((select a true) 9) ((= (store b false v) ((as const (Array Bool Int)) 7)) true))\n",
	"elim_uncnstr_datatypes.smt2":                  "sat\n(((val b) 7) ((not (= n zero)) true))\n",
	"elim_uncnstr_core_scopes.smt2":                "sat\n(((not a) true) ((or a b) true))\nunsat\n(other negative disjunction)\nsat\n(((not a) true) ((or a b) true))\n",
	"elim_uncnstr_proofs.smt2":                     "sat\nunsat\n",
	"solve_eqs_boolean_scopes.smt2":                "sat\n((a true) (b true))\nunsat\nsat\n((a true) (b true))\n",
	"solve_eqs_real_definitions.smt2":              "sat\n((x 2.0) (y 1.0))\n",
	"solve_eqs_ite_definitions.smt2":               "sat\n(((ite c (= x 2) (= x 3)) true))\n",
	"solve_eqs_core.smt2":                          "unsat\n(positive equality negative)\n",
	"solve_eqs_cycle.smt2":                         "sat\n(((= a (f b)) true) ((= b (f a)) true))\n",
	"solve_eqs_as_array_scopes.smt2":               "sat\nunsat\nsat\n",
	"solve_eqs_proof.smt2":                         "unsat\n",
	"propagate_values_model_scopes.smt2":           "sat\n((a true) (b false) (c true))\nunsat\nsat\n((a true) (b false) (c true))\n",
	"propagate_values_core.smt2":                   "unsat\n(negative implication positive)\n",
	"propagate_values_proof.smt2":                  "unsat\n",
	"tactic_model_scopes.smt2":                     "sat\n((a true))\nunsat\nsat\n((a true))\nsat\n((a true))\n",
	"tactic_unsat_core.smt2":                       "unsat\n(positive negative)\nsat\n",
	"tactic_false_proof.smt2":                      "unsat\n((set-logic QF_UF)\n(proof\n(asserted false)))\n",
	"tactic_pretty_proof.smt2":                     "unsat\n(asserted false)\n",
	"tactic_unknown_recovery.smt2":                 "unknown\nunsat\nunsat\n",
	"tactic_failure_recovery.smt2":                 "unknown\nsat\nsat\n((a true))\n",
	"tactic_resource_limit_recovery.smt2":          "unknown\nsat\nsat\n((a true))\n",
	"array_as_array_direct_core_scopes.smt2":       "unknown\nunknown\nunknown\n",
	"model_macro_cleanup_scopes.smt2":              "sat\n((c false) ((f false) false) ((f true) false))\nsat\n((c true) ((f false) false) ((f true) true))\nsat\n((c false) ((f false) false) ((f true) false))\n",
	"model_compact_live_updates.smt2":              "sat\n(model (define-fun f ((x!0 Bool)) Bool (ite (= x!0 false) false (ite (= x!0 true) false false)))\n)\nsat\n(model (define-fun f ((x!0 Bool)) Bool false)\n)\n(((f false) false) ((f true) false))\nsat\n(model (define-fun f ((x!0 Bool)) Bool (ite (= x!0 false) false (ite (= x!0 true) false false)))\n)\n",
	"array_explicit_extensionality_scopes.smt2":    "sat\nunsat\nsat\nunsat\nsat\n",
	"array_default_store_visitation_scopes.smt2":   "sat\nsat\nunsat\nsat\n",
	"array_function_reference_signatures.smt2":     "unsat\nunsat\nunsat\nsat\n",
	"array_canonical_constructor_reads.smt2":       "sat\n(((select a i) true) ((select b j) false))\nunsat\nsat\nunsat\nunsat\nsat\n(((select a i) true) ((select b j) false))\n",
	"array_constructor_default_models.smt2":        "sat\n(((= a ((as const (Array Bool Bool)) true)) true) ((= b (store a false false)) true) ((select a true) true) ((select b false) false) ((select b true) true))\nunsat\nsat\n(((= a ((as const (Array Bool Bool)) true)) true) ((= b (store a false false)) true) ((select a true) true) ((select b false) false) ((select b true) true))\n",
	"array_store_chain_model_propagation.smt2":     "sat\n(((= b (store a true false)) true) ((= c (store b false true)) true) ((select b false) true) ((select c false) true) ((select c true) false))\nunsat\nsat\n(((= b (store a true false)) true) ((= c (store b false true)) true) ((select b false) true) ((select c false) true) ((select c true) false))\n",
	"array_cyclic_store_model_scopes.smt2":         "sat\n(((select a true) true) ((= a (store a true true)) true))\nunsat\nsat\n(((select a true) true) ((= a (store a true true)) true))\n",
	"array_weak_live_parent_scopes.smt2":           "sat\n(((= a b) true))\nunsat\nunsat\nsat\n(((= a b) true))\n",
	"array_late_default_alias_scopes.smt2":         "sat\nunsat\nsat\n",
	"array_multidimensional_read_queue.smt2":       "sat\nunsat\nsat\nunsat\nsat\n",
	"array_multidimensional_read_queue_proof.smt2": "sat\nunsat\nsat\nunsat\nsat\n",
	"array_nested_interface_scopes.smt2":           "sat\nunsat\nsat\n",
	"array_extensional_disequality_timing.smt2":    "sat\nunsat\nsat\nsat\nsat\n",
	"array_simple_boolean_witness_scopes.smt2":     "sat\n(((distinct a b) true))\nunsat\nsat\n(((distinct a b) true))\n",
	"array_full_boolean_witness_scopes.smt2":       "sat\n(((distinct a b) true))\nunsat\nsat\n(((distinct a b) true))\n",
	"array_extensional_simple_live_updates.smt2":   "sat\nunsat\nsat\nsat\n",
	"array_extensional_live_updates.smt2":          "sat\nunsat\nsat\nsat\n",
	"array_extensional_proof_scopes.smt2":          "unsat\nsat\n",
	"array_extensional_disabled_scopes.smt2":       "sat\nsat\n",
	"array_extensional_enabled_scopes.smt2":        "unsat\nsat\n",
	"bit_vector_symbolic_carry_scopes.smt2":        "sat\n(((= (bvadd x y) #xa) true) ((= (bvsub x y) #x4) true))\nunsat\nsat\n(((= (bvadd x y) #xa) true) ((= (bvsub x y) #x4) true))\n",
	"utvpi_mixed_model_refusal.smt2":               "unknown\n",
	"utvpi_mixed_sum_model_refusal.smt2":           "unknown\n(:reason-unknown \"invalid rational value passed as an integer\")\n",
	"utvpi_integer_parity_scopes.smt2":             "unsat\nsat\n((x 1) (y 1))\nunsat\nsat\n((x 1) (y 1))\n",
	"utvpi_mixed_models.smt2":                      "sat\n(((>= i 0) true) ((<= i 1) true) ((> r 0.0) true) ((< r (/ 1.0 3.0)) true))\nunsat\nsat\n(((>= i 0) true) ((<= i 1) true) ((> r 0.0) true) ((< r (/ 1.0 3.0)) true))\n",
	"utvpi_real_strict_scopes.smt2":                "sat\n(((> (+ x y) 0.0) true) ((< (+ x y) (/ 1.0 3.0)) true) ((= x y) true))\nunsat\nsat\n(((> (+ x y) 0.0) true) ((< (+ x y) (/ 1.0 3.0)) true) ((= x y) true))\n",
	"utvpi_unknown_first_push.smt2":                "sat\n((x (/ 1.0 2.0)) (y (/ 1.0 2.0)))\nunsat\nsat\n((x (/ 1.0 2.0)) (y (/ 1.0 2.0)))\n",
	"basic_graph_integer.smt2":                     "sat\n((i 1))\nunsat\nsat\n((i 1))\n",
	"basic_graph_real.smt2":                        "sat\n(((> r 0.0) true) ((< r (/ 1.0 3.0)) true))\nunsat\nsat\n(((> r 0.0) true) ((< r (/ 1.0 3.0)) true))\n",
	"basic_dense_mixed.smt2":                       "sat\n(((>= i 0) true) ((<= i 1) true) ((> r 0.0) true) ((< r (/ 1.0 3.0)) true))\nunsat\nsat\n(((>= i 0) true) ((<= i 1) true) ((> r 0.0) true) ((< r (/ 1.0 3.0)) true))\n",
	"basic_dense_forced_equality.smt2":             "sat\nunsat\nsat\n",
	"basic_disabled_arithmetic_scopes.smt2":        "sat\n((p true))\nunknown\nsat\n((p true))\n",
	"basic_graph_mixed_model_refusal.smt2":         "unknown\n",
	"basic_unknown_first_push_dense.smt2":          "sat\n((r (/ 1.0 3.0)))\nunsat\nsat\n((r (/ 1.0 3.0)))\n",
	"ufidl_congruence_equality_bounds.smt2":        "sat\n(((>= (f u) 3) true) ((<= (f v) 2) true) ((distinct u v) true))\nunsat\nsat\n(((>= (f u) 3) true) ((<= (f v) 2) true) ((distinct u v) true))\n",
	"ufidl_dense_model_scopes.smt2":                "sat\n((x 6) (y 2))\nunsat\nsat\n((x 6) (y 2))\n",
	"ufidl_congruence_models.smt2":                 "sat\n(((f x) 5) ((f y) 7) ((distinct x y) true))\nunsat\nsat\n(((f x) 5) ((f y) 7) ((distinct x y) true))\n",
	"rdl_dense_model_scopes.smt2":                  "sat\n((x (/ 3.0 2.0)) (y (/ 1.0 2.0)))\nunsat\nsat\n((x (/ 3.0 2.0)) (y (/ 1.0 2.0)))\n",
	"rdl_graph_strict_scopes.smt2":                 "sat\n(((> x 0.0) true) ((< x (/ 1.0 3.0)) true))\nunsat\nsat\n(((> x 0.0) true) ((< x (/ 1.0 3.0)) true))\n",
	"idl_dense_model_scopes.smt2":                  "sat\n((x 6) (y 2))\nunsat\nsat\n((x 6) (y 2))\n",
	"idl_first_push_simplex.smt2":                  "sat\n((x 3) (y 1))\nunsat\nsat\n((x 3) (y 1))\n",
	"bit_vector_auto_carry.smt2":                   "sat\n(((bvadd x y) #xa) ((bvsub x y) #x4))\nunsat\nsat\n(((bvadd x y) #xa) ((bvsub x y) #x4))\n",
	"lra_auto_ite_profile.smt2":                    "sat\n((x (/ 3.0 2.0)))\nunsat\nsat\n((x (/ 3.0 2.0)))\n",
	"quantified_mixed_auto_profile.smt2":           "sat\n(((= (f 3.0) 4.0) true))\nunsat\nsat\n(((= (f 7.0) 8.0) true))\n",
	"array_auto_unit_profile.smt2":                 "sat\n(((select a true) true))\nsat\n(((select a true) true) ((select a false) false))\nsat\n(((select a true) true))\nunsat\nsat\n(((select a true) true))\n",
	"array_model_relevancy.smt2":                   "sat\n(((select a 3) 7) ((select a 99) 11))\nsat\n(((select a 3) 7) ((select a 4) 19) ((select a 99) 11))\nsat\n(((select a 3) 7) ((select a 99) 11))\nunsat\nsat\n(((select a 3) 7) ((select a 99) 11))\n",
	"real_auto_rational_profile.smt2":              "sat\n(((= x threshold) true))\nunsat\nsat\n(((= x threshold) true))\n",
	"integer_auto_deep_ite.smt2":                   "sat\n((holds true))\nunsat\nsat\n((holds true))\n",
	"quantified_ematching_saturation.smt2":         "unknown\nunsat\nunknown\n",
	"quantified_ematching_relevancy.smt2":          "unsat\nunsat\n",
	"quantified_model_relevancy.smt2":              "sat\n(((f 7) 7) ((f 11) 11))\nunsat\nsat\n(((f 11) 11))\n",
	"integer_uf_model_relevancy.smt2":              "sat\n(((distinct x y) true) ((distinct (f x) (f y)) true))\nunsat\nsat\n(((distinct x y) true) ((distinct (f x) (f y)) true))\n",
	"arithmetic_eq_options.smt2":                   "unsat\nsat\nunsat\nsat\nunsat\nsat\n",
	"rational_square_interval_scopes.smt2":         "unsat\nsat\nsat\n((d (/ 121.0 225.0)) (|squared difference| (/ 121.0 225.0)) ((let ((q d)) (+ q 0)) (/ 121.0 225.0)))\nunsat\nsat\nsat\n",
	"shared_bound_queue.smt2":                      "unknown\nsat\n((x 2.0) ((f x) 0.0) ((f z) 0.0))\nsat\n",
	"shared_nonlinear_model.smt2":                  "sat\nunknown\nsat\nsat\n((x 2.0) (y 1.0) (z (- 1.0)) ((f z) 0.0))\n",
	"row_conflict_relaxation.smt2":                 "unsat\nsat\nsat\n",
	"grobner_factor_dependencies.smt2":             "unsat\nsat\nsat\n",
	"nested_bound_dependency_scopes.smt2":          "unsat\nsat\nunsat\nsat\n",
	"nonlinear_bound_provenance_scopes.smt2":       "sat\nunsat\nsat\nunsat\nsat\n",
	"integer_bound_provenance_scopes.smt2":         "unsat\nunsat\nsat\n",
	"mixed_cut_bound_provenance_scopes.smt2":       "unsat\nsat\n",
	"integer_euclidean_scopes.smt2":                "unsat\nsat\n((x 1) (y 1))\n",
	"mixed_euclidean_large_integer.smt2":           "sat\n((x 1) (y 1))\n",
	"integer_equality_branch_scopes.smt2":          "unsat\nsat\n((x 1) (y 1))\n",
	"integer_branch_cut_scopes.smt2":               "sat\n((x 0) (y 1))\nunsat\nsat\n",
	"mixed_gomory_scopes.smt2":                     "unsat\nsat\n",
	"integer_freedom_patch_scopes.smt2":            "sat\n((x 1) (y 2))\nunsat\nsat\n",
	"mixed_integer_freedom_patch.smt2":             "sat\n((x 1) (y 2))\nsat\nunsat\nsat\n",
	"shared_linear_expression_bounds.smt2":         "unsat\nunsat\nsat\n",
	"row_bound_propagation_scopes.smt2":            "unsat\n(x_strict y_lower blocked_sum)\nsat\n((x (/ 3.0 2.0))\n (y 2.0)\n ((+ x y) (/ 7.0 2.0)))\n",
	"sequence_word_equations_relations.smt2":       "unsat\nsat\n((x \"aa\"))\nsat\n((x \"ab\"))\nsat\n((x \"bc\"))\nsat\n((x \"ab\"))\nsat\nunsat\nsat\nsat\nsat\nsat\nsat\nsat\n",
	// sequence_helper_inventory: the automaton product bug is fixed in the fork (FORK_BUGFIXES.md 77).
	"sequence_helper_inventory.smt2":                  "unsat\nsat\nunsat\nsat\nunsat\nunsat\nunsat\nunsat\nunsat\nunsat\nunsat\nunsat\nsat\n",
	"mixed_equality_and_ite_join.smt2":                "sat\nunsat\nunsat\nunsat\nsat\n",
	"integer_gcd_scopes.smt2":                         "unsat\nsat\n",
	"integer_extended_gcd.smt2":                       "unsat\nsat\n",
	"mixed_integer_gcd_scopes.smt2":                   "sat\nunsat\nunsat\nsat\n",
	"nonlinear_nested_row_aliases.smt2":               "unsat\nsat\n",
	"nonlinear_nested_integer_row_aliases.smt2":       "unsat\nsat\n",
	"shared_arithmetic_equality_cycle.smt2":           "sat\nunsat\nsat\n",
	"shared_arithmetic_integer_cycle.smt2":            "sat\nunsat\nsat\n",
	"nonlinear_max_min_bounds.smt2":                   "unsat\n",
	"nonlinear_max_min_model.smt2":                    "sat\n",
	"shared_arithmetic_fixed_rows.smt2":               "unsat\nsat\n",
	"shared_arithmetic_fixed_integer.smt2":            "unsat\n",
	"nonlinear_numeric_progress.smt2":                 "unsat\nsat\n((x 3) (y 4))\n",
	"nonlinear_cluster_inequalities.smt2":             "unsat\nsat\n((x 1.0) (y 1.0) (z (- 1.0)))\n",
	"nonlinear_cluster_strict.smt2":                   "unsat\n",
	"nonlinear_horner_bound.smt2":                     "unsat\n",
	"nonlinear_completed_square.smt2":                 "unsat\n",
	"nonlinear_nested_multivariate.smt2":              "unsat\nsat\n",
	"nonlinear_nested_integer.smt2":                   "unsat\n",
	"nested_rational_high_degree.smt2":                "unsat\nunsat\nsat\n((x 1.0)\n (y 2.0)\n ((+ (* (/ 1 2) x x y) (* (- 1) x y) (* (/ 3 2) y)) 2.0))\n",
	"linearized_product_real_scopes.smt2":             "sat\n((y 1.0))\nsat\n((y (/ 1.0 2.0)))\nsat\n((y (- 1.0)))\n",
	"linearized_product_integer_scopes.smt2":          "unsat\nsat\n((y 1))\n",
	"nonlinear_integer_factor_scopes.smt2":            "unsat\nsat\n",
	"nonlinear_integer_zero_split.smt2":               "sat\n",
	"nonlinear_integer_upper_split.smt2":              "sat\n",
	"nonlinear_grobner_expanded_square.smt2":          "unsat\nsat\n",
	"nonlinear_grobner_rational_square.smt2":          "unsat\n",
	"nonlinear_grobner_coupled.smt2":                  "unsat\nsat\n",
	"nonlinear_zero_candidate.smt2":                   "sat\n((x 0.0) ((* x x) 0.0))\n",
	"nonlinear_interval_candidate.smt2":               "sat\n",
	"nonlinear_product_scopes.smt2":                   "unsat\nsat\n((x 2.0) (y 3.0) ((* x y) 6.0))\n",
	"nonlinear_positive_product.smt2":                 "unsat\n",
	"integer_zero_divisor.smt2":                       "sat\n(((div x 0) (div 1 0)) ((mod x 0) (mod 1 0)) ((rem x 0) (rem 1 0)))\n",
	"integer_division_model.smt2":                     "sat\n((x (- 7)) ((div x 3) (- 3)) ((mod x 3) 2) ((rem x 3) 2))\n",
	"integer_negative_divisor.smt2":                   "sat\n((x (- 7)) ((div x (- 3)) 3) ((mod x (- 3)) 2) ((rem x (- 3)) (- 2)))\n",
	"integer_division_scopes.smt2":                    "unsat\nsat\n((x 5))\n",
	"mixed_floor_scopes.smt2":                         "sat\n((i (- 2)))\nunsat\nsat\n",
	"mixed_is_int.smt2":                               "unsat\n",
	"mixed_not_is_int.smt2":                           "unsat\n",
	"mixed_arithmetic_model.smt2":                     "sat\n((i 1) (r (/ 3.0 2.0)))\n",
	"mixed_integer_fraction.smt2":                     "unsat\n",
	"mixed_negative_epsilon.smt2":                     "unsat\n",
	"mixed_arithmetic_scopes.smt2":                    "unsat\nsat\n((i 1) (r (/ 1.0 2.0)))\n",
	"all_quantified_arithmetic_after_push.smt2":       "unsat\nsat\n",
	"quantified_bounds.smt2":                          "unsat\nsat\n",
	"bit_vector_sharing_scopes.smt2":                  "unsat\nsat\nunsat\nsat\n",
	"inferred_trigger.smt2":                           "unsat\n",
	"function_overloads.smt2":                         "sat\n",
	"function_definitions.smt2":                       "unsat\n",
	"definition_scopes.smt2":                          "sat\nsat\n",
	"definition_capture.smt2":                         "unsat\n",
	"definition_coercions.smt2":                       "unsat\n",
	"function_coercions.smt2":                         "unsat\n",
	"global_definitions.smt2":                         "unsat\n",
	"boolean_model.smt2":                              "sat\n(model\n  (define-fun p () Bool true)\n)\n",
	"constant_array.smt2":                             "unsat\n",
	"string_value.smt2":                               "sat\n((x \"a\"\"b\"))\n",
	"global_declarations.smt2":                        "sat\nsat\n",
	"boolean_scopes.smt2":                             "sat\n((|p spaced| true))\nunsat\nsat\na\"b\n",
	"uf_congruence.smt2":                              "unsat\n",
	"linear_integer.smt2":                             "sat\n((x 4))\nunsat\nsat\n",
	"linear_real.smt2":                                "sat\n((x (/ 3.0 2.0)))\n",
	"pareto_optimization.smt2":                        "sat\n(objectives\n (x 3)\n (y 3)\n)\n((x 3)\n (y 3))\nunsat\nsat\n(objectives\n (x 3)\n (y 3)\n)\n((x 3)\n (y 3))\n",
	"pareto_bit_vector_optimization.smt2":             "sat\n(objectives\n (x 3)\n (y 3)\n)\n((x #b11)\n (y #b11))\nunsat\nsat\n(objectives\n (x 3)\n (y 3)\n)\n((x #b11)\n (y #b11))\n",
	"pareto_soft_optimization.smt2":                   "sat\n(objectives\n (x 0)\n (y 0)\n)\n((a true)\n (b true))\nunsat\nsat\n(objectives\n (x 0)\n (y 0)\n)\n((a true)\n (b true))\n",
	"pareto_single_negative_soft.smt2":                "sat\n(objectives\n ( (- 1))\n)\nsat\n(objectives\n ( (- 1))\n)\nsat\n",
	"pareto_single_objective_negative_softs.smt2":     "sat\n(objectives\n ( (- 3))\n)\n((x 0)\n (a false))\nsat\n(objectives\n ( (- 3))\n)\nsat\n",
	"box_single_objective_rechecks.smt2":              "sat\n(objectives\n (x 4)\n)\nsat\n(objectives\n (x 4)\n)\nsat\n",
	"pareto_soft_minimize_push_pop.smt2":              "sat\n(objectives\n (p (- 3))\n (q 0)\n)\nsat\n(objectives\n (p (- 3))\n (q 0)\n)\nsat\n(objectives\n (p (- 3))\n (q 0)\n (x 3)\n)\n",
	"box_soft_minimize_push_pop.smt2":                 "sat\n(objectives\n (p (- 3))\n (q (- 3))\n)\nsat\n(objectives\n (p (- 3))\n (q (- 3))\n)\nsat\n(objectives\n (p (- 3))\n (q (- 3))\n (x (* (- 1) oo))\n)\n",
	"pareto_soft_two_maximize.smt2":                   "sat\n(objectives\n (p 0)\n (x 4)\n (y 1)\n)\n(model \n  (define-fun x () Int\n    4)\n  (define-fun y () Int\n    1)\n  (define-fun a () Bool\n    true)\n)\nsat\n(objectives\n (p 0)\n (x 1)\n (y 4)\n)\nsat\n(objectives\n (p 0)\n (x 2)\n (y 3)\n)\nsat\n",
	"box_int_real_four_objectives.smt2":               "sat\n(objectives\n (x 0)\n (y 50)\n (z (+ (/ 15.0 2.0) (* (- 1.0) epsilon)))\n ((+ x y) (- 3))\n)\n(model \n  (define-fun z () Real\n    0.0)\n  (define-fun y () Int\n    (- 3))\n  (define-fun x () Int\n    0)\n)\nsat\n(objectives\n (x 0)\n (y 50)\n (z (+ (/ 15.0 2.0) (* (- 1.0) epsilon)))\n ((+ x y) (- 3))\n)\nsat\n(objectives\n (x 0)\n (y 50)\n (z (+ (/ 15.0 2.0) (* (- 1.0) epsilon)))\n ((+ x y) (- 3))\n)\n",
	"pareto_weighted_soft_minimize_rechecks.smt2":     "sat\n(objectives\n (p 2)\n (q 0)\n (x (- 2))\n)\nsat\n(objectives\n (p 0)\n (q 3)\n (x 3)\n)\nunsat\n(objectives\n (p 0)\n (q 3)\n (x 3)\n)\nsat\n(objectives\n (p 2)\n (q 0)\n (x (- 2))\n)\nsat\n(objectives\n (p 2)\n (q 0)\n (x (- 2))\n)\nsat\n(objectives\n (p 2)\n (q 0)\n (x (- 2))\n)\n",
	"lex_then_box_soft_arith.smt2":                    "sat\n(objectives\n (p 0)\n ((- x y) 5)\n (y 4)\n)\nsat\n(objectives\n (p 0)\n ((- x y) 9)\n (y 0)\n)\n",
	"pareto_real_two_maximize.smt2":                   "sat\n(objectives\n (x (/ 7.0 4.0))\n ((* 2.0 y) (/ 7.0 2.0))\n)\nsat\n(objectives\n (x (/ 5.0 4.0))\n ((* 2.0 y) (/ 9.0 2.0))\n)\nsat\n",
	"box_same_term_three_objectives.smt2":             "sat\n(objectives\n (y 99)\n (y (* (- 1) oo))\n ((- x y) oo)\n)\nsat\n",
	"lex_minimize_negated_then_more.smt2":             "sat\n(objectives\n ((- x) (- 5))\n (y oo)\n (q  (interval 0 2))\n (r 0)\n)\n",
	"lex_unbounded_real_idl_profile.smt2":             "sat\n(objectives\n (p 0)\n (x 7)\n (y oo)\n (q  (interval (- 3) (- 1)))\n (s  (interval 0 (/ 3.0 2.0)))\n)\nsat\n(objectives\n (p 0)\n (x 7)\n (y oo)\n (q (- 1))\n (s  (interval 0 (/ 3.0 2.0)))\n)\nsat\n(objectives\n (p 0)\n (x 7)\n (y oo)\n (q  (interval (- 3) (- 1)))\n (s  (interval 0 (/ 3.0 2.0)))\n)\n",
	"box_soft_push_pop_objective_lifetimes.smt2":      "sat\n(objectives\n (p 0)\n (x (* (- 1) oo))\n (y 19)\n ((- y x) oo)\n)\n(model \n  (define-fun a () Bool\n    true)\n  (define-fun x () Int\n    (- 14))\n  (define-fun y () Int\n    3)\n)\nsat\n(objectives\n (p 0)\n (x (* (- 1) oo))\n (y 19)\n ((- y x) oo)\n)\nsat\n(objectives\n (p 0)\n (x 1)\n (y 19)\n ((- y x) 18)\n)\nsat\n(objectives\n (p 0)\n (x (* (- 1) oo))\n (y 19)\n ((- y x) oo)\n)\n",
	"box_symba_soft_pop_unknown_display.smt2":         "unknown\n(objectives\n (p  (interval 0 1))\n (x  (interval (* (- 1) oo) 3))\n (y  (interval 4 oo))\n ((- y x)  (interval 1 oo))\n)\n(model \n  (define-fun a () Bool\n    false)\n  (define-fun y () Int\n    4)\n  (define-fun x () Int\n    3)\n)\nunknown\n(objectives\n (p  (interval 0 1))\n (x  (interval (* (- 1) oo) 3))\n (y  (interval 4 oo))\n ((- y x)  (interval 1 oo))\n)\nsat\n(objectives\n (p 0)\n (x 1)\n (y 19)\n ((- y x) 18)\n)\nunknown\n(objectives\n (p  (interval 0 1))\n (x  (interval (* (- 1) oo) 3))\n (y  (interval 4 oo))\n ((- y x)  (interval 1 oo))\n)\n",
	"tseitin_cnf_and_fallback.smt2":                   "sat\n(model \n  (define-fun b () Bool\n    false)\n  (define-fun a () Bool\n    true)\n  (define-fun y () Int\n    4)\n  (define-fun c () Bool\n    true)\n  (define-fun x () Int\n    3)\n)\n(goals\n(goal\n  (or (not c) (= x y) (not k!3))\n  (or c (not (<= y 3)) (not k!3))\n  (or (not c) (not (= x y)) k!3)\n  (or c (<= y 3) k!3)\n  (or (= x y) (not (<= y 3)) (not k!3))\n  (or (not (= x y)) (<= y 3) k!3)\n  (or a b k!3)\n  (or (not (<= x 2)) b k!3)\n  (or a (not (<= x y)) k!3)\n  (or (not (<= x 2)) (not (<= x y)) k!3)\n  (or (not b) k!4)\n  (or (not c) k!4)\n  (or b c (not k!4))\n  (or (not a) (not (<= y 1)))\n  (or (not a) k!4)\n  (or (not a) k!5)\n  (or (<= (+ x y) 4) k!5)\n  (or a (not (<= (+ x y) 4)) (not k!5))\n  (or c (not k!5))\n  (or (not c) k!5)\n  :precision precise :depth 4)\n)\n",
	"ufbv_tactic_arith_goal.smt2":                     "sat\n(goals\n(goal\n  :precision precise :depth 50)\n)\n",
	"qfnra_uf_nlsat_undecided.smt2":                   "unknown\n(goals\n(goal\n  (<= 0.0 x)\n  (<= x 10.0)\n  (= (f z) (+ 1 z))\n  (or (not (<= z 3)) (= (f (f z)) 5))\n  (not (= x (to_real z)))\n  :precision precise :depth 25)\n)\n",
	"collect_statistics_decl_keys.smt2":               "(\n :(declare-fun (_ Int *) *)    5\n :(declare-fun + (Int Int) Int)    1\n :(declare-fun + *)    1\n :(declare-fun < (Int Int) Bool)    1\n :(declare-fun < *)    1\n :(declare-fun = (Bool Bool) Bool)    1\n :(declare-fun = (Int Int) Bool)    1\n :(declare-fun = *)    2\n :(declare-fun => (Bool Bool) Bool)    1\n :(declare-fun => *)    1\n :(declare-fun > (Int Int) Bool)    4\n :(declare-fun > *)    4\n :(declare-fun Int () Int)    5\n :(declare-fun and (Bool Bool) Bool)    3\n :(declare-fun and *)    3\n :(declare-fun distinct (Int Int Int) Bool)    1\n :(declare-fun distinct *)    1\n :(declare-fun if *)    1\n :(declare-fun ite (Bool Bool Bool) Bool)    1\n :(declare-fun not (Bool) Bool)    1\n :(declare-fun not *)    1\n :(declare-fun or (Bool Bool) Bool)    4\n :(declare-fun or *)    4\n :(declare-fun xor (Bool Bool) Bool)    1\n :(declare-fun xor *)    1\n :(declare-sort Bool)    46\n :(declare-sort Int)    25\n :function-applications    60\n :uninterpreted-constants    5\n)\n(goals\n(goal\n  (or (and a (> x 2)) (and b (< y x)) (ite c (= x y) (> y 3)))\n  (or (not a) (and (> y 1) (or b c)))\n  (= c (or a (> (+ x y) 4)))\n  (distinct x y 7)\n  (=> b (xor a c))\n  :precision precise :depth 1)\n)\n",
	"reason_unknown_after_search.smt2":                "unsat\n(:reason-unknown \"unknown\")\nunknown\n(:reason-unknown \"fail tactic\")\n(:reason-unknown \"state of the most recent check-sat command is not known\")\nunsat\n(:reason-unknown \"unknown\")\n",
	"lra_lu_extend_add_last_rows.smt2":                "sat\nsat\nsat\nsat\n(model \n  (define-fun x3 () Real\n    (- (/ 2841.0 13.0)))\n  (define-fun x2 () Real\n    (/ 295.0 13.0))\n  (define-fun x1 () Real\n    (- (/ 3398.0 13.0)))\n  (define-fun x4 () Real\n    (- (/ 3077.0 26.0)))\n  (define-fun x5 () Real\n    (- (/ 705.0 13.0)))\n  (define-fun x0 () Real\n    (- (/ 6971.0 26.0)))\n)\n",
	"box_soft_minmax_push_pop.smt2":                   "sat\n(objectives\n (p 0)\n (q 0)\n (x (* (- 1) oo))\n (y 19)\n)\nsat\n(objectives\n (p 0)\n (q 0)\n (x (* (- 1) oo))\n (y 19)\n)\nsat\n(objectives\n (p 0)\n (q 0)\n (x 1)\n (y 19)\n)\nsat\n",
	"lex_unexecuted_soft_offset_interval.smt2":        "sat\n(objectives\n (x 5)\n (y oo)\n (q  (interval (- 1) 1))\n)\n",
	"lex_unexecuted_softs_interval_continuation.smt2": "sat\n(objectives\n (p 0)\n (x 7)\n (y oo)\n (q  (interval (- 3) (- 1)))\n (s  (interval 0 (/ 3.0 2.0)))\n)\nsat\n(objectives\n (p 0)\n (x 7)\n (y oo)\n (q  (interval (- 3) (- 1)))\n (s  (interval 0 (/ 3.0 2.0)))\n)\n",
	"box_farkas_engine.smt2":                          "sat\n(objectives\n (x 0)\n (y 0)\n (z 0)\n ((+ x y) 0)\n)\nsat\n(objectives\n (x 0)\n (y 0)\n (z 0)\n ((+ x y) 0)\n)\n",
	"box_symba_engine.smt2":                           "sat\n(objectives\n (x 0)\n (y 50)\n (z (+ (/ 15.0 2.0) (* (- 1.0) epsilon)))\n ((+ x y) (- 3))\n)\nsat\n(objectives\n (x 0)\n (y 50)\n (z (+ (/ 15.0 2.0) (* (- 1.0) epsilon)))\n ((+ x y) (- 3))\n)\n",
	"box_farkas_real_unknown_bounds.smt2":             "unknown\n(objectives\n (x  (interval 0 oo))\n (y  (interval 1 oo))\n)\n(model \n  (define-fun y () Real\n    1.0)\n  (define-fun x () Real\n    0.0)\n)\nunknown\nunsat\n",
	"lex_symba_unknown_bounds.smt2":                   "unknown\n(objectives\n (x  (interval 0 oo))\n (y  (interval 0 oo))\n)\n",
	"lex_farkas_unknown_bounds.smt2":                  "unknown\n(objectives\n (x  (interval 0 oo))\n (y  (interval 0 oo))\n)\n",
	"simplify_command.smt2":                           "(+ 5 x)\n(+ (* x x) (* 2 x y) (* y y))\ntrue\n3\n(rewrite (= (+ 1 2) 3))\n",
	"simplify_sequence_command.smt2":                  "(= c #x61)\n",
	"pending_default_portfolio_option_error.smt2":     "unknown\n",
	"get_assertions.smt2":                             "((and a true))\n((and a true)\n (! b :named n))\n((and a true))\n",
	"get_assignment.smt2":                             "sat\n((|p q| true) (q false))\nsat\n((|p q| true) (q false) (r false))\nsat\n((|p q| true) (q false))\n",
	"get_unsat_assumptions.smt2":                      "unsat\n(a)\nunsat\n(b)\nunsat\n((not b))\nunsat\n(a)\n",
	"get_consequences.smt2":                           "sat\n\n(=> a a)\nsat\n\n(=> a (= x 3))\nsat\n\n(=> true (= y 4))\nsat\n\n(=> true (= y 4))\nunsat\n\n",
	"get_option.smt2":                                 "17\ntrue\nfalse\ntrue\ntrue\ntrue\n123\n0\n2\ncontinued-execution\ntrue\n",
	"get_info.smt2":                                   "(:name \"Z3\")\n(:authors \"Leonardo de Moura, Nikolaj Bjorner and Christoph Wintersteiger\")\n(:version \"4.7.1\")\n(:error-behavior continued-execution)\n(:status unknown)\n(:assertion-stack-levels 0)\n(:status sat)\n(:assertion-stack-levels 2)\n(:status sat)\n(:assertion-stack-levels 0)\n",
	"labels.smt2":                                     "sat\n(labels)\nunknown\n(labels)\n",
	"expression_labels.smt2":                          "sat\n(labels)\nsat\nsat\n(labels)\n",
	"display.smt2":                                    "(+ x 1)\n(and true false)\n",
	"declare_map.smt2":                                "unsat\n",
	"interpolation_commands.smt2":                     "unsat\n(interpolants\n q)\nsat\nunsat\n(interpolants\n p)\nunsat\n(interpolants\n p)\nunsat\n(interpolants\n (not (>= x 0)))\n",
	"lexicographic_integer_optimization.smt2":         "sat\n(objectives\n (x 3)\n (y 2)\n)\n((x 3)\n (y 2))\nsat\n(objectives\n (x 0)\n (y 5)\n)\n((x 0)\n (y 5))\n",
	"bit_vector.smt2":                                 "sat\n((x #xf))\n",
	"bit_vector_optimization.smt2":                    "sat\n(objectives\n (x 9)\n)\n((x #x9))\nsat\n(objectives\n (x 3)\n)\n((x #x3))\nsat\n(objectives\n (x 15)\n (y 8)\n)\n((x #xf)\n (y #x8))\n",
	"box_optimization.smt2":                           "sat\n(objectives\n (x 5)\n (y 5)\n)\n((x 5)\n (y 0))\nsat\n(objectives\n (x 5)\n (y 5)\n)\n((x 0)\n (y 5))\nunsat\n",
	"bounded_integer_optimization.smt2":               "sat\n(objectives\n (x 3)\n)\n((x 3))\nsat\n(objectives\n (x 0)\n)\n((x 0))\n",
	"bounded_real_strict_optimization.smt2":           "sat\n(objectives\n (x (+ 5.0 (* (- 1.0) epsilon)))\n)\n((x (/ 9.0 2.0)))\nsat\n(objectives\n (x epsilon)\n)\n((x (/ 1.0 2.0)))\n",
	"strict_lexicographic_interval.smt2":              "sat\n(objectives\n (x  (interval (/ 9.0 2.0) (+ 5.0 (* (- 1.0) epsilon))))\n (y (/ 9.0 2.0))\n)\n((x (/ 9.0 2.0))\n (y (/ 9.0 2.0)))\n",
	"array_read_store.smt2":                           "unsat\n",
	"quantified_boolean.smt2":                         "unsat\n",
	"parallel_let.smt2":                               "sat\n((p true))\n",
	"declaration_scopes.smt2":                         "sat\nsat\n",
	"named_core.smt2":                                 "unsat\n(positive negative)\n",
	"quantified_let_capture.smt2":                     "unsat\n",
	"indexed_bit_vector.smt2":                         "unsat\n",
	"nary_equality.smt2":                              "unsat\n",
	"unknown_static_classifier.smt2":                  "sat\n((xr 1.0)\n (yr 2.0))\nsat\n((xi 2)\n (yi 3))\nsat\n((ur 4.0)\n ((fr ur) 7.0))\nsat\n((ui 6)\n ((fi ui) 9))\n",
	"unbounded_real_optimization.smt2":                "sat\n(objectives\n (x oo)\n)\n((x 0.0))\nsat\n(objectives\n (x (* (- 1) oo))\n)\n((x 0.0))\n",
	"unbounded_lexicographic_interval.smt2":           "sat\n(objectives\n (x oo)\n (y  (interval (* (- 1) oo) oo))\n)\n((x 0.0)\n (y 0.0))\n",
	"weighted_soft_optimization.smt2":                 "sat\n(objectives\n ( 1)\n)\n((a false)\n (b true))\nsat\n(objectives\n (first 0)\n (second (/ 9.0 4.0))\n)\n((a true)\n (b false))\nsat\n(objectives\n (second (- 2))\n)\n((a false))\nsat\n(objectives\n (soft-first (- 2))\n (x 1)\n (soft-last 0)\n)\n((a false)\n (x 1))\nsat\n(objectives\n (duplicate 2)\n)\n((a true))\nsat\n(objectives\n (zero 0)\n)\n",

	"fixedpoint_pdr_untransformed_linear_trace.smt2":    "sat\n(and Goal (P 0 7))\n",
	"fixedpoint_pdr_untransformed_nonlinear_trace.smt2": "sat\n(and Goal (P 0) (Q 0))\n",
	"fixedpoint_pdr_utvpi_fragment.smt2":                "unsat\n",
	"fixedpoint_pdr_general_arithmetic_fragment.smt2":   "unsat\n",
	"fixedpoint_pdr_arithmetic_inductive.smt2":          "unsat\n",
	"fixedpoint_pdr_multicore.smt2":                     "unsat\n",
	"fixedpoint_pdr_sliced_trace.smt2":                  "sat\n(and Goal (P!slice!0 0))\n",
	"fixedpoint_pdr_sliced_compound_tail.smt2":          "sat\n(and Goal (P!slice!0 0))\n",
	"fixedpoint_pdr_sliced_compound_head.smt2":          "unsat\n",
	"fixedpoint_pdr_inductive_reachability.smt2":        "sat\ntrue\n",
	"fixedpoint_pdr_bit_blast.smt2":                     "sat\n",
	"fixedpoint_pdr_scale.smt2":                         "sat\n",
	"sortmax_soft_hash_order.smt2":                      "sat\n(objectives\n ( 1)\n)\n",
	"setup_unknown_qf_fp_with_int.smt2":                 "sat\n(model \n  (define-fun f () (_ FloatingPoint 3 5)\n    (fp #b0 #b010 #x0))\n  (define-fun y () Int\n    1)\n  (define-fun x () Int\n    1)\n)\n",
	"setup_basic_qf_fp_with_int.smt2":                   "sat\n(model \n  (define-fun f () (_ FloatingPoint 3 5)\n    (fp #b0 #b010 #x0))\n  (define-fun y () Int\n    1)\n  (define-fun x () Int\n    1)\n)\n",
	"maxres_single_correction_set.smt2":                 "sat\n(objectives\n ( 3)\n)\n(model \n  (define-fun y () Int\n    0)\n  (define-fun x () Int\n    8)\n)\n",
	"setup_unknown_uflra_ground.smt2":                   "sat\n(model \n  (define-fun y () Real\n    (- (/ 5.0 2.0)))\n  (define-fun x () Real\n    (- 5.0))\n  (define-fun f ((x!0 Real)) Real\n    (ite (= x!0 (- 5.0)) (- (/ 1.0 2.0))\n    (ite (= x!0 (- (/ 5.0 2.0))) (- (/ 15.0 2.0))\n      (- (/ 1.0 2.0)))))\n)\n",
	"parser_error_unknown_names_qf_lia.smt2":            "(error \"line 2 column 18: unknown sort 'Array'\")\n(error \"line 4 column 11: unknown constant y\")\n(error \"line 5 column 15: unknown function/constant f\")\n(error \"line 6 column 19: unknown function/constant g\")\n(error \"line 7 column 16: Parsing function declaration. Expecting sort list '(': unknown sort 'Foo'\")\n(error \"line 8 column 21: unknown constant a\")\nsat\n",
	"parser_error_unknown_sorts_functions_qf_lia.smt2":  "(error \"line 3 column 27: unknown sort 'BitVec'\")\n(error \"line 4 column 35: unknown sort 'FloatingPoint'\")\n(error \"line 5 column 18: unknown sort 'Seq'\")\n(error \"line 6 column 18: unknown sort 'RegEx'\")\n(error \"line 7 column 18: unknown sort 'Foo'\")\n(error \"line 8 column 17: unknown sort 'Array'\")\n(error \"line 9 column 19: unknown sort 'Array'\")\n(error \"line 10 column 25: invalid use of indexed indentifier, unknown builtin function foo\")\n(error \"line 11 column 31: invalid use of indexed indentifier, unknown builtin function extract\")\n(error \"line 12 column 22: Sorts Int and (_ BitVec 4) are incompatible\")\n(error \"line 13 column 23: unknown function/constant bvadd\")\n(error \"line 14 column 23: unknown constant y\")\n(error \"line 15 column 26: unknown function/constant g\")\n(error \"line 16 column 21: unknown sort 'Array'\")\n(error \"line 17 column 17: unknown constant w\")\nsat\n",
	"parser_error_sort_mismatch_qf_lia.smt2":            "(error \"line 3 column 16: Sorts Int and (_ BitVec 4) are incompatible\")\n(error \"line 4 column 22: Sorts Int and (_ BitVec 4) are incompatible\")\n(error \"line 5 column 24: Sorts Int and (_ BitVec 4) are incompatible\")\n(error \"line 6 column 29: Sort mismatch between first argument and argument 2\")\n(error \"line 7 column 22: Sorts (_ BitVec 4) and Int are incompatible\")\n",
	"parser_error_application_messages.smt2":            "(error \"line 5 column 21: Sorts Int and Bool are incompatible\")\n(error \"line 6 column 15: Sort mismatch at argument #1 for function (declare-fun f (Int) Int) supplied sort is Bool\")\n(error \"line 7 column 12: Wrong number of arguments (1) passed to function (declare-fun g (Int Int) Bool)\")\n(error \"line 8 column 17: Wrong number of arguments (2) passed to function (declare-fun f (Int) Int)\")\n(error \"line 9 column 18: invalid sorted variables: unknown sort 'Foo'\")\n(error \"line 10 column 25: Invalid function definition: unknown sort 'Bar'\")\n(error \"line 11 column 20: Parsing function declaration. Expecting sort list '(': unknown sort 'Baz'\")\n(error \"line 12 column 22: Invalid function declaration: unknown sort 'Baz'\")\n(error \"line 13 column 20: invalid sorted variables: unknown sort 'Qux'\")\n(error \"line 14 column 14: Sort mismatch at argument #2 for function (declare-fun + (Int Int) Int) supplied sort is Bool\")\n(error \"line 15 column 16: Sort mismatch at argument #1 for function (declare-fun and (Bool Bool) Bool) supplied sort is Int\")\n(error \"line 16 column 10: invalid function application, arguments missing\")\n(error \"line 17 column 24: select requires 0 arguments, but was provided with 2 arguments\")\n(error \"line 18 column 31: operator is applied to arguments of the wrong sort\")\n(error \"line 19 column 24: invalid bit-vector constant, index expected\")\n(error \"line 20 column 24: Wrong number of arguments (0) passed to function (declare-fun f (Int) Int)\")\n(error \"line 21 column 19: invalid datatype declaration, unknown sort 'Zork'\")\nsat\n",
	"parser_error_set_logic_after_init.smt2":            "(error \"line 3 column 11: logic must be set before initialization\")\nsat\n",
	"fpa_to_sbv_propagate_values_cleanup.smt2":          "sat\n((f (fp #b0 #b110 #x0))\n (((_ fp.to_sbv 4) RTZ f) #x3))\n",
	"fpa_add_ite_argument_order.smt2":                   "sat\n(model \n  (define-fun f () (_ FloatingPoint 3 5)\n    (fp #b0 #b001 #xc))\n  (define-fun g () (_ FloatingPoint 3 5)\n    (fp #b0 #b100 #x2))\n)\n",
	"mbqi_auflia_arith_macro_lifetimes.smt2":            "sat\n((a 3)\n (b 2)\n ((f a) 8)\n ((h a b) 10))\n",
	"quantified_goal_pb_preprocess.smt2":                "(goals\n(goal\n  (forall ((x Int)) (! (=> (p x) (> (f x) x)) :pattern ((p x))))\n  (forall ((x Int) (y Int)) (=> (and (> x 0) (> y x)) (> (f y) (f x))))\n  (exists ((z Int)) (and (p z) (< z a)))\n  (p a)\n  (= (f b) (+ a 2))\n  (> b 0)\n  :precision precise :depth 1)\n)\nunknown\n",
	"quantified_goal_qfnra_nlsat.smt2":                  "(goals\n(goal\n  (forall ((x Int)) (! (or (not (p x)) (not (<= (f x) x))) :pattern ((p x))))\n  (forall ((x Int) (y Int)) (or (<= x 0) (<= y x) (not (<= (f y) (f x)))))\n  (exists ((z Int)) (not (or (not (p z)) (<= (f b) (+ 2 z)))))\n  (p (+ (- 2) (f b)))\n  (not (<= b 0))\n  :precision precise :depth 22)\n)\nunknown\n",
	"quantified_goal_qfnra.smt2":                        "(goals\n(goal\n  (forall ((x Int)) (! (or (not (p x)) (not (<= (f x) x))) :pattern ((p x))))\n  (forall ((x Int) (y Int)) (or (<= x 0) (<= y x) (not (<= (f y) (f x)))))\n  (exists ((z Int)) (not (or (not (p z)) (<= (f b) (+ 2 z)))))\n  (p (+ (- 2) (f b)))\n  (not (<= b 0))\n  :precision precise :depth 24)\n)\nunknown\n",
	"quantified_goal_nlsat.smt2":                        "(error \"tactic failed: apply purify-arith before applying nlsat\")\nunknown\n",
	"qe_bv_uf_exists_expansion.smt2":                    "(goals\n(goal\n  (= ((_ extract 7 4) (h #xff)) #x0)\n  (or (= (h #x5f) c)\n      (= (h #x5d) c)\n      (= (h #x57) c)\n      (= (h #xbf) c)\n      (= (h #xaf) c)\n      (= (h #x2d) c)\n      (= (h #x1f) c)\n      (= (h #x1d) c)\n      (= (h #xbb) c)\n      (= (h #xab) c)\n      (= (h #xb9) c)\n      (= (h #x3b) c)\n      (= (h #x19) c)\n      (= (h #x5e) c)\n      (= (h #x1e) c)\n      (= (h #x1c) c)\n      (= (h #xba) c)\n      (= (h #xaa) c)\n      (= (h #xbe) c)\n      (= (h #xae) c)\n      (= (h #xbc) c)\n      (= (h #xdd) c)\n      (= (h #xcd) c)\n      (= (h #xe7) c)\n      (= (h #xe5) c)\n      (= (h #xd7) c)\n      (= (h #xe3) c)\n      (= (h #xf1) c)\n      (= (h #xe1) c)\n      (= (h #xb3) c)\n      (= (h #xa3) c)\n      (= (h #x81) c)\n      (= (h #x96) c)\n      (= (h #xb7) c)\n      (= (h #xa7) c)\n      (= (h #x97) c)\n      (= (h #x27) c)\n      (= (h #x25) c)\n      (= (h #x56) c)\n      (= (h #xd6) c)\n      (= (h #xf6) c)\n      (= (h #x7a) c)\n      (= (h #x6a) c)\n      (= (h #x78) c)\n      (= (h #x3c) c)\n      (= (h #x7c) c)\n      (= (h #xfd) c)\n      (= (h #xed) c)\n      (= (h #xfb) c)\n      (= (h #xf9) c)\n      (= (h #x7b) c)\n      (= (h #x79) c)\n      (= (h #x7f) c)\n      (= (h #x6f) c)\n      (= (h #x7d) c)\n      (= (h #x6d) c)\n      (= (h #x77) c)\n      (= (h #x67) c)\n      (= (h #x65) c)\n      (= (h #x71) c)\n      (= (h #x61) c)\n      (= (h #x70) c)\n      (= (h #x51) c)\n      (= (h #xd1) c)\n      (= (h #xdb) c)\n      (= (h #xd9) c)\n      (= (h #x9b) c)\n      (= (h #x8b) c)\n      (= (h #x99) c)\n      (= (h #x89) c)\n      (= (h #x9d) c)\n      (= (h #xde) c)\n      (= (h #xdc) c)\n      (= (h #xfe) c)\n      (= (h #xfc) c)\n      (= (h #xfa) c)\n      (= (h #xea) c)\n      (= (h #xf8) c)\n      (= (h #xd8) c)\n      (= (h #x58) c)\n      (= (h #x5b) c)\n      (= (h #x59) c)\n      (= (h #x6b) c)\n      (= (h #x69) c)\n      (= (h #x4d) c)\n      (= (h #x41) c)\n      (= (h #xcb) c)\n      (= (h #x4b) c)\n      (= (h #x49) c)\n      (= (h #x68) c)\n      (= (h #xcc) c)\n      (= (h #xec) c)\n      (= (h #xe4) c)\n      (= (h #xc4) c)\n      (= (h #x50) c)\n      (= (h #x44) c)\n      (= (h #x5c) c)\n      (= (h #x54) c)\n      (= (h #x74) c)\n      (= (h #x76) c)\n      (= (h #x7e) c)\n      (= (h #xee) c)\n      (= (h #x4e) c)\n      (= (h #x4c) c)\n      (= (h #x4a) c)\n      (= (h #x48) c)\n      (= (h #x18) c)\n      (= (h #x2a) c)\n      (= (h #x3a) c)\n      (= (h #x3e) c)\n      (= (h #x3f) c)\n      (= (h #x37) c)\n      (= (h #x35) c)\n      (= (h #x75) c)\n      (= (h #x55) c)\n      (= (h #x45) c)\n      (= (h #x4f) c)\n      (= (h #x0f) c)\n      (= (h #x2f) c)\n      (= (h #x2b) c)\n      (= (h #x63) c)\n      (= (h #x73) c)\n      (= (h #xf3) c)\n      (= (h #xf7) c)\n      (= (h #xff) c)\n      (= (h #xdf) c)\n      (= (h #x9f) c)\n      (= (h #x9e) c)\n      (= (h #x9c) c)\n      (= (h #x85) c)\n      (= (h #x86) c)\n      (= (h #x42) c)\n      (= (h #xc7) c)\n      (= (h #x87) c)\n      (= (h #x8f) c)\n      (= (h #xef) c)\n      (= (h #xeb) c)\n      (= (h #xe9) c)\n      (= (h #xe8) c)\n      (= (h #xa8) c)\n      (= (h #xb1) c)\n      (= (h #xa0) c)\n      (= (h #x80) c)\n      (= (h #xd4) c)\n      (= (h #xd0) c)\n      (= (h #xd3) c)\n      (= (h #x53) c)\n      (= (h #x5a) c)\n      (= (h #xda) c)\n      (= (h #x9a) c)\n      (= (h #x98) c)\n      (= (h #x90) c)\n      (= (h #x91) c)\n      (= (h #x95) c)\n      (= (h #xd5) c)\n      (= (h #xc5) c)\n      (= (h #xc9) c)\n      (= (h #xc8) c)\n      (= (h #xc1) c)\n      (= (h #xc3) c)\n      (= (h #x83) c)\n      (= (h #x47) c)\n      (= (h #x43) c)\n      (= (h #x0b) c)\n      (= (h #x0a) c)\n      (= (h #x1a) c)\n      (= (h #x1b) c)\n      (= (h #x93) c)\n      (= (h #x92) c)\n      (= (h #xb2) c)\n      (= (h #xa2) c)\n      (= (h #x62) c)\n      (= (h #x22) c)\n      (= (h #x02) c)\n      (= (h #x20) c)\n      (= (h #x21) c)\n      (= (h #x31) c)\n      (= (h #xb8) c)\n      (= (h #xb0) c)\n      (= (h #xf0) c)\n      (= (h #xe0) c)\n      (= (h #xe2) c)\n      (= (h #xe6) c)\n      (= (h #x66) c)\n      (= (h #x6e) c)\n      (= (h #x2e) c)\n      (= (h #x36) c)\n      (= (h #xb6) c)\n      (= (h #xb4) c)\n      (= (h #xf4) c)\n      (= (h #xf5) c)\n      (= (h #xb5) c)\n      (= (h #xbd) c)\n      (= (h #x3d) c)\n      (= (h #x39) c)\n      (= (h #x38) c)\n      (= (h #x30) c)\n      (= (h #x32) c)\n      (= (h #x72) c)\n      (= (h #xf2) c)\n      (= (h #xd2) c)\n      (= (h #x52) c)\n      (= (h #x12) c)\n      (= (h #x10) c)\n      (= (h #x34) c)\n      (= (h #x14) c)\n      (= (h #x94) c)\n      (= (h #x84) c)\n      (= (h #xa6) c)\n      (= (h #xa5) c)\n      (= (h #xa1) c)\n      (= (h #xa9) c)\n      (= (h #x29) c)\n      (= (h #x28) c)\n      (= (h #x09) c)\n      (= (h #x08) c)\n      (= (h #x88) c)\n      (= (h #x8a) c)\n      (= (h #x82) c)\n      (= (h #xca) c)\n      (= (h #xc2) c)\n      (= (h #xc0) c)\n      (= (h #x40) c)\n      (= (h #x60) c)\n      (= (h #x64) c)\n      (= (h #x6c) c)\n      (= (h #x2c) c)\n      (= (h #x0e) c)\n      (= (h #x04) c)\n      (= (h #x0c) c)\n      (= (h #x8c) c)\n      (= (h #x8e) c)\n      (= (h #xcf) c)\n      (= (h #xce) c)\n      (= (h #xc6) c)\n      (= (h #x46) c)\n      (= (h #x07) c)\n      (= (h #x05) c)\n      (= (h #x0d) c)\n      (= (h #x8d) c)\n      (= (h #xad) c)\n      (= (h #xac) c)\n      (= (h #xa4) c)\n      (= (h #x24) c)\n      (= (h #x26) c)\n      (= (h #x06) c)\n      (= (h #x16) c)\n      (= (h #x17) c)\n      (= (h #x15) c)\n      (= (h #x11) c)\n      (= (h #x13) c)\n      (= (h #x33) c)\n      (= (h #x23) c)\n      (= (h #x03) c)\n      (= (h #x01) c)\n      (= (h #x00) c))\n  (bvugt c #x20)\n  (= ((_ extract 0 0) c) #b1)\n  (= ((_ extract 7 4) (h #xfd)) #x0)\n  (bvule ((_ extract 3 0) (h #xfd)) #xd)\n  (= ((_ extract 7 3) (h #xf7)) #b00000)\n  (= ((_ extract 7 3) (h #xf5)) #b00000)\n  (bvule ((_ extract 2 0) (h #xf5)) #b101)\n  (bvule (h #xbf) #xcf)\n  (bvule (h #xbd) #xcd)\n  (bvule (h #xb7) #xc7)\n  (bvule (h #xb5) #xc5)\n  (= ((_ extract 7 4) (h #xfe)) #x0)\n  (bvule ((_ extract 3 0) (h #xfe)) #xe)\n  (= ((_ extract 7 4) (h #xfc)) #x0)\n  (bvule ((_ extract 3 0) (h #xfc)) #xc)\n  (= ((_ extract 7 3) (h #xf6)) #b00000)\n  (bvule ((_ extract 2 0) (h #xf6)) #b110)\n  (= ((_ extract 7 3) (h #xf4)) #b00000)\n  (bvule ((_ extract 2 0) (h #xf4)) #b100)\n  (bvule (h #xbe) #xce)\n  (bvule (h #xbc) #xcc)\n  (bvule (h #xb6) #xc6)\n  (bvule (h #xb4) #xc4)\n  (bvule (h #x7f) #x8f)\n  (bvule (h #x7d) #x8d)\n  (bvule (h #x77) #x87)\n  (bvule (h #x75) #x85)\n  (= ((_ extract 7 7) (h #x3f)) #b0)\n  (bvule ((_ extract 6 0) (h #x3f)) #b1001111)\n  (= ((_ extract 7 7) (h #x3d)) #b0)\n  (bvule ((_ extract 6 0) (h #x3d)) #b1001101)\n  (= ((_ extract 7 7) (h #x37)) #b0)\n  (bvule ((_ extract 6 0) (h #x37)) #b1000111)\n  (= ((_ extract 7 7) (h #x35)) #b0)\n  (bvule ((_ extract 6 0) (h #x35)) #b1000101)\n  (bvule (h #x7e) #x8e)\n  (bvule (h #x7c) #x8c)\n  (bvule (h #x76) #x86)\n  (bvule (h #x74) #x84)\n  (= ((_ extract 7 7) (h #x3e)) #b0)\n  (bvule ((_ extract 6 0) (h #x3e)) #b1001110)\n  (= ((_ extract 7 7) (h #x3c)) #b0)\n  (bvule ((_ extract 6 0) (h #x3c)) #b1001100)\n  (= ((_ extract 7 7) (h #x36)) #b0)\n  (bvule ((_ extract 6 0) (h #x36)) #b1000110)\n  (= ((_ extract 7 7) (h #x34)) #b0)\n  (bvule ((_ extract 6 0) (h #x34)) #b1000100)\n  (= ((_ extract 7 4) (h #xfb)) #x0)\n  (bvule ((_ extract 3 0) (h #xfb)) #xb)\n  (= ((_ extract 7 4) (h #xf9)) #x0)\n  (bvule ((_ extract 3 0) (h #xf9)) #x9)\n  (= ((_ extract 7 2) (h #xf3)) #b000000)\n  (= ((_ extract 7 1) (h #xf1)) #b0000000)\n  (bvule (h #xbb) #xcb)\n  (bvule (h #xb9) #xc9)\n  (bvule (h #xb3) #xc3)\n  (bvule (h #xb1) #xc1)\n  (= ((_ extract 7 4) (h #xfa)) #x0)\n  (bvule ((_ extract 3 0) (h #xfa)) #xa)\n  (= ((_ extract 7 4) (h #xf8)) #x0)\n  (bvule ((_ extract 3 0) (h #xf8)) #x8)\n  (= ((_ extract 7 2) (h #xf2)) #b000000)\n  (bvule ((_ extract 1 0) (h #xf2)) #b10)\n  (= (h #xf0) #x00)\n  (bvule (h #xba) #xca)\n  (bvule (h #xb8) #xc8)\n  (bvule (h #xb2) #xc2)\n  (bvule (h #xb0) #xc0)\n  (bvule (h #x7b) #x8b)\n  (bvule (h #x79) #x89)\n  (bvule (h #x73) #x83)\n  (bvule (h #x71) #x81)\n  (= ((_ extract 7 7) (h #x3b)) #b0)\n  (bvule ((_ extract 6 0) (h #x3b)) #b1001011)\n  (= ((_ extract 7 7) (h #x39)) #b0)\n  (bvule ((_ extract 6 0) (h #x39)) #b1001001)\n  (= ((_ extract 7 7) (h #x33)) #b0)\n  (bvule ((_ extract 6 0) (h #x33)) #b1000011)\n  (= ((_ extract 7 7) (h #x31)) #b0)\n  (bvule ((_ extract 6 0) (h #x31)) #b1000001)\n  (bvule (h #x7a) #x8a)\n  (bvule (h #x78) #x88)\n  (bvule (h #x72) #x82)\n  (bvule (h #x70) #x80)\n  (= ((_ extract 7 7) (h #x3a)) #b0)\n  (bvule ((_ extract 6 0) (h #x3a)) #b1001010)\n  (= ((_ extract 7 7) (h #x38)) #b0)\n  (bvule ((_ extract 6 0) (h #x38)) #b1001000)\n  (= ((_ extract 7 7) (h #x32)) #b0)\n  (bvule ((_ extract 6 0) (h #x32)) #b1000010)\n  (= ((_ extract 7 7) (h #x30)) #b0)\n  (bvule ((_ extract 6 0) (h #x30)) #b1000000)\n  (bvule (h #xdf) #xef)\n  (bvule (h #xdd) #xed)\n  (bvule (h #xd7) #xe7)\n  (bvule (h #xd5) #xe5)\n  (bvule (h #x9f) #xaf)\n  (bvule (h #x9d) #xad)\n  (bvule (h #x97) #xa7)\n  (bvule (h #x95) #xa5)\n  (bvule (h #xde) #xee)\n  (bvule (h #xdc) #xec)\n  (bvule (h #xd6) #xe6)\n  (bvule (h #xd4) #xe4)\n  (bvule (h #x9e) #xae)\n  (bvule (h #x9c) #xac)\n  (bvule (h #x96) #xa6)\n  (bvule (h #x94) #xa4)\n  (= ((_ extract 7 7) (h #x5f)) #b0)\n  (bvule ((_ extract 6 0) (h #x5f)) #b1101111)\n  (= ((_ extract 7 7) (h #x5d)) #b0)\n  (bvule ((_ extract 6 0) (h #x5d)) #b1101101)\n  (= ((_ extract 7 7) (h #x57)) #b0)\n  (bvule ((_ extract 6 0) (h #x57)) #b1100111)\n  (= ((_ extract 7 7) (h #x55)) #b0)\n  (bvule ((_ extract 6 0) (h #x55)) #b1100101)\n  (= ((_ extract 7 6) (h #x1f)) #b00)\n  (bvule ((_ extract 5 0) (h #x1f)) #b101111)\n  (= ((_ extract 7 6) (h #x1d)) #b00)\n  (bvule ((_ extract 5 0) (h #x1d)) #b101101)\n  (= ((_ extract 7 6) (h #x17)) #b00)\n  (bvule ((_ extract 5 0) (h #x17)) #b100111)\n  (= ((_ extract 7 6) (h #x15)) #b00)\n  (bvule ((_ extract 5 0) (h #x15)) #b100101)\n  (= ((_ extract 7 7) (h #x5e)) #b0)\n  (bvule ((_ extract 6 0) (h #x5e)) #b1101110)\n  (= ((_ extract 7 7) (h #x5c)) #b0)\n  (bvule ((_ extract 6 0) (h #x5c)) #b1101100)\n  (= ((_ extract 7 7) (h #x56)) #b0)\n  (bvule ((_ extract 6 0) (h #x56)) #b1100110)\n  (= ((_ extract 7 7) (h #x54)) #b0)\n  (bvule ((_ extract 6 0) (h #x54)) #b1100100)\n  (= ((_ extract 7 6) (h #x1e)) #b00)\n  (bvule ((_ extract 5 0) (h #x1e)) #b101110)\n  (= ((_ extract 7 6) (h #x1c)) #b00)\n  (bvule ((_ extract 5 0) (h #x1c)) #b101100)\n  (= ((_ extract 7 6) (h #x16)) #b00)\n  (bvule ((_ extract 5 0) (h #x16)) #b100110)\n  (= ((_ extract 7 6) (h #x14)) #b00)\n  (bvule ((_ extract 5 0) (h #x14)) #b100100)\n  (bvule (h #xdb) #xeb)\n  (bvule (h #xd9) #xe9)\n  (bvule (h #xd3) #xe3)\n  (bvule (h #xd1) #xe1)\n  (bvule (h #x9b) #xab)\n  (bvule (h #x99) #xa9)\n  (bvule (h #x93) #xa3)\n  (bvule (h #x91) #xa1)\n  (bvule (h #xda) #xea)\n  (bvule (h #xd8) #xe8)\n  (bvule (h #xd2) #xe2)\n  (bvule (h #xd0) #xe0)\n  (bvule (h #x9a) #xaa)\n  (bvule (h #x98) #xa8)\n  (bvule (h #x92) #xa2)\n  (bvule (h #x90) #xa0)\n  (= ((_ extract 7 7) (h #x5b)) #b0)\n  (bvule ((_ extract 6 0) (h #x5b)) #b1101011)\n  (= ((_ extract 7 7) (h #x59)) #b0)\n  (bvule ((_ extract 6 0) (h #x59)) #b1101001)\n  (= ((_ extract 7 7) (h #x53)) #b0)\n  (bvule ((_ extract 6 0) (h #x53)) #b1100011)\n  (= ((_ extract 7 7) (h #x51)) #b0)\n  (bvule ((_ extract 6 0) (h #x51)) #b1100001)\n  (= ((_ extract 7 6) (h #x1b)) #b00)\n  (bvule ((_ extract 5 0) (h #x1b)) #b101011)\n  (= ((_ extract 7 6) (h #x19)) #b00)\n  (bvule ((_ extract 5 0) (h #x19)) #b101001)\n  (= ((_ extract 7 6) (h #x13)) #b00)\n  (bvule ((_ extract 5 0) (h #x13)) #b100011)\n  (= ((_ extract 7 6) (h #x11)) #b00)\n  (bvule ((_ extract 5 0) (h #x11)) #b100001)\n  (= ((_ extract 7 7) (h #x5a)) #b0)\n  (bvule ((_ extract 6 0) (h #x5a)) #b1101010)\n  (= ((_ extract 7 7) (h #x58)) #b0)\n  (bvule ((_ extract 6 0) (h #x58)) #b1101000)\n  (= ((_ extract 7 7) (h #x52)) #b0)\n  (bvule ((_ extract 6 0) (h #x52)) #b1100010)\n  (= ((_ extract 7 7) (h #x50)) #b0)\n  (bvule ((_ extract 6 0) (h #x50)) #b1100000)\n  (= ((_ extract 7 6) (h #x1a)) #b00)\n  (bvule ((_ extract 5 0) (h #x1a)) #b101010)\n  (= ((_ extract 7 6) (h #x18)) #b00)\n  (bvule ((_ extract 5 0) (h #x18)) #b101000)\n  (= ((_ extract 7 6) (h #x12)) #b00)\n  (bvule ((_ extract 5 0) (h #x12)) #b100010)\n  (= ((_ extract 7 6) (h #x10)) #b00)\n  (bvule ((_ extract 5 0) (h #x10)) #b100000)\n  (bvule (h #xed) #xfd)\n  (bvule (h #xe7) #xf7)\n  (bvule (h #xe5) #xf5)\n  (bvule (h #xaf) #xbf)\n  (bvule (h #xad) #xbd)\n  (bvule (h #xa7) #xb7)\n  (bvule (h #xa5) #xb5)\n  (bvule (h #xee) #xfe)\n  (bvule (h #xec) #xfc)\n  (bvule (h #xe6) #xf6)\n  (bvule (h #xe4) #xf4)\n  (bvule (h #xae) #xbe)\n  (bvule (h #xac) #xbc)\n  (bvule (h #xa6) #xb6)\n  (bvule (h #xa4) #xb4)\n  (bvule (h #xeb) #xfb)\n  (bvule (h #xe9) #xf9)\n  (bvule (h #xe3) #xf3)\n  (bvule (h #xe1) #xf1)\n  (bvule (h #xab) #xbb)\n  (bvule (h #xa9) #xb9)\n  (bvule (h #xa3) #xb3)\n  (bvule (h #xa1) #xb1)\n  (bvule (h #xea) #xfa)\n  (bvule (h #xe8) #xf8)\n  (bvule (h #xe2) #xf2)\n  (bvule (h #xe0) #xf0)\n  (bvule (h #xaa) #xba)\n  (bvule (h #xa8) #xb8)\n  (bvule (h #xa2) #xb2)\n  (bvule (h #xa0) #xb0)\n  (= ((_ extract 7 7) (h #x6f)) #b0)\n  (= ((_ extract 7 7) (h #x6d)) #b0)\n  (bvule ((_ extract 6 0) (h #x6d)) #b1111101)\n  (= ((_ extract 7 7) (h #x67)) #b0)\n  (bvule ((_ extract 6 0) (h #x67)) #b1110111)\n  (= ((_ extract 7 7) (h #x65)) #b0)\n  (bvule ((_ extract 6 0) (h #x65)) #b1110101)\n  (= ((_ extract 7 6) (h #x2f)) #b00)\n  (= ((_ extract 7 6) (h #x2d)) #b00)\n  (bvule ((_ extract 5 0) (h #x2d)) #b111101)\n  (= ((_ extract 7 6) (h #x27)) #b00)\n  (bvule ((_ extract 5 0) (h #x27)) #b110111)\n  (= ((_ extract 7 6) (h #x25)) #b00)\n  (bvule ((_ extract 5 0) (h #x25)) #b110101)\n  (= ((_ extract 7 7) (h #x6e)) #b0)\n  (bvule ((_ extract 6 0) (h #x6e)) #b1111110)\n  (= ((_ extract 7 7) (h #x6c)) #b0)\n  (bvule ((_ extract 6 0) (h #x6c)) #b1111100)\n  (= ((_ extract 7 7) (h #x66)) #b0)\n  (bvule ((_ extract 6 0) (h #x66)) #b1110110)\n  (= ((_ extract 7 7) (h #x64)) #b0)\n  (bvule ((_ extract 6 0) (h #x64)) #b1110100)\n  (= ((_ extract 7 6) (h #x2e)) #b00)\n  (bvule ((_ extract 5 0) (h #x2e)) #b111110)\n  (= ((_ extract 7 6) (h #x2c)) #b00)\n  (bvule ((_ extract 5 0) (h #x2c)) #b111100)\n  (= ((_ extract 7 6) (h #x26)) #b00)\n  (bvule ((_ extract 5 0) (h #x26)) #b110110)\n  (= ((_ extract 7 6) (h #x24)) #b00)\n  (bvule ((_ extract 5 0) (h #x24)) #b110100)\n  (= ((_ extract 7 7) (h #x6b)) #b0)\n  (bvule ((_ extract 6 0) (h #x6b)) #b1111011)\n  (= ((_ extract 7 7) (h #x69)) #b0)\n  (bvule ((_ extract 6 0) (h #x69)) #b1111001)\n  (= ((_ extract 7 7) (h #x63)) #b0)\n  (bvule ((_ extract 6 0) (h #x63)) #b1110011)\n  (= ((_ extract 7 7) (h #x61)) #b0)\n  (bvule ((_ extract 6 0) (h #x61)) #b1110001)\n  (= ((_ extract 7 6) (h #x2b)) #b00)\n  (bvule ((_ extract 5 0) (h #x2b)) #b111011)\n  (= ((_ extract 7 6) (h #x29)) #b00)\n  (bvule ((_ extract 5 0) (h #x29)) #b111001)\n  (= ((_ extract 7 6) (h #x23)) #b00)\n  (bvule ((_ extract 5 0) (h #x23)) #b110011)\n  (= ((_ extract 7 6) (h #x21)) #b00)\n  (bvule ((_ extract 5 0) (h #x21)) #b110001)\n  (= ((_ extract 7 7) (h #x6a)) #b0)\n  (bvule ((_ extract 6 0) (h #x6a)) #b1111010)\n  (= ((_ extract 7 7) (h #x68)) #b0)\n  (bvule ((_ extract 6 0) (h #x68)) #b1111000)\n  (= ((_ extract 7 7) (h #x62)) #b0)\n  (bvule ((_ extract 6 0) (h #x62)) #b1110010)\n  (= ((_ extract 7 7) (h #x60)) #b0)\n  (bvule ((_ extract 6 0) (h #x60)) #b1110000)\n  (= ((_ extract 7 6) (h #x2a)) #b00)\n  (bvule ((_ extract 5 0) (h #x2a)) #b111010)\n  (= ((_ extract 7 6) (h #x28)) #b00)\n  (bvule ((_ extract 5 0) (h #x28)) #b111000)\n  (= ((_ extract 7 6) (h #x22)) #b00)\n  (bvule ((_ extract 5 0) (h #x22)) #b110010)\n  (= ((_ extract 7 6) (h #x20)) #b00)\n  (bvule ((_ extract 5 0) (h #x20)) #b110000)\n  (= ((_ extract 7 7) (h #x4b)) #b0)\n  (bvule ((_ extract 6 0) (h #x4b)) #b1011011)\n  (= ((_ extract 7 7) (h #x49)) #b0)\n  (bvule ((_ extract 6 0) (h #x49)) #b1011001)\n  (= ((_ extract 7 7) (h #x43)) #b0)\n  (bvule ((_ extract 6 0) (h #x43)) #b1010011)\n  (= ((_ extract 7 7) (h #x41)) #b0)\n  (bvule ((_ extract 6 0) (h #x41)) #b1010001)\n  (= ((_ extract 7 5) (h #x0b)) #b000)\n  (bvule ((_ extract 4 0) (h #x0b)) #b11011)\n  (= ((_ extract 7 5) (h #x03)) #b000)\n  (bvule ((_ extract 4 0) (h #x03)) #b10011)\n  (= ((_ extract 7 7) (h #x42)) #b0)\n  (bvule ((_ extract 6 0) (h #x42)) #b1010010)\n  (= ((_ extract 7 7) (h #x40)) #b0)\n  (bvule ((_ extract 6 0) (h #x40)) #b1010000)\n  (= ((_ extract 7 5) (h #x02)) #b000)\n  (bvule ((_ extract 4 0) (h #x02)) #b10010)\n  (= ((_ extract 7 5) (h #x0f)) #b000)\n  (= ((_ extract 7 5) (h #x0d)) #b000)\n  (bvule ((_ extract 4 0) (h #x0d)) #b11101)\n  (= ((_ extract 7 5) (h #x0e)) #b000)\n  (bvule ((_ extract 4 0) (h #x0e)) #b11110)\n  (= ((_ extract 7 5) (h #x0c)) #b000)\n  (bvule ((_ extract 4 0) (h #x0c)) #b11100)\n  (= ((_ extract 7 5) (h #x06)) #b000)\n  (bvule ((_ extract 4 0) (h #x06)) #b10110)\n  (= ((_ extract 7 5) (h #x04)) #b000)\n  (bvule ((_ extract 4 0) (h #x04)) #b10100)\n  (= ((_ extract 7 5) (h #x07)) #b000)\n  (bvule ((_ extract 4 0) (h #x07)) #b10111)\n  (= ((_ extract 7 5) (h #x05)) #b000)\n  (bvule ((_ extract 4 0) (h #x05)) #b10101)\n  (bvule (h #x87) #x97)\n  (bvule (h #x89) #x99)\n  (bvule (h #xc9) #xd9)\n  (bvule (h #xcf) #xdf)\n  (bvule (h #xce) #xde)\n  (= ((_ extract 7 7) (h #x4f)) #b0)\n  (bvule ((_ extract 6 0) (h #x4f)) #b1011111)\n  (= ((_ extract 7 7) (h #x4d)) #b0)\n  (bvule ((_ extract 6 0) (h #x4d)) #b1011101)\n  (= ((_ extract 7 7) (h #x47)) #b0)\n  (bvule ((_ extract 6 0) (h #x47)) #b1010111)\n  (= ((_ extract 7 7) (h #x45)) #b0)\n  (bvule ((_ extract 6 0) (h #x45)) #b1010101)\n  (= ((_ extract 7 7) (h #x4c)) #b0)\n  (bvule ((_ extract 6 0) (h #x4c)) #b1011100)\n  (= ((_ extract 7 7) (h #x4e)) #b0)\n  (bvule ((_ extract 6 0) (h #x4e)) #b1011110)\n  (= ((_ extract 7 7) (h #x46)) #b0)\n  (bvule ((_ extract 6 0) (h #x46)) #b1010110)\n  (= ((_ extract 7 7) (h #x44)) #b0)\n  (bvule ((_ extract 6 0) (h #x44)) #b1010100)\n  (bvule (h #xc6) #xd6)\n  (bvule (h #xcd) #xdd)\n  (bvule (h #xcc) #xdc)\n  (bvule (h #x8c) #x9c)\n  (bvule (h #x8e) #x9e)\n  (bvule (h #x86) #x96)\n  (bvule (h #x84) #x94)\n  (bvule (h #x80) #x90)\n  (bvule (h #x82) #x92)\n  (bvule (h #xc2) #xd2)\n  (bvule (h #xc4) #xd4)\n  (bvule (h #xc0) #xd0)\n  (bvule (h #xc7) #xd7)\n  (bvule (h #xc5) #xd5)\n  (bvule (h #x85) #x95)\n  (bvule (h #x8d) #x9d)\n  (bvule (h #x8f) #x9f)\n  (bvule (h #x8b) #x9b)\n  (bvule (h #x83) #x93)\n  (bvule (h #x81) #x91)\n  (bvule (h #xc1) #xd1)\n  (bvule (h #xc3) #xd3)\n  (bvule (h #xcb) #xdb)\n  (bvule (h #xca) #xda)\n  (bvule (h #xc8) #xd8)\n  (bvule (h #x8a) #x9a)\n  (bvule (h #x88) #x98)\n  (= ((_ extract 7 7) (h #x48)) #b0)\n  (bvule ((_ extract 6 0) (h #x48)) #b1011000)\n  (= ((_ extract 7 7) (h #x4a)) #b0)\n  (bvule ((_ extract 6 0) (h #x4a)) #b1011010)\n  (= ((_ extract 7 5) (h #x0a)) #b000)\n  (bvule ((_ extract 4 0) (h #x0a)) #b11010)\n  (= ((_ extract 7 5) (h #x09)) #b000)\n  (bvule ((_ extract 4 0) (h #x09)) #b11001)\n  (= ((_ extract 7 5) (h #x01)) #b000)\n  (bvule ((_ extract 4 0) (h #x01)) #b10001)\n  (= ((_ extract 7 5) (h #x08)) #b000)\n  (bvule ((_ extract 4 0) (h #x08)) #b11000)\n  (= ((_ extract 7 5) (h #x00)) #b000)\n  (bvule ((_ extract 4 0) (h #x00)) #b10000)\n  :precision precise :depth 1)\n)\n",
	"qe_sat_array_forall_index.smt2":                    "(goals\n(goal\n  :precision precise :depth 1)\n)\nsat\n",
	"qe_sat_real_int_nested_exists_canceled.smt2":       "(error \"tactic failed: canceled\")\nunknown\n",
	"fp_parser_ambiguous_constant.smt2":                 "(error \"line 3 column 11: ambiguous constant reference, more than one constant with the same sort, use a qualified expression (as <symbol> <sort>) to disumbiguate x\")\nsat\n(error \"line 8 column 13: Invalid function name. Expecting sort list startig with '(' to disambiguate function name\")\n(error \"line 9 column 13: Invalid function name. Expecting sort list startig with '(' to disambiguate function name\")\n(error \"line 10 column 12: Invalid function name. Expecting sort list startig with '(' to disambiguate function name\")\n(error \"line 11 column 13: Invalid function name. Expecting sort list startig with '(' to disambiguate function name\")\n",
	"fp_query_func_decl_ref_errors.smt2":                "(error \"line 2 column 7: invalid function declaration reference, unknown function foo\")\n(error \"line 3 column 31: invalid function declaration reference, unknown function foo\")\nunsat\n(error \"line 5 column 28: Invalid function name invalid sort, unexpected ')'\")\n(error \"line 6 column 15: Invalid function name. Expecting sort list startig with '(' to disambiguate function name invalid sort, symbol or '_' expected\")\n(error \"line 7 column 14: invalid sort, symbol, '_' or '(' expected\")\n(error \"line 8 column 14: invalid indexed function declaration reference, index expected\")\n(error \"line 9 column 15: invalid indexed function declaration reference, integer or ')' expected\")\n(error \"line 10 column 28: invalid indexed function declaration reference, unknown builtin function foo\")\n(error \"line 11 column 9: invalid indexed function declaration reference, '_' expected\")\n(error \"line 12 column 33: invalid function declaration reference, ')' expected\")\n(error \"line 13 column 7: invalid function declaration reference, symbol or '(' expected\")\n(error \"line 14 column 8: invalid function declaration reference, symbol or '(' expected\")\n",
	"fp_query_builtin_macro_refs.smt2":                  "(error \"line 4 column 10: Invalid query argument, expected uinterpreted function name, but argument is interpreted\")\n(error \"line 5 column 23: Invalid query argument, expected uinterpreted function name, but argument is interpreted\")\n(error \"line 6 column 7: invalid function declaration reference, must provide signature for builtin symbol +\")\n(error \"line 7 column 7: ambiguous function declaration reference, provide full signature to disumbiguate (<symbol> (<sort>*) <sort>) f\")\n(error \"line 8 column 20: invalid function declaration reference, unknown function f\")\n(error \"line 9 column 7: invalid function declaration reference, named expressions (aka macros) cannot be referenced m\")\n(error \"line 10 column 20: invalid function declaration reference, named expressions (aka macros) cannot be referenced m\")\n(error \"line 11 column 21: invalid function declaration reference, unknown function m\")\n(error \"line 12 column 11: Invalid query argument, expected uinterpreted function name, but argument is interpreted\")\n(error \"line 13 column 21: Invalid query argument, expected uinterpreted function name, but argument is interpreted\")\n",
	"parser_error_sort_contexts.smt2":                   "(error \"line 1 column 19: Invalid function declaration invalid sort, unexpected ')'\")\n(error \"line 2 column 17: Parsing function declaration. Expecting sort list '(' invalid sort, symbol or '_' expected\")\n(error \"line 3 column 16: invalid sort, symbol, '_' or '(' expected\")\n(error \"line 4 column 17: invalid sort, symbol, '_' or '(' expected\")\n(error \"line 5 column 18: Invalid constant declaration invalid sort, symbol or '_' expected\")\n(error \"line 6 column 17: Invalid function definition invalid sort, unexpected ')'\")\n(error \"line 7 column 19: invalid sorted variables invalid sort, symbol or '_' expected\")\n(error \"line 8 column 20: invalid sorted variables invalid sort, unexpected ')'\")\n(error \"line 9 column 20: invalid sort, symbol, '_' or '(' expected\")\n(error \"line 11 column 18: Invalid qualified identifier invalid sort, symbol or '_' expected\")\n(error \"line 12 column 36: invalid sort, symbol or '_' expected\")\n(error \"line 13 column 19: invalid sort, symbol or '_' expected\")\n(error \"line 14 column 16: invalid (indexed) identifier, '(_' or symbol expected\")\n",
	"fp_bmc_linear_hyper_res_positions.smt2":            "sat\n(let ((a!1 (forall ((A (_ BitVec 3)) (B (_ BitVec 3)))\n             (=> (and (p B) (= A (bvadd #b001 B)) (not (bvule #b011 B))) (p A)))))\n(let ((a!2 (hyper-res (asserted (=> (p #b010) query!0))\n                      (asserted a!1)\n                      (=> (p #b001) query!0))))\n  ((_ hyper-res 1 0)\n    (hyper-res a!2 (asserted a!1) (=> (p #b000) query!0))\n    (asserted (p #b000))\n    query!0)))\n",
	"fp_pdr_karr_infinite_sorts.smt2":                   "(error \"query failed: Rule contains infinite sorts in rule <null>:\ncnt(0,0,0).\n\")\nunknown\n",
	"fp_pdr_karr_bv_loop_counter.smt2":                  "(error \"query failed: Rule contains infinite sorts in rule <null>:\np(#b00,0).\n\")\nunknown\n",
	"fp_query_params_persist.smt2":                      "sat\n(= (:var 0) #b1)\nq2\nsat\nq3\nsat\nq4\nsat\nq5\nsat\n(= (:var 0) #b1)\nq6\nsat\n(= (:var 0) #b1)\nq7\nsat\n(= (:var 0) #b1)\nq8\nsat\nq9\nsat\n",
	"fp_tab_relation_query.smt2":                        "sat\n",
	"fp_bmc_int_two_queries.smt2":                       "sat\n(let ((a!1 (forall ((A Int) (B Int))\n             (=> (and (p B) (not (<= 3 B)) (= A (+ 1 B))) (p A)))))\n(let ((a!2 (hyper-res (asserted (=> (p 2) query!0))\n                      (asserted a!1)\n                      (=> (p 1) query!0))))\n  ((_ hyper-res 1 0)\n    (hyper-res a!2 (asserted a!1) (=> (p 0) query!0))\n    (asserted (p 0))\n    query!0)))\nsat\n(let ((a!1 (asserted (forall ((A Int)) (=> (p A) (query!1 A))))))\n  ((_ hyper-res 1 0)\n    (hyper-res a!1 (=> (p 0) (query!1 0)))\n    (asserted (p 0))\n    (query!1 0)))\n",
	"fp_clp_int_engine_kernel.smt2":                     "sat\n",
	"fp_clp_requery_after_coi.smt2":                     "sat\nunsat\nunsat\n",
	"fp_clp_context_rules_requery.smt2":                 "sat\nunsat\nunsat\n",
	"fp_clp_nullary_inlined_requery.smt2":               "sat\nunsat\nunsat\nunsat\n",
	"fp_clp_repeat_nullary_fact.smt2":                   "sat\nunsat\n",
	"fp_clp_repeat_mixed_fact.smt2":                     "sat\nsat\n",
	"fp_clp_scale_requery.smt2":                         "sat\nsat\nsat\n",
	"fp_clp_requery_output_hash_order.smt2":             "sat\nsat\nsat\n",
	"fp_tab_requery_rule_manager.smt2":                  "sat\nsat\nsat\n",

	// lra_flush_bound_axioms_introsort_*: QF_LRA scripts (theory_lra) with
	// more than 16 bounds on one variable; theory_lra's flush_bound_axioms
	// sorts them with std::sort(compare_bounds()), the second approved site
	// of the libstdc++ port in smtcore/libstdcxx_sort.go. With
	// sort.SliceStable their models differed from the fork. Keep them green.
	"lra_flush_bound_axioms_introsort_s150.smt2": "sat\n(model \n  (define-fun x () Real\n    (- (/ 1.0 2.0)))\n)\n",
	"lra_flush_bound_axioms_introsort_s30.smt2":  "sat\n(model \n  (define-fun y () Real\n    (- 5.0))\n  (define-fun x () Real\n    (- (/ 15.0 2.0)))\n)\n",
}

// parseErrorScripts are scriptResults vectors whose expected output holds
// parser errors: run returns the first reported error, and the C++ reference
// exits with a nonzero status.
var parseErrorScripts = map[string]bool{
	"parse_errors_expression_texts.smt2":  true,
	"parse_errors_command_arguments.smt2": true,
	"parse_errors_ext_cmd_arity.smt2":     true,
	"declare_map_errors.smt2":             true,
	"macro_name_survives_pop.smt2":        true,
	"output_channel_open_failure.smt2":    true,
	"get_unsat_core_disabled.smt2":        true,
	"sort_constructor_arity_error.smt2":   true,
	"plugins6_declare_rel_arguments.smt2": true,
	// AUDIT.md FUZZ-F5: get_ordinary_relation_plugin's missing plugin.
	"plugins6_external_relation_missing.smt2": true,
	// rlimit_agree2: the escaped optimize() exception is a command error.
	"opt_rlimit_sat_preprocess_escape.smt2": true,

	"opt_lex_exception_objectives_display.smt2": true, // gaps_misc2
	"opt_box_exception_bounds_display.smt2":     true, // gaps_misc2

	// z3 4.7.1 bugs fixed in the fork whose correct output reports a command error.
	"z3_bug_bvarray2uf_quantifier.smt2": true, // apply: not handled by bvarray2uf
	"z3_bug_get_value_max_steps.smt2":   true, // get-value: max. steps exceeded
	// AUDIT.md ast_05-F2: one-Real to_fp is rejected.
	"fpa_to_fp_one_real.smt2": true,

	"rlimit_error_line_source_message.smt2": true, // gaps_misc: source exception text

	"check_sat_assuming_non_literal.smt2": true, // AUDIT.md sat_04-F2

	// AUDIT.md ast_04-F1
	"pp_single_line_sort_mismatch.smt2": true,

	// AUDIT.md ast_07-F3
	"smt2_pp_user_sort_param_error.smt2": true,

	// AUDIT.md ast_05-F2
	"fpa_decl_error_messages.smt2": true,

	// AUDIT.md ast_03-F5
	"quantifier_pattern_nopattern_error.smt2": true,

	// AUDIT.md ast_03-F4
	"datatype_decl_errors.smt2": true,

	// AUDIT.md ast_02-F2
	"bv_zero_width_sort.smt2": true,

	// AUDIT.md ast_02-F1
	"bv_argument_sort_mismatch_message.smt2": true,

	// AUDIT.md ast_01-F1
	"array_decl_error_messages.smt2": true,

	"decl_error_texts_missing_arguments.smt2": true, // AUDIT.md cmd_context_01-F2

	"decl_error_texts_duplicate.smt2": true, // AUDIT.md cmd_context_01-F2

	"error_behavior_immediate_exit.smt2": true, // AUDIT.md parsers_shell_01-F6

	"define_fun_rec_var_body_pop_declare.smt2": true, // AUDIT.md cmd_context_02-F4

	// AUDIT.md interp_02-F4: compute-interpolant reports the command error.
	"interp_unsupported_rule_message.smt2": true,

	"match_non_datatype.smt2":   true,
	"match_pattern_errors.smt2": true,

	"opt_message_texts.smt2": true,

	"assert_effect_before_rparen.smt2":        true,
	"declare_const_effect_before_rparen.smt2": true,
	"define_fun_effect_before_rparen.smt2":    true,
	"define_sort_effect_before_rparen.smt2":   true,
	"set_option_effect_before_rparen.smt2":    true,

	"assert_non_boolean.smt2":       true,
	"quantifier_empty_binders.smt2": true,

	"sat_scc_tr_unknown_param.smt2":                    true,
	"parser_error_unknown_names_qf_lia.smt2":           true,
	"parser_error_unknown_sorts_functions_qf_lia.smt2": true,
	"parser_error_sort_mismatch_qf_lia.smt2":           true,
	"parser_error_application_messages.smt2":           true,
	"parser_error_set_logic_after_init.smt2":           true,
	"fp_parser_ambiguous_constant.smt2":                true,
	"fp_query_func_decl_ref_errors.smt2":               true,
	"fp_query_builtin_macro_refs.smt2":                 true,
	"parser_error_sort_contexts.smt2":                  true,

	"list_predeclared_sort_redeclare_errors.smt2":   true,
	"list_predeclared_ambiguous_nil.smt2":           true,
	"parametric_datatype_constructor_as_print.smt2": true,
	"list_predeclared_legacy_field_error.smt2":      true,

	// AUDIT.md ast_sub_02-F4: the bad nnf mode comes first.
	"nnf_tactic_params.smt2": true,
}

// expectedParseError checks run's error against the first error line of a
// parseErrorScripts vector's expected output.
func expectedParseError(name string, err error) bool {
	if !parseErrorScripts[name] || err == nil {
		return false
	}
	// run returns the first command error; it is usually the first output
	// line, but a command such as get-value can report it after earlier
	// output, nested in its own result list.
	return strings.Contains(scriptResults[name], "(error \""+err.Error()+"\")")
}

func TestSMTLibRunnerScripts(t *testing.T) {
	for name, expected := range scriptResults {
		t.Run(name, func(t *testing.T) {
			script, err := os.ReadFile(filepath.Join("test_vectors", name))
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			err = run(bytes.NewReader(script), &out)
			if sourceDebugMacroCoercionRefusal(t, name, err, &out) {
				return
			}
			if sourceDebugModusPonensRefusal(t, name, err, &out) {
				return
			}
			if sourceDebugQSATDefinitionRefusal(t, name, err, &out) {
				return
			}
			if sourceDebugGoalProofRefusal(t, name, err, &out) {
				return
			}
			if parseErrorScripts[name] && !expectedParseError(name, err) {
				t.Fatal("expected the first parser error", err, out.String())
			}
			if err != nil && !parseErrorScripts[name] {
				t.Fatal(err, out.String())
			}
			if canonicalReferenceOutput(name, out.String()) != canonicalReferenceOutput(name, expected) {
				t.Fatal("Go SMT-LIB result", out.String(), "want", expected)
			}
		})
	}
}

// The native executable is a release build. With proofs, solve-eqs builds
// mk_modus_ponens(asserted a, trans(a = b, b iff false)) whose second fact is
// (= a false), an OP_EQ; ast.cpp:2644 asserts it is implies, iff or oeq in
// source debug builds.
func sourceDebugModusPonensRefusal(t *testing.T, name string, err error, out *bytes.Buffer) bool {
	t.Helper()
	if !ast.ASTSourceDebug || name != "solve_eqs_proof.smt2" {
		return false
	}
	want := "line 8 column 26: " + ast.ErrASTDomain.Error()
	if err == nil || err.Error() != want || out.String() != "(error \""+want+"\")\n" {
		t.Fatalf("source debug modus ponens assertion err=%q output=%q", err, out.String())
	}
	return true
}

// The native executable is a release build. sine_filter.cpp re-asserts the
// kept formulas with a null proof; goal.cpp asserts proofs_enabled() ==
// (pr != 0) in source debug builds (AUDIT.md tactic_top_01-F5).
func sourceDebugGoalProofRefusal(t *testing.T, name string, err error, out *bytes.Buffer) bool {
	t.Helper()
	if !ast.ASTSourceDebug || name != "sine_filter_proofs.smt2" {
		return false
	}
	want := "line 8 column 18: " + ast.ErrASTDomain.Error()
	if err == nil || err.Error() != want || out.String() != "(error \""+want+"\")\n" {
		t.Fatalf("source debug goal proof assertion err=%q output=%q", err, out.String())
	}
	return true
}

// The native executable is a release build. qsat.cpp:626 asserts
// validate_defs("check_sat") in source debug builds: every predicate must
// evaluate (without model completion) to its literal's value. With (div x0 0)
// the literal evaluates to (<= (div 4 0) 2), not false, so the assertion
// fails; the release build never checks it.
func sourceDebugQSATDefinitionRefusal(t *testing.T, name string, err error, out *bytes.Buffer) bool {
	t.Helper()
	column, ok := map[string]string{
		"qe2_div_by_zero_atom.smt2":  "31",
		"qe2_apply_div_by_zero.smt2": "10",
	}[name]
	if !ast.ASTSourceDebug || !ok {
		return false
	}
	want := "line 4 column " + column + ": " + ast.ErrASTDomain.Error()
	if err == nil || err.Error() != want || out.String() != "(error \""+want+"\")\n" {
		t.Fatalf("source debug qsat validate_defs assertion err=%q output=%q", err, out.String())
	}
	return true
}

// The native executable is a release build. Its macro substitution accepts
// Int arguments in Real binders, while rewriter_def.h:49 asserts exact binder
// and replacement sorts in source debug builds, before application coercion.
// The error is reported where pop_app_frame runs mk_app: the closing paren.
func sourceDebugMacroCoercionRefusal(t *testing.T, name string, err error, out *bytes.Buffer) bool {
	t.Helper()
	if !ast.ASTSourceDebug || name != "definition_coercions.smt2" {
		return false
	}
	wantOutput := "(error \"line 3 column 24: " + ast.ErrASTDomain.Error() + "\")\nsat\n"
	if err == nil || err.Error() != "line 3 column 24: "+ast.ErrASTDomain.Error() || out.String() != wantOutput {
		t.Fatalf("source debug macro-binding sort assertion err=%q output=%q", err, out.String())
	}
	return true
}

// Explicitly opt in to the repository's C++ executable. Ordinary Go semantic
// tests use checked-in vectors and do not require a native reference build.
func TestSMTLibRunnerCPPReference(t *testing.T) {
	reference := os.Getenv("G3_CPP_REFERENCE")
	if reference == "" {
		t.Skip("set G3_CPP_REFERENCE to the C++ z3 executable")
	}
	for name := range scriptResults {
		t.Run(name, func(t *testing.T) {
			script, err := os.ReadFile(filepath.Join("test_vectors", name))
			if err != nil {
				t.Fatal(err)
			}
			var goOutput bytes.Buffer
			err = run(bytes.NewReader(script), &goOutput)
			// Source debug builds (g3checked) stop where a C++ SASSERT fails;
			// the reference is a release build, so its output is checked
			// against the expected release result instead.
			debugRefusal := sourceDebugMacroCoercionRefusal(t, name, err, &goOutput) ||
				sourceDebugModusPonensRefusal(t, name, err, &goOutput) ||
				sourceDebugQSATDefinitionRefusal(t, name, err, &goOutput) ||
				sourceDebugGoalProofRefusal(t, name, err, &goOutput)
			if err != nil && !debugRefusal && !expectedParseError(name, err) {
				t.Fatal(err, goOutput.String())
			}
			cmd := exec.Command(reference, "-in")
			cmd.Stdin = bytes.NewReader(script)
			var cppDiagnostics bytes.Buffer
			cmd.Stderr = &cppDiagnostics
			cppOutput, err := cmd.Output()
			if err != nil && !parseErrorScripts[name] {
				t.Fatal("C++ reference", err, string(cppOutput), cppDiagnostics.String())
			}
			if debugRefusal {
				if canonicalOutput(string(cppOutput)) != canonicalOutput(scriptResults[name]) {
					t.Fatal("native macro coercion result", string(cppOutput))
				}
				return
			}
			if canonicalReferenceOutput(name, goOutput.String()) != canonicalReferenceOutput(name, string(cppOutput)) {
				t.Fatalf("Go/C++ mismatch\nGo:\n%s\nC++:\n%s\nC++ diagnostics:\n%s", goOutput.String(), cppOutput, cppDiagnostics.String())
			}
		})
	}
}

// TestTraceLogCPPReference compares the trace=true AST log of g3 and the C++
// reference byte for byte. The log records every [mk-app] with its AST id, so
// it checks that expr_ref lifetimes (and so id recycling) follow the source.
// AUDIT.md FUZZ_B-F9: dom-simplify released nothing until the end of the pass.
func TestTraceLogCPPReference(t *testing.T) {
	reference := os.Getenv("G3_CPP_REFERENCE")
	if reference == "" {
		t.Skip("set G3_CPP_REFERENCE to the C++ z3 executable")
	}
	for _, name := range []string{
		"dom_simplify_trace_lifetimes.smt2",
		"bvarray2uf_shared_store.smt2",           // FUZZ_C-F1
		"purify_arith_mod_div_shared.smt2",       // FUZZ_C-F3
		"purify_arith_div_constraint_order.smt2", // FUZZ_C-F7
		"purify_arith_zero_power_order.smt2",     // FUZZ_C-F7
		"qe2_apply_div_by_zero.smt2",             // FUZZ_C-F4
		"cofactor_term_ite_trace_ids.smt2",       // FUZZ_H-F6
		"arith_mod_self_build_order.smt2",        // FUZZ_D-F6
		"purify_root_power_order.smt2",           // tactic_arith_03-F10
		"purify_asin_proof_order.smt2",           // tactic_arith_03-F10
		"purify_root_object_order.smt2",          // tactic_arith_03-F10
		"tseitin_core_failure_state.smt2",        // failed core run keeps its imp state
	} {
		t.Run(name, func(t *testing.T) {
			input, err := filepath.Abs(filepath.Join("test_vectors", name))
			if err != nil {
				t.Fatal(err)
			}
			if ast.ASTSourceDebug && name == "qe2_apply_div_by_zero.smt2" {
				// qsat.cpp:626 validate_defs SASSERT fails in source debug
				// builds (see sourceDebugQSATDefinitionRefusal), so g3 stops
				// before the run the release reference traces.
				t.Skip("source debug build refuses at the qsat validate_defs assertion")
			}
			dir := t.TempDir()
			goLog, cppLog := filepath.Join(dir, "g3.log"), filepath.Join(dir, "z3.log")
			var goOutput bytes.Buffer
			if err = runArguments([]string{"trace=true", "trace_file_name=" + goLog, input}, strings.NewReader(""), &goOutput); err != nil {
				t.Fatal(err, goOutput.String())
			}
			cppOutput, err := exec.Command(reference, "trace=true", "trace_file_name="+cppLog, input).CombinedOutput()
			if err != nil {
				t.Fatal("C++ reference", err, string(cppOutput))
			}
			if goOutput.String() != string(cppOutput) {
				t.Fatalf("Go/C++ output mismatch\nGo:\n%s\nC++:\n%s", goOutput.String(), cppOutput)
			}
			got, err := os.ReadFile(goLog)
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(cppLog)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("Go/C++ trace log mismatch\nGo:\n%s\nC++:\n%s", got, want)
			}
		})
	}
}

func canonicalReferenceOutput(name, output string) string {
	if name == "sequence_word_equations_relations.smt2" {
		// The fifth scope, (str.contains "abc" x) with |x| = 2, has two models,
		// "ab" and "bc". Which one is printed depends on search state carried
		// over from earlier scopes (z3 4.7.1 itself prints either, depending on
		// which earlier scopes ran). The Go seq theory does not yet follow
		// theory_seq's unit decomposition (a TRACE build shows z3 creating
		// (= "a" (seq.unit #x61)) atoms in the first scope that Go does not),
		// so its choice can differ. Accept exactly the valid models there.
		lines := strings.Split(output, "\n")
		models := 0
		for i, line := range lines {
			if strings.HasPrefix(line, "((x ") {
				models++
				if models == 4 && (line == "((x \"ab\"))" || line == "((x \"bc\"))") {
					lines[i] = "((x <length-2 substring of \"abc\">))"
				}
			}
		}
		output = strings.Join(lines, "\n")
	}
	if name == "fixedpoint_pdr_sliced_trace.smt2" || name == "fixedpoint_pdr_sliced_compound_tail.smt2" || name == "fixedpoint_pdr_sliced_compound_head.smt2" {
		// Native relation-query setup first allocates a synthetic query
		// predicate, while Go's public declaration-query surface does not.
		// The resulting slice fresh-ID offset is nonsemantic.
		output = strings.NewReplacer("P!slice!0", "P!slice!#", "P!slice!1", "P!slice!#").Replace(output)
	}
	if name == "fp_spacer_array_instantiation.smt2" {
		// dl_mk_array_instantiation.cpp writes its complete input/output rule
		// dumps to stdout unconditionally. Compare the actual command response
		// while retaining the native executable as the semantic oracle.
		var responses []string
		for _, line := range strings.Split(output, "\n") {
			line = strings.TrimSpace(line)
			if line == "sat" || line == "unsat" || line == "unknown" {
				responses = append(responses, line)
			}
		}
		return strings.Join(responses, "\n")
	}
	if name == "difference_shortcut_cores_real.smt2" || name == "difference_shortcut_cores_int.smt2" {
		// Conflict analysis stores core labels in an unordered declaration map.
		// Compare exact membership within each core, keeping every result/scope.
		lines := strings.Split(strings.TrimSpace(output), "\n")
		for i, line := range lines {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "(") && strings.HasSuffix(line, ")") {
				labels := strings.Fields(line[1 : len(line)-1])
				sort.Strings(labels)
				line = "(" + strings.Join(labels, " ") + ")"
			}
			lines[i] = line
		}
		return strings.Join(lines, "\n")
	}

	if name == "sat_cores.smt2" {
		// Source dep2asm is an unordered obj_map. This vector requires all
		// three labels, so compare the exact core membership, not hash order.
		fields := strings.Fields(strings.NewReplacer("(", " ", ")", " ").Replace(output))
		if len(fields) == 4 && fields[0] == "unsat" {
			sort.Strings(fields[1:])
			return strings.Join(fields, " ")
		}
	}
	return canonicalOutput(output)
}

// Keep this reference limitation separate from the agreement set. Direct smt
// inherits QF_LIA after pb2bv has introduced BV terms, so the release reference
// omits the required BV theory and can return an invalid integer model. The
// corresponding ALL vector checks the complete mixed-theory model in Go/C++;
// source QF_IDL's eventual strategy instead bit-blasts before its SAT backend.
func TestSMTLibRunnerPB2BVArithmeticLogicReferenceGap(t *testing.T) {
	reference := os.Getenv("G3_CPP_REFERENCE")
	if reference == "" {
		t.Skip("set G3_CPP_REFERENCE to prebuilt z3")
	}
	script, err := os.ReadFile(filepath.Join("test_vectors", "pb2bv_qflia_direct_smt_reference_gap.smt2"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(reference, "-in")
	cmd.Stdin = bytes.NewReader(script)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatal(err, string(output))
	}
	want := "sat\n(((>= (+ (* 2 x) (* 3 y) (* 5 z) (* 7 w)) 17) false))\n"
	if canonicalOutput(string(output)) != canonicalOutput(want) {
		t.Fatalf("reference logic-profile behavior changed; reassess this isolated gap: %s", output)
	}
}

// The native combined solver uses its strategic tactic pipeline before the
// incremental core is selected. Preserve that nonincremental LIRA route while
// the matching incremental UTVPI variant intentionally remains unknown.
func TestSMTLibRunnerUTVPINonincrementalStrategy(t *testing.T) {
	script, err := os.ReadFile(filepath.Join("test_vectors", "utvpi_mixed_sum_model.smt2"))
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := run(bytes.NewReader(script), &output); err != nil {
		t.Fatal(err, output.String())
	}
	if canonicalOutput(output.String()) != "sat" {
		t.Fatal("ALL did not select the quantifier-free LIRA strategy", output.String())
	}
	if reference := os.Getenv("G3_CPP_REFERENCE"); reference != "" {
		cmd := exec.Command(reference, "-in")
		cmd.Stdin = bytes.NewReader(script)
		native, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(err, string(native))
		}
		if canonicalOutput(string(native)) != "sat" {
			t.Fatal("native strategic-solver result changed", string(native))
		}
	}
}

// Preserve whitespace inside quoted names and strings; only printer layout
// outside token spellings may differ between the two executables.
func canonicalOutput(text string) string {
	var out strings.Builder
	var quoted byte
	escape, space := false, false
	for i := 0; i < len(text); i++ {
		c := text[i]
		if quoted != 0 {
			out.WriteByte(c)
			if quoted == '"' && c == '"' && i+1 < len(text) && text[i+1] == '"' {
				out.WriteByte(text[i+1])
				i++
				continue
			}
			if c == quoted && !escape {
				quoted = 0
			}
			escape = quoted == '|' && c == '\\'
			continue
		}
		if c == ' ' || c == '\n' || c == '\r' || c == '\t' {
			space = out.Len() != 0
			continue
		}
		if space {
			out.WriteByte(' ')
			space = false
		}
		out.WriteByte(c)
		if c == '"' || c == '|' {
			quoted = c
			escape = false
		}
	}
	return out.String()
}

func TestSMTLibRunnerProofScript(t *testing.T) {
	for _, name := range []string{"reset_proof_sessions.smt2", "proof.smt2", "assertion_conflict_proof.smt2", "check_phase_repeated_proof.smt2", "recursive_sum_proof.smt2", "datatype_constructor_conflict_proof.smt2", "string_literal_proof.smt2", "datatype_cycle_proof.smt2", "datatype_update_equality_proof.smt2", "datatype_metadata_proof.smt2", "closest_theory_variables_proof.smt2", "pb_native_watches_proof.smt2", "pb_simplex_proof.smt2"} {
		t.Run(name, func(t *testing.T) { testSMTLibProofScript(t, name) })
	}
}

func testSMTLibProofScript(t *testing.T, name string) {
	t.Helper()
	script, err := os.ReadFile(filepath.Join("test_vectors", name))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err = run(bytes.NewReader(script), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "unsat\n") || !strings.Contains(out.String(), "(asserted") || !strings.Contains(out.String(), "false)") {
		t.Fatal("missing proof output", out.String())
	}
	if name == "reset_proof_sessions.smt2" && !completeResetProofSessions(out.String()) {
		t.Fatal("reset lost one of the two complete proof sessions", out.String())
	}
	if name == "string_literal_proof.smt2" && !strings.Contains(out.String(), `"quoted""text"`) {
		t.Fatal("proof lost its source quoted string literal", out.String())
	}
	if reference := os.Getenv("G3_CPP_REFERENCE"); reference != "" {
		cmd := exec.Command(reference, "-in")
		cmd.Stdin = bytes.NewReader(script)
		value, err := cmd.CombinedOutput()
		if err != nil || !strings.HasPrefix(string(value), "unsat\n") || !strings.Contains(string(value), "(asserted") || !strings.Contains(string(value), "false)") {
			t.Fatal("C++ proof output", string(value), err)
		}
		if name == "reset_proof_sessions.smt2" && !completeResetProofSessions(string(value)) {
			t.Fatal("C++ reset lost one of the two complete proof sessions", string(value))
		}
		if name == "string_literal_proof.smt2" && !strings.Contains(string(value), `"quoted""text"`) {
			t.Fatal("C++ proof lost its source quoted string literal", string(value))
		}
	}
}

func completeResetProofSessions(output string) bool {
	sections := strings.Split(output, "unsat\n")
	if len(sections) != 3 || sections[0] != "" {
		return false
	}
	for _, proof := range sections[1:] {
		if !strings.Contains(proof, "(asserted") || !strings.Contains(proof, "false)") {
			return false
		}
	}
	return true
}

// The retained C++ backend gives up on the unbounded satisfiable scopes in
// proof mode. Preserve this case separately from strict output comparisons;
// x=p=q=0 is an independently checked rational witness for those scopes.
func TestSMTLibRunnerNestedUnboundedProofModeReferenceUnknown(t *testing.T) {
	script, err := os.ReadFile(filepath.Join("test_vectors", "nested_bound_dependency_scopes.smt2"))
	if err != nil {
		t.Fatal(err)
	}
	unbounded := strings.Replace(string(script), "(assert (>= x 2.0))\n", "", 1)
	var out bytes.Buffer
	if err = run(strings.NewReader(unbounded), &out); err != nil {
		t.Fatal(err)
	}
	// With proofs, the SMT-LIB front end uses the plain SMT solver
	// (produce_interpolants is a synonym of produce_proofs), which answers
	// unknown here, as the C++ binary does.
	if canonicalOutput(out.String()) != canonicalOutput("unsat\nunknown\nunsat\nunknown\n") {
		t.Fatal(out.String())
	}
	if reference := os.Getenv("G3_CPP_REFERENCE"); reference != "" {
		for _, entry := range []struct{ script, expected string }{
			{unbounded, "unsat\nunknown\nunsat\nunknown\n"},
			{strings.Replace(unbounded, "(push 1)", "(assert (= x 0.0))\n(push 1)", 1), "unsat\nsat\nunsat\nsat\n"},
		} {
			cmd := exec.Command(reference, "-in")
			cmd.Stdin = strings.NewReader(entry.script)
			value, err := cmd.CombinedOutput()
			if err != nil || canonicalOutput(string(value)) != canonicalOutput(entry.expected) {
				t.Fatal("C++ unbounded scope or zero witness", string(value), err)
			}
		}
	}
}

func TestSMTLibRunnerCommandLine(t *testing.T) {
	for _, args := range [][]string{{"-in"}, {"-smt2", "test_vectors/uf_congruence.smt2"}, {"-file:test_vectors/uf_congruence.smt2"}, {"--", "test_vectors/uf_congruence.smt2"}} {
		var out bytes.Buffer
		if err := runArguments(args, strings.NewReader("(assert false)(check-sat)"), &out); err != nil {
			t.Fatal(args, err)
		}
		if out.String() != "unsat\n" {
			t.Fatal(args, out.String())
		}
	}
	for _, args := range [][]string{nil, {"-in", "test_vectors/uf_congruence.smt2"}} {
		var out bytes.Buffer
		if err := runArguments(args, strings.NewReader(""), &out); err == nil {
			t.Fatal("invalid frontend selection accepted", args)
		}
	}
	var out bytes.Buffer
	if err := runArguments([]string{"proof=true", "-in"}, strings.NewReader("(assert false)(check-sat)(get-proof)"), &out); err != nil {
		t.Fatal("source command-line parameter refresh", err)
	}
	if !strings.HasPrefix(out.String(), "unsat\n") || !strings.Contains(out.String(), "asserted") {
		t.Fatal(out.String())
	}

	const statisticsScript = "(assert false)(check-sat)"
	out.Reset()
	if err := runArguments([]string{"-st", "-in"}, strings.NewReader(statisticsScript), &out); err != nil {
		t.Fatal("statistics command line", err)
	}
	if !strings.HasPrefix(out.String(), "unsat\n(") || !strings.Contains(out.String(), ":time") || !strings.Contains(out.String(), ":total-time") || !strings.HasSuffix(out.String(), ")\n") {
		t.Fatal("statistics output", out.String())
	}
	if reference := os.Getenv("G3_CPP_REFERENCE"); reference != "" {
		cmd := exec.Command(reference, "-st", "-in")
		cmd.Stdin = strings.NewReader(statisticsScript)
		native, err := cmd.CombinedOutput()
		if err != nil || !strings.HasPrefix(string(native), "unsat\n(") || !strings.Contains(string(native), ":time") || !strings.Contains(string(native), ":total-time") {
			t.Fatal("native statistics output", err, string(native))
		}
	}
	out.Reset()
	if err := runArguments([]string{"-ist", "-in"}, strings.NewReader(statisticsScript), &out); err != nil || out.String() != "unsat\n" {
		t.Fatal("internal statistics must remain inert for SMT-LIB", err, out.String())
	}
}

// The retained C++ executable can return models violating p and (or a b)
// after changing relevancy from 0 to 2. Keep this case outside the strict
// comparison table: require valid Go models and expose the reference defect.
// The fork's backport of upstream z3 5dfe4a4b4 keeps relevancy from being
// raised after setup, so models stay valid (z3 4.7.1 printed p = false).
func TestSMTLibRunnerRelevancyUpdatesKeepModelsValid(t *testing.T) {
	script, err := os.ReadFile(filepath.Join("test_vectors", "relevancy_update_scopes.smt2"))
	if err != nil {
		t.Fatal(err)
	}
	valid := "sat\n((p true) ((or a b) true))\nsat\n((p true) ((or a b) true))\nsat\n((p true) ((or a b) true))\nunsat\nsat\n((p true) ((or a b) true))\n"
	var out bytes.Buffer
	if err = run(bytes.NewReader(script), &out); err != nil {
		t.Fatal(err, out.String())
	}
	if canonicalOutput(out.String()) != canonicalOutput(valid) {
		t.Fatal("Go model violates an active assertion after option update or pop", out.String())
	}
	if reference := os.Getenv("G3_CPP_REFERENCE"); reference != "" {
		cmd := exec.Command(reference, "-in")
		cmd.Stdin = bytes.NewReader(script)
		value, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal("C++ reference", err, string(value))
		}
		if canonicalOutput(string(value)) == canonicalOutput(valid) {
			return // A reference with the model defect fixed agrees with Go.
		}
		knownDefect := "sat\n((p true) ((or a b) true))\nsat\n((p false) ((or a b) false))\nsat\n((p false) ((or a b) false))\nunsat\nsat\n((p false) ((or a b) false))\n"
		if canonicalOutput(string(value)) != canonicalOutput(knownDefect) {
			t.Fatal("unexpected C++ option-update behavior", string(value))
		}
		t.Log("C++ reference returned models violating asserted formulas after the relevancy update; Go models remain valid")
	}
}

// TestMPSPrintModelOrder: AUDIT.md util_lp_06-F1. lp_solver::print_model
// walks std::unordered_map<std::string, unsigned> m_names_to_columns, which
// fill_solver_on_columns filled while walking mps_reader's m_columns; the
// "column values" lines follow libstdc++'s node order, not sorted names.
// The expected text is build/z3's output for the vector.
func TestMPSPrintModelOrder(t *testing.T) {
	input := filepath.Join("test_vectors", "lp_mps_print_model_order.mps")
	want := "extended A[3,9]\nstatus is OPTIMAL\nobjective = 0\ncolumn values\nXONE = 2\nBETA = 3\nYTWO = -1\nGAMMA = 0\nZTHREE = 6\nALPHA = 3\n"
	var out bytes.Buffer
	if err := runArguments([]string{input}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err, out.String())
	}
	if out.String() != want {
		t.Fatalf("g3 output\n%s\nwant\n%s", out.String(), want)
	}
	if reference := os.Getenv("G3_CPP_REFERENCE"); reference != "" {
		cpp, err := exec.Command(reference, input).CombinedOutput()
		if err != nil {
			t.Fatal(err, string(cpp))
		}
		if !bytes.Equal(out.Bytes(), cpp) {
			t.Fatalf("Go/C++ mismatch\nGo:\n%s\nC++:\n%s", out.String(), cpp)
		}
	}
}

func TestNLSATConflictDistinguishesRealRoots(t *testing.T) {
	// The native 4.7.1 solver can exclude both roots after trying only
	// the negative one. The positive roots are an explicit satisfying model.
	input, err := os.ReadFile(filepath.Join("test_vectors", "nlsat_disconnected_resultant_roots.smt2"))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(bytes.NewReader(input), &out); err != nil {
		t.Fatal(err, out.String())
	}
	const want = "sat\n(((> x 0) true)\n ((> y 0) true))\nunsat\nsat\n"
	if got := out.String(); got != want {
		t.Fatalf("root selection, model and scoped conflict: got %q, want %q", got, want)
	}
}
