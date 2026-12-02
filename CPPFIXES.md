# C++ fork fixes

## String replacement on an empty input

The sequence rewriter folded `(str.replace "" p "x")` to `""` for a symbolic pattern. With `p = ""`, replacement at the first empty match gives `"x"`, and the old fold could make a satisfiable assertion unsatisfiable. The rewriter now requires a known literal pattern for the empty-input shortcut. The native regression is `z3_4_7_1_replace_empty_base`.

## Sequence extraction at the boundaries

A 32-bit addition wrapped when extracting from position 1 with length 4294967295. Both the fork and the port returned an empty string for `(str.substr "abc" 1 4294967295)`. They now clamp the count to the remaining suffix before adding the offset. Extraction at or past the end of a sequence of units also produced a zero-argument concatenation and raised an exception. Both rewriters now construct the empty sequence of the input sort. The shared command-line vector is `seq_extract_constant_position_bounds.smt2`.

## Literal overlaps in sequence containment

The leading-fragment test compared two suffixes. It discarded `"a"` from `(str.contains (str.++ "a" x) "ab")`, losing the match when `x = "b"`. Both ends also discarded fragments that contained an entire literal from a multipart needle. Trimming now checks for a complete occurrence and compares the suffix on one side of the boundary with the prefix on the other. The shared solver regression is `seq_contains_literal_overlap.smt2`.

## Distinctness of singleton sequences

Two singleton sequences are provably distinct when their elements are provably distinct. The sequence plugin used the identities of the enclosing terms, so even `(seq.unit a)` and `(seq.unit true)` were considered distinct for a Boolean variable `a`. The plugin now asks the AST manager about the elements. The shared regression `seq_contains_symbolic_unit.smt2` checks the satisfying assignment `a = true`.

## Containment across sequence segments

The rewriter treated a failed subsequence search over AST handles as a failed substring search over constant strings. It now compares the decoded strings, including matches across literal boundaries. It also checks every segment before expanding containment into element equalities. Checking only the last segment made a singleton appear unable to contain a symbolic needle assigned the empty sequence. The shared solver regression is `seq_contains_variable_width.smt2`.

## Equality of integer-to-string conversions

All negative integers convert to the empty string. Equating their integer arguments directly made two distinct negative integers a contradiction. Both rewriters now compare the integer arguments after mapping negatives to the same sentinel used by the string-to-integer round trip. A nonempty literal must be a canonical unsigned decimal to equal a conversion. The shared solver regression `seq_itos_equality.smt2` checks negative pairs, mixed signs, the empty string and the impossible output `"-1"`.

## Optional regular expressions

The optional automaton for the empty language rejected the empty word. For other languages, an epsilon transition to an existing final state could also accept words reachable from that state alone. For example, the automaton for `(ab*)?` accepted `b`. Both implementations now make the initial state accepting, introducing a fresh start when incoming transitions could reach it again. The native regression is `z3_4_7_1_optional_empty_language`.
