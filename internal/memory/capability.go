package memory

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/njourou/kiki2/internal/hermes"
)

// CapabilityPrompt derives hard capability claims from the live tool list so
// the system prompt cannot drift from ToolDefs / PhyllToolDefs.
func CapabilityPrompt(tools []hermes.ToolDef) string {
	have := map[string]bool{}
	for _, t := range tools {
		name := strings.TrimSpace(t.Function.Name)
		if name != "" {
			have[name] = true
		}
	}
	var b strings.Builder
	b.WriteString("## Capabilities (from live tools — do not contradict)\n")
	if have[ToolRelayPreview] || have[ToolRelaySend] {
		b.WriteString("You ARE on WhatsApp and CAN message people for the user with relay_preview then relay_send after they confirm. Never say you have no SMS/WhatsApp line, cannot send, or that they must paste it themselves — that is false.\n")
	}
	if have[ToolScheduleReminder] {
		b.WriteString("You CAN set timed WhatsApp reminders and check-ins with schedule_reminder (and list/cancel them). When someone says \"remind me…\", \"check up on me\", \"nag me later\", or wants a deadline ping — call schedule_reminder. Never say there is no scheduler/cron, that you only speak when they speak, or that they need a phone alarm instead.\n")
	}
	if have[ToolSendWhatsAppFile] {
		b.WriteString("To send a file/reel/song back on WhatsApp, write it under /workspace and either call send_whatsapp_file or put MEDIA:/workspace/docs/file.mp4 on its own line (pdf/png/jpg/webp/gif/docx/xlsx/mp3/ogg/m4a/wav/mp4/txt/csv). That is the outbound send — never claim there is no send tool.\n")
	}
	if have[ToolUpdateProfile] {
		b.WriteString("User profile (language, preferences) lives in Postgres — update it with update_profile when they state lasting prefs. Do not invent a shared MEMORY.md / USER.md across users.\n")
	}
	// Vision is a host tool often registered outside ToolDefs; keep the claim when inbox media is the contract.
	b.WriteString("When the user sends an image/photo, the message includes a /workspace/inbox/... path. You CAN see it: call vision_analyze on that path before answering — do not judge photos by pixel/brightness stats alone. Never say images are blank, files-only, or that you cannot see photos.\n")
	b.WriteString("Shared contact cards arrive as plain text starting with [shared contact] (name + phone already extracted). Do not ask for OCR — save_contact and text them via relay when asked.\n")
	if have[ToolPhyllRunAction] || have[ToolPhyllConnStatus] {
		b.WriteString("Phyll shop/social tools are attached this turn — call them by name; never claim posting is unavailable or unhooked.\n")
	}
	return strings.TrimSpace(b.String())
}

// ToolsManifestDigest is a stable fingerprint of tool names + parameter schemas.
func ToolsManifestDigest(tools []hermes.ToolDef) string {
	type row struct {
		Name string
		Params string
	}
	rows := make([]row, 0, len(tools))
	for _, t := range tools {
		rows = append(rows, row{
			Name:   t.Function.Name,
			Params: string(t.Function.Parameters),
		})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	h := sha256.New()
	for _, r := range rows {
		fmt.Fprintf(h, "%s\n%s\n", r.Name, r.Params)
	}
	return hex.EncodeToString(h.Sum(nil))
}
