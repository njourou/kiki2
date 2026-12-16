# Kiki runtime prompt

Behavior rules are built each turn in the Go control plane (`internal/job` + `internal/memory`), not from this file.

- Voice / secrecy / lore: `internal/job/identity.go`
- Capability claims: `memory.CapabilityPrompt` from the live tool list
- Tools: `memory.ToolDefs` / `PhyllToolDefs`

Do not duplicate relay, vision, file-send, or scheduler rules here — they drift.
