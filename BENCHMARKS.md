# Windows dev server shutdown comparison

**Question** — If the wrapper disappears, can the original listener still answer? If someone else takes its place, can a caller tell the port is busy?

## Results

Windows x64 build 26300, Node 24.15.0, Git 2.54.0, Go 1.27.5. Five consecutive rounds on one developer machine on 28 December 2026. Each round used fresh temporary Git worktrees, random loopback ports and a separately launched sibling server. The numbers below count successful independent rebinds after stop. See the [raw observations](test/results.ndjson).

| Fixture | Kill root only | bgproc 0.3.0 | PortPilot core 0.4.0 | ProcBox alpha |
| --- | ---: | ---: | ---: | ---: |
| Direct Node listener | 5/5 | 5/5 | 5/5 | 5/5 |
| Live parent and detached child | 0/5 | 0/5 | 5/5 | 5/5 |
| Parent exits before stop | 0/5 | 0/5 | 0/5 | 5/5 |
| Pinned pnpm 11.18.0 runs Node | 0/5 | 0/5 | 5/5 | 5/5 |

**Port reuse is a different test.** A deliberately unrelated replacement took over the target port before stop. The correct action was to leave it alive. All tools did that in all five rounds. Root-only stop, bgproc and PortPilot returned success for their own stop operation. ProcBox returned exit 2, zero job members, `portState: foreign` and `verified: false` in all five rounds. The independent sibling still answered with its original identity in all 100 trials.

In the early exit case, PortPilot reported a failed launch and later a non-running project. bgproc warned that the registered process was already dead. In both cases the descendant answered our probe. These tools have different contracts. A successful stop of a registered PID does not necessarily claim the port was released.

## Method and boundaries

- [Fixture](test/fixture.cjs) and [runner](test/compare.mjs). Each server returns a random identifier and PID. The runner confirms readiness, waits 350 ms, invokes stop, waits 400 ms and checks identity and actual rebinding. Remaining disposable listeners receive a test-only shutdown request. Fixtures self-expire after 45 seconds.
- The native baseline is Node's direct child kill, not Windows tree termination. [bgproc](https://github.com/ascorbic/bgproc/tree/97a2292) uses its CLI. [PortPilot](https://github.com/VolchokLV/portpilot/tree/65cb322704a9ba7bcfb009b21b92fdf2591bb4d6) uses its unmodified startProject and stopProject functions in separate processes, with a [small adapter](test/portpilot.mjs) to avoid CA installation, proxy setup or hosts edits. The early exit start and stop errors are expected observations.
- ProcBox uses `stop web --force --verify --json`, which permits job termination after a break attempt. The runner also checks worktree isolation, log availability and refusal of stale run IDs. Only ProcBox is checked against its specific JSON contract.
- Pinned pnpm uses a matching version and a local script with dependency checks off. This does not reproduce a global version mismatch or any particular coding agent's code. No agent products were benchmarked. [gob](https://github.com/juanibiapina/gob) and [Candle](https://github.com/facetlayer/candle) list Linux and macOS, so they were excluded. [Bulkhead](https://github.com/dooly6276/claude-bulkhead) uses session hooks and was not exercised by this command-level suite.
- Normal, non-elevated Windows shell permissions for local TCP tables, pipes and process inspection are needed. During development, restricted sandbox attempts blocked TCP and CIM queries. The five measured rounds ran outside that sandbox with identical settings across tools. No conclusions about speed, other machines or other operating systems follow from this sample.

## Reproduce in PowerShell

Use a clean scratch directory for the external tools. Review third-party code before running it. No global packages or permanent services are required.

~~~powershell
go build -trimpath -o procbox.exe .
$env:PROCBOX_LAB = Join-Path $env:TEMP ("procbox-lab-" + [guid]::NewGuid())
New-Item -Type Directory $env:PROCBOX_LAB
npm install --prefix $env:PROCBOX_LAB --ignore-scripts --no-fund --no-audit bgproc@0.3.0 pnpm@11.18.0
git clone https://github.com/VolchokLV/portpilot.git "$env:PROCBOX_LAB/portpilot"
Push-Location "$env:PROCBOX_LAB/portpilot"
git checkout --detach 65cb322704a9ba7bcfb009b21b92fdf2591bb4d6
npm ci --ignore-scripts --no-audit --no-fund
node node_modules/typescript/bin/tsc
Pop-Location
$env:CASES = 'direct,nested,early,pnpm,reuse'
1..5 | ForEach-Object {
  node test/compare.mjs native bgproc portpilot procbox
  if ($LASTEXITCODE -ne 0) { throw "Trial failed" }
}
~~~

Each line of stdout records one trial. The raw file follows the loop order, 20 lines per round. The start and stop fields are adapter exit codes, with 0 for success. To check only ProcBox, see [the shorter contribution workflow](CONTRIBUTING.md).

## Windows readiness tests

Run `node test/ready.mjs` after building the Windows binary. A Node fixture must return two 503 responses before a 204. Separate cases reject redirects and hang until the startup deadline. Both must release the port for another bind.

Run `node test/dotnet.mjs` to opt into the .NET fixture. Use SDK 8 or newer. It prints the SDK version and skips explicitly when no SDK is installed. CI passes `--require-sdk` to treat that skip as failure. A temporary project builds with empty NuGet sources. A supervised `dotnet run` must serve a loopback health response within 45 seconds. The test verifies the run ID at shutdown, job exit, a fresh bind and an independent sibling's response. Each build or CLI invocation has a 90-second outer limit.
