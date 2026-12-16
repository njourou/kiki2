package memory

import (
	"context"
	"fmt"
	"time"

	"github.com/njourou/kiki2/internal/store"
)

// Consolidator promotes completed notes into long-term memories.
// Never deletes or mutates open tasks. Never writes Hermes USER.md.
type Consolidator struct {
	Store    *store.Store
	Embedder Embedder
	// Age before a done note is promoted.
	MinAge time.Duration
	Limit  int
}

type ConsolidateStats struct {
	Promoted int
	Skipped  int
	Errors   int
}

func (c *Consolidator) Run(ctx context.Context) (ConsolidateStats, error) {
	age := c.MinAge
	if age <= 0 {
		age = 24 * time.Hour
	}
	limit := c.Limit
	if limit <= 0 {
		limit = 200
	}
	notes, err := c.Store.ListDoneNotesOlderThan(ctx, age, limit)
	if err != nil {
		return ConsolidateStats{}, err
	}
	var stats ConsolidateStats
	for _, n := range notes {
		content := fmt.Sprintf("Completed %s: %s", n.Kind, n.Content)
		var emb []float32
		if c.Embedder != nil {
			if v, err := c.Embedder.Embed(ctx, content); err == nil {
				emb = v
			}
		}
		if err := c.Store.AddMemory(ctx, n.UserID, "past_work", content, emb); err != nil {
			stats.Errors++
			continue
		}
		stats.Promoted++
	}
	return stats, nil
}
