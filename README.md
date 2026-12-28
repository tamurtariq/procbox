# ProcBox

**Stop a Windows dev server and verify what happened to its port.**

[![Windows CI](https://github.com/tamurtariq/procbox/actions/workflows/windows.yml/badge.svg)](https://github.com/tamurtariq/procbox/actions/workflows/windows.yml)
[![Release](https://img.shields.io/github/v/release/tamurtariq/procbox?include_prereleases&label=download)](https://github.com/tamurtariq/procbox/releases)
[![MIT](https://img.shields.io/badge/license-MIT-317a64)](LICENSE)

A coding agent can stop a launcher while its dev server keeps listening. Or the server can stop and a different process can take the same port. ProcBox tracks a Windows process tree from launch and reports these outcomes separately.

~~~text
> procbox status web
web  id=…  active=1  pids=[13872]  tcp=5173 (owned)

> procbox stop web --force --verify
web  id=…  active=0  pids=[]  tcp=5173 (free)  verified=true  forced=true
~~~

[Download the Windows x64 alpha](https://github.com/tamurtariq/procbox/releases) · [Compare the tools](BENCHMARKS.md) · [Report a failure](https://github.com/tamurtariq/procbox/issues/new/choose)

## Try it in two terminals

Download `procbox.exe` and compare `Get-FileHash .\procbox.exe` with the published SHA-256 checksum. The alpha is unsigned. You can also [build from source](#build-and-test). The executable needs no Go runtime, cloud account, MCP server or background service.

Open two PowerShell terminals in the same project. This example uses Node.js for a disposable loopback server. Pick an unused port.

**Terminal A** holds the supervisor open. Use a background terminal in a coding agent.

~~~powershell
.\procbox.exe run --name web --port 5173 -- node -e "require('http').createServer().listen(5173,'127.0.0.1')"
~~~

**Terminal B** inspects the job and requests shutdown.

~~~powershell
.\procbox.exe status --json
.\procbox.exe logs web
.\procbox.exe stop web --verify --json
~~~

If the job still has members, review the active PIDs and use `stop web --force --json` to permit forced termination of the remaining job. This can discard in-memory work. Check the exit code with `$LASTEXITCODE`.

For a Vite project you can use `procbox run --name web --port 5173 -- npm run dev -- --port 5173 --strictPort`. The ProcBox port flag declares what to check. It does not configure your server.

## Using ProcBox with coding agents

Claude Code, Codex and OpenCode can invoke the CLI through an ordinary Windows shell. ProcBox has no privileged access to their sessions. It cannot adopt an existing server. The tests exercise subprocess behavior directly and do not benchmark these agent products.

1. Launch with `run` in a persistent terminal. Keep the supervising process alive.
2. Read `status web --json`. The response is an array. Save the run ID. Wait for `portState` to become `owned` and perform an application health check if needed.
3. Use `stop web --id RUN_ID --verify --json` to guard against stopping a replacement run. Verification is always enabled. Check both the exit code and the returned fields.
4. If the port is `foreign`, leave that listener alone. Ask the developer what should happen next.

| Command | Behavior |
| --- | --- |
| `run --name NAME [--port N] -- COMMAND ...` | Launch non-interactive work in the foreground. An active descendant keeps the supervisor alive after the launcher exits. |
| `status [NAME] [--json]` | Inspect jobs in the current Git worktree, or in the current directory outside Git. |
| `logs NAME [--json]` | Read up to the most recent 64 KiB of combined output while the job is live. |
| `stop NAME [--id ID] [--force] [--verify] [--json]` | Try a console break, then verify. Only `--force` permits a job termination fallback on this command. |

| Stop exit | Meaning |
| --- | --- |
| 0 | No job members remain. A declared port has no observed TCP listener. Without a port, verification covers job membership only and `portState` is `unchecked`. |
| 1 | Usage, launch or communication failed. Diagnostics may be on stderr. No proof of shutdown. |
| 2 | Verification failed, ownership changed or the run ID did not match. Check the JSON error field. |

## How it works

Windows assigns the new process to a [Job Object at creation](https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-updateprocthreadattribute). This avoids a gap where a wrapper can spawn a child before tracking starts. The supervisor holds the job handle. Closing it, including on supervisor failure, ends the job. Ctrl+C in terminal A also requests cleanup with forced fallback.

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
~~~

See [the test protocol](BENCHMARKS.md) for the pinned pnpm fixture. Contributions that show a missed child, a wrong success result or a useful new shell case are especially welcome. [Contributing](CONTRIBUTING.md) · [Discussions](https://github.com/tamurtariq/procbox/discussions) · [MIT license](LICENSE)
