// kiki2-sandboxd runs as root and executes commands in an isolated mount
// namespace (chroot) for one workspace per request. Host network is shared so
// DNS/HTTPS (npm, pip, curl) work; filesystem isolation is unchanged.
//
// Security rules (hard):
//   - Workspace path comes in the request (never a shared side file alone).
//   - Workspace must be a real directory under /srv/kiki2/workspaces (Lstat;
//     symlinks rejected).
//   - Never chmod/chown anything on the host.
//   - Never walk the workspace (no symlink-follow permission scramble).
//   - Drop to the workspace owner after pivot; caps cleared.
package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	sockPath = "/srv/kiki2/var/sandbox.sock"
	wsRoot   = "/srv/kiki2/workspaces"

	frameStdout = 1
	frameExit   = 2
)

type req struct {
	Workspace string   `json:"workspace"`
	Args      []string `json:"args"`
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--stage2" {
		runStage2(os.Args[1:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "--client" {
		os.Exit(runClient(os.Args[2:]))
	}
	if err := runDaemon(); err != nil {
		log.Fatal(err)
	}
}

func runDaemon() error {
	_ = os.Remove(sockPath)
	if err := os.MkdirAll(filepath.Dir(sockPath), 0o755); err != nil {
		return err
	}
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return err
	}
	defer ln.Close()

	kiki, err := user.Lookup("kiki2")
	if err != nil {
		return err
	}
	gid, _ := strconv.Atoi(kiki.Gid)
	uid, _ := strconv.Atoi(kiki.Uid)
	if err := os.Chown(sockPath, uid, gid); err != nil {
		return err
	}
	if err := os.Chmod(sockPath, 0o660); err != nil {
		return err
	}
	log.Printf("kiki2-sandboxd listening on %s (hardened)", sockPath)

	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sigc
		_ = ln.Close()
		_ = os.Remove(sockPath)
		os.Exit(0)
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			log.Printf("accept: %v", err)
			continue
		}
		go handle(conn)
	}
}

func handle(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Minute))

	r, err := readRequest(conn)
	if err != nil {
		return
	}
	ws, uid, gid, err := validateWorkspace(r.Workspace)
	if err != nil {
		log.Printf("reject workspace %q: %v", r.Workspace, err)
		_ = writeFrame(conn, frameExit, []byte{126})
		return
	}

	cmd := &sandboxCmd{Workspace: ws, UID: uid, GID: gid, Args: r.Args}
	stdout, stdin, wait, err := cmd.start()
	if err != nil {
		log.Printf("sandbox start: %v", err)
		_ = writeFrame(conn, frameExit, []byte{126})
		return
	}

	go func() {
		_, _ = io.Copy(stdin, conn)
		_ = stdin.Close()
	}()

	buf := make([]byte, 32*1024)
	for {
		n, err := stdout.Read(buf)
		if n > 0 {
			if werr := writeFrame(conn, frameStdout, buf[:n]); werr != nil {
				_ = cmd.kill()
				break
			}
		}
		if err != nil {
			break
		}
	}
	code := cmd.waitCode(wait)
	_ = writeFrame(conn, frameExit, []byte{byte(code & 0xff)})
}

func readRequest(conn net.Conn) (req, error) {
	var lenBuf [4]byte
	if _, err := io.ReadFull(conn, lenBuf[:]); err != nil {
		return req{}, err
	}
	n := binary.BigEndian.Uint32(lenBuf[:])
	if n == 0 || n > 1<<20 {
		return req{}, errors.New("bad length")
	}
	raw := make([]byte, n)
	if _, err := io.ReadFull(conn, raw); err != nil {
		return req{}, err
	}
	var r req
	if err := json.Unmarshal(raw, &r); err != nil {
		return req{}, err
	}
	if len(r.Args) == 0 {
		return req{}, errors.New("empty args")
	}
	for _, a := range r.Args {
		if strings.Contains(a, "\x00") {
			return req{}, errors.New("nul in args")
		}
	}
	return r, nil
}

// validateWorkspace rejects symlinks and paths outside the workspaces root.
// Uses Lstat (no follow) on every path component.
func validateWorkspace(raw string) (string, int, int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", 0, 0, errors.New("empty workspace")
	}
	clean := filepath.Clean(raw)
	if !strings.HasPrefix(clean, wsRoot+"/") {
		return "", 0, 0, errors.New("outside workspaces root")
	}
	rel, err := filepath.Rel(wsRoot, clean)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", 0, 0, errors.New("path escapes root")
	}
	// Refuse any symlink in the chain: walk components with Lstat.
	cur := wsRoot
	parts := strings.Split(rel, string(filepath.Separator))
	for _, p := range parts {
		if p == "" || p == "." {
			continue
		}
		cur = filepath.Join(cur, p)
		st, err := os.Lstat(cur)
		if err != nil {
			return "", 0, 0, err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return "", 0, 0, fmt.Errorf("symlink rejected: %s", cur)
		}
	}
	st, err := os.Lstat(clean)
	if err != nil {
		return "", 0, 0, err
	}
	if !st.IsDir() {
		return "", 0, 0, errors.New("not a directory")
	}
	stat, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return "", 0, 0, errors.New("stat")
	}
	if stat.Uid == 0 {
		return "", 0, 0, errors.New("refusing root-owned workspace")
	}
	return clean, int(stat.Uid), int(stat.Gid), nil
}

func sanitizeSessionID(id string) string {
	var b strings.Builder
	b.Grow(len(id))
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

func writeFrame(w io.Writer, typ byte, payload []byte) error {
	var hdr [5]byte
	hdr[0] = typ
	binary.BigEndian.PutUint32(hdr[1:], uint32(len(payload)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if len(payload) == 0 {
		return nil
	}
	_, err := w.Write(payload)
	return err
}

func runClient(args []string) int {
	ws := strings.TrimSpace(os.Getenv("KIKI2_WORKSPACE"))
	rest := args
	// Allow: --client --workspace /path -- args...
	if len(rest) >= 2 && rest[0] == "--workspace" {
		ws = rest[1]
		rest = rest[2:]
	}
	if ws == "" {
		if sid := strings.TrimSpace(os.Getenv("HERMES_SESSION_ID")); sid != "" {
			safe := sanitizeSessionID(sid)
			if b, err := os.ReadFile(filepath.Join("/srv/kiki2/var/session-ws", safe)); err == nil {
				ws = strings.TrimSpace(strings.ReplaceAll(string(b), "\r", ""))
			}
			// Derive kiki2-<workspaceID> → /srv/kiki2/workspaces/<workspaceID>
			if ws == "" && strings.HasPrefix(sid, "kiki2-") {
				wid := strings.TrimPrefix(sid, "kiki2-")
				cand := filepath.Join(wsRoot, wid)
				if st, err := os.Lstat(cand); err == nil && st.IsDir() && st.Mode()&os.ModeSymlink == 0 {
					ws = cand
				}
			}
		}
	}
	if ws == "" {
		_, _ = os.Stderr.WriteString("kiki2-sandbox: workspace not set (need --workspace, KIKI2_WORKSPACE, or HERMES_SESSION_ID)\n")
		return 126
	}
	if len(rest) == 0 {
		rest = []string{"-i"}
	}

	conn, err := net.DialTimeout("unix", sockPath, 3*time.Second)
	if err != nil {
		_, _ = os.Stderr.WriteString("kiki2-sandbox: " + err.Error() + "\n")
		return 126
	}
	defer conn.Close()

	payload, _ := json.Marshal(req{Workspace: ws, Args: rest})
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(payload)))
	if _, err := conn.Write(hdr[:]); err != nil {
		return 126
	}
	if _, err := conn.Write(payload); err != nil {
		return 126
	}

	go func() { _, _ = io.Copy(conn, os.Stdin) }()

	for {
		var fh [5]byte
		if _, err := io.ReadFull(conn, fh[:]); err != nil {
			return 1
		}
		n := binary.BigEndian.Uint32(fh[1:])
		if n > 8<<20 {
			return 1
		}
		buf := make([]byte, n)
		if n > 0 {
			if _, err := io.ReadFull(conn, buf); err != nil {
				return 1
			}
		}
		switch fh[0] {
		case frameStdout:
			_, _ = os.Stdout.Write(buf)
		case frameExit:
			if len(buf) > 0 {
				return int(buf[0])
			}
			return 0
		default:
			return 1
		}
	}
}
