# Contributing to ProcBox

A useful first contribution is a reproducible case where the status of a server differs from what the agent reports. Keep examples local, short-lived and independent of private code.

## Linux and WSL2

Follow the [Linux build and test commands](README.md#build-and-test) and run `go vet ./...`. A WSL2 smoke test with Python 3 is available from a Windows checkout via `node test/wsl-agent.mjs fixture` after building the Linux executable. Include the kernel version, distribution and whether a shell ran inside WSL2 in bug reports. Avoid posting private paths or raw agent output.

## Run the checks on Windows

Use current Go, Git and Node 24. Run these commands from the repo root in PowerShell.

~~~powershell
go fmt ./...
go vet ./...
go test ./...
go build -trimpath -o procbox.exe .
$env:CASES = 'direct,nested,early,reuse,npm'
node test/compare.mjs procbox
node test/lifecycle.mjs
node test/background.mjs
node test/ready.mjs
node test/wait.mjs
node test/integrate.mjs
node test/dotnet.mjs
~~~

The [live agent tests](AGENT-TESTS.md) use signed-in CLIs and may consume model quota. Run them manually only. CI uses local process fixtures and needs no agent credentials.

The tests use local TCP sockets and Windows Job Objects. Run from a normal user terminal. A restricted sandbox may block Windows listener inspection. See [the comparison protocol](BENCHMARKS.md) for the pinned pnpm test and external tools.

## Before a pull request

Describe the failure, expected behavior and exact versions. Prefer a test first. For lifecycle changes, check that a second worktree's server stays alive. Treat incomplete evidence as unverified. Preserve the rule that only a launch-owned job can be terminated. Keep launcher arguments, private logs and credentials out of public reports.

For larger changes, start a [discussion](https://github.com/tamurtariq/procbox/discussions) so others can test the proposed workflow.
