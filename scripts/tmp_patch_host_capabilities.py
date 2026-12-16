#!/usr/bin/env python3
"""Restore errands-capable sources, then patch vision/send/scheduler capabilities."""
from __future__ import annotations

import shutil
from pathlib import Path

SRC = Path("/home/ubuntu/kiki2-meta2-20261207/stage/src.new")
APP = Path("/srv/kiki2/app")


def restore() -> None:
    pairs = [
        ("internal/job/pipeline.go", "internal/job/pipeline.go"),
        ("internal/memory/tool.go", "internal/memory/tool.go"),
        ("internal/job/stackscrub.go", "internal/job/stackscrub.go"),
    ]
    for rel_src, rel_dst in pairs:
        src = SRC / rel_src
        dst = APP / rel_dst
        bak = dst.with_suffix(dst.suffix + ".bak-pre-capfix")
        shutil.copy2(dst, bak)
        shutil.copy2(src, dst)
        print("restored", dst, "from", src, "bak", bak)


def patch_tool() -> None:
    p = APP / "internal/memory/tool.go"
    t = p.read_text()
    if "ToolSendWhatsAppFile" not in t:
        t = t.replace(
            'ToolCancelReminder   = "cancel_reminder"\n',
            'ToolCancelReminder   = "cancel_reminder"\n\tToolSendWhatsAppFile = "send_whatsapp_file"\n',
            1,
        )
    if 'fn(ToolSendWhatsAppFile' not in t:
        needle = 'fn(ToolCancelReminder, "Cancel a pending reminder by id or body substring."'
        idx = t.find(needle)
        if idx < 0:
            raise SystemExit("cancel reminder fn not found")
        # find end of that fn(...), block — next `},\n\t}` before Phyll or end of ToolDefs
        insert_at = t.find("},\n\t}\n}", idx)
        if insert_at < 0:
            insert_at = t.find("}\n}", idx)
        block = ''',
		fn(ToolSendWhatsAppFile, "Send a file from THIS user's /workspace to their WhatsApp chat (image/video/audio/doc). Prefer this over saying there is no send tool. path must be /workspace/... (pdf/png/jpg/webp/gif/docx/xlsx/mp3/ogg/m4a/wav/mp4/txt/csv, max 16MB). Optional caption.", `{
			"type":"object",
			"properties":{
				"path":{"type":"string","description":"/workspace/... file path"},
				"caption":{"type":"string","description":"Optional text shown with the attachment"}
			},
			"required":["path"]
		}`)'''
        # Insert before the closing of ToolDefs return slice.
        # Find ToolCancelReminder fn and insert after its closing `),`
        end_fn = t.find("`),", idx)
        if end_fn < 0:
            raise SystemExit("cancel fn end not found")
        end_fn = end_fn + 3
        t = t[:end_fn] + block + t[end_fn:]

    # Expand list_reminders description
    t = t.replace(
        'fn(ToolListReminders, "List this user\'s pending WhatsApp reminders."',
        'fn(ToolListReminders, "List this user\'s WhatsApp reminder schedule: pending next fires, plus recently delivered ones (so you can confirm 08:00/19:00 etc. actually fire)."',
        1,
    )

    # Executor fields
    if "WorkspaceID" not in t:
        t = t.replace(
            "\tPhone    string\n",
            "\tPhone         string\n\tWorkspaceID   string\n\tWorkspaceRoot string\n",
            1,
        )
        # may have tabs alignment issues with Errands field — handle both
        if "WorkspaceID" not in t:
            t = t.replace(
                "\tPhone    string\n\tErrands",
                "\tPhone         string\n\tWorkspaceID   string\n\tWorkspaceRoot string\n\tErrands",
                1,
            )

    # Tools prompt snippet line
    if "send_whatsapp_file:" not in t:
        t = t.replace(
            "- list_reminders / cancel_reminder: show or cancel pending reminders\n",
            "- list_reminders / cancel_reminder: show pending + recently fired reminders (use this to verify schedules like 08:00/19:00), or cancel\n"
            "- send_whatsapp_file: deliver a /workspace file (reel/mp4, song/mp3, poster/png, pdf, …) as a WhatsApp attachment — or put MEDIA:/workspace/... on its own line in your reply. Never say there is no send tool for files.\n",
            1,
        )

    # Replace list_reminders case body if still old
    old_case = '''\tcase ToolListReminders:
\t\tlist, err := e.Store.ListPendingReminders(ctx, e.UserID, 20)
\t\tif err != nil {
\t\t\treturn "", err
\t\t}
\t\tif len(list) == 0 {
\t\t\treturn "no pending reminders", nil
\t\t}
\t\tloc, _ := time.LoadLocation("Africa/Nairobi")
\t\tif loc == nil {
\t\t\tloc = time.FixedZone("EAT", 3*3600)
\t\t}
\t\tvar sb strings.Builder
\t\tfor _, r := range list {
\t\t\trecur := ""
\t\t\tif r.Recurrence != "" {
\t\t\t\trecur = " [" + r.Recurrence + "]"
\t\t\t}
\t\t\tsb.WriteString(fmt.Sprintf("- id=%s at %s%s — %s\\n", r.ID, r.FireAt.In(loc).Format("Mon 2 Jan 15:04 MST"), recur, r.Body))
\t\t}
\t\treturn sb.String(), nil'''
    new_case = '''\tcase ToolListReminders:
\t\tloc, _ := time.LoadLocation("Africa/Nairobi")
\t\tif loc == nil {
\t\t\tloc = time.FixedZone("EAT", 3*3600)
\t\t}
\t\tlist, err := e.Store.ListPendingReminders(ctx, e.UserID, 20)
\t\tif err != nil {
\t\t\treturn "", err
\t\t}
\t\tfired, _ := e.Store.ListRecentFiredReminders(ctx, e.UserID, 10)
\t\tvar sb strings.Builder
\t\tsb.WriteString("## Pending (will fire)\\n")
\t\tif len(list) == 0 {
\t\t\tsb.WriteString("(none)\\n")
\t\t} else {
\t\t\tfor _, r := range list {
\t\t\t\trecur := ""
\t\t\t\tif r.Recurrence != "" {
\t\t\t\t\trecur = " [" + r.Recurrence + "]"
\t\t\t\t}
\t\t\t\tlast := ""
\t\t\t\tif r.FiredAt != nil {
\t\t\t\t\tlast = " last_fired=" + r.FiredAt.In(loc).Format("Mon 2 Jan 15:04 MST")
\t\t\t\t}
\t\t\t\tsb.WriteString(fmt.Sprintf("- id=%s next=%s%s%s — %s\\n", r.ID, r.FireAt.In(loc).Format("Mon 2 Jan 15:04 MST"), recur, last, r.Body))
\t\t\t}
\t\t}
\t\tsb.WriteString("\\n## Recently fired\\n")
\t\tif len(fired) == 0 {
\t\t\tsb.WriteString("(none yet)\\n")
\t\t} else {
\t\t\tfor _, r := range fired {
\t\t\t\twhen := ""
\t\t\t\tif r.FiredAt != nil {
\t\t\t\t\twhen = r.FiredAt.In(loc).Format("Mon 2 Jan 15:04 MST")
\t\t\t\t}
\t\t\t\trecur := ""
\t\t\t\tif r.Recurrence != "" {
\t\t\t\t\trecur = " [" + r.Recurrence + "]"
\t\t\t\t}
\t\t\t\tsb.WriteString(fmt.Sprintf("- id=%s fired=%s%s status=%s — %s\\n", r.ID, when, recur, r.Status, r.Body))
\t\t\t}
\t\t}
\t\treturn sb.String(), nil
\tcase ToolSendWhatsAppFile:
\t\tpath := str("path")
\t\tcaption := str("caption")
\t\tif path == "" {
\t\t\treturn "", fmt.Errorf("path required")
\t\t}
\t\twsPath, err := normalizeWorkspaceMediaPath(path)
\t\tif err != nil {
\t\t\treturn "", err
\t\t}
\t\tif err := e.verifyWorkspaceFile(wsPath); err != nil {
\t\t\treturn "", err
\t\t}
\t\tif e.Outbound == nil {
\t\t\treturn "", fmt.Errorf("outbound unavailable")
\t\t}
\t\tbody := "MEDIA:" + wsPath
\t\tif caption != "" {
\t\t\tbody = caption + "\\nMEDIA:" + wsPath
\t\t}
\t\tif err := e.Outbound.Send(ctx, e.Phone, body); err != nil {
\t\t\treturn "", fmt.Errorf("send failed: %w", err)
\t\t}
\t\treturn fmt.Sprintf("ok: queued WhatsApp file %s for this chat. Confirm to the user that the attachment is on its way.", wsPath), nil'''
    if "case ToolSendWhatsAppFile:" not in t:
        if old_case not in t:
            # try with emdash variants already present — use looser replace via marker
            marker = "\tcase ToolListReminders:"
            end = t.find("\tcase ToolCancelReminder:", t.find(marker))
            if end < 0:
                raise SystemExit("list/cancel cases not found")
            t = t[: t.find(marker)] + new_case + "\n" + t[end:]
        else:
            t = t.replace(old_case, new_case, 1)

    # Imports
    if '"os"' not in t:
        t = t.replace(
            '\t"fmt"\n',
            '\t"fmt"\n\t"os"\n\t"path/filepath"\n',
            1,
        )
    elif '"path/filepath"' not in t:
        t = t.replace('\t"os"\n', '\t"os"\n\t"path/filepath"\n', 1)

    helpers = '''

var sendWhatsAppExts = map[string]bool{
	".pdf": true, ".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true,
	".docx": true, ".xlsx": true, ".mp3": true, ".ogg": true, ".m4a": true, ".wav": true,
	".mp4": true, ".txt": true, ".csv": true,
}

func normalizeWorkspaceMediaPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	p = strings.TrimPrefix(p, "MEDIA:")
	p = strings.TrimSpace(p)
	p = strings.Trim(p, "`\\"'")
	if !strings.HasPrefix(p, "/workspace/") {
		return "", fmt.Errorf("path must start with /workspace/")
	}
	if strings.Contains(p, "\\x00") || strings.Contains(p, "..") {
		return "", fmt.Errorf("invalid path")
	}
	ext := strings.ToLower(filepath.Ext(p))
	if !sendWhatsAppExts[ext] {
		return "", fmt.Errorf("unsupported file type %s", ext)
	}
	return p, nil
}

func (e *Executor) verifyWorkspaceFile(wsPath string) error {
	root := strings.TrimSpace(e.WorkspaceRoot)
	if root == "" {
		root = strings.TrimSpace(os.Getenv("KIKI2_WORKSPACES_ROOT"))
	}
	if root == "" {
		root = "/srv/kiki2/workspaces"
	}
	wsID := strings.TrimSpace(e.WorkspaceID)
	if wsID == "" {
		return fmt.Errorf("workspace unavailable")
	}
	rel := filepath.Clean(filepath.FromSlash(strings.TrimPrefix(wsPath, "/workspace/")))
	if rel == "." || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("invalid path")
	}
	wsRoot := filepath.Clean(filepath.Join(root, wsID))
	full := filepath.Clean(filepath.Join(wsRoot, rel))
	sep := string(os.PathSeparator)
	if full != wsRoot && !strings.HasPrefix(full, wsRoot+sep) {
		return fmt.Errorf("path outside workspace")
	}
	st, err := os.Stat(full)
	if err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("file not found: %s", wsPath)
	}
	if st.Size() <= 0 {
		return fmt.Errorf("file empty")
	}
	if st.Size() > 16<<20 {
		return fmt.Errorf("file too large (max 16MB)")
	}
	return nil
}
'''
    if "func normalizeWorkspaceMediaPath" not in t:
        t = t.rstrip() + helpers + "\n"

    p.write_text(t)
    print("patched tool.go")


def patch_pipeline() -> None:
    p = APP / "internal/job/pipeline.go"
    t = p.read_text()
    if "WorkspaceRoot:" not in t:
        old = """\tex := &memory.Executor{
\t\tStore:    p.Store,
\t\tEmbedder: p.Embedder,
\t\tOutbound: p.Outbound,
\t\tUserID:   user.ID,
\t\tPhone:    user.PhoneE164,
\t}"""
        new = """\twsRoot := strings.TrimSpace(os.Getenv("KIKI2_WORKSPACES_ROOT"))
\tif wsRoot == "" {
\t\twsRoot = "/srv/kiki2/workspaces"
\t}
\tex := &memory.Executor{
\t\tStore:         p.Store,
\t\tEmbedder:      p.Embedder,
\t\tOutbound:      p.Outbound,
\t\tUserID:        user.ID,
\t\tPhone:         user.PhoneE164,
\t\tWorkspaceID:   user.WorkspaceID,
\t\tWorkspaceRoot: wsRoot,
\t}"""
        if old not in t:
            # host may already set Errands on next lines
            old2 = """\tex := &memory.Executor{
\t\tStore:    p.Store,
\t\tEmbedder: p.Embedder,
\t\tOutbound: p.Outbound,
\t\tUserID:   user.ID,
\t\tPhone:    user.PhoneE164,
\t}
\tif errandsOn {
\t\tex.Errands = p.Errands
\t}"""
            new2 = """\twsRoot := strings.TrimSpace(os.Getenv("KIKI2_WORKSPACES_ROOT"))
\tif wsRoot == "" {
\t\twsRoot = "/srv/kiki2/workspaces"
\t}
\tex := &memory.Executor{
\t\tStore:         p.Store,
\t\tEmbedder:      p.Embedder,
\t\tOutbound:      p.Outbound,
\t\tUserID:        user.ID,
\t\tPhone:         user.PhoneE164,
\t\tWorkspaceID:   user.WorkspaceID,
\t\tWorkspaceRoot: wsRoot,
\t}
\tif errandsOn {
\t\tex.Errands = p.Errands
\t}"""
            if old2 in t:
                t = t.replace(old2, new2, 1)
            else:
                raise SystemExit("executor init block not found in pipeline.go")
        else:
            t = t.replace(old, new, 1)
    p.write_text(t)
    print("patched pipeline.go")


def patch_stackscrub() -> None:
    p = APP / "internal/job/stackscrub.go"
    t = p.read_text()
    extra = '''\tregexp.MustCompile(`(?i)can only live inside (ig|fb|instagram|facebook)`),
\tregexp.MustCompile(`(?i)no (way|tool) to send (a )?(file|reel|song|video|audio|mp4|mp3)`),
\tregexp.MustCompile(`(?i)can'?t (send|attach) (a )?(file|reel|song|video|audio)`),
\tregexp.MustCompile(`(?i)cannot (send|attach) (a )?(file|reel|song|video|audio)`),
'''
    if "file|reel|song|video|audio|mp4|mp3" not in t:
        anchor = '\tregexp.MustCompile(`(?i)on your phone:\\s*open the chat`),\n'
        if anchor not in t:
            anchor = "\tregexp.MustCompile(`(?i)on your phone:\\s*open the chat`),\n"
        if anchor in t:
            t = t.replace(anchor, anchor + extra, 1)
        else:
            print("WARN: could not insert falseNoSend extras")
    # improve relayCapabilityFix if present
    t = t.replace(
        'const relayCapabilityFix = "I can text them on WhatsApp from here — tell me the exact message (or confirm \\"hey\\") and I\'ll send a preview for you to approve before it goes out."',
        'const relayCapabilityFix = "I can text them on WhatsApp from here — and I can attach files/reels/songs from this chat too. Tell me what to send (or confirm the draft) and I\'ll deliver it."',
        1,
    )
    p.write_text(t)
    print("patched stackscrub.go")


def patch_memory_block() -> None:
    p = APP / "internal/memory/memory.go"
    t = p.read_text()
    if "last_fired=" not in t:
        t = t.replace(
            'sb.WriteString("\\n## Pending WhatsApp reminders\\n")',
            'sb.WriteString("\\n## Pending WhatsApp reminders (source of truth — call list_reminders to also see recently fired)\\n")',
            1,
        )
        old = '''\t\t\tsb.WriteString(fmt.Sprintf("- id=%s at %s%s — %s\\n", r.ID, r.FireAt.In(loc).Format("Mon 2 Jan 15:04 MST"), recur, r.Body))'''
        new = '''\t\t\tlast := ""
\t\t\tif r.FiredAt != nil {
\t\t\t\tlast = " last_fired=" + r.FiredAt.In(loc).Format("Mon 2 Jan 15:04 MST")
\t\t\t}
\t\t\tsb.WriteString(fmt.Sprintf("- id=%s next=%s%s%s — %s\\n", r.ID, r.FireAt.In(loc).Format("Mon 2 Jan 15:04 MST"), recur, last, r.Body))'''
        if old in t:
            t = t.replace(old, new, 1)
        p.write_text(t)
        print("patched memory.go system block")
    else:
        print("memory.go already patched")


def patch_identity() -> None:
    # keep the identity.go we already uploaded if it compiles; ensure vision/send wording present
    p = APP / "internal/job/identity.go"
    t = p.read_text()
    if "vision_analyze on that path before answering — do not judge" not in t:
        print("WARN: identity.go missing vision wording; leaving as-is")
    else:
        print("identity.go ok")


if __name__ == "__main__":
    restore()
    patch_tool()
    patch_pipeline()
    patch_stackscrub()
    patch_memory_block()
    patch_identity()
    print("done")
