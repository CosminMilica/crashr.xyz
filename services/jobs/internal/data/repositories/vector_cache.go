package repositories

import (
	"container/list"
	"sync"

	"github.com/google/uuid"
)

// VectorCacheSize bounds the job vectors kept decoded in memory: a bge-m3 vector is 4 KB, so about 16 MB.
const VectorCacheSize = 4096

// vectorKey is a job's vector as made by a model from one version of its ad.
type vectorKey struct {
	job    uuid.UUID
	model  string
	adHash string
}

type vectorEntry struct {
	key    vectorKey
	vector []float32
}

// vectorCache keeps the most recently read job vectors, least recently used out first.
type vectorCache struct {
	mu      sync.Mutex
	size    int
	order   *list.List
	entries map[vectorKey]*list.Element
}

func newVectorCache(size int) *vectorCache {
	return &vectorCache{size: size, order: list.New(), entries: map[vectorKey]*list.Element{}}
}

func (c *vectorCache) get(key vectorKey) ([]float32, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	c.order.MoveToFront(element)
	return element.Value.(*vectorEntry).vector, true
}

func (c *vectorCache) put(key vectorKey, vector []float32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if element, ok := c.entries[key]; ok {
		element.Value.(*vectorEntry).vector = vector
		c.order.MoveToFront(element)
		return
	}
	c.entries[key] = c.order.PushFront(&vectorEntry{key: key, vector: vector})
	for c.order.Len() > c.size {
		oldest := c.order.Back()
		c.order.Remove(oldest)
		delete(c.entries, oldest.Value.(*vectorEntry).key)
	}
}

func (c *vectorCache) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.order.Len()
}
