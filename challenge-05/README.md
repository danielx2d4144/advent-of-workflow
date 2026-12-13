# Advent of Workflow — Challenge 05: The District Relay

**Status 13 Dec 2026: code written, `go mod tidy` done, all 7 unit tests PASS.**
Live Dapr run NOT attempted yet (Docker/Dapr CLI not installed — out of
scope for this step, see "Live-run status"). No submission made.

- Challenge: https://github.com/diagrid-labs/advent-of-workflow — issue #12
  (fetched live from the public repo via the GitHub API, 13 Dec 2026;
  created 2026-12-09; drops 9 Dec 2026, submissions close 3 Jan 2027 23:59 CET)
- Pattern: child workflows — the parent starts one child workflow
  per district, waits for all of them, and combines what they return
- Fixed input: plan `PLAN-24`; north-ridge 120 households,
  glacier-bay 75, aurora-flats 210
- Expected outcome (worked out from the rules, not hard-coded):
  `totalSleighLoads` **10**, `totalHouseholds` **405**

## Hand-worked calculation (from the issue's input and rules)

| District | Households | Sleigh loads (÷ 50, rounded up) | Manifest ID |
|---|---|---|---|
| north-ridge | 120 | 120 / 50 = 2.4 → **3** | MAN-north-ridge |
| glacier-bay | 75 | 75 / 50 = 1.5 → **2** | MAN-glacier-bay |
| aurora-flats | 210 | 210 / 50 = 4.2 → **5** | MAN-aurora-flats |
| **Total** | **405** | **10** | |

`totalSleighLoads = 3 + 2 + 5 = 10`. This re-verifies the earlier
plan's number (`totalSleighLoads` 10) against the official issue
text — the plan was correct, and the issue was followed, not the
plan. The issue does not print the answer ("it is not printed
here, and the reviewer checks it"); the value above is derived
from its input and rules.

## Files

| File | What it is |
|---|---|
| `go.mod` | Module `github.com/danielx2d4144/advent-of-workflow/challenge-05`, `github.com/dapr/go-sdk v1.16.0` (the Dapr 1.19-era SDK, same as Challenges 01–04). `go mod tidy` (13 Dec 2026) verified deps against the module cache; `go.sum` is identical to Challenge 03's. |
| `activities.go` | Types + the pure functions `loadRoster` (household count), `allocateCapacity` (households ÷ 50, rounded up), `sealManifest` (`MAN-<district>`), `planDistrict` (the three-step chain for one district) and `combinePlan` (districts in input order, totals from the children), plus the thin Dapr activity wrappers `LoadRoster`, `AllocateCapacity`, `SealManifest`. |
| `workflow.go` | `DistrictWorkflow` (child: load-roster → allocate-capacity → seal-manifest) and `PlanWorkflow` (parent: one child per district, wait for all, combine). |
| `main.go` | Registers both workflows + the three activities, starts the worker, schedules one parent instance `plan-PLAN-24` with the fixed input, waits, prints. |
| `activities_test.go` | Unit tests for the pure functions + the full chain for every district and the station-wide totals. No Dapr needed. |

## How child workflows work (what the reviewer checks)

1. Each district runs as a **child workflow**, started with the
   SDK's call-child-workflow method, `ctx.CallChildWorkflow(
   DistrictWorkflow, ...)`. A child is a full workflow instance of
   its own, started from the parent, with its own instance ID
   (`district-<district>`) and its own history. Districts planned
   by activities called from the parent, or by plain functions, do
   not pass.
2. The three activities run **inside the child workflow**, each
   scheduled as an activity: `load-roster`, then
   `allocate-capacity` on the household count that activity
   returned, then `seal-manifest`. Each district's numbers come
   from its child.
3. The parent starts every child first and collects the tasks,
   then waits for all of them together, in input order.
4. The totals are computed in the parent from **what the children
   returned** (`combinePlan`), never from the parent re-reading
   its own input.

**SDK notes (verified against the installed SDK, durabletask-go
v0.15.1):** `WorkflowContext.CallChildWorkflow(workflow,
options...)` returns a `Task`; `workflow.WithChildWorkflowInput(
...)` sets the child's input and `workflow.WithChildWorkflow-
InstanceID(...)` sets its instance ID. `Task.Await(&out)` waits
for the child and decodes its output.

No database, no HTTP call, no hard-coded loads or totals anywhere.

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
cd challenge-05
go mod tidy
go test ./...         # expect: all tests pass
go vet ./...

# 3. Live run
dapr run --app-id district-relay -- go run .
# Watch in the dashboard: Workflows -> instance plan-PLAN-24 ->
# Event History must show the child workflows being started and
# completed. Screenshot the part where the children are started
# and completed.
# Printed output must show totalSleighLoads: 10,
# totalHouseholds: 405, with the three districts in input order.
```

## Test results — PASSED 13 Dec 2026

Run in this workspace:
- Go: `~/workspace/go-1.24/go/bin/go` (go1.26.10 toolchain, same
  requirement as Challenges 01–04: `go-sdk v1.16.0` needs go >= 1.26.10).
- Commands: `go mod tidy` (exit 0), `go vet ./...` (exit 0, no
  findings), `go test -v ./...` (exit 0), `go build ./...` (exit 0;
  the produced binary was removed afterwards), `gofmt -l .` (no
  unformatted files after one `gofmt -w` pass).
- **7/7 tests PASS, 0 failed**
  (`ok github.com/danielx2d4144/advent-of-workflow/challenge-05 0.011s`).
- No code changes were needed after the format pass — the logic
  passed as written on the first run.

```
=== RUN   TestLoadRoster
--- PASS: TestLoadRoster (0.00s)
=== RUN   TestAllocateCapacity
--- PASS: TestAllocateCapacity (0.00s)
=== RUN   TestAllocateCapacity_NegativeErrors
--- PASS: TestAllocateCapacity_NegativeErrors (0.00s)
=== RUN   TestSealManifest
--- PASS: TestSealManifest (0.00s)
=== RUN   TestPlanDistrict_FixedDistricts
--- PASS: TestPlanDistrict_FixedDistricts (0.00s)
=== RUN   TestCombinePlan_FixedInput
--- PASS: TestCombinePlan_FixedInput (0.00s)
=== RUN   TestFullChain_FixedInput
--- PASS: TestFullChain_FixedInput (0.00s)
PASS
ok      github.com/danielx2d4144/advent-of-workflow/challenge-05    0.011s
```

This confirms the full chain on the fixed input: north-ridge 3
loads, glacier-bay 2, aurora-flats 5, `totalSleighLoads` 10,
`totalHouseholds` 405, districts in input order. These are unit
tests of the pure functions only — they do not prove a live Dapr
run works, and they do not prove the districts actually run as
child workflows in Dapr (that is visible only in the Event
History — see below).

## Live-run status — NOT ATTEMPTED YET

Same position as Challenges 01–04 (13 Dec 2026):

- Go: **installed** — Go 1.24.0 at `~/workspace/go-1.24`
  (toolchain auto-upgraded to go1.26.10, same as Challenges 01–04).
  `go mod tidy` + `go vet ./...` + `go test -v ./...` +
  `go build ./...` all ran green (see Test results).
- Docker / Podman: **not installed**. `dapr init` needs one of them running.
- Dapr CLI: **not installed**.
- Memory: 7.8 GB total, only ~137–143 MB free at the Challenge 01
  check. Running Docker + a Dapr sidecar + the Dev Dashboard in this
  VM is unproven and may not fit.
- The Challenge 05 issue text was fetched live from the public repo
  via the GitHub API (issue #12, created 2026-12-09). Nothing was
  registered, forked, pushed, or submitted.

**No live Dapr run, screenshots, or workflow output exist yet — none is
faked here.** Docker/Dapr were deliberately not attempted in this step
(tests only, per the task). Next step:
1. Try installing Docker + Dapr CLI 1.19+ in this VM and `dapr init` /
   `dapr run`. If the VM cannot run Docker (memory), do the live run on
   Daniel's laptop instead — the code is identical, and the screenshots
   are taken where the dashboard runs (localhost:9090).
2. Only after a real Dapr run shows the child workflows starting and
   completing in the parent's Event History may this be submitted.

## Screenshots needed for submission

**One screenshot** — this challenge is dashboard-provable. Screenshot
the **Event History of the parent workflow** in the Dapr Dev Dashboard
on your own machine at http://localhost:9090: open the Workflows page,
click the parent's instance ID `plan-PLAN-24`, scroll down to the Event
History table. Capture the part where the child workflows are started
and completed. A partial screenshot is accepted if a history does not
fit on one screen. Workflow/activity names in it must match the source:
`PlanWorkflow`, `DistrictWorkflow`, `LoadRoster`, `AllocateCapacity`,
`SealManifest`.

## Submission — draft text (do NOT submit yet)

Nothing has been registered, forked, pushed, or submitted. Daniel must do
these himself (they need his sign-in):

- [ ] Register at https://www.diagrid.io/advent-of-workflow with his email
      + GitHub handle `danielx2d4144` (if not already done for Challenges 01–04).
- [ ] Fork `diagrid-labs/advent-of-workflow` to `danielx2d4144/advent-of-workflow`
      (public until results, 13 Jan 2027) and put this `challenge-05/`
      folder in it.
- [ ] Open ONE submission issue in
      `diagrid-labs/advent-of-workflow-leaderboard`
      (https://github.com/diagrid-labs/advent-of-workflow-leaderboard/issues/new/choose),
      never a PR. Draft contents:

> **Challenge number:** 05 — The District Relay
>
> **Link to my work:** `https://github.com/danielx2d4144/advent-of-workflow/tree/main/challenge-05`
> (directory link, not just the repo root — update the branch/path if different)
>
> **Workflow output:**
> ```
> <paste the full printed output for instance plan-PLAN-24 — it must
>  include totalSleighLoads: 10 and the three districts in input order>
> ```
>
> **Screenshots:** Event History table of the parent workflow from the
> Dapr Dev Dashboard (Workflows → instance `plan-PLAN-24`, showing
> the child workflows being started and completed).
>
> **Numbers to report:** `totalSleighLoads: 10`

- [ ] Wait for a pass/fail label (~1 day). If fail, fix and comment on the
      SAME issue — one resubmission allowed, before 3 Jan 2027 23:59 CET.
- [ ] Repeat for challenges 06–12 (tracker: `../README.md`).

## API notes (verified against the installed SDK, and compiled by `go test` on 13 Dec 2026)

- Dapr Go SDK v1.19 docs + `pkg.go.dev/github.com/dapr/durabletask-go/workflow`
  confirm: `dapr.NewWorkflowClient()`, `workflow.NewRegistry()`,
  `r.AddWorkflow` / `r.AddActivity`, `client.StartWorker(ctx, r)`,
  `client.ScheduleWorkflow(ctx, name, workflow.WithInstanceID(...), workflow.WithInput(...))`,
  `client.WaitForWorkflowCompletion(ctx, id, workflow.WithFetchPayloads(true))`,
  `ctx.CallActivity(fn, workflow.WithActivityInput(...)).Await(&out)`,
  and `ctx.CallChildWorkflow(fn, workflow.WithChildWorkflowInput(...),
  workflow.WithChildWorkflowInstanceID(...))` (returns a `Task`;
  `Task.Await(&out)` waits for the child).
- `go-sdk v1.16.0` is the Dapr 1.19-era SDK (durabletask-go v0.15.1).
  Same versions as Challenges 01–04; `go.sum` is identical.
