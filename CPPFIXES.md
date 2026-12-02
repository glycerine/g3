# C++ fork fixes

## String replacement on an empty input

The sequence rewriter folded `(str.replace "" p "x")` to `""` for a symbolic pattern. With `p = ""`, replacement at the first empty match gives `"x"`, and the old fold could make a satisfiable assertion unsatisfiable. The rewriter now requires a known literal pattern for the empty-input shortcut. The native regression is `z3_4_7_1_replace_empty_base`.
