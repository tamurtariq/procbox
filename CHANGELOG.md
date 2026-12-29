# Changelog

## 0.6.0-alpha.1

- Add Linux x86-64 support, including Ubuntu on WSL2. Track orphaned descendants, inspect TCP socket ownership and verify shutdown using process descriptors.
- Generate project skills for Linux commands and add WSL2 live client tests.
- Add Linux integration and Go CodeQL jobs alongside Windows checks. Linux supervisor crashes can leave descendants running. See the README for the platform limits.

## 0.5.0-alpha.1

- Install, inspect and remove project skills for Claude Code, Codex and OpenCode. Existing edits and linked paths block changes.
- Add a Windows CI check for skill management and an opt-in live test that omits ProcBox from the prompt.
- Show a real Claude Code task and an independent port check in the README.

## 0.4.0-alpha.1

- Check an existing run with `wait`. A failed readiness check leaves the original job available for diagnosis.
- Add optional run ID checks to named status, wait and logs. Reject empty ID arguments on all guarded commands.
- Print the last N lines of the existing in-memory log buffer with `logs --tail N`.
- Reject an explicitly empty `--http=` value so a missing health path cannot silently skip the HTTP check.

## 0.3.0-alpha.1

- Optionally require HTTP 2xx from a loopback endpoint before `start` returns. Check job ownership on both sides of the request.
- Configure the startup timeout from 100 milliseconds to ten minutes. TCP-only launches still default to 15 seconds.
- Exercise delayed responses, hung requests, redirects and an isolated ASP.NET Core server in Windows CI.

## 0.2.0-alpha.1

- Start a background supervisor with `procbox start --name web --port 43173 -- node server.js`. The command returns when the job owns the requested TCP listener.
- Preserve `run` for foreground use. Both modes support the same worktree-scoped status, log and verified stop commands.
- Add a short [runnable demo](examples/demo), a Windows background lifecycle test and an opt-in [live coding agent test](AGENT-TESTS.md).

## 0.1.0-alpha.1

- Windows x64 CLI with foreground Job Object supervision and cleanup on supervisor exit.
- Worktree-scoped status and log inspection over local named pipes.
- Verified stop, optional forced termination, stale run ID checks and distinct TCP ownership results.
- Reproducible server fixtures for ordinary and detached launches, early wrapper exit, pinned pnpm and replacement listeners.
