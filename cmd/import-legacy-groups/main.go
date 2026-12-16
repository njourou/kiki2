// import-legacy-groups loads Kiki1 group prompts/prefs into legacy_groups + workspaces.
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
	"github.com/njourou/kiki2/internal/workspace"
)

type entry struct {
	JID         string `json:"jid"`
	Slug        string `json:"slug"`
	DisplayName string `json:"display_name"`
	Prompt      string `json:"prompt"`
	Memory      string `json:"memory"`
	Source      string `json:"source"`
}

func main() {
	fromJSON := flag.String("from-json", "", "path to groups JSON from dump_legacy_groups.py")
	wsRoot := flag.String("workspaces", "", "workspaces root (default KIKI2_WORKSPACES_ROOT)")
	mapOut := flag.String("map-out", "/srv/kiki2/var/wa/groups.json", "WA group map JSON path")
	flag.Parse()
	if *fromJSON == "" {
		log.Fatal("need -from-json")
	}
	if *wsRoot == "" {
		*wsRoot = os.Getenv("KIKI2_WORKSPACES_ROOT")
	}
	if *wsRoot == "" {
		*wsRoot = "/srv/kiki2/workspaces"
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("KIKI2_DATABASE_URL")
	}
	if dsn == "" {
		log.Fatal("DATABASE_URL required")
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
		log.Fatal(err)
	}

	st := &store.Store{Pool: pool}
	wm := &workspace.Manager{Root: *wsRoot}
	type mapRow struct {
		JID   string `json:"jid"`
		Slug  string `json:"slug"`
		Phone string `json:"phone"`
		Name  string `json:"name"`
	}
	var maps []mapRow
	ok := 0
	for _, e := range entries {
		src := e.Source
		if src == "" {
			src = "v1"
		}
		if err := st.UpsertLegacyGroup(ctx, e.JID, e.Slug, e.DisplayName, e.Prompt, e.Memory, src); err != nil {
			log.Printf("skip %s: %v", e.Slug, err)
			continue
		}
		u, err := st.UpsertGroupUser(ctx, e.JID, e.Slug, e.DisplayName)
		if err != nil {
			log.Printf("user %s: %v", e.Slug, err)
			continue
		}
		info, err := wm.Ensure(u.WorkspaceID, e.DisplayName)
		if err != nil {
			log.Printf("ws %s: %v", e.Slug, err)
			continue
		}
		_ = os.WriteFile(filepath.Join(info.Path, "docs", "GROUP_MEMORY.md"), []byte(strings.TrimSpace(e.Memory)+"\n"), 0o640)
		_ = os.WriteFile(filepath.Join(info.Path, "docs", "GROUP_PROMPT.md"), []byte(strings.TrimSpace(e.Prompt)+"\n"), 0o640)
		maps = append(maps, mapRow{
			JID: e.JID, Slug: e.Slug, Phone: store.GroupPhoneFromJID(e.JID), Name: e.DisplayName,
		})
		ok++
	}
	if err := os.MkdirAll(filepath.Dir(*mapOut), 0o750); err != nil {
		log.Fatal(err)
	}
	b, _ := json.MarshalIndent(maps, "", "  ")
	if err := os.WriteFile(*mapOut, b, 0o640); err != nil {
		log.Fatal(err)
	}
	jids, _ := st.ListLegacyGroupJIDs(ctx)
	fmt.Println(strings.Join(jids, ","))
	log.Printf("imported %d groups; map %s", ok, *mapOut)
}
