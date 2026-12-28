# Live agent smoke tests

**28 December 2026 · ProcBox 0.2.0-alpha.1 · native Windows x64 · Node 24.15.0**

Can a coding agent launch a server, get its shell back, find a detached child after the wrapper exits, and free the port without disrupting an unrelated server?

| CLI | Launch and identify child | Verified stop | Independent rebind | Sibling still answered |
| --- | --- | --- | --- | --- |
| Claude Code 2.1.316 | Pass | Pass | Pass | Pass |
| Codex CLI 0.180.0 | Pass | Pass | Pass | Pass |
| OpenCode 2.4.2 | Pass | Pass | Pass | Pass |

One confirmed end-to-end run per CLI on one machine. These are compatibility checks with explicit command instructions. They do not estimate reliability, autonomous tool choice or performance. Claude Code and Codex used their configured defaults. OpenCode used `openai/gpt-6-sol`. We did not test desktop apps, WSL or Linux.

A preliminary Claude Code call could not authenticate. It succeeded after interactive sign-in. One Codex launch attempt returned no recorded result, so we reran it and counted only the confirmed result. Earlier checks on prestarted servers are excluded from the table.

## What the test checks

The [opt-in runner](test/agent.mjs) creates a disposable Git directory with the local executable and a Node fixture. It opens an independent control server. The agent receives the launch command, the port to confirm, and instructions to use the returned run ID for a forced, verified stop. No agent is given the run ID in advance.

The observer polls the test listener for its unique marker and checks ProcBox's Windows job report for an owned port with the wrapper PID absent. A passing run requires the CLI to exit successfully, its output stream to contain the observed run ID and a positive verification field, a new bind to succeed on the original port, and the sibling to return its original marker and PID. The observer checks before cleanup. This verifies the resulting behavior, not the exact wording of each agent's final reply or the number of tool calls.

## Reproduce from the repository root

Requires Git, Node 24, a Windows build of ProcBox and the chosen CLI installed and signed in. Each invocation sends a real request to your configured model provider. It may use subscription quota or incur API charges. **Run only the command you want to test.** The suite is excluded from CI. Keep normal security controls enabled. Restricted Windows environments may deny listener or named-pipe access.

~~~powershell
go build -trimpath -o procbox.exe .
node test/agent.mjs claude launch
node test/agent.mjs codex launch
node test/agent.mjs opencode launch
~~~

The Codex test uses its workspace sandbox and built-in automatic approval review. The Claude test limits its shell allowlist to the fixture commands and disables interactive approvals. OpenCode uses a process-local permission configuration. Set `OPENCODE_BIN_PATH` to its native executable if only the npm shim is available. Set `PROCBOX_TEST_MODEL` to an available OpenCode provider/model when needed.

Use `inspect` instead of `launch` to let the runner start the job before the agent inspects and stops it. Each run prints a JSON summary. Avoid posting raw agent sessions, credentials or identifiable paths. A diagnostic run with `PROCBOX_TEST_DEBUG=1` can print parts of the CLI response on failure.

For a free, deterministic local check without agent access, use `node test/background.mjs`. See also the [original v0.1 comparison](BENCHMARKS.md).
