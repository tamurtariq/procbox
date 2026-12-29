# ProcBox

**Let Claude Code, Codex and OpenCode start a Windows dev server, check readiness and verify shutdown.**

[![Windows CI](https://github.com/tamurtariq/procbox/actions/workflows/windows.yml/badge.svg)](https://github.com/tamurtariq/procbox/actions/workflows/windows.yml)
[![Release](https://img.shields.io/github/v/release/tamurtariq/procbox?include_prereleases&label=download)](https://github.com/tamurtariq/procbox/releases)
[![MIT](https://img.shields.io/badge/license-MIT-317a64)](LICENSE)

A coding agent can stop a launcher while its dev server keeps listening. Or the server can stop and a different process can take the same port. ProcBox tracks a Windows process tree from launch and reports these outcomes separately.

![ProcBox installs three project skills. Claude Code selects ProcBox, starts and stops a Windows server, and a fresh process rebinds the port.](docs/procbox.gif)

[Download the Windows x64 alpha](https://github.com/tamurtariq/procbox/releases) · [Live agent results](AGENT-TESTS.md) · [Compare the tools](BENCHMARKS.md) · [Report a failure](https://github.com/tamurtariq/procbox/issues/new/choose)

## Automatic integration

Put a trusted copy of `procbox.exe` on the agent's PATH. In a trusted project, run the following commands and start a fresh agent session.

~~~powershell
procbox.exe version
procbox.exe integrate install all
procbox.exe integrate status all
~~~

Try a request like this in a project with a dev script that listens on port 5173.

> Start npm run dev in the background on port 5173. Check that our server owns the port, then stop that run and verify the port is free.

ProcBox installs a small [skill](integration/procbox/SKILL.md) that agents can select from your request. The agent decides when to use it. Ordinary shell commands are unchanged. Normal approval and workspace trust settings still apply.

| Install just one | Project file |
| --- | --- |
| `procbox.exe integrate install claude` | [Claude Code](https://code.claude.com/docs/en/skills) · `.claude/skills/procbox/SKILL.md` |
| `procbox.exe integrate install codex` | [Codex](https://developers.openai.com/codex/skills/) · `.agents/skills/procbox/SKILL.md` |
| `procbox.exe integrate install opencode` | [OpenCode](https://opencode.ai/docs/skills/) · `.opencode/skills/procbox/SKILL.md` |

Use `procbox.exe integrate remove all` to remove matching files. Substitute a single target to manage just that path. OpenCode can also discover the other two directories. The commands use the nearest Git worktree root or the current folder outside Git. They refuse the home and drive roots.

Add `--json` for an array of file states. `installed` means the file matches this build. Check the agent's PATH and project trust separately. Exit 2 means an existing file differs or a path is linked. Review it manually. A conflict blocks changes to all selected targets. Before upgrading, use the original executable to remove its unmodified skill if the new one differs.

## Try it in one terminal

Download `procbox.exe` and compare `Get-FileHash .\procbox.exe` with the published SHA-256 checksum. The alpha is unsigned. You can also [build from source](#build-and-test). The executable needs no Go runtime, cloud account, MCP server or installed service.

In PowerShell, start a disposable loopback server with Node.js. Pick a free port. The first command waits until the new job owns the listener. The separate `wait` command checks that the health endpoint returns HTTP 2xx.

~~~powershell
$job = .\procbox.exe start --name web --port 43173 --json -- node -e "require('http').createServer((req,res)=>res.end('ok')).listen(43173,'127.0.0.1',()=>console.log('listening'))" | ConvertFrom-Json
if (!$job.id) { throw 'Startup failed' }
.\procbox.exe wait web --id $job.id --http /health --timeout 30s --json
.\procbox.exe logs web --id $job.id --tail 10
.\procbox.exe stop web --id $job.id --verify --json
~~~

If the job still has members, review the active PIDs and use `.\procbox.exe stop web --id $job.id --force --json` to permit forced termination of the remaining job. This can discard in-memory work. Check the exit code with `$LASTEXITCODE`.

For a Vite project you can use `procbox start --name web --port 5173 -- npm run dev -- --port 5173 --strictPort`. The ProcBox port flag declares what to check. It does not configure your server.

### HTTP readiness

By default `start` waits up to 15 seconds for TCP ownership. Set `--timeout` to a Go duration from `100ms` to `10m` for slow builds. Startup failure ends only the newly launched job.

Add `--http /health` for a plain GET to `127.0.0.1` on the declared port. Use a read-only endpoint safe for repeated requests. ProcBox checks ownership before and after a 2xx response. It retries other statuses and connection failures until the deadline, bypasses proxies and never follows redirects. Each request gets at most one second. Only simple paths are supported, without query strings or credentials. IPv6-only servers can still use TCP mode.

Successful HTTP checks include `httpStatus` in JSON. This is a point-in-time observation. Later `status` calls inspect the job and port without issuing HTTP requests.

### Check an existing server without restarting it

`procbox wait web --http /health --timeout 5s --json` checks an existing, reachable supervisor with a declared port. A timeout leaves its job running so you can inspect logs. Failing the initial `start` readiness check tears down the new job. Choose the command according to which behavior you need.

Pass the ID from `start` to every named command. If another job takes the name, the old ID fails. Without an explicit ID, `wait` pins its first observation. It does not wait for a new supervisor to appear. Exit 0 means ready, 1 indicates invalid arguments or setup failure, and 2 indicates failed verification, including a missing supervisor. On failure, JSON can contain the last observed state alongside `error`. The `verified` field refers to shutdown only.

### Reproduce the demo

The terminal view shows a scripted install and a live Claude Code request. It displays selected fields from the tool events and speeds up the waits. The [launcher](examples/demo/server.js) exits after spawning its child. Copy the two files in `examples/demo` into a disposable project, install the skills and ask the agent to start `node server.js` as `web` on TCP 43173, verify ownership, then stop only that run. The demo authorizes forced cleanup of that disposable job. Run `node check-port.js` to test a fresh bind.

To try the same lifecycle manually from a checkout with `procbox.exe` at the repo root, run these commands one at a time. If startup fails, stop here and inspect the error.

~~~powershell
cd examples/demo
..\..\procbox.exe start --name web --port 43173 -- node server.js
..\..\procbox.exe status web
..\..\procbox.exe stop web --force --verify
node check-port.js
~~~

## Using ProcBox with coding agents

**Claude Code, Codex CLI and OpenCode each completed a live Windows smoke test** with a detached Node child. The prompt never named ProcBox. [See versions, permissions and test limitations](AGENT-TESTS.md). ProcBox cannot adopt an existing server.

1. Launch with `start --name web --port 5173 --json -- COMMAND ...`. Save the returned object's `id`. A successful launch reports `portState: owned`. The `verified` field applies to shutdown only.
2. Read `status web --id RUN_ID --json`. The response is an array. Use `wait web --id RUN_ID --http /health --json` for a fresh HTTP check. If it times out, inspect `logs web --id RUN_ID --tail 20`.
3. Use `stop web --id RUN_ID --verify --json` to guard against stopping a replacement run. Verification is always enabled. Check both the exit code and the returned fields.
4. If the port is `foreign`, leave that listener alone. Ask the developer what should happen next.

| Command | Behavior |
| --- | --- |
| `integrate install/status/remove TARGET [--json]` | Manage the project skill for `claude`, `codex`, `opencode` or `all`. |
| `start --name NAME --port N [--http PATH] [--timeout 15s] [--json] -- COMMAND ...` | Launch a background supervisor and wait for TCP ownership and optional HTTP readiness. |
| `run --name NAME [--port N] -- COMMAND ...` | Launch non-interactive work in the foreground. An active descendant keeps the supervisor alive after the launcher exits. |
| `status [NAME] [--id ID] [--json]` | Inspect jobs in the current Git worktree, or the current directory outside Git. An ID requires a name. |
| `wait NAME [--id ID] [--http PATH] [--timeout 15s] [--json]` | Recheck TCP ownership or HTTP readiness without stopping the job. |
| `logs NAME [--id ID] [--tail N] [--json]` | Show up to N lines of the latest 64 KiB of combined output. N can be 1 through 65536. The first or last line can be partial. |
| `stop NAME [--id ID] [--force] [--verify] [--json]` | Try a console break, then verify. Only `--force` permits a job termination fallback on this command. |

| Stop exit | Meaning |
| --- | --- |
| 0 | No job members remain. A declared port has no observed TCP listener. Without a port, verification covers job membership only and `portState` is `unchecked`. |
| 1 | Usage, launch or communication failed. Diagnostics may be on stderr. No proof of shutdown. |
| 2 | Verification failed, ownership changed or the run ID did not match. Check the JSON error field. |

## How it works

Windows assigns the new process to a [Job Object at creation](https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-updateprocthreadattribute). This avoids a gap where a wrapper can spawn a child before tracking starts. The supervisor holds the job handle. Closing it, including on supervisor failure, ends the job. Ctrl+C during a foreground `run` also requests cleanup with forced fallback.

The verifier reads job membership and the [IPv4 and IPv6 TCP listener tables](https://learn.microsoft.com/en-us/windows/win32/api/iphlpapi/nf-iphlpapi-getextendedtcptable). A port number or a saved PID never grants ownership. A local, user-restricted named pipe connects commands. No persistent process registry is needed.

### Limits of the alpha

- Native Windows x64 only. No Linux, WSL, remote Docker, external service managers or UDP tracking.
- A free TCP listener table is a point-in-time observation. A subsequent bind can still fail. The benchmark checks actual rebinding separately.
- Console breaks depend on sharing a console. Detached processes may require `--force`. A shell that kills its background tasks will also end ProcBox.
- The supervisor runs trusted commands with your privileges. Its job is not a security sandbox. Restricted job nesting or denied TCP queries can prevent use. Batch shims accept simple arguments only.
- Output stays in memory and can include secrets. Inspect before sharing. See [security reporting](SECURITY.md).

## Build and test

On Windows with Go 1.24 or newer, Git and Node 24 for the fixtures:

~~~powershell
go build -trimpath -o procbox.exe .
go test ./...
$env:CASES = 'direct,nested,early,reuse,npm'
node test/compare.mjs procbox
node test/lifecycle.mjs
node test/background.mjs
node test/ready.mjs
node test/wait.mjs
node test/integrate.mjs
node test/dotnet.mjs
~~~

See [the test protocol](BENCHMARKS.md) for the pinned pnpm fixture. Contributions that show a missed child, a wrong success result or a useful new shell case are especially welcome. [Contributing](CONTRIBUTING.md) · [Discussions](https://github.com/tamurtariq/procbox/discussions) · [MIT license](LICENSE)
