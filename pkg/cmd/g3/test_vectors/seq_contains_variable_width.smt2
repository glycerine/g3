(declare-const x (Seq Int))
(assert (= x (as seq.empty (Seq Int))))
(assert (seq.contains (seq.unit 1) x))
(check-sat)
