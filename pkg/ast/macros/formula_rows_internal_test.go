package macros

import "testing"

// take prefers the narrowest retained buffer that fits, so a wide buffer
// stays available for the next wide batch.
func TestFormulaRowsTakePrefersNarrowestFit(t *testing.T) {
	var rows FormulaRows
	for _, width := range []int{64, 4, 16} {
		rows.give(make([]Formula, 0, width))
	}
	if got := rows.take(10); cap(got) != 16 || len(got) != 0 {
		t.Fatalf("take(10) returned cap %d len %d", cap(got), len(got))
	}
	if got := rows.take(100); cap(got) != 100 || rows.n != 2 {
		t.Fatalf("take(100) returned cap %d with %d retained", cap(got), rows.n)
	}
	if got := rows.take(0); cap(got) != 4 {
		t.Fatalf("take(0) returned cap %d", cap(got))
	}
	if got := rows.take(1); cap(got) != 64 || rows.n != 0 {
		t.Fatalf("take(1) returned cap %d with %d retained", cap(got), rows.n)
	}
	if got := rows.take(0); got != nil {
		t.Fatal("an empty recycler allocated storage for zero rows")
	}
}

// A full recycler keeps its widest buffers and never grows past its bound.
func TestFormulaRowsGiveKeepsWidestWhenFull(t *testing.T) {
	var rows FormulaRows
	for width := 1; width <= formulaRowsRetained; width++ {
		rows.give(make([]Formula, width, 8*width))
	}
	rows.give(make([]Formula, 0, 4)) // narrower than every retained buffer
	rows.give(make([]Formula, 0, 100))
	rows.give(nil)
	if rows.n != formulaRowsRetained {
		t.Fatalf("retained %d buffers", rows.n)
	}
	seen := map[int]bool{}
	for i := 0; i < rows.n; i++ {
		if len(rows.free[i]) != 0 {
			t.Fatal("retained a buffer with visible rows")
		}
		seen[cap(rows.free[i])] = true
	}
	for _, width := range []int{16, 24, 32, 100} {
		if !seen[width] {
			t.Fatalf("lost the buffer of width %d: %v", width, seen)
		}
	}
	rows.Release()
	if rows.n != 0 {
		t.Fatal("Release kept its count")
	}
	for _, kept := range rows.free {
		if kept != nil {
			t.Fatal("Release kept storage")
		}
	}
	(*FormulaRows)(nil).Release()
}
