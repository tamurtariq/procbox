---
name: procbox
description: Start and supervise a Windows dev server in the background, confirm TCP or HTTP readiness, inspect recent logs, and stop it with verified port release. Use for local server lifecycle tasks, including detached launchers and smoke tests.
---

Use the trusted `procbox.exe` on PATH in the project worktree. Keep normal shell permissions. Run each command separately. Replace placeholders with the requested details. Use a short lowercase job name such as `web`.

- Start the requested command with `procbox.exe start --name web --port PORT --json -- COMMAND`. The server itself must bind PORT. Save the returned `id` and check `portState` is `owned`. Never launch a second copy on failure.
- For a requested health check use `procbox.exe wait web --id ID --http /health --json` with the actual read-only path on 127.0.0.1. Omit `--http /health` for TCP. A failed wait leaves the job running.
- Inspect a live run with `procbox.exe status web --id ID --json` (an array) or `procbox.exe logs web --id ID --tail 10`. If resuming, obtain the ID from status and confirm this is the intended job.
- Leave the server running unless asked to stop or clean up. Use `procbox.exe stop web --id ID --verify --json`. When explicitly authorized to force cleanup, use `procbox.exe stop web --id ID --force --verify --json`. Require `verified: true` and a free port before reporting success.

Report errors, including stale IDs, permission denials or a foreign listener. Never kill by port or retry without the ID.
