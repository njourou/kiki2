package job

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	"github.com/njourou/kiki2/internal/hermes"
	"github.com/njourou/kiki2/internal/memory"
	"github.com/njourou/kiki2/internal/sandbox"
)

// SessionPinInput fingerprints config + tools so Hermes sessions rotate when
// capability contracts change (replaces manual KIKI2_SESSION_EPOCHS).
type SessionPinInput struct {
	Tools      []hermes.ToolDef
	HermesURL  string
	HermesModel string
	SkillsRoot string
	ErrandsOn  bool
	PromptVer  string
}

// SessionIDFor returns kiki2-<workspaceID>-<8hex> from a stable config/tools hash.
func SessionIDFor(workspaceID string) string {
	return SessionIDForPin(workspaceID, SessionPinInput{
		Tools:       memory.ToolDefs(),
		HermesURL:   strings.TrimSpace(os.Getenv("KIKI2_HERMES_URL")),
		HermesModel: strings.TrimSpace(os.Getenv("KIKI2_HERMES_MODEL")),
		SkillsRoot:  strings.TrimSpace(os.Getenv("KIKI2_SKILLS_ROOT")),
		ErrandsOn:   strings.EqualFold(os.Getenv("KIKI2_ERRANDS"), "on") || strings.EqualFold(os.Getenv("KIKI2_ERRANDS"), "1") || strings.EqualFold(os.Getenv("KIKI2_ERRANDS"), "true"),
		PromptVer:   PromptVersion,
	})
}

// SessionIDForPin is the testable form of SessionIDFor.
func SessionIDForPin(workspaceID string, pin SessionPinInput) string {
	base := "kiki2-" + workspaceID
	tag := sessionPinTag(pin)
	if tag == "" {
		return base
	}
	return base + "-" + tag
}

func sessionPinTag(pin SessionPinInput) string {
	h := sha256.New()
	fmt.Fprintf(h, "prompt=%s\n", pin.PromptVer)
	fmt.Fprintf(h, "hermes_url=%s\n", pin.HermesURL)
	fmt.Fprintf(h, "hermes_model=%s\n", pin.HermesModel)
	fmt.Fprintf(h, "skills=%s\n", pin.SkillsRoot)
	fmt.Fprintf(h, "errands=%v\n", pin.ErrandsOn)
	fmt.Fprintf(h, "tools=%s\n", memory.ToolsManifestDigest(pin.Tools))
	sum := hex.EncodeToString(h.Sum(nil))
	if len(sum) < 8 {
		return sandbox.SanitizeSessionID(sum)
	}
	return sandbox.SanitizeSessionID(sum[:8])
}

// WorkspaceIDFromSession strips kiki2- prefix and optional -<pin> suffix.
func WorkspaceIDFromSession(sessionID string) string {
	sid := strings.TrimSpace(sessionID)
	if !strings.HasPrefix(sid, "kiki2-") {
		return ""
	}
	rest := strings.TrimPrefix(sid, "kiki2-")
	// workspace ids are like u_2547... or uuid-ish without needing the pin.
	// Pin is always 8 hex chars after the last '-' when present.
	if i := strings.LastIndex(rest, "-"); i > 0 {
		tag := rest[i+1:]
		if len(tag) == 8 && isHex(tag) {
			return rest[:i]
		}
	}
	return rest
}

func isHex(s string) bool {
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return false
		}
	}
	return s != ""
}
