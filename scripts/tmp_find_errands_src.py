from pathlib import Path

roots = [
    Path("/home/ubuntu/kiki2-meta2-20261207/stage/src.new"),
    Path("/home/ubuntu/kiki2-errands-20261207/stage/src"),
    Path("/home/ubuntu/kiki2-errands-20261207/backups/tone/src"),
    Path("/home/ubuntu/kiki2-errands-20261207/backups/cansend/src"),
    Path("/home/ubuntu/kiki2-errands-20261207/backups/src"),
    Path("/home/ubuntu/kiki2-relay-20261207/backups/app-full"),
]
for root in roots:
    print("====", root, "exists", root.exists())
    for rel in [
        "internal/job/pipeline.go",
        "internal/memory/tool.go",
        "internal/job/stackscrub.go",
    ]:
        p = root / rel
        if not p.exists():
            print(" missing", rel)
            continue
        t = p.read_text(errors="ignore")
        marks = {
            "Errands": t.count("Errands"),
            "ErrandDrafter": t.count("ErrandDrafter"),
            "ErrandsPrompt": t.count("ErrandsPrompt"),
            "errandCapability": t.count("errandCapability"),
            "scrubFalseNoSendFor": t.count("scrubFalseNoSendFor"),
            "DraftFromRequest": t.count("DraftFromRequest"),
            "phyll": t.lower().count("phyll"),
        }
        print(rel, "lines", t.count("\n") + 1, marks)
