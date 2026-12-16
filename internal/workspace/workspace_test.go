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
	_ = os.MkdirAll(filepath.Join(tpl, "docs"), 0o755)
	_ = os.WriteFile(filepath.Join(tpl, "PROFILE.md"), []byte("id={{.WORKSPACE_ID}} name={{.DISPLAY_NAME}}\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tpl, "library", "INDEX.md"), []byte("# index\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tpl, "docs", "WORKSPACE.md"), []byte("managed-v1 {{.WORKSPACE_ID}}\n"), 0o644)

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
	managed, err := os.ReadFile(filepath.Join(info.Path, "docs", "WORKSPACE.md"))
	if err != nil || !strings.Contains(string(managed), "managed-v1") {
		t.Fatalf("managed=%q err=%v", managed, err)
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

func TestManagedSeedSyncsOnTemplateChange(t *testing.T) {
	root := t.TempDir()
	tpl := t.TempDir()
	_ = os.MkdirAll(filepath.Join(tpl, "docs"), 0o755)
	_ = os.MkdirAll(filepath.Join(tpl, "library"), 0o755)
	_ = os.WriteFile(filepath.Join(tpl, "docs", "WORKSPACE.md"), []byte("v1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tpl, "library", "INDEX.md"), []byte("# index v1\n"), 0o644)

	m := &Manager{Root: root, TemplateRoot: tpl}
	if _, err := m.Ensure("u1", "U"); err != nil {
		t.Fatal(err)
	}
	idxPath := filepath.Join(root, "u1", "library", "INDEX.md")
	_ = os.WriteFile(idxPath, []byte("# user edited\n"), 0o644)

	_ = os.WriteFile(filepath.Join(tpl, "docs", "WORKSPACE.md"), []byte("v2-updated\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tpl, "library", "INDEX.md"), []byte("# index v2 should not overwrite\n"), 0o644)

	if _, err := m.Ensure("u1", "U"); err != nil {
		t.Fatal(err)
	}
	managed, _ := os.ReadFile(filepath.Join(root, "u1", "docs", "WORKSPACE.md"))
	if !strings.Contains(string(managed), "v2-updated") {
		t.Fatalf("managed seed not synced: %q", managed)
	}
	idx, _ := os.ReadFile(idxPath)
	if !strings.Contains(string(idx), "user edited") {
		t.Fatalf("INDEX.md was overwritten: %q", idx)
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

func TestResolveRejectsSymlinkedParentEscape(t *testing.T) {
	root := t.TempDir()
	m := &Manager{Root: root}
	if _, err := m.Ensure("u1", "U"); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	link := filepath.Join(root, "u1", "library", "out")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	if _, err := m.Resolve("u1", "library/out/new.txt"); err == nil {
		t.Fatal("expected reject for write via escaping symlink parent")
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
