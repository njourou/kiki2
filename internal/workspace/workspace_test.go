package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureAndResolve(t *testing.T) {
	root := t.TempDir()
	tpl := t.TempDir()
	_ = os.MkdirAll(filepath.Join(tpl, "library"), 0o755)
	_ = os.WriteFile(filepath.Join(tpl, "PROFILE.md"), []byte("id={{.WORKSPACE_ID}} name={{.DISPLAY_NAME}}\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tpl, "library", "INDEX.md"), []byte("# index\n"), 0o644)

	m := &Manager{Root: root, TemplateRoot: tpl}
	info, err := m.Ensure("user_demo", "Demo")
	if err != nil {
		t.Fatal(err)
	}
	if info.Path != filepath.Join(root, "user_demo") {
		t.Fatalf("path=%s", info.Path)
	}
	body, err := os.ReadFile(filepath.Join(info.Path, "PROFILE.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "user_demo") || !strings.Contains(string(body), "Demo") {
		t.Fatalf("profile=%q", body)
	}
	idx, err := m.ReadLibraryIndex("user_demo")
	if err != nil || !strings.Contains(idx, "# index") {
		t.Fatalf("index=%q err=%v", idx, err)
	}

	abs, err := m.Resolve("user_demo", "library/foo.sh")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "user_demo", "library", "foo.sh")
	if abs != want {
		t.Fatalf("got %s want %s", abs, want)
	}
}

func TestResolveRejectsEscape(t *testing.T) {
	m := &Manager{Root: t.TempDir()}
	_, _ = m.Ensure("u1", "U")
	cases := []string{"../etc/passwd", "..\\..\\secret", "/etc/passwd", "library/../../x"}
	for _, c := range cases {
		if _, err := m.Resolve("u1", c); err == nil {
			t.Fatalf("expected reject for %q", c)
		}
	}
}

func TestValidateID(t *testing.T) {
	m := &Manager{}
	if err := m.ValidateID("../x"); err == nil {
		t.Fatal("expected invalid")
	}
	if err := m.ValidateID("ok_user-1"); err != nil {
		t.Fatal(err)
	}
}
