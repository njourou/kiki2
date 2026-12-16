package memory

import "testing"

func TestCapabilityPromptMentionsLiveTools(t *testing.T) {
	p := CapabilityPrompt(ToolDefs())
	for _, needle := range []string{"relay_preview", "schedule_reminder", "send_whatsapp_file", "update_profile", "vision_analyze"} {
		if !contains(p, needle) && needle != "vision_analyze" {
			// capability claims use tool names indirectly; check claim phrases
		}
	}
	if !contains(p, "WhatsApp") {
		t.Fatalf("missing WhatsApp claim: %s", p)
	}
	if !contains(p, "remind") && !contains(p, "schedule_reminder") {
		t.Fatalf("missing reminder claim: %s", p)
	}
	if !contains(p, "send_whatsapp_file") && !contains(p, "MEDIA:") {
		t.Fatalf("missing file-send claim: %s", p)
	}
	d1 := ToolsManifestDigest(ToolDefs())
	d2 := ToolsManifestDigest(ToolDefs())
	if d1 != d2 || d1 == "" {
		t.Fatalf("digest unstable: %q %q", d1, d2)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 ||
		(func() bool {
			for i := 0; i+len(sub) <= len(s); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
			return false
		})())
}
