package ast

import (
	"fmt"
	"sync"
	"testing"
)

func activityRecycleKeys(t testing.TB, m *ASTManager, n int) []ASTHandle {
	t.Helper()
	sort, err := m.MkBoolSort()
	astTestMust(t, err)
	keys := make([]ASTHandle, n)
	for i := range keys {
		keys[i], err = m.MkVar(uint32(i), sort)
		astTestMust(t, err)
		astTestPin(t, m, keys[i])
	}
	return keys
}

// activityRecycleOrder fills a new cache and returns the keys in the table's
// release order together with its layout.
func activityRecycleOrder(m *ASTManager, keys []ASTHandle) (order []astNodeRef, slots, size int32, err error) {
	c, err := NewActivityCache(m, nil)
	if err != nil {
		return nil, 0, 0, err
	}
	for i, k := range keys {
		if err = c.Insert(k, keys[(i+1)%len(keys)]); err != nil {
			return nil, 0, 0, err
		}
	}
	for i, k := range keys {
		got, err := c.Find(k)
		if err != nil || got != keys[(i+1)%len(keys)] {
			return nil, 0, 0, fmt.Errorf("key %d maps to %v: %v", i, got, err)
		}
	}
	if len(keys) != 0 {
		slots, size = c.table.slots, c.table.size
		err = c.table.each(func(e *astActivityEntry) error {
			order = append(order, e.key)
			return nil
		})
		if err != nil {
			return nil, 0, 0, err
		}
	}
	return order, slots, size, c.Close()
}

// A cache built on recycled storage has the same slots, chains and release
// order as one built on new storage, for tables narrower and wider than the
// storage it inherited.
func TestActivityCacheRecycledStorageKeepsTableOrder(t *testing.T) {
	warm := astTestManager(t)
	const most = 300
	warmKeys := activityRecycleKeys(t, warm, most)
	refs := func(m *ASTManager, h ASTHandle) uint32 { n, e := m.GetRefCount(h); astTestMust(t, e); return n }
	before := refs(warm, warmKeys[0])
	for _, n := range []int{1, 60, 3, 200, 9, 0, 33, 64, 65, 300, 17, 60} {
		// A new manager per width never has recycled storage for it.
		control := astTestManager(t)
		want, wantSlots, wantSize, err := activityRecycleOrder(control, activityRecycleKeys(t, control, n))
		astTestMust(t, err)
		got, slots, size, err := activityRecycleOrder(warm, warmKeys[:n])
		astTestMust(t, err)
		if slots != wantSlots || size != wantSize || len(got) != len(want) {
			t.Fatalf("width %d: recycled table has %d slots and %d entries, new table %d and %d", n, slots, size, wantSlots, wantSize)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("width %d: release order differs at %d: %v, want %v", n, i, got[i], want[i])
			}
		}
		if n != 0 && len(warm.activityFree) == 0 {
			t.Fatalf("width %d: closing the cache recycled nothing", n)
		}
	}
	if after := refs(warm, warmKeys[0]); after != before {
		t.Fatalf("recycling changed a key's reference count from %d to %d", before, after)
	}
	// A recycled table starts empty: earlier keys are absent.
	c, err := NewActivityCache(warm, nil)
	astTestMust(t, err)
	astTestMust(t, c.Insert(warmKeys[5], warmKeys[6]))
	if !c.table.recycled || c.table.size != 1 {
		t.Fatal("the cache did not start on recycled storage with one entry")
	}
	for i, k := range warmKeys[:64] {
		got, err := c.Find(k)
		astTestMust(t, err)
		if want := (ASTHandle{}); i != 5 && got != want {
			t.Fatalf("recycled storage exposed a stale entry for key %d", i)
		}
	}
	astTestMust(t, c.Close())
}

// The manager retains a bounded amount of narrow storage, and a cache that
// lives on new storage keeps a single spare.
func TestActivityCacheRecyclingIsBounded(t *testing.T) {
	m := astTestManager(t)
	keys := activityRecycleKeys(t, m, 400)
	var caches []*ActivityCache
	for i := 0; i < 3*activityFreeSets; i++ {
		c, err := NewActivityCache(m, nil)
		astTestMust(t, err)
		for j, k := range keys[:20+30*i] {
			astTestMust(t, c.Insert(k, keys[j]))
		}
		if c.table.recycled || c.table.small != nil {
			t.Fatal("a cache on new storage kept a second spare")
		}
		caches = append(caches, c)
	}
	for _, c := range caches {
		astTestMust(t, c.Close())
		astTestMust(t, c.Close())
	}
	if len(m.activityFree) != activityFreeSets {
		t.Fatalf("retained %d sets, want %d", len(m.activityFree), activityFreeSets)
	}
	cells := 0
	for _, e := range m.activityFree {
		for _, a := range [...][]activityChashCell{e.table.spare, e.table.small} {
			if cap(a) > activityFreeCells {
				t.Fatalf("retained a table array of %d cells", cap(a))
			}
			cells += cap(a)
		}
		if e.table.cells != nil || e.table.slots != 0 || e.table.size != 0 || len(e.queue) != 0 ||
			cap(e.queue) > activityFreeQueue || e.pending || e.incomingHeld || e.unused != 0 || e.qhead != 0 {
			t.Fatal("a retained set is not an empty table")
		}
	}
	if cells == 0 || cells > 2*activityFreeSets*activityFreeCells {
		t.Fatalf("retained %d cells", cells)
	}
	// Cleanup recycles too, and the cache stays usable afterwards.
	c, err := NewActivityCache(m, nil)
	astTestMust(t, err)
	astTestMust(t, c.Insert(keys[0], keys[1]))
	if len(m.activityFree) != activityFreeSets-1 {
		t.Fatal("the cache did not take a retained set")
	}
	astTestMust(t, c.Cleanup())
	if len(m.activityFree) != activityFreeSets || c.activityCacheEntries != nil {
		t.Fatal("Cleanup did not return the set")
	}
	astTestMust(t, c.Insert(keys[2], keys[3]))
	got, err := c.Find(keys[2])
	astTestMust(t, err)
	if got != keys[3] {
		t.Fatal("lookup after Cleanup", got)
	}
	astTestMust(t, c.Close())
	// Once warm, a narrow cache lifetime allocates only its header.
	allocs := testing.AllocsPerRun(50, func() {
		c, err := NewActivityCache(m, nil)
		astTestMust(t, err)
		for j, k := range keys[:48] {
			astTestMust(t, c.Insert(k, keys[j+1]))
		}
		astTestMust(t, c.Close())
	})
	if allocs != 1 {
		t.Fatalf("a warm narrow cache made %v allocations", allocs)
	}
}

// Each manager owns its retained sets. Managers on separate goroutines share
// no cache storage, so this is also a data-race check.
func TestActivityCacheRecyclingIsOwnedByOneManager(t *testing.T) {
	const owners, rounds = 4, 300
	type worker struct {
		m    *ASTManager
		keys []ASTHandle
		want []astNodeRef
	}
	workers := make([]worker, owners)
	for i := range workers {
		m := astTestManager(t)
		keys := activityRecycleKeys(t, m, 24+12*i)
		want, _, _, err := activityRecycleOrder(m, keys)
		astTestMust(t, err)
		workers[i] = worker{m, keys, want}
	}
	errs := make([]error, owners)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := workers[i]
			for round := 0; round < rounds && errs[i] == nil; round++ {
				got, _, _, err := activityRecycleOrder(w.m, w.keys)
				if err != nil {
					errs[i] = err
					return
				}
				for j := range got {
					if got[j] != w.want[j] {
						errs[i] = fmt.Errorf("round %d: release order changed at %d", round, j)
						return
					}
				}
			}
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("owner %d: %v", i, err)
		}
	}
}
