package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/njourou/kiki2/internal/config"
	"github.com/njourou/kiki2/internal/db"
	"github.com/njourou/kiki2/internal/migrate"
	"github.com/njourou/kiki2/internal/store"
	"github.com/njourou/kiki2/internal/workspace"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		panic(err)
	}
	if cfg.DatabaseURL == "" {
		panic("no database url")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		panic(err)
	}
	defer pool.Close()

	abs, err := filepath.Abs(cfg.MigrationsDir)
	if err != nil {
		panic(err)
	}
	if err := (&migrate.Runner{Pool: pool, FS: os.DirFS(abs), Dir: "."}).Up(ctx); err != nil {
		panic(err)
	}
	fmt.Println("migrate: ok")

	st := &store.Store{Pool: pool}
	u, err := st.UpsertUserByPhone(ctx, "+254700000099", "Dummy", "user")
	if err != nil {
		panic(err)
	}
	fmt.Println("user:", u.ID, u.WorkspaceID)

	ws := &workspace.Manager{Root: cfg.WorkspacesRoot, TemplateRoot: "templates/workspace"}
	info, err := ws.Ensure(u.WorkspaceID, u.DisplayName)
	if err != nil {
		panic(err)
	}
	fmt.Println("workspace:", info.Path)
	idx, err := ws.ReadLibraryIndex(u.WorkspaceID)
	if err != nil {
		panic(err)
	}
	fmt.Println("index_bytes:", len(idx))

	if err := st.AppendMessage(ctx, u.ID, "in", "test-1", "hello kiki2"); err != nil {
		panic(err)
	}
	msgs, err := st.RecentMessages(ctx, u.ID, 5)
	if err != nil {
		panic(err)
	}
	fmt.Println("messages:", len(msgs))
	fmt.Println("smoke: ok")
}
