package job

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/njourou/kiki2/internal/store"
)

var (
	reSharedContact = regexp.MustCompile(`(?i)\[shared contact`)
	reContactName   = regexp.MustCompile(`(?im)^name:\s*(.+)$`)
	reContactPhone  = regexp.MustCompile(`(?im)^phone:\s*(\+?\d[\d\s\-]+)$`)
)

type sharedContact struct {
	Name  string
	Phone string
}

func parseSharedContacts(body string) []sharedContact {
	if !reSharedContact.MatchString(body) {
		return nil
	}
	var out []sharedContact
	// Split on repeated name: blocks for multi-contact shares.
	blocks := strings.Split(body, "\nname:")
	for i, b := range blocks {
		chunk := b
		if i > 0 {
			chunk = "name:" + b
		}
		name, phone := "", ""
		if m := reContactName.FindStringSubmatch(chunk); len(m) == 2 {
			name = strings.TrimSpace(m[1])
		}
		if m := reContactPhone.FindStringSubmatch(chunk); len(m) == 2 {
			phone = store.NormalizePhoneE164(m[1])
		}
		if phone == "" {
			continue
		}
		if name == "" || strings.EqualFold(name, "Unknown") {
			name = "Contact " + phone
		}
		out = append(out, sharedContact{Name: name, Phone: phone})
	}
	return out
}

// ingestSharedContacts persists vCard shares so relay_preview can resolve them,
// and returns a short system cue for the model.
func ingestSharedContacts(ctx context.Context, st store.UsersAndMemory, userID, body string) string {
	list := parseSharedContacts(body)
	if len(list) == 0 || st == nil {
		return ""
	}
	var parts []string
	for _, c := range list {
		_ = st.UpsertContact(ctx, userID, c.Name, c.Phone, "shared via WhatsApp contact card")
		parts = append(parts, fmt.Sprintf("%s (%s)", c.Name, c.Phone))
	}
	return "## Shared contact just received\nSaved: " + strings.Join(parts, ", ") +
		". You CAN text them on this WhatsApp line via relay_preview → user confirms → relay_send. " +
		"Never say you lack SMS/WhatsApp or cannot send. Ask what to say if unclear, then draft with relay_preview."
}
