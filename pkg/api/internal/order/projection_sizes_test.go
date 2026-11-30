package order

import "testing"

func TestReserveSizeAddsHeadroomWithinLimit(t *testing.T) {
	for _, tc := range []struct{ n, limit, want int }{
		{0, 100, 0}, {-3, 100, 0}, {1, 100, 5}, {16, 100, 24}, {400, 12_001, 504},
		{90, 100, 100}, {20_000, 12_001, 12_001},
	} {
		if got := reserveSize(tc.n, tc.limit); got != tc.want {
			t.Fatalf("reserveSize(%d, %d) = %d, want %d", tc.n, tc.limit, got, tc.want)
		}
	}
}

// Remembered sizes change only capacities. The projection starts with the
// same sentinel rows and empty maps as an ordinary one.
func TestSizedGroundProjectionStartsEmpty(t *testing.T) {
	plain := newSizedGroundProjection(nil, 7, nil)
	if len(plain.input) != 1 || len(plain.terms) != 1 || plain.sourceIDs == nil || plain.compiler.ceiling != 7 {
		t.Fatal("a projection without remembered sizes is not the ordinary projection")
	}
	empty := newSizedGroundProjection(nil, 7, &ProjectionSizes{})
	if cap(empty.input) != cap(plain.input) || cap(empty.terms) != cap(plain.terms) {
		t.Fatal("empty remembered sizes reserved storage")
	}
	sizes := ProjectionSizes{input: 400, children: 900, terms: 300, arguments: 500, sources: 399, symbols: 80, applications: 280}
	g := newSizedGroundProjection(nil, 1_000_000, &sizes)
	if len(g.input) != 1 || g.input[0] != (projectionNode{}) || len(g.terms) != 1 || g.terms[0] != (groundApplication{}) {
		t.Fatal("a sized projection lost its sentinel rows")
	}
	if len(g.children) != 0 || len(g.arguments) != 0 || len(g.sourceIDs) != 0 || len(g.symbols) != 0 ||
		len(g.applications) != 0 || len(g.constants) != 0 || g.compiler.ceiling != 500_000 {
		t.Fatal("a sized projection did not start empty")
	}
	if cap(g.input) != 504 || cap(g.children) != 1129 || cap(g.terms) != 379 || cap(g.arguments) != 629 {
		t.Fatalf("reserved %d inputs, %d edges, %d terms, %d arguments", cap(g.input), cap(g.children), cap(g.terms), cap(g.arguments))
	}
	huge := ProjectionSizes{input: 1 << 30, children: 1 << 30, terms: 1 << 30, arguments: 1 << 30}
	g = newSizedGroundProjection(nil, 1, &huge)
	if cap(g.input) != projectionInputLimit || cap(g.terms) != projectionTermLimit ||
		cap(g.children) != 4*projectionInputLimit || cap(g.arguments) != 4*projectionTermLimit {
		t.Fatal("a reservation exceeded the projection limits")
	}
	var recorded ProjectionSizes
	g.input, g.children = g.input[:10], g.children[:20]
	g.sourceIDs[g.input[0].expr] = 1
	recorded.record(&g)
	if recorded.input != 10 || recorded.children != 20 || recorded.terms != 1 || recorded.sources != 1 {
		t.Fatalf("recorded %+v", recorded)
	}
	(*ProjectionSizes)(nil).record(&g)
}
