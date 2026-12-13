# Advent of Workflow — Challenge 04: Reindeer Telemetry Array

**Status 13 Dec 2026: code written, `go mod tidy` done, all 8 unit tests PASS.**
Live Dapr run NOT attempted yet (Docker/Dapr CLI not installed — out of
scope for this step, see "Live-run status"). No submission made.

- Challenge: https://github.com/diagrid-labs/advent-of-workflow — issue #11
  (fetched live from the public repo via the GitHub API, 13 Dec 2026;
  created 2026-12-07; drops 7 Dec 2026, submissions close 3 Jan 2027 23:59 CET)
- Pattern: continue-as-new — the monitor runs one cycle per
  generation, then restarts itself as a fresh instance with the
  same instance ID, carrying its state into the new run as input
- Fixed input: reindeer `Comet`, starting cycle 1, cycle budget 6,
  no alerts yet
- Expected outcome (worked out from the rules, not hard-coded):
  `cyclesRun` **4**, `alertCount` **2**, status **flight-ready**

## Hand-worked calculation (from the issue's input and rules)

| Cycle | heartRate | harnessTension | flightReady | Alerts |
|---|---|---|---|---|
| 1 | 62 | 310 | false | none (62 ≤ 85, 310 ≤ 400) |
| 2 | 91 | 320 | false | heartRate 91 (> 85) |
| 3 | 70 | 455 | false | harnessTension 455 (> 400) |
| 4 | 66 | 300 | true | none — monitor stops |

Thresholds: heartRate above 85, harnessTension above 400. Both
are strict — exactly 85 or exactly 400 trips nothing.

After each cycle, in the issue's order: if `flightReady` is true,
stop with status `flight-ready`; else if the cycle equals the
cycle budget, stop with status `budget-exhausted`; otherwise wait
the interval and continue as new with the next cycle and the
alerts so far.

Cycle 4 is flight-ready, so the monitor stops there — it never
reaches the budget of 6. **4 cycles run, 2 alerts raised**
(cycle 2 heartRate 91, cycle 3 harnessTension 455), status
**flight-ready**. This re-verifies the earlier plan's numbers
(`cyclesRun` 4, `alertCount` 2) against the official issue text —
the plan was correct, and the issue was followed, not the plan.
The issue does not print the answers ("they are not printed
here, and the reviewer checks them"); the values above are
derived from its input and rules.

## Files

| File | What it is |
|---|---|
| `go.mod` | Module `github.com/danielx2d4144/advent-of-workflow/challenge-04`, `github.com/dapr/go-sdk v1.16.0` (the Dapr 1.19-era SDK, same as Challenges 01–03). `go mod tidy` (13 Dec 2026) verified deps against the module cache; `go.sum` is identical to Challenge 03's. |
| `activities.go` | Types + the pure functions `readTelemetry` (returns that row of Comet's telemetry table), `checkThresholds` (heartRate > 85, harnessTension > 400), and `evaluateCycle` (the per-generation decision: stop flight-ready / stop budget-exhausted / continue with the next cycle and the alerts so far), plus the thin Dapr activity wrapper `ReadTelemetry`. |
| `workflow.go` | `MonitorWorkflow`: calls `read-telemetry`, decides via `evaluateCycle`, returns the result if the monitor stops, otherwise waits a durable timer (5 s) and calls `ctx.ContinueAsNew` with the next input. |
| `main.go` | Registers workflow + activity, starts the worker, schedules one instance `telemetry-comet` with the fixed input, waits, prints. |
| `activities_test.go` | Unit tests for the pure functions + the full chain across all four cycles. No Dapr needed. |

## How continue-as-new works (what the reviewer checks)

1. `ReadTelemetry` takes the reindeer and the cycle, returns that
   row of the telemetry table. It calls no database, HTTP endpoint
   or other service. The readings come from this activity — they
   are never hard-coded in the workflow.
2. One cycle per generation: one reading, then either stop or
   continue as new. No loop inside a generation runs more than
   one cycle.
3. The restart is the SDK's **continue-as-new** call,
   `ctx.ContinueAsNew(nextInput)`. The workflow restarts itself
   as a fresh instance with the same instance ID, carrying the
   next cycle number and the alerts so far as input, and its old
   history is discarded — each generation's history holds only
   its own cycle.
4. The wait between cycles is a **durable timer created through
   the SDK**, `ctx.CreateTimer(5 * time.Second)`. No sleep, no
   delay, no polling loop anywhere in the workflow or the activity.
5. The monitor has an exit condition and stops by itself:
   flight-ready, or the cycle budget. It never loops forever.

**SDK notes (verified against the installed SDK, durabletask-go
v0.15.1):** `WorkflowContext.ContinueAsNew(newInput, options...)`
marks the generation to restart; the workflow function returns
afterwards and the runtime starts the new generation under the
same instance ID. `CreateTimer(...).Await(nil)` is the SDK's own
idiom for awaiting a timer (used in the SDK's tests).

No database, no HTTP call, no hard-coded cycles or alerts anywhere.

## How to run

Toolchain is installed in this workspace (`~/workspace/go-1.24/go/bin/go`,
GOPATH/GOCACHE under `~/workspace/.gopath` / `~/workspace/.gocache`).
`go mod tidy`, `go vet ./...`, `go test ./...` and `go build ./...` are
done (see Test results). Live run still needs Docker + Dapr — see
"Live-run status".

```bash
# 1. One-time setup (needs Docker or Podman running)
dapr --version        # must be 1.19+
dapr init
diagrid-dev-dashboard # http://localhost:9090, separate terminal

# 2. Build + offline tests (no Dapr needed for the tests)
cd challenge-04
go mod tidy
go test ./...         # expect: all tests pass
go vet ./...

# 3. Live run (takes ~15 s: four cycles, three 5 s timers between them)
dapr run --app-id telemetry-array -- go run .
# Watch in the dashboard: Workflows -> instance telemetry-comet ->
# Event History must show the continue-as-new restart: the instance
# carries on under the same instance ID with a fresh history.
# Screenshot a generation that shows the continue-as-new, or the
# final generation with its short, fresh history.
# Printed output must show cyclesRun: 4, alertCount: 2,
# status: flight-ready.
```

## Test results — PASSED 13 Dec 2026

Run in this workspace:
- Go: `~/workspace/go-1.24/go/bin/go` (go1.26.10 toolchain, same
  requirement as Challenges 01–03: `go-sdk v1.16.0` needs go >= 1.26.10).
- Commands: `go mod tidy` (exit 0), `go vet ./...` (exit 0, no
  findings), `go test -v ./...` (exit 0), `go build ./...` (exit 0;
  the produced binary was removed afterwards), `gofmt -l .` (no
  unformatted files after one `gofmt -w` pass).
- **8/8 tests PASS, 0 failed**
  (`ok github.com/danielx2d4144/advent-of-workflow/challenge-04 0.013s`).
- No code changes were needed after the format pass — the logic
  passed as written on the first run.

```
=== RUN   TestReadTelemetry_FixedTable
--- PASS: TestReadTelemetry_FixedTable (0.00s)
=== RUN   TestCheckThresholds
--- PASS: TestCheckThresholds (0.00s)
=== RUN   TestCheckThresholds_Boundaries
--- PASS: TestCheckThresholds_Boundaries (0.00s)
=== RUN   TestEvaluateCycle_ContinuesAsNew
--- PASS: TestEvaluateCycle_ContinuesAsNew (0.00s)
=== RUN   TestEvaluateCycle_BudgetExhausted
--- PASS: TestEvaluateCycle_BudgetExhausted (0.00s)
=== RUN   TestEvaluateCycle_FlightReadyBeatsBudget
--- PASS: TestEvaluateCycle_FlightReadyBeatsBudget (0.00s)
=== RUN   TestReadTelemetry_UnknownCycleErrors
--- PASS: TestReadTelemetry_UnknownCycleErrors (0.00s)
=== RUN   TestFullChain_FixedInput
--- PASS: TestFullChain_FixedInput (0.00s)
PASS
ok      github.com/danielx2d4144/advent-of-workflow/challenge-04    0.013s
```

This confirms the full chain on the fixed input: 4 cycles run,
2 alerts (cycle 2 heartRate 91, cycle 3 harnessTension 455),
status flight-ready. These are unit tests of the pure functions
only — they do not prove a live Dapr run works, and they do not
prove the continue-as-new restart actually happens in Dapr (that
is visible only in the Event History — see below).

## Live-run status — NOT ATTEMPTED YET

Same position as Challenges 01–03 (13 Dec 2026):

- Go: **installed** — Go 1.24.0 at `~/workspace/go-1.24`
  (toolchain auto-upgraded to go1.26.10, same as Challenges 01–03).
  `go mod tidy` + `go vet ./...` + `go test -v ./...` +
  `go build ./...` all ran green (see Test results).
- Docker / Podman: **not installed**. `dapr init` needs one of them running.
- Dapr CLI: **not installed**.
- Memory: 7.8 GB total, only ~137–143 MB free at the Challenge 01
  check. Running Docker + a Dapr sidecar + the Dev Dashboard in this
  VM is unproven and may not fit.
- The Challenge 04 issue text was fetched live from the public repo
  via the GitHub API (issue #11, created 2026-12-07). Nothing was
  registered, forked, pushed, or submitted.

**No live Dapr run, screenshots, or workflow output exist yet — none is
faked here.** Docker/Dapr were deliberately not attempted in this step
(tests only, per the task). Next step:
1. Try installing Docker + Dapr CLI 1.19+ in this VM and `dapr init` /
   `dapr run`. If the VM cannot run Docker (memory), do the live run on
   Daniel's laptop instead — the code is identical, and the screenshots
   are taken where the dashboard runs (localhost:9090).
2. Only after a real Dapr run shows the continue-as-new restart in
   the Event History may this be submitted.

## Screenshots needed for submission

**One screenshot** — this challenge is dashboard-provable. Screenshot
the **Event History** in the Dapr Dev Dashboard on your own machine at
http://localhost:9090: open the Workflows page, click instance
`telemetry-comet`, scroll down to the Event History table. Capture a
generation that shows the continue-as-new, or the final generation
with its short, fresh history. A partial screenshot is accepted if a
history does not fit on one screen. Workflow/activity names in it must
match the source: `MonitorWorkflow`, `ReadTelemetry`.

## Submission — draft text (do NOT submit yet)

Nothing has been registered, forked, pushed, or submitted. Daniel must do
these himself (they need his sign-in):

- [ ] Register at https://www.diagrid.io/advent-of-workflow with his email
      + GitHub handle `danielx2d4144` (if not already done for Challenges 01–03).
- [ ] Fork `diagrid-labs/advent-of-workflow` to `danielx2d4144/advent-of-workflow`
      (public until results, 13 Jan 2027) and put this `challenge-04/`
      folder in it.
- [ ] Open ONE submission issue in
      `diagrid-labs/advent-of-workflow-leaderboard`
      (https://github.com/diagrid-labs/advent-of-workflow-leaderboard/issues/new/choose),
      never a PR. Draft contents:

> **Challenge number:** 04 — Reindeer Telemetry Array
>
> **Link to my work:** `https://github.com/danielx2d4144/advent-of-workflow/tree/main/challenge-04`
> (directory link, not just the repo root — update the branch/path if different)
>
> **Workflow output:**
> ```
> <paste the full printed output for instance telemetry-comet — it must
>  include cyclesRun: 4, alertCount: 2 and status: flight-ready>
> ```
>
> **Screenshots:** Event History table from the Dapr Dev Dashboard
> (Workflows → instance `telemetry-comet`, showing the
> continue-as-new restart, or the final generation with its short,
> fresh history).
>
> **Numbers to report:** `cyclesRun: 4`, `alertCount: 2`

- [ ] Wait for a pass/fail label (~1 day). If fail, fix and comment on the
      SAME issue — one resubmission allowed, before 3 Jan 2027 23:59 CET.
- [ ] Repeat for challenges 05–12 (tracker: `../README.md`).

## API notes (verified against the installed SDK, and compiled by `go test` on 13 Dec 2026)

- Dapr Go SDK v1.19 docs + `pkg.go.dev/github.com/dapr/durabletask-go/workflow`
  confirm: `dapr.NewWorkflowClient()`, `workflow.NewRegistry()`,
  `r.AddWorkflow` / `r.AddActivity`, `client.StartWorker(ctx, r)`,
  `client.ScheduleWorkflow(ctx, name, workflow.WithInstanceID(...), workflow.WithInput(...))`,
  `client.WaitForWorkflowCompletion(ctx, id, workflow.WithFetchPayloads(true))`,
  `ctx.CallActivity(fn, workflow.WithActivityInput(...)).Await(&out)`,
  `ctx.CreateTimer(delay)` (durable timer),
  and `ctx.ContinueAsNew(newInput, options...)` (restarts the workflow
  as a fresh instance with the same instance ID).
- `go-sdk v1.16.0` is the Dapr 1.19-era SDK (durabletask-go v0.15.1).
  Same versions as Challenges 01–03; `go.sum` is identical.
