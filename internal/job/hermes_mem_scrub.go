package job

import (
	"os"
	"path/filepath"
)

// scrubHermesSharedMemory empties Hermes shared profile files so no user fact
// can linger for the next turn. Memory stays Postgres/workspace-scoped.
func scrubHermesSharedMemory() {
	home := os.Getenv("HERMES_HOME")
	if home == "" {
		home = "/srv/kiki2/.hermes"
	}
	for _, name := range []string{"USER.md", "MEMORY.md"} {
		path := filepath.Join(home, "memories", name)
		_ = os.WriteFile(path, nil, 0o644)
	}
}
