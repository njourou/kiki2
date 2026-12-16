// import-legacy-roster loads a JSON dump of Kiki1 phones into legacy_roster.
// Typical:
//
//	python3 scripts/dump_legacy_roster.py > /tmp/roster.json
//	DATABASE_URL=... go run ./cmd/import-legacy-roster -from-json /tmp/roster.json
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/njourou/kiki2/internal/db"
	"github.com/njourou/kiki2/internal/migrate"
	"github.com/njourou/kiki2/internal/store"
)

type entry struct {
	Phone    string `json:"phone"`
	Name     string `json:"name"`
	Username string `json:"username"`
	Source   string `json:"source"`
}

func main() {
	fromJSON := flag.String("from-json", "", "path to roster JSON array from dump_legacy_roster.py")
	printAllow := flag.Bool("print-allowlist", true, "print comma-separated phones for KIKI2_WA_ALLOWLIST")
	flag.Parse()
	if *fromJSON == "" {
		log.Fatal("need -from-json")
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("KIKI2_DATABASE_URL")
	}
	if dsn == "" {
		log.Fatal("DATABASE_URL or KIKI2_DATABASE_URL required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	migDir := os.Getenv("KIKI2_MIGRATIONS_DIR")
	if migDir == "" {
		migDir = "migrations"
	}
	abs, _ := filepath.Abs(migDir)
	if err := (&migrate.Runner{Pool: pool, FS: os.DirFS(abs), Dir: "."}).Up(ctx); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	raw, err := os.ReadFile(*fromJSON)
	if err != nil {
		log.Fatal(err)
	}
	var entries []entry
	if err := json.Unmarshal(raw, &entries); err != nil {
		log.Fatalf("json: %v", err)
	}

	st := &store.Store{Pool: pool}
	ok, skip := 0, 0
	for _, e := range entries {
		src := e.Source
		if src == "" {
			src = "v1"
		}
		if err := st.UpsertLegacyRoster(ctx, e.Phone, e.Name, e.Username, src); err != nil {
			log.Printf("skip %q: %v", e.Phone, err)
			skip++
			continue
		}
		ok++
	}
	log.Printf("upserted %d (skipped %d)", ok, skip)

	phones, err := st.ListLegacyRosterPhones(ctx)
	if err != nil {
		log.Fatal(err)
	}
	owner := strings.TrimSpace(os.Getenv("KIKI2_OWNER_PHONE"))
	if owner != "" {
		op := store.NormalizePhoneE164(owner)
		seen := false
		for _, p := range phones {
			if p == op {
				seen = true
				break
			}
		}
		if !seen && op != "" {
			phones = append([]string{op}, phones...)
		}
	}
	if *printAllow {
		fmt.Println(strings.Join(phones, ","))
	}
	log.Printf("roster size %d", len(phones))
}
