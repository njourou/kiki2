package job

import "testing"

func TestParseSharedContacts(t *testing.T) {
	body := `[shared contact — structured vCard, not an image; no OCR needed]
name: Unknown
phone: +254740028870
If the user wants you to text them: save_contact, then relay_preview with a draft, wait for confirm, then relay_send.`
	got := parseSharedContacts(body)
	if len(got) != 1 {
		t.Fatalf("len=%d", len(got))
	}
	if got[0].Phone != "+254740028870" {
		t.Fatalf("phone %q", got[0].Phone)
	}
	if got[0].Name == "" || got[0].Name == "Unknown" {
		t.Fatalf("name %q", got[0].Name)
	}
}
