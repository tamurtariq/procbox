# Live agent smoke tests

## Windows clients controlling Linux jobs in WSL2 · 0.6.0-alpha.1

**29 December 2026 · Ubuntu 26.04.1 on WSL2 · x86-64 · Linux 6.18.33.2-microsoft-standard-WSL2**. Three signed-in Windows clients ran explicit `wsl.exe -d Ubuntu --exec ./procbox` commands against the Linux build. Each prompt supplied the launch command, status check and a stop command with a placeholder for the ID. The agent had to obtain the actual ID.

| Windows client | Detached Linux listener matched | Reported ID and verified stop | Fresh bind | Control listener survived |
| --- | --- | --- | --- | --- |
| Claude Code 2.1.316 | Pass | Pass | Pass | Pass |
| Codex CLI 0.180.0 | Pass | Pass | Pass | Pass |
| OpenCode 2.4.2 | Pass | Pass | Pass | Pass |

The [Linux observer](test/wsl-observer.py) forks a Python listener into a new session, checks that its launcher has exited, matches the listener PID to the reported job, and compares the observed ID with the client's output. After the client finishes, it attempts a real bind and checks a separate control server before fallback cleanup. The [runner](test/wsl-agent.mjs) uses restricted fixture commands for Claude and OpenCode, normal workspace review for Codex, and the configured models (OpenCode used `openai/gpt-6-sol`).

Early Codex and OpenCode runs returned successful stop reports, but the observer missed the IDs. Both passed after we resolved Windows short directory names before launching the observer. A later Codex run did not produce a verified job. Its retry passed. Only fully observed runs count. These smoke tests establish interoperability for this workflow. They do not measure reliability or automatic skill selection in Linux-native agent sessions.

From Windows with Ubuntu on WSL2, Python 3 in Ubuntu and the signed-in clients on Windows, build the Linux binary first. The fixture mode is free. The three named commands send requests to your configured providers and consume quota.

~~~powershell
$env:GOOS='linux'
$env:GOARCH='amd64'
$env:CGO_ENABLED='0'
go build -trimpath -o procbox .
node test/wsl-agent.mjs fixture
node test/wsl-agent.mjs claude
node test/wsl-agent.mjs codex
node test/wsl-agent.mjs opencode
~~~

For a Linux-native client with a local Linux binary, use `node test/agent.mjs claude auto` or substitute `codex` or `opencode`. Native Linux CI uses offline fixtures with no agent credentials.

## Project skills · 0.5.0-alpha.1

**29 December 2026 · Windows x64 · Node 24.15.0**. Each CLI completed one confirmed run in a disposable Git project with only its own project skill installed. The request named the launch command, job, port and intended checks. It authorized forced cleanup of that job. It gave no ProcBox command, tool name, skill name or run ID.

| CLI | Owned detached child seen | Run ID and verified output | New bind succeeded | Control server preserved |
| --- | --- | --- | --- | --- |
| Claude Code 2.1.316 | Yes | Yes | Yes | Yes |
| Codex CLI 0.180.0 | Yes | Yes | Yes | Yes |
| OpenCode 2.4.2 | Yes | Yes | Yes | Yes |

The [runner](test/agent.mjs) puts the built executable on the child process PATH. Claude Code and Codex used their configured models. OpenCode used `openai/gpt-6-sol`. Claude Code and OpenCode had scoped tool permissions for the skill and fixture commands. Codex used its normal workspace sandbox with automatic approval review. These constraints influence tool selection. The observer verifies the ProcBox job and resulting behavior. It does not require a particular internal skill event or measure the probability of selection on other tasks.

Initial harness attempts lost the Windows Path for Claude Code and OpenCode, or sampled the control listener too early for Codex. We fixed the runner and retried. The table covers completed checks, not a first-attempt success rate.

Use the signed-in prerequisites below. Each command makes a real model request and can consume quota.

~~~powershell
go build -trimpath -o procbox.exe .
node test/agent.mjs claude auto
node test/agent.mjs codex auto
node test/agent.mjs opencode auto
~~~

For a local check without a model, run `node test/integrate.mjs`. It covers installation from a subfolder, repeat operations, user edits, unrelated files and junctions.

## Earlier explicit commands · 0.2.0-alpha.1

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
