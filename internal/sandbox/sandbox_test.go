package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestActivateDeactivate(t *testing.T) {
	dir := t.TempDir()
	ws := filepath.Join(dir, "ws")
	_ = os.MkdirAll(ws, 0o700)
	ptr := filepath.Join(dir, "active")
	SetActiveWorkspaceFileOverride(ptr)
	t.Cleanup(func() { SetActiveWorkspaceFileOverride("") })

	if err := Activate(ws); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(ptr)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(b)) != ws {
		t.Fatalf("got %q", b)
	}
	if err := Deactivate(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ptr); !os.IsNotExist(err) {
		t.Fatalf("expected removed, err=%v", err)
	}
}

func TestActivateSessionParallelSafe(t *testing.T) {
	dir := t.TempDir()
	SetSessionWorkspaceDirOverride(filepath.Join(dir, "session-ws"))
	t.Cleanup(func() { SetSessionWorkspaceDirOverride("") })

	wsA := filepath.Join(dir, "a")
	wsB := filepath.Join(dir, "b")
	_ = os.MkdirAll(wsA, 0o700)
	_ = os.MkdirAll(wsB, 0o700)

	if err := ActivateSession("kiki2-userA", wsA); err != nil {
		t.Fatal(err)
	}
	if err := ActivateSession("kiki2-userB", wsB); err != nil {
		t.Fatal(err)
	}
	gotA, err := LookupSessionWorkspace("kiki2-userA")
	if err != nil || gotA != wsA {
		t.Fatalf("A: %q %v", gotA, err)
	}
	gotB, err := LookupSessionWorkspace("kiki2-userB")
	if err != nil || gotB != wsB {
		t.Fatalf("B: %q %v", gotB, err)
	}
	_ = DeactivateSession("kiki2-userA")
	// Mapping is kept so Hermes can still resolve after the worker turn ends.
	gotA, err = LookupSessionWorkspace("kiki2-userA")
	if err != nil || gotA != wsA {
		t.Fatalf("A should remain after deactivate: %q %v", gotA, err)
	}
	gotB, _ = LookupSessionWorkspace("kiki2-userB")
	if gotB != wsB {
		t.Fatalf("B should remain: %q", gotB)
	}
}

func TestBubblewrapCommand(t *testing.T) {
	if _, err := lookBwrap(); err != nil {
		t.Skip("bwrap not installed on this host")
	}
	args, err := BubblewrapCommand("/tmp/ws", []string{"/bin/bash", "-c", "pwd"})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--bind /tmp/ws /workspace") {
		t.Fatalf("missing bind: %v", args)
	}
	if !strings.Contains(joined, "/bin/bash") {
		t.Fatalf("missing command: %v", args)
	}
}
