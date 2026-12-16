//go:build linux

package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

type sandboxCmd struct {
	Workspace string
	UID, GID  int
	Args      []string
	cmd       *exec.Cmd
}

func (c *sandboxCmd) start() (stdout io.ReadCloser, stdin io.WriteCloser, wait <-chan int, err error) {
	self, err := os.Executable()
	if err != nil {
		return nil, nil, nil, err
	}
	args := []string{
		"--stage2",
		"--ws", c.Workspace,
		"--uid", strconv.Itoa(c.UID),
		"--gid", strconv.Itoa(c.GID),
		"--",
	}
	args = append(args, c.Args...)
	cmd := exec.Command(self, args...)
	// Share the host network namespace so DNS/HTTPS work (npm, pip, curl).
	// Filesystem isolation remains via NEWNS + chroot; NEWNET left empty
	// previously and broke every name lookup (EAI_AGAIN).
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWNS | syscall.CLONE_NEWIPC |
			syscall.CLONE_NEWUTS | syscall.CLONE_NEWPID,
		Pdeathsig: syscall.SIGKILL,
	}
	stdin, err = cmd.StdinPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	stdout, err = cmd.StdoutPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return nil, nil, nil, err
	}
	c.cmd = cmd
	ch := make(chan int, 1)
	go func() {
		werr := cmd.Wait()
		code := 0
		if werr != nil {
			if ee, ok := werr.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else {
				code = 1
			}
		}
		ch <- code
	}()
	return stdout, stdin, ch, nil
}

func (c *sandboxCmd) kill() error {
	if c.cmd != nil && c.cmd.Process != nil {
		return c.cmd.Process.Kill()
	}
	return nil
}

func (c *sandboxCmd) waitCode(wait <-chan int) int {
	if wait == nil {
		return 1
	}
	return <-wait
}

func runStage2(args []string) {
	ws, uid, gid, bashArgs, err := parseStage2(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "stage2: %v\n", err)
		os.Exit(126)
	}
	if err := setupRoot(ws, uid, gid); err != nil {
		fmt.Fprintf(os.Stderr, "sandbox: %v\n", err)
		os.Exit(126)
	}
	// setupRoot used umask 0 for mount points; restore a normal mask for user files.
	syscall.Umask(0o022)
	env := []string{
		"HOME=/workspace",
		"TMPDIR=/tmp",
		"PATH=/usr/bin:/bin",
		"KIKI2_INSIDE_BWRAP=1",
	}
	bash := "/usr/bin/bash"
	if _, err := os.Stat(bash); err != nil {
		bash = "/bin/bash"
	}
	if err := dropPrivs(uid, gid); err != nil {
		fmt.Fprintf(os.Stderr, "drop: %v\n", err)
		os.Exit(126)
	}
	_ = setNoNewPrivs()
	argv := append([]string{bash}, bashArgs...)
	if err := syscall.Exec(bash, argv, env); err != nil {
		fmt.Fprintf(os.Stderr, "exec: %v\n", err)
		os.Exit(126)
	}
}

func parseStage2(args []string) (ws string, uid, gid int, bashArgs []string, err error) {
	i := 1 // skip --stage2
	for i < len(args) {
		switch args[i] {
		case "--ws":
			if i+1 >= len(args) {
				return "", 0, 0, nil, fmt.Errorf("missing --ws")
			}
			ws = args[i+1]
			i += 2
		case "--uid":
			if i+1 >= len(args) {
				return "", 0, 0, nil, fmt.Errorf("missing --uid")
			}
			uid, _ = strconv.Atoi(args[i+1])
			i += 2
		case "--gid":
			if i+1 >= len(args) {
				return "", 0, 0, nil, fmt.Errorf("missing --gid")
			}
			gid, _ = strconv.Atoi(args[i+1])
			i += 2
		case "--":
			bashArgs = args[i+1:]
			i = len(args)
		default:
			return "", 0, 0, nil, fmt.Errorf("unknown %s", args[i])
		}
	}
	if ws == "" || uid == 0 || len(bashArgs) == 0 {
		return "", 0, 0, nil, fmt.Errorf("incomplete stage2 args")
	}
	return ws, uid, gid, bashArgs, nil
}

func setupRoot(ws string, uid, gid int) error {
	// Unit UMask=0077 would make mount-point dirs 0700; after setpriv, bash
	// cannot traverse /usr to load libtinfo.so (EACCES).
	syscall.Umask(0)
	if err := syscall.Mount("none", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, ""); err != nil {
		return fmt.Errorf("make-private: %w", err)
	}
	root, err := os.MkdirTemp("", "kiki2-sbx-")
	if err != nil {
		return err
	}
	// MkdirTemp is 0700; after setuid the sandbox user must traverse "/".
	if err := os.Chmod(root, 0o755); err != nil {
		return fmt.Errorf("chmod root: %w", err)
	}
	// Bind-mount so the tree is a mount point (needed if we pivot later).
	if err := syscall.Mount(root, root, "", syscall.MS_BIND, ""); err != nil {
		return fmt.Errorf("bind root: %w", err)
	}
	for _, d := range []string{"usr", "lib", "lib64", "bin", "sbin", "etc", "proc", "dev", "tmp", "workspace", "skills", "old"} {
		p := filepath.Join(root, d)
		if err := os.MkdirAll(p, 0o755); err != nil {
			return err
		}
		_ = os.Chmod(p, 0o755)
	}
	// Follow symlinks only for whitelisted OS paths (/usr,/bin,/lib,…). Never for workspace.
	resolveOS := func(p string) string {
		base := p
		if strings.HasPrefix(p, "/proc/1/root") {
			base = strings.TrimPrefix(p, "/proc/1/root")
			if base == "" {
				base = "/"
			}
		}
		allowed := strings.HasPrefix(base, "/usr") || strings.HasPrefix(base, "/bin") ||
			strings.HasPrefix(base, "/lib") || strings.HasPrefix(base, "/sbin") ||
			strings.HasPrefix(base, "/etc/ssl") || strings.HasPrefix(base, "/etc/ca-certificates") ||
			strings.HasPrefix(base, "/etc/alternatives") || base == "/etc/resolv.conf"
		if !allowed {
			return p
		}
		// Resolve within pid1 root when applicable.
		probe := p
		if resolved, err := filepath.EvalSymlinks(probe); err == nil {
			return resolved
		}
		return p
	}
	bindRO := func(src, dst string) {
		src = resolveOS(src)
		st, err := os.Lstat(src)
		if err != nil {
			return
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return
		}
		if st.IsDir() {
			_ = os.MkdirAll(dst, 0o755)
		} else {
			_ = os.MkdirAll(filepath.Dir(dst), 0o755)
			f, err := os.OpenFile(dst, os.O_CREATE, 0o644)
			if err == nil {
				_ = f.Close()
			}
		}
		if err := syscall.Mount(src, dst, "", syscall.MS_BIND|syscall.MS_REC, ""); err != nil {
			return
		}
		// Do not remount RDONLY here: on this kernel a bind remount inherits
		// MS_NOEXEC and Execve(/usr/bin/bash) returns EACCES.
	}
	// Bind from pid 1's mount namespace so systemd ProtectSystem/noexec on this
	// service does not poison the sandbox's /usr and break shared libraries.
	host := func(p string) string { return "/proc/1/root" + p }
	bindRO(host("/usr"), filepath.Join(root, "usr"))
	bindRO(host("/lib"), filepath.Join(root, "lib"))
	bindRO(host("/lib64"), filepath.Join(root, "lib64"))
	_ = os.RemoveAll(filepath.Join(root, "bin"))
	_ = os.Symlink("usr/bin", filepath.Join(root, "bin"))
	_ = os.RemoveAll(filepath.Join(root, "sbin"))
	_ = os.Symlink("usr/sbin", filepath.Join(root, "sbin"))
	bindRO(host("/etc/ssl"), filepath.Join(root, "etc/ssl"))
	bindRO(host("/etc/ca-certificates"), filepath.Join(root, "etc/ca-certificates"))
	bindRO(host("/etc/alternatives"), filepath.Join(root, "etc/alternatives"))
	bindRO(host("/etc/resolv.conf"), filepath.Join(root, "etc/resolv.conf"))

	st, err := os.Lstat(ws)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("workspace vanished or became symlink")
	}
	if err := syscall.Mount(ws, filepath.Join(root, "workspace"), "", syscall.MS_BIND|syscall.MS_REC, ""); err != nil {
		return fmt.Errorf("bind workspace: %w", err)
	}
	// Shared skills: host KIKI2_SKILLS_ROOT (default /srv/kiki2/skills) → /skills (read-only).
	skillsSrc := strings.TrimSpace(os.Getenv("KIKI2_SKILLS_ROOT"))
	if skillsSrc == "" {
		skillsSrc = "/srv/kiki2/skills"
	}
	if st, err := os.Lstat(skillsSrc); err == nil && st.IsDir() && st.Mode()&os.ModeSymlink == 0 {
		skillsDst := filepath.Join(root, "skills")
		if err := syscall.Mount(skillsSrc, skillsDst, "", syscall.MS_BIND|syscall.MS_REC, ""); err == nil {
			_ = syscall.Mount("", skillsDst, "", syscall.MS_BIND|syscall.MS_REMOUNT|syscall.MS_RDONLY, "")
		}
	}
	if err := syscall.Mount("proc", filepath.Join(root, "proc"), "proc", 0, ""); err != nil {
		return fmt.Errorf("proc: %w", err)
	}
	if err := syscall.Mount("tmpfs", filepath.Join(root, "tmp"), "tmpfs", 0, "mode=1777,size=256m"); err != nil {
		return fmt.Errorf("tmp: %w", err)
	}
	if err := syscall.Mount("tmpfs", filepath.Join(root, "dev"), "tmpfs", 0, "mode=755,size=8m"); err != nil {
		return fmt.Errorf("dev: %w", err)
	}
	for _, n := range []string{"null", "zero", "urandom", "random", "tty"} {
		src := filepath.Join("/proc/1/root/dev", n)
		dst := filepath.Join(root, "dev", n)
		f, err := os.OpenFile(dst, os.O_CREATE, 0o666)
		if err == nil {
			_ = f.Close()
		}
		_ = syscall.Mount(src, dst, "", syscall.MS_BIND, "")
	}

	// chroot (not pivot_root): AppArmor treats pivot_root paths as
	// "disconnected" and denies lib opens for non-root (libtinfo EACCES).
	if err := syscall.Chroot(root); err != nil {
		return fmt.Errorf("chroot: %w", err)
	}
	if err := os.Chdir("/workspace"); err != nil {
		return fmt.Errorf("chdir workspace: %w", err)
	}
	return nil
}

func dropPrivs(uid, gid int) error {
	if err := syscall.Setgroups([]int{}); err != nil {
		return fmt.Errorf("setgroups: %w", err)
	}
	if err := syscall.Setgid(gid); err != nil {
		return fmt.Errorf("setgid: %w", err)
	}
	if err := syscall.Setuid(uid); err != nil {
		return fmt.Errorf("setuid: %w", err)
	}
	return nil
}

func setNoNewPrivs() error {
	const PR_SET_NO_NEW_PRIVS = 38
	_, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, PR_SET_NO_NEW_PRIVS, 1, 0)
	if errno != 0 {
		return errno
	}
	return nil
}
