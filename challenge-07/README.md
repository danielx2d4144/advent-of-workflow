# Advent of Workflow — Challenge 07: Sleigh Bay Rollback

**Status 13 Dec 2026: code written, `go mod tidy` done, all 13 unit tests PASS.
Not pushed yet.** Live Dapr run NOT attempted yet (Docker/Dapr CLI not
installed — out of scope for this step, see "Live-run status"). No
submission made.

- Challenge: https://github.com/diagrid-labs/advent-of-workflow — issue #14
  (fetched live from the public repo, 13 Dec 2026; drops 13 Dec 2026,
  submissions close 3 Jan 2027 23:59 CET)
- Pattern: compensation / saga, combined with task chaining and
  activity retry policies
- Fixed input: booking `BK-12`; toy `TRAIN`, quantity 40; wrapping
  line `WL-2`; sleigh bay `BAY-4`; pilot `Rudolph`, `pilotAvailable`
  false
- Expected outcome (worked out from the rules, not hard-coded):
  `compensationsRun` **3** — the booking ends **compensated**, failed
  step `assign-pilot`, completed steps `[reserve-stock
  reserve-wrapping-line reserve-sleigh-bay]`, compensations
  `[release-sleigh-bay release-wrapping-line release-stock]`

## Hand-worked calculation (from the issue's input and rules)

| Step | Result | Why |
|---|---|---|
| reserve-stock | succeeds | first three succeed per the issue |
| reserve-wrapping-line | succeeds | first three succeed per the issue |
| reserve-sleigh-bay | succeeds | first three succeed per the issue |
| assign-pilot | throws on every attempt | `pilotAvailable` is false, so its retries run out |
| release-sleigh-bay | runs (compensation 1) | last completed step, released first |
| release-wrapping-line | runs (compensation 2) | middle completed step, released second |
| release-stock | runs (compensation 3) | first completed step, released last |

`compensationsRun = 3`: three reservations completed, so three
releases run — one per completed reservation, in reverse order of
completion. `assign-pilot` never completed, so nothing is released
for it. The issue does not print the answer ("it is not printed
here, and the reviewer checks it"); the value above is derived
from its input and rules.

## Files

| File | What it is |
|---|---|
| `go.mod` | Module `github.com/danielx2d4144/advent-of-workflow/challenge-07`, `github.com/dapr/go-sdk v1.16.0` (the Dapr 1.19-era SDK, same as Challenges 01–06). `go mod tidy` (13 Dec 2026) verified deps against the module cache; `go.sum` is identical to Challenge 06's. |
| `activities.go` | Types + the pure functions `reserveStock`, `reserveWrappingLine`, `reserveSleighBay` (succeed for this input), `assignPilot` (throws `pilot Rudolph unavailable` on every attempt when the pilot is unavailable), `releaseReservation` (releases one completed step), `compensationFor` / `compensationsFor` (one release per completed step, reverse order), `buildResult` (explicit `booked` / `compensated` state; `compensationsRun` counted from the compensations that ran), plus the thin Dapr activity wrappers `ReserveStock`, `ReserveWrappingLine`, `ReserveSleighBay`, `AssignPilot`, `ReleaseStock`, `ReleaseWrappingLine`, `ReleaseSleighBay`. |
| `workflow.go` | `SleighBayWorkflow`: chain the four reservations strictly in sequence, each with the retry policy; when a step's retries are exhausted, compensate only the completed steps, in reverse order, each as its own activity, and finish with a compensated result. |
| `main.go` | Registers workflow + activities, starts the worker, schedules one instance `booking-BK-12-run-1` with the fixed input, waits, prints. |
| `activities_test.go` | Unit tests for the pure functions + the full chain, simulating the runtime retrying assign-pilot until the policy gives up. No Dapr needed. |

## How the retry policy + compensation work (what the reviewer checks)

1. **Every reservation activity has a retry policy declared
   through the SDK where the workflow schedules it**:
   `workflow.WithActivityRetryPolicy(reservationRetryPolicy)` on
   each of the four `CallActivity` calls — maximum attempts 5,
   first retry interval 1 s, backoff coefficient 2.0, maximum
   interval 10 s, retry timeout 60 s. Checked in the source.
2. Retries belong to the runtime. **No retry loop is written in
   the activity or around the activity call in the workflow.**
   Each runtime retry re-invokes `assign-pilot`, which throws
   again while the pilot is unavailable — that is how the
   retries run out.
3. **Compensation starts only after the pilot step's retries
   are exhausted.** A `CallActivity` with a retry policy returns
   an error only once the policy gives up, and the workflow
   compensates only in the error branch of that call.
   Compensating on the first failure does not pass, and this
   workflow never does.
4. **Compensation runs only for the steps that completed, in
   reverse order of completion, each as its own activity.** The
   workflow keeps the completed-steps list as it chains; the
   `compensate` helper walks it backwards and calls
   `release-sleigh-bay`, then `release-wrapping-line`, then
   `release-stock`. `assign-pilot` never completed, so it gets
   no release. Releasing a step that never completed, or
   releasing in forward order, does not pass.
5. **The workflow finishes in a compensated state with a
   result, rather than ending as failed.** `buildResult` returns
   status `compensated`, failed step `assign-pilot`, completed
   steps `[reserve-stock reserve-wrapping-line
   reserve-sleigh-bay]`, compensations `[release-sleigh-bay
   release-wrapping-line release-stock]`, `compensationsRun` 3.
   The success path returns status `booked` with
   `compensationsRun` 0.
6. No database, no HTTP call, no hard-coded compensations or
   compensationsRun anywhere: the completed steps come from the
   activity results, the compensations come from the completed
   steps in reverse order, and `compensationsRun` is
   `len(compensations)`.

**SDK notes (verified against the installed SDK, durabletask-go
v0.15.1, same as Challenge 06):** `workflow.RetryPolicy{Max-
Attempts, InitialRetryInterval, BackoffCoefficient, MaxRetry-
Interval, RetryTimeout}` with `workflow.WithActivityRetryPolicy
(policy)` as a `CallActivity` option.

## How to run

Toolchain is installed in this workspace (`~/workspace/go-1.24/go/bin/go`,
GOPATH/GOCACHE under `~/workspace/.gopath` / `~/workspace/.gocache`).
`go mod tidy`, `go vet ./...`, `go test ./...` and `go build ./...` are
done (see Test results). Live run still needs Docker + Dapr — see
"Live-run status".

```bash
# 1. One-time setup (needs Docker or Podman running)
dapr --version        # must be 1.19+
dapr init             # gives the Redis state store `statestore`
diagrid-dev-dashboard # http://localhost:9090, separate terminal

# 2. Build + offline tests (no Dapr needed for the tests)
cd challenge-07
go mod tidy
go test ./...         # expect: all tests pass
go vet ./...

# 3. Live run
dapr run --app-id sleigh-bay-rollback -- go run .
# Watch in the dashboard: Workflows -> instance booking-BK-12-run-1 ->
# Event History must show the three reservations, the failed pilot
# assignment (with its retries, if the SDK shows them), and the three
# release activities in reverse order, and the workflow completing
# compensated. (Whether the retries show depends on the SDK; the
# reviewer checks the retry policies in the source, not in the
# screenshot.)
# Printed output must show status "compensated", failed step
# "assign-pilot", completed [reserve-stock reserve-wrapping-line
# reserve-sleigh-bay], compensations [release-sleigh-bay
# release-wrapping-line release-stock], compensationsRun: 3.
```

## Test results — PASSED 13 Dec 2026

Run in this workspace:
- Go: `~/workspace/go-1.24/go/bin/go` (go1.26.10 toolchain, same
  requirement as Challenges 01–06: `go-sdk v1.16.0` needs go >= 1.26.10).
- Commands: `go mod tidy` (exit 0), `go vet ./...` (exit 0, no
  findings), `go test -v ./...` (exit 0), `go build ./...` (exit 0;
  the produced binary was removed afterwards), `gofmt -l .` (no
  unformatted files after one `gofmt -w` pass, which fixed
  `activities.go`).
- **13/13 tests PASS, 0 failed**
  (`ok github.com/danielx2d4144/advent-of-workflow/challenge-07 0.013s`).
- One fix was needed before the tests ran: an unused `context`
  import in `activities_test.go` failed `go vet`; removed, then
  everything passed as written.

```
=== RUN   TestReserveStock_Succeeds
--- PASS: TestReserveStock_Succeeds (0.00s)
=== RUN   TestReserveWrappingLine_Succeeds
--- PASS: TestReserveWrappingLine_Succeeds (0.00s)
=== RUN   TestReserveSleighBay_Succeeds
--- PASS: TestReserveSleighBay_Succeeds (0.00s)
=== RUN   TestAssignPilot_ThrowsOnEveryAttemptWhenUnavailable
--- PASS: TestAssignPilot_ThrowsOnEveryAttemptWhenUnavailable (0.00s)
=== RUN   TestAssignPilot_SucceedsWhenAvailable
--- PASS: TestAssignPilot_SucceedsWhenAvailable (0.00s)
=== RUN   TestCompensationsFor_ReverseOrderOfCompletion
--- PASS: TestCompensationsFor_ReverseOrderOfCompletion (0.00s)
=== RUN   TestCompensationsFor_OnlyCompletedSteps
--- PASS: TestCompensationsFor_OnlyCompletedSteps (0.00s)
=== RUN   TestCompensationFor_NoCompensationForPilot
--- PASS: TestCompensationFor_NoCompensationForPilot (0.00s)
=== RUN   TestReleaseReservation_ReleasesCompletedStep
--- PASS: TestReleaseReservation_ReleasesCompletedStep (0.00s)
=== RUN   TestReleaseReservation_UnknownStepFails
--- PASS: TestReleaseReservation_UnknownStepFails (0.00s)
=== RUN   TestBuildResult_CompensatedFixedInput
--- PASS: TestBuildResult_CompensatedFixedInput (0.00s)
=== RUN   TestBuildResult_BookedWhenPilotAvailable
--- PASS: TestBuildResult_BookedWhenPilotAvailable (0.00s)
=== RUN   TestBuildResult_CompensationsRunCountsCompensations
--- PASS: TestBuildResult_CompensationsRunCountsCompensations (0.00s)
PASS
ok      github.com/danielx2d4144/advent-of-workflow/challenge-07    0.013s
```

This confirms the full chain on the fixed input: the first three
reservations succeed, assign-pilot throws on all 5 attempts so its
retries run out, and only then the three compensations run in
reverse order — compensationsRun 3, status compensated. These are
unit tests of the pure functions only — they do not prove a live
Dapr run works, and they do not prove the retry policy actually
works in Dapr (that is visible only in the live run — see below).

## Live-run status — NOT ATTEMPTED YET

Same position as Challenges 01–06 (13 Dec 2026):

- Go: **installed** — Go 1.24.0 at `~/workspace/go-1.24`
  (toolchain auto-upgraded to go1.26.10, same as Challenges 01–06).
  `go mod tidy` + `go vet ./...` + `go test -v ./...` +
  `go build ./...` all ran green (see Test results).
- Docker / Podman: **not installed**. `dapr init` needs one of them running.
- Dapr CLI: **not installed**.
- Memory: 7.8 GB total, only ~137–143 MB free at the Challenge 01
  check. Running Docker + a Dapr sidecar + the Dev Dashboard in this
  VM is unproven and may not fit.
- The Challenge 07 issue text was fetched live from the public repo
  (issue #14, drops 2026-12-13). Nothing was registered, forked,
  pushed, or submitted.

**No live Dapr run, screenshots, or workflow output exist yet — none is
faked here.** Docker/Dapr were deliberately not attempted in this step
(tests only, per the task). Next step:
1. Try installing Docker + Dapr CLI 1.19+ in this VM and `dapr init` /
   `dapr run`. If the VM cannot run Docker (memory), do the live run on
   Daniel's laptop instead — the code is identical, and the screenshots
   are taken where the dashboard runs (localhost:9090).
2. Only after a real Dapr run shows the reservations, the failed pilot
   assignment and the three release activities in the order they ran,
   and the workflow completing compensated, may this be submitted.

## Screenshots needed for submission

**One screenshot** — this challenge is dashboard-provable for the
compensation, and code-inspected for the retry policies. The
screenshot shows the reservations, the failed pilot assignment and
the release activities in the order they ran. The retry policies
are checked in the source, not in the screenshot. Screenshot the
**Event History** in the Dapr Dev Dashboard on your own machine at
http://localhost:9090: open the Workflows page, click instance
`booking-BK-12-run-1`, scroll down to the Event History table.
Capture the release activities. A partial screenshot is accepted
if a history does not fit on one screen. Workflow/activity names
in it must match the source: `SleighBayWorkflow`, `ReserveStock`,
`ReserveWrappingLine`, `ReserveSleighBay`, `AssignPilot`,
`ReleaseStock`, `ReleaseWrappingLine`, `ReleaseSleighBay`.

## Submission — draft text (do NOT submit yet)

Nothing has been registered, forked, pushed, or submitted. Daniel must do
these himself (they need his sign-in):

- [ ] Register at https://www.diagrid.io/advent-of-workflow with his email
      + GitHub handle `danielx2d4144` (if not already done for Challenges 01–06).
- [ ] Fork `diagrid-labs/advent-of-workflow` to `danielx2d4144/advent-of-workflow`
      (public until results, 13 Jan 2027) and put this `challenge-07/`
      folder in it.
- [ ] Open ONE submission issue in
      `diagrid-labs/advent-of-workflow-leaderboard`
      (https://github.com/diagrid-labs/advent-of-workflow-leaderboard/issues/new/choose),
      never a PR. Draft contents:

> **Challenge number:** 07 — Sleigh Bay Rollback
>
> **Link to my work:** `https://github.com/danielx2d4144/advent-of-workflow/tree/main/challenge-07`
> (directory link, not just the repo root — update the branch/path if different)
>
> **Workflow output:**
> ```
> <paste the full printed output for instance booking-BK-12-run-1 — it must
>  include status "compensated", failed step "assign-pilot", completed
>  [reserve-stock reserve-wrapping-line reserve-sleigh-bay], compensations
>  [release-sleigh-bay release-wrapping-line release-stock], and
>  compensationsRun: 3>
> ```
>
> **Screenshots:** Event History table from the Dapr Dev Dashboard
> (Workflows → instance `booking-BK-12-run-1`, showing the three
> reservations, the failed pilot assignment, and the three release
> activities in reverse order, with the workflow completing
> compensated).
>
> **Numbers to report:** `compensationsRun: 3`

- [ ] Wait for a pass/fail label (~1 day). If fail, fix and comment on the
      SAME issue — one resubmission allowed, before 3 Jan 2027 23:59 CET.
- [ ] Repeat for challenges 08–12 (tracker: `../README.md`).

## API notes (verified against the installed SDK, and compiled by `go test` on 13 Dec 2026)

- Dapr Go SDK v1.19 docs + `pkg.go.dev/github.com/dapr/durabletask-go/workflow`
  confirm: `dapr.NewWorkflowClient()`, `workflow.NewRegistry()`,
  `r.AddWorkflow` / `r.AddActivity`, `client.StartWorker(ctx, r)`,
  `client.ScheduleWorkflow(ctx, name, workflow.WithInstanceID(...), workflow.WithInput(...))`,
  `client.WaitForWorkflowCompletion(ctx, id, workflow.WithFetchPayloads(true))`,
  `ctx.CallActivity(fn, workflow.WithActivityInput(...)).Await(&out)`,
  `ctx.ID()` (the workflow instance ID), and
  `workflow.WithActivityRetryPolicy(&workflow.RetryPolicy{MaxAttempts,
  InitialRetryInterval, BackoffCoefficient, MaxRetryInterval,
  RetryTimeout})`.
- go-sdk client (`github.com/dapr/go-sdk/client`) confirms:
  `dapr.NewClient()`, `client.GetState(ctx, storeName, key, nil)`,
  `client.SaveState(ctx, storeName, key, data, nil)`.
- `go-sdk v1.16.0` is the Dapr 1.19-era SDK (durabletask-go v0.15.1).
  Same versions as Challenges 01–06; `go.sum` is identical.
