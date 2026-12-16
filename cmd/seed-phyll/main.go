// seed-phyll creates Phyll Collections on kiki2 with shop/social memory and workspace docs.
// Does not post to Instagram/Facebook or write the live catalogue.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/njourou/kiki2/internal/config"
	"github.com/njourou/kiki2/internal/db"
	"github.com/njourou/kiki2/internal/migrate"
	"github.com/njourou/kiki2/internal/phyll"
	"github.com/njourou/kiki2/internal/store"
	"github.com/njourou/kiki2/internal/workspace"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if cfg.DatabaseURL == "" {
		log.Fatal("DATABASE_URL required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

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

	u, err := st.UpsertUserByPhone(ctx, phyll.PhoneE164, "Phyll", "user")
	if err != nil {
		log.Fatal(err)
	}
	_ = st.UpsertLegacyRoster(ctx, phyll.PhoneE164, "Phyll", "phyll", "seed")
	_ = st.MarkFreshStartAck(ctx, phyll.PhoneE164)

	mems := []struct{ kind, content string }{
		{"fact", "Phyll runs Phyll Collections, a Nairobi home décor and bedding shop. Phone/WhatsApp order line +254725548525."},
		{"fact", "Storefront https://www.phyllcollections.co.ke/ — product API https://phyll.marcktech.africa/api/products — admin writes via PHYLL_ADMIN_* (kiki2 host)."},
		{"fact", "Composio entities phyll-instagram and phyll-facebook are Phyll's own IG/FB. Use phyll_connection_status / phyll_run_action / phyll_products / phyll_product_add / phyll_product_update."},
		{"preference", "Standing hashtags #PhyllCollections #NairobiShopping #KenyaHomeDecor. CTA Order on WhatsApp wa.me/254725548525. Free delivery on 3 pieces and above."},
		{"preference", "Prefers reels/video over stills. When she forwards several product photos and asks for a video/reel, use /skills/phyll-poster make_reel.py (cream-card slideshow — her approved WA look). Plans posts with a time — honour it; never touch something already scheduled or published. Caption before multi-image."},
		{"preference", "Sheng/Swahili-English mix; if she asks for English stay in English. Casual shop tone."},
		{"past_work", "Open: post Ailyons AFK 114 dispenser once shop photo is live; bow duvet reel still unpublished; bow duvet catalogue save may need re-run."},
	}
	for _, m := range mems {
		if err := st.AddMemory(ctx, u.ID, m.kind, m.content, nil); err != nil {
			log.Fatalf("memory: %v", err)
		}
	}
	_ = st.UpsertWorkingNote(ctx, u.ID, "open_task", "Confirm Phyll IG/FB still ACTIVE via phyll_connection_status before first live post on kiki2.")
	_ = st.UpsertWorkingNote(ctx, u.ID, "note", "Shop repos: njourou/phyll (Vercel → www.phyllcollections.co.ke), njourou/phyll-backend (FTP → phyll.marcktech.africa).")
	_ = st.UpsertProfile(ctx, u.ID, "Sheng/Swahili-English mix; English when she asks",
		"Phyll Collections shop owner. Prefers reels/video; honour scheduled post times; CTA wa.me/254725548525.")

	ws := &workspace.Manager{Root: cfg.WorkspacesRoot, TemplateRoot: filepath.Join("templates", "workspace"), SkillsRoot: cfg.SkillsRoot}
	info, err := ws.Ensure(u.WorkspaceID, u.DisplayName)
	if err != nil {
		log.Fatalf("workspace: %v", err)
	}
	docs := filepath.Join(info.Path, "docs")
	skills := filepath.Join(info.Path, "skills", "phyll-shop") // personal workspace skill
	_ = os.MkdirAll(docs, 0o750)
	_ = os.MkdirAll(skills, 0o750)
	_ = os.MkdirAll(filepath.Join(info.Path, "inbox"), 0o750)

	reposMD := `# Phyll shop repositories

| Repo | Purpose | Live |
|------|---------|------|
| njourou/phyll | Next.js storefront | https://www.phyllcollections.co.ke |
| njourou/phyll-backend | Laravel API + catalogue | https://phyll.marcktech.africa |

## Catalogue

- Public read: GET https://phyll.marcktech.africa/api/products
- Admin write: PHYLL_ADMIN_API_URL + PHYLL_ADMIN_TOKEN (host secrets; never in chat)
- Kiki2 tools: phyll_products, phyll_product_add, phyll_product_update

## Social

- Composio user ids: phyll-instagram, phyll-facebook
- Tools: phyll_connection_status, phyll_run_action
- IG graph user id 28922970967353655 · FB page 1979443465690154

## Frontend ship rule

Build must pass before push. Never tell Phyll to Redeploy by hand on Vercel.
`
	skillMD := `# Phyll shop ops (kiki2)

Paired to Phyll WhatsApp +254725548525 only.

1. Check connections with phyll_connection_status.
2. Search catalogue with phyll_products.
3. Add/update products: preview (confirm=false) → Phyll says yes → confirm=true. Live writes need PHYLL_LIVE=1.
4. Social publish: same confirm gate via phyll_run_action. Default PHYLL_LIVE=off.
5. Photos she sends land in /workspace/inbox — pass those paths as images[].
6. Free delivery: 3 pieces and above. Hashtags + wa.me/254725548525 CTA.
7. Posters / IG graphics: ALWAYS use /skills/phyll-poster/ (see that SKILL.md). Never freestyle layout.
`
	_ = os.WriteFile(filepath.Join(docs, "REPOS.md"), []byte(reposMD), 0o640)
	_ = os.WriteFile(filepath.Join(skills, "SKILL.md"), []byte(skillMD), 0o640)

	// Index library tip (create-once; only write if empty/default)
	idx := filepath.Join(info.Path, "library", "INDEX.md")
	_ = os.MkdirAll(filepath.Dir(idx), 0o750)
	_ = os.WriteFile(idx, []byte("# Library\n\n- docs/REPOS.md — shop + API + Composio pairing\n- /workspace/skills/phyll-shop/SKILL.md — publish/update workflow (personal)\n- /skills/phyll-poster/SKILL.md — IG product posters (shared RO)\n"), 0o640)

	fmt.Printf("seeded phyll=%s id=%s ws=%s\n", u.PhoneE164, u.ID, info.Path)
	fmt.Printf("ALLOWLIST_ADD=%s\n", phyll.PhoneE164)
}
