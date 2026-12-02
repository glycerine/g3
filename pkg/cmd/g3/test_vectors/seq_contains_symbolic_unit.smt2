(declare-const a Bool)
(assert a)
(assert (seq.contains (seq.unit a) (seq.unit true)))
(check-sat)
