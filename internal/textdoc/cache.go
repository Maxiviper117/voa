package textdoc

import "container/list"

type shapedKey struct{ id, revision, epoch uint64 }
type shapedEntry[T any] struct {
	key   shapedKey
	value T
	bytes int
}

// LayoutCache is a bounded line-layout LRU. Epoch identifies shaping inputs,
// such as font configuration, device scale, and width. A different document
// must use a fresh cache. It never shapes lines outside a requested viewport.
type LayoutCache[T any] struct {
	entries                map[shapedKey]*list.Element
	lru                    list.List
	limit, bytes, maxBytes int
}

// NewLayoutCache creates a bounded cache of shaped runs. maxBytes bounds
// retained source UTF-8 size, separately from the entry count.
func NewLayoutCache[T any](limit, maxBytes int) *LayoutCache[T] {
	return &LayoutCache[T]{entries: make(map[shapedKey]*list.Element), limit: max(0, limit), maxBytes: max(0, maxBytes)}
}

// Resolve gets or shapes one visible line. Large lines bypass retention.
func (c *LayoutCache[T]) Resolve(line Line, epoch uint64, shape func(string) (T, error)) (T, error) {
	k := shapedKey{line.ID, line.Revision, epoch}
	if e := c.entries[k]; e != nil {
		c.lru.MoveToFront(e)
		return e.Value.(shapedEntry[T]).value, nil
	}
	value, err := shape(line.Text)
	if err != nil {
		return value, err
	}
	if c.limit == 0 || len(line.Text) > c.maxBytes {
		return value, nil
	}
	e := c.lru.PushFront(shapedEntry[T]{k, value, len(line.Text)})
	c.entries[k] = e
	c.bytes += len(line.Text)
	for c.lru.Len() > c.limit || c.bytes > c.maxBytes {
		last := c.lru.Back()
		entry := last.Value.(shapedEntry[T])
		delete(c.entries, entry.key)
		c.bytes -= entry.bytes
		c.lru.Remove(last)
	}
	return value, nil
}

// Len reports retained shaped line entries.
func (c *LayoutCache[T]) Len() int { return c.lru.Len() }
