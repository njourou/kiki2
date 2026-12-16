package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/njourou/kiki2/internal/config"
	"github.com/njourou/kiki2/internal/db"
	"github.com/njourou/kiki2/internal/gateway"
	"github.com/njourou/kiki2/internal/migrate"
	"github.com/njourou/kiki2/internal/mpesa"
	"github.com/njourou/kiki2/internal/outbox"
	"github.com/njourou/kiki2/internal/queue"
	"github.com/njourou/kiki2/internal/recharge"
	"github.com/njourou/kiki2/internal/relayflow"
	"github.com/njourou/kiki2/internal/store"
	"github.com/njourou/kiki2/internal/workspace"
	"github.com/redis/go-redis/v9"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var users store.UsersAndMemory

	if cfg.DatabaseURL != "" {
		pool, err := db.Connect(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Fatal(err)
		}
		defer pool.Close()
		abs, _ := filepath.Abs(cfg.MigrationsDir)
		if err := (&migrate.Runner{Pool: pool, FS: os.DirFS(abs), Dir: "."}).Up(ctx); err != nil {
			log.Fatalf("migrate: %v", err)
		}
		users = &store.Store{Pool: pool}
	} else {
		log.Printf("database unset — using in-memory store (dev only)")
		users = store.NewMemoryStore()
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("redis required for gateway: %v", err)
	}
	lane := queue.NewRedisLane(rdb, cfg.RedisPrefix, cfg.Debounce)
	bus := outbox.NewRedisBus(rdb, cfg.RedisPrefix)
	go lane.FlusherLoop(ctx)

	tpl := filepath.Join("templates", "workspace")
	if _, err := os.Stat(tpl); err != nil {
		tpl = ""
	}
	ws := &workspace.Manager{Root: cfg.WorkspacesRoot, TemplateRoot: tpl, SkillsRoot: cfg.SkillsRoot}

	daraja := mpesa.NewDarajaFromEnv()
	srv := &gateway.Server{
		Addr:       cfg.GatewayAddr,
		Store:      users,
		Queue:      lane,
		Outbox:     bus,
		Workspaces: ws,
		Adapter:    gateway.NewFakeAdapter(),
		OwnerPhone: cfg.OwnerPhone,
		Recharge: &recharge.Flow{
			Store:  users,
			Daraja: daraja,
			Outbox: bus,
		},
		Relay: &relayflow.Flow{
			Store:  users,
			Outbox: bus,
		},
		MpesaCBToken: firstNonEmpty(os.Getenv("KIKI2_MPESA_CB_TOKEN"), os.Getenv("MPESA_CB_TOKEN")),
	}
	if err := srv.ListenAndServe(ctx); err != nil {
		log.Fatal(err)
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
