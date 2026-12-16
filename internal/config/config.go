package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is process configuration loaded from environment.
// Never log DatabaseURL, HermesAPIKey, or RedisPassword.
type Config struct {
	DatabaseURL     string
	RedisAddr       string
	RedisPassword   string
	RedisDB         int
	RedisPrefix     string
	HermesURL       string
	HermesAPIKey    string
	HermesModel     string
	WorkspacesRoot  string
	SkillsRoot      string
	GatewayAddr     string
	Debounce        time.Duration
	OwnerPhone      string
	MigrationsDir   string
	MaxToolLoops    int
	WorkerID        string
	KeepAliveIdle   time.Duration
}

func Load() (Config, error) {
	c := Config{
		DatabaseURL:    firstEnv("KIKI2_DATABASE_URL", "DATABASE_URL"),
		RedisAddr:      getenv("KIKI2_REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:  firstEnv("KIKI2_REDIS_PASSWORD", "REDIS_PASSWORD"),
		RedisDB:        getenvInt("KIKI2_REDIS_DB", 9),
		RedisPrefix:    firstEnv("KIKI2_REDIS_PREFIX", "REDIS_KEY_PREFIX"),
		HermesURL:      strings.TrimRight(getenv("KIKI2_HERMES_URL", "http://127.0.0.1:19642"), "/"),
		HermesAPIKey:   firstEnv("KIKI2_HERMES_API_KEY", "API_SERVER_KEY"),
		HermesModel:    getenv("KIKI2_HERMES_MODEL", "kiki2"),
		WorkspacesRoot: getenv("KIKI2_WORKSPACES_ROOT", "./var/workspaces"),
		SkillsRoot:     getenv("KIKI2_SKILLS_ROOT", "/srv/kiki2/skills"),
		GatewayAddr:    getenv("KIKI2_GATEWAY_ADDR", "127.0.0.1:8090"),
		Debounce:       getenvDuration("KIKI2_DEBOUNCE", 2*time.Second),
		OwnerPhone:     os.Getenv("KIKI2_OWNER_PHONE"),
		MigrationsDir:  getenv("KIKI2_MIGRATIONS_DIR", "migrations"),
		MaxToolLoops:   getenvInt("KIKI2_MAX_TOOL_LOOPS", 24),
		WorkerID:       getenv("KIKI2_WORKER_ID", hostnameFallback()),
		KeepAliveIdle:  getenvDuration("KIKI2_WORKER_KEEPALIVE", 30*time.Second),
	}
	if c.RedisPrefix == "" {
		c.RedisPrefix = "kiki2:"
	}
	if !strings.HasSuffix(c.RedisPrefix, ":") {
		c.RedisPrefix += ":"
	}
	applyRedisURL(&c, firstEnv("KIKI2_REDIS_URL", "REDIS_URL"))
	return c, nil
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// applyRedisURL parses redis://[:password@]host:port[/db] into Config fields.
func applyRedisURL(c *Config, raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	// minimal parser — avoid pulling net/url surprises with rediss:// later
	u := raw
	if i := strings.Index(u, "://"); i >= 0 {
		u = u[i+3:]
	}
	if at := strings.LastIndex(u, "@"); at >= 0 {
		userinfo := u[:at]
		u = u[at+1:]
		if strings.HasPrefix(userinfo, ":") {
			c.RedisPassword = strings.TrimPrefix(userinfo, ":")
		} else if _, pass, ok := strings.Cut(userinfo, ":"); ok {
			c.RedisPassword = pass
		} else if userinfo != "" && c.RedisPassword == "" {
			c.RedisPassword = userinfo
		}
	}
	hostport, dbpart, hasDB := strings.Cut(u, "/")
	if hostport != "" {
		c.RedisAddr = hostport
	}
	if hasDB && dbpart != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(dbpart)); err == nil {
			c.RedisDB = n
		}
	}
}

func (c Config) RequireDatabase() error {
	if strings.TrimSpace(c.DatabaseURL) == "" {
		return fmt.Errorf("KIKI2_DATABASE_URL is required")
	}
	return nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func getenvInt(k string, def int) int {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func getenvDuration(k string, def time.Duration) time.Duration {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}

func hostnameFallback() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "worker-1"
	}
	return h
}
