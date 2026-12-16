package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/njourou/kiki2/internal/config"
	"github.com/njourou/kiki2/internal/db"
	"github.com/njourou/kiki2/internal/hermes"
	"github.com/njourou/kiki2/internal/job"
	"github.com/njourou/kiki2/internal/memory"
	"github.com/njourou/kiki2/internal/migrate"
	"github.com/njourou/kiki2/internal/outbox"
	"github.com/njourou/kiki2/internal/queue"
	"github.com/njourou/kiki2/internal/reminder"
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
	var byID store.ByID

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
		st := &store.Store{Pool: pool}
		users = st
		byID = st
	} else {
		log.Fatal("KIKI2_DATABASE_URL / DATABASE_URL required for worker")
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("redis required for worker: %v", err)
	}
	lane := queue.NewRedisLane(rdb, cfg.RedisPrefix, cfg.Debounce)
	bus := outbox.NewRedisBus(rdb, cfg.RedisPrefix)

	tpl := filepath.Join("templates", "workspace")
	if _, err := os.Stat(tpl); err != nil {
		tpl = ""
	}
	ws := &workspace.Manager{Root: cfg.WorkspacesRoot, TemplateRoot: tpl, SkillsRoot: cfg.SkillsRoot}
	hc := hermes.NewClient(cfg.HermesURL, cfg.HermesAPIKey)
	hc.Model = cfg.HermesModel
	emb := memory.NewEmbedderFromEnv()

	pipe := &job.Pipeline{
		Store:        users,
		Memory:       &memory.Retriever{Store: users, Embedder: emb},
		Workspaces:   ws,
		Hermes:       hc,
		Outbound:     outbox.Sender{Bus: bus},
		Cancel:       lane,
		OwnerPhone:   cfg.OwnerPhone,
		MaxToolLoops: cfg.MaxToolLoops,
		Embedder:     emb,
	}

	// Timed WhatsApp reminders → outbox (kiki2-native; Hermes cron stays disabled).
	if st, ok := users.(*store.Store); ok {
		go reminder.Loop(ctx, st, bus, 20*time.Second)
		log.Printf("reminders: ticker started")
	}

	log.Printf("kiki2-worker %s hermes=%s workspaces=%s", cfg.WorkerID, cfg.HermesURL, cfg.WorkspacesRoot)
	for {
		j, err := lane.Claim(ctx, cfg.WorkerID)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("claim: %v", err)
			continue
		}
		user, err := byID.GetUserByID(ctx, j.UserID)
		if err != nil {
			log.Printf("user %s: %v", j.UserID, err)
			_ = lane.Fail(ctx, j.ID, err.Error())
			continue
		}

		jobCtx, jobCancel := context.WithCancel(ctx)
		inj, err := lane.RunningInject(jobCtx, j.ID)
		if err != nil {
			jobCancel()
			log.Printf("inject: %v", err)
			_ = lane.Fail(ctx, j.ID, err.Error())
			continue
		}
		// Heartbeat so a crashed worker unlocks within ~runningTTL.
		go func(id string) {
			t := time.NewTicker(20 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-jobCtx.Done():
					return
				case <-t.C:
					_ = lane.Heartbeat(context.Background(), id)
				}
			}
		}(j.ID)

		_, leftover, err := pipe.RunWithInject(jobCtx, user, j, inj)
		jobCancel()
		if err != nil {
			log.Printf("job %s failed: %v", j.ID, err)
			_ = lane.Fail(ctx, j.ID, err.Error())
			continue
		}
		if len(leftover) > 0 {
			_ = lane.RequeueMessages(ctx, user.ID, leftover)
		}
		_ = lane.Complete(ctx, j.ID)
	}
}
