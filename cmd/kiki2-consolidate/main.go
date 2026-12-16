package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/njourou/kiki2/internal/config"
	"github.com/njourou/kiki2/internal/db"
	"github.com/njourou/kiki2/internal/memory"
	"github.com/njourou/kiki2/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if err := cfg.RequireDatabase(); err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	_ = filepath.Clean(cfg.MigrationsDir) // keep layout stable; consolidate is read/write app data only
	st := &store.Store{Pool: pool}
	c := &memory.Consolidator{
		Store:    st,
		Embedder: memory.NewEmbedderFromEnv(),
		MinAge:   24 * time.Hour,
		Limit:    500,
	}
	stats, err := c.Run(ctx)
	if err != nil {
		log.Fatalf("consolidate: %v", err)
	}
	log.Printf("kiki2-consolidate promoted=%d errors=%d", stats.Promoted, stats.Errors)
	os.Exit(0)
}
