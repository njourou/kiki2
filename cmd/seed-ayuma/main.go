// seed-ayuma loads Ayuma's contacts (Collins driver, sister Dolly) and core memories,
// marks fresh-start ack so we don't claim notes weren't carried, and upserts Collins/Dolly users.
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
	"github.com/njourou/kiki2/internal/store"
)

const (
	ayumaPhone  = "+254711159923"
	collinsPhone = "+254720734514"
	dollyPhone  = "+254726711408"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if cfg.DatabaseURL == "" {
		log.Fatal("DATABASE_URL required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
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

	ayuma, err := st.UpsertUserByPhone(ctx, ayumaPhone, "Ayuma", "user")
	if err != nil {
		log.Fatal(err)
	}
	if _, err := st.UpsertUserByPhone(ctx, collinsPhone, "Collins", "user"); err != nil {
		log.Fatal(err)
	}
	if _, err := st.UpsertUserByPhone(ctx, dollyPhone, "Dolly", "user"); err != nil {
		log.Fatal(err)
	}

	_ = st.UpsertLegacyRoster(ctx, ayumaPhone, "Ayuma", "ayuma", "seed")
	_ = st.UpsertLegacyRoster(ctx, collinsPhone, "Collins", "collins", "seed")
	_ = st.UpsertLegacyRoster(ctx, dollyPhone, "Dolly", "dolly", "seed")
	_ = st.MarkFreshStartAck(ctx, ayumaPhone)

	contacts := []struct{ label, phone, notes string }{
		{"Collins", collinsPhone, "Ayuma's driver. Synonyms: driver, Collins the driver."},
		{"Dolly", dollyPhone, "Ayuma's sister. Synonyms: sister, sis, Dolly."},
	}
	for _, c := range contacts {
		if err := st.UpsertContact(ctx, ayuma.ID, c.label, c.phone, c.notes); err != nil {
			log.Fatalf("contact %s: %v", c.label, err)
		}
	}

	mems := []struct{ kind, content string }{
		{"contact_ctx", "Collins (+254720734514) is Ayuma's driver. She often asks Kiki to text him (pickup times, confirmations). Use list_contacts + relay_preview then relay_send after she confirms."},
		{"contact_ctx", "Dolly (+254726711408) is Ayuma's sister. When Ayuma says text my sister / Dolly, relay to Dolly."},
		{"fact", "Ayuma uses Kiki as a bridge to message Collins the driver and her sister Dolly. After a relay is sent, tell Ayuma it was sent. Related replies from them are forwarded to her; their unrelated chats with Kiki must not alert her."},
		{"preference", "Prefer short WhatsApp-style confirmations when relaying for Ayuma. Always preview before send."},
	}
	for _, m := range mems {
		if err := st.AddMemory(ctx, ayuma.ID, m.kind, m.content, nil); err != nil {
			log.Fatalf("memory: %v", err)
		}
	}
	_ = st.UpsertWorkingNote(ctx, ayuma.ID, "note", "Contacts ready: Collins (driver) and Dolly (sister). Relay with preview→confirm→send.")

	fmt.Printf("seeded ayuma=%s id=%s\n", ayuma.PhoneE164, ayuma.ID)
	fmt.Printf("ALLOWLIST_ADD=%s,%s,%s\n", ayumaPhone, collinsPhone, dollyPhone)
}
