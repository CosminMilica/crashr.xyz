package services

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"jobs/internal/models"
)

const (
	// InsightTTL is the longest a summary is served from memory; the importer's writes drop it sooner (Invalidate).
	InsightTTL = 10 * time.Minute
	// InsightEntries bounds the summaries kept, one per areas, days and UTC day asked.
	InsightEntries = 256
)

// InsightCache keeps GET /insights's summaries: they count only the catalog, the same for everyone.
type InsightCache struct {
	mu      sync.Mutex
	entries map[string]cachedInsights
	// generation counts the drops, so a summary read before one is not kept after it.
	generation uint64
}

type cachedInsights struct {
	insights *models.Insights
	at       time.Time
}

func NewInsightCache() *InsightCache {
	return &InsightCache{entries: map[string]cachedInsights{}}
}

// Invalidate drops every summary, after the jobs or the snapshots changed.
func (c *InsightCache) Invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.entries)
	c.generation++
}

func insightKey(areas []string, days int, today time.Time) string {
	return strings.Join(areas, "\x00") + "|" + strconv.Itoa(days) + "|" + today.Format(time.DateOnly)
}

func (c *InsightCache) get(key string, now time.Time) (*models.Insights, uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok || now.Sub(entry.at) >= InsightTTL {
		return nil, c.generation
	}
	return entry.insights, c.generation
}

func (c *InsightCache) put(key string, insights *models.Insights, now time.Time, generation uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if generation != c.generation {
		return
	}
	if len(c.entries) >= InsightEntries {
		for k, entry := range c.entries {
			if now.Sub(entry.at) >= InsightTTL {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= InsightEntries {
			clear(c.entries)
		}
	}
	c.entries[key] = cachedInsights{insights: insights, at: now}
}
