package main

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

// decodedImageCache keeps decoded preview images alive across note switches.
type decodedImageCache struct {
	mu       sync.Mutex
	entries  map[string]*imageCacheEntry
	order    []string // least recently used first
	bytes    int64
	maxBytes int64
	hits     int64
	misses   int64
}

type imageCacheEntry struct {
	src   ui.ImageSource
	bytes int64
}

const maxDecodedImageBytes = 128 << 20
const maxDecodedImageEntries = 256 // also bound the cost of many tiny images

func newDecodedImageCache() *decodedImageCache {
	return &decodedImageCache{
		entries:  make(map[string]*imageCacheEntry),
		maxBytes: maxDecodedImageBytes,
	}
}

// get returns the decoded image for key, marking it most recently used.
func (c *decodedImageCache) get(key string) (ui.ImageSource, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		c.misses++
		return nil, false
	}
	c.hits++
	c.touch(key)
	return entry.src, true
}

// stats reports the hit and miss counts so tests can pin reuse behavior.
func (c *decodedImageCache) stats() (hits, misses int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hits, c.misses
}

// put stores a decoded image under key, evicting least recently used entries
// until the budget fits. Images whose decoded size is unknown or larger than
// the whole budget are not stored.
func (c *decodedImageCache) put(key string, src ui.ImageSource) {
	bitmap, ok := src.(*ui.Bitmap)
	if !ok || bitmap == nil {
		// An SVG's intrinsic dimensions do not bound its parsed paths.
		return
	}
	w, h := bitmap.Size()
	var size int64
	// MyGO may retain each half-sized bitmap level after painting.
	for {
		size += int64(w) * int64(h) * 4
		if size > c.maxBytes {
			return
		}
		if w <= 1 && h <= 1 {
			break
		}
		w, h = max(1, (w+1)/2), max(1, (h+1)/2)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.entries[key]; ok {
		c.bytes -= old.bytes
		c.touch(key)
	} else {
		c.order = append(c.order, key)
	}
	c.entries[key] = &imageCacheEntry{src: src, bytes: size}
	c.bytes += size
	for c.bytes > c.maxBytes || len(c.order) > maxDecodedImageEntries {
		oldest := c.order[0]
		c.order[0] = ""
		c.order = c.order[1:]
		c.bytes -= c.entries[oldest].bytes
		delete(c.entries, oldest)
	}
}

// touch moves key to the most recently used end. The caller holds the lock.
func (c *decodedImageCache) touch(key string) {
	for i, k := range c.order {
		if k == key {
			copy(c.order[i:], c.order[i+1:])
			c.order[len(c.order)-1] = key
			return
		}
	}
}
