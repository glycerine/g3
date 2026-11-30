package ast

// Source: src/ast/act_cache.cpp:56-225; src/ast/act_cache.h:23-53.

import (
	"reflect"

	"github.com/glycerine/g3/pkg/arena"
)

// Native entries own the key/value references recorded by their acquisition
// flags. The source's chained table (table) fixes the release order.
type astActivityEntry struct {
	key, value                          astNodeRef
	hash                                uint32 // obj_ptr_hash<expr>: the key's AST hash
	accessed, dummy, keyHeld, valueHeld bool
}

// ActivityCache's queue borrows keys owned by live entries. Entries remain
// stable while numerical/AST deletion may stop and be acknowledged later.
type ActivityCache struct {
	self    *ActivityCache
	manager *ASTManager
	*activityCacheEntries
	cause     error
	maxUnused uint32
	closed    bool
}

// Many rewriter caches close without an insertion. Allocate their table,
// eviction queue and interrupted-deletion state together on the first insert.
type activityCacheEntries struct {
	table         activityChashtable
	queue         []astNodeRef
	qhead, unused uint32
	retiring      astActivityEntry
	incoming      ASTHandle
	incomingHeld  bool
	pending       bool
}

// A closed cache leaves narrow table and queue storage with its manager for
// the next cache. Rewriters open and close caches far more often than they
// fill them, and most tables stay narrow, so a few narrow sets serve nearly
// every cache. An idle manager retains at most activityFreeSets sets of two
// arrays of activityFreeCells cells and one queue: about 38 KiB. Wider storage
// goes back to the collector. The manager and its caches are confined to one
// goroutine.
const (
	activityFreeSets  = 4   // sets retained per manager
	activityFreeCells = 160 // widest cell array retained: a table of 128 slots
	activityFreeQueue = 128 // longest eviction queue retained
)

// recycleActivityEntries retains the storage of entries whose references were
// all released.
func (m *ASTManager) recycleActivityEntries(e *activityCacheEntries) {
	if e == nil || e.pending || e.incomingHeld || len(m.activityFree) >= activityFreeSets {
		return
	}
	t := &e.table
	var widest [2][]activityChashCell
	for _, cells := range [...][]activityChashCell{t.cells, t.spare, t.small} {
		switch c := cap(cells); {
		case c == 0 || c > activityFreeCells:
		case c > cap(widest[0]):
			widest[0], widest[1] = cells, widest[0]
		case c > cap(widest[1]):
			widest[1] = cells
		}
	}
	queue := e.queue[:0]
	if cap(queue) > activityFreeQueue {
		queue = nil
	}
	if widest[0] == nil && queue == nil {
		return
	}
	*e = activityCacheEntries{queue: queue}
	e.table.spare, e.table.small, e.table.recycled = widest[0], widest[1], true
	m.activityFree = append(m.activityFree, e)
}

// newActivityEntries returns empty entries, reusing retained storage. A
// recycled table is a zero table with spares, so its first insertion
// initializes it exactly like a new one.
func (m *ASTManager) newActivityEntries() *activityCacheEntries {
	if n := len(m.activityFree); n != 0 {
		e := m.activityFree[n-1]
		m.activityFree[n-1] = nil
		m.activityFree = m.activityFree[:n-1]
		return e
	}
	return new(activityCacheEntries)
}

func activityCacheBytes() uint64 {
	// The cache constructor reserves its complete logical header. First
	// insertion uses the same native Go allocation policy as table growth.
	return uint64(reflect.TypeOf(ActivityCache{}).Size() + reflect.TypeOf(activityCacheEntries{}).Size())
}

func NewActivityCache(m *ASTManager, maxUnused *uint32) (*ActivityCache, error) {
	if m == nil {
		return nil, ErrASTHandle
	}
	if e := m.lock(); e != nil {
		return nil, e
	}
	n := m.table.size
	m.mu.Unlock()
	if maxUnused != nil {
		n = *maxUnused
	}
	if n < 1024 {
		n = 1024
	}
	if e := m.BudgetField.Reserve(activityCacheBytes()); e != nil {
		return nil, e
	}
	c := &ActivityCache{manager: m, maxUnused: n}
	c.self = c
	return c, nil
}
func (c *ActivityCache) open() error {
	if c == nil || c.self != c || c.closed {
		return ErrASTHandle
	}
	if c.cause != nil {
		return c.cause
	}
	if !astValidateHandles && c.manager != nil && c.manager.lockFree() {
		return nil
	}
	_, e := c.manager.ProofsEnabled()
	return e
}
func (c *ActivityCache) retire(entry *astActivityEntry) error {
	if entry.keyHeld {
		consumed, e := c.manager.DecRefHeldConsumed(c.manager.external(entry.key))
		if consumed {
			entry.keyHeld = false
		}
		if e != nil {
			return e
		}
	}
	if entry.valueHeld {
		consumed, e := c.manager.DecRefHeldConsumed(c.manager.external(entry.value))
		if consumed {
			entry.valueHeld = false
		}
		if e != nil {
			return e
		}
	}
	return nil
}
func (c *ActivityCache) finishPending() error {
	if !c.pending {
		return nil
	}
	if e := c.retire(&c.retiring); e != nil {
		return e
	}
	c.pending = false
	c.retiring = astActivityEntry{}
	return nil
}
func (c *ActivityCache) deleteUnused() error {
	size := uint32(len(c.queue))
	for c.qhead < size {
		k := c.queue[c.qhead]
		c.qhead++
		hash, e := c.manager.GetHash(c.manager.external(k))
		if e != nil {
			return e
		}
		entry := c.table.find(k, hash)
		if entry == nil {
			return ErrASTDomain
		}
		if !entry.accessed {
			c.unused--
			c.retiring = *entry
			c.pending = true
			c.table.erase(entry)
			if e := c.finishPending(); e != nil {
				return e
			}
			break
		}
	}
	if c.qhead == size {
		c.queue = c.queue[:0]
		c.qhead = 0
	} else if c.qhead > c.maxUnused {
		copy(c.queue, c.queue[c.qhead:])
		c.queue = c.queue[:size-c.qhead]
		c.qhead = 0
	}
	return nil
}
func (c *ActivityCache) Insert(k, v ASTHandle) (err error) {
	if e := c.open(); e != nil {
		return e
	}
	defer func() {
		if err != nil {
			c.cause = err
		}
	}()
	if k.IsNull() {
		return ErrASTDomain
	}
	// Checked handles replace invalid source pointers, without changing the
	// statement order for valid expressions.
	m := c.manager
	var hash uint32
	key, value := astNodeRef{k.slot, k.generation}, astNodeRef{v.slot, v.generation}
	var keyNode, valueNode *astNodeRecord
	if !astValidateHandles && m.lockFree() {
		keyNode = m.activityOperand(k)
		if !v.IsNull() {
			valueNode = m.activityOperand(v)
		}
	}
	ready := keyNode != nil && (v.IsNull() || valueNode != nil)
	if ready {
		hash = keyNode.hash
	} else {
		if _, e := m.GetSort(k); e != nil {
			return e
		}
		var e error
		hash, e = m.GetHash(k)
		if e != nil {
			return e
		}
		if !v.IsNull() {
			if _, e := m.GetSort(v); e != nil {
				return e
			}
		}
	}
	if c.activityCacheEntries == nil {
		c.activityCacheEntries = m.newActivityEntries()
	}
	if c.unused >= c.maxUnused {
		ready = false // eviction may invoke a destructor before acquisition
		if e := c.deleteUnused(); e != nil {
			return e
		}
	}
	// chashtable::insert_if_not_there grows a full table before it looks
	// the key up, also when the key is already present.
	c.table.prepareInsert()
	entry := c.table.put(key, hash, k.origin == m.origin)
	if entry.dummy {
		if ready {
			keyNode.rc++
			entry.keyHeld = true
			if valueNode != nil {
				valueNode.rc++
			}
		} else {
			if e := m.IncRef(k); e != nil {
				return e
			}
			entry.keyHeld = true
			if e := m.IncRef(v); e != nil {
				return e
			}
		}
		entry.valueHeld = !v.IsNull()
		entry.value = value
		entry.dummy = false
		if uint64(len(c.queue)) >= uint64(^uint32(0)) {
			return arena.ErrBounds
		}
		c.queue = append(c.queue, key)
		c.unused++
	} else if m.external(entry.value) != v {
		if e := m.IncRef(v); e != nil {
			return e
		}
		// Publish after the old-value DEC, preserving source statement order.
		c.incoming, c.incomingHeld = v, !v.IsNull()
		consumed, e := c.manager.DecRefHeldConsumed(c.manager.external(entry.value))
		if consumed {
			entry.valueHeld = false
		}
		if e != nil {
			return e
		}
		entry.value, entry.valueHeld = value, c.incomingHeld
		c.incoming, c.incomingHeld = ASTHandle{}, false
		entry.accessed = false
		// Preserve the source quirk: replacing an accessed entry does not increment
		// unused and does not append its key to the queue.
	}
	return nil
}
func (c *ActivityCache) Find(k ASTHandle) (ASTHandle, error) {
	if e := c.open(); e != nil {
		return ASTHandle{}, e
	}
	if k.IsNull() {
		return ASTHandle{}, ErrASTDomain
	}
	hash, e := c.manager.GetHash(k)
	if e != nil {
		return ASTHandle{}, e
	}
	if c.activityCacheEntries == nil {
		return ASTHandle{}, nil
	}
	if k.origin != c.manager.origin {
		return ASTHandle{}, nil
	}
	entry := c.table.find(astNodeRef{k.slot, k.generation}, hash)
	if entry == nil {
		return ASTHandle{}, nil
	}
	if !entry.accessed {
		entry.accessed = true
		if ASTSourceDebug && c.unused == 0 {
			return ASTHandle{}, ErrASTDomain
		}
		c.unused--
	}
	return c.manager.external(entry.value), nil
}
func (c *ActivityCache) decRefs() error {
	if c.activityCacheEntries == nil {
		return nil
	}
	if c.incomingHeld {
		consumed, e := c.manager.DecRefHeldConsumed(c.incoming)
		if consumed {
			c.incomingHeld = false
			c.incoming = ASTHandle{}
		}
		if e != nil {
			return e
		}
	}
	if e := c.finishPending(); e != nil {
		return e
	}
	// act_cache::dec_refs walks the cmap: slot order, then each chain.
	return c.table.each(c.retire)
}
func (c *ActivityCache) clear(cleanup bool) (err error) {
	if c == nil || c.self != c || c.closed {
		return ErrASTHandle
	}
	defer func() {
		if err != nil {
			c.cause = err
		}
	}()
	if e := c.decRefs(); e != nil {
		return e
	}
	if cleanup {
		c.manager.recycleActivityEntries(c.activityCacheEntries)
		c.activityCacheEntries = nil
	} else if c.activityCacheEntries != nil {
		c.table.reset()
		c.queue = c.queue[:0]
		c.unused = 0
		c.qhead = 0
	}
	c.cause = nil
	return nil
}
func (c *ActivityCache) Reset() error         { return c.clear(false) }
func (c *ActivityCache) Cleanup() error       { return c.clear(true) }
func (c *ActivityCache) CheckInvariant() bool { return true }
func (c *ActivityCache) Size() (uint32, error) {
	if e := c.open(); e != nil {
		return 0, e
	}
	if c.activityCacheEntries == nil {
		return 0, nil
	}
	return uint32(c.table.size), nil
}
func (c *ActivityCache) Empty() (bool, error) {
	n, e := c.Size()
	return n == 0, e
}
func (c *ActivityCache) Close() error {
	if c == nil || c.self != c {
		return ErrASTHandle
	}
	if c.closed {
		return nil
	}
	if e := c.decRefs(); e != nil {
		return e
	}
	c.manager.recycleActivityEntries(c.activityCacheEntries)
	c.activityCacheEntries = nil
	c.manager.BudgetField.Release(activityCacheBytes())
	c.closed = true
	return nil
}

// activityOperand verifies that a live expression belongs to this manager.
// Its node stays in place while the cache grows its private table.
func (m *ASTManager) activityOperand(h ASTHandle) *astNodeRecord {
	if h.origin != m.origin || h.slot == 0 || h.slot >= m.nextNode {
		return nil
	}
	n := m.nodeAt(h.slot)
	if !n.live || n.generation != h.generation || n.kind > ASTQuantifier {
		return nil
	}
	return n
}
