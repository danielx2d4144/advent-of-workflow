# Advent of Workflow — Challenge 06: Vacuum Tube Failure

**Status 15 Dec 2026: code written, all 8 unit tests PASS. Pushed to
Daniel's fork under `challenge-06/` 13 Dec 2026 (commit 57d1577f).**
Live Dapr run 14 Dec 2026 (Dapr 1.19.1 slim, no Docker) found a real
bug the unit tests missed: `TestTube` closed the SDK's shared client
connection, killing the workflow worker. Fix applied 15 Dec 2026 —
removed `defer client.Close()`; a diagnostic live run with that fix
COMPLETED with `totalAttempts` 11 and `wornCount` 3. No submission made.

- Challenge: https://github.com/diagrid-labs/advent-of-workflow — issue #13
  (fetched live from the public repo via the GitHub API, 13 Dec 2026;
  created 2026-12-11; drops 11 Dec 2026, submissions close 3 Jan 2027 23:59 CET)
- Pattern: activity retry policy + Dapr state store, combined with
  fan-out / fan-in — and a caught non-retryable failure
- Fixed input: bank `B-3`; T1 fails first 2, T2 0, T3 1, T4 0,
  T5 2, T6 0; supplier `closed`
- Expected outcome (worked out from the rules, not hard-coded):
  `totalAttempts` **11**, `wornCount` **3**, worn tubes
  **[T1, T3, T5]**, replacement order failed with reason
  **"supplier closed"**

## Hand-worked calculation (from the issue's input and rules)

| Tube | failFirst | Attempts (fails, then passes) | Worn? |
|---|---|---|---|
| T1 | 2 | 3 (fails 1–2, passes 3) | yes |
| T2 | 0 | 1 | no |
| T3 | 1 | 2 (fails 1, passes 2) | yes |
| T4 | 0 | 1 | no |
| T5 | 2 | 3 (fails 1–2, passes 3) | yes |
| T6 | 0 | 1 | no |
| **Total** | | **11** | **3 worn** |

`totalAttempts = 3 + 1 + 2 + 1 + 3 + 1 = 11`. A tube that needed
more than one attempt is worn, listed in input order: T1, T3, T5.
This re-verifies the earlier plan's numbers (`totalAttempts` 11,
`wornCount` 3) against the official issue text — the plan was
correct, and the issue was followed, not the plan. The issue does
not print the answers ("they are not printed here, and the
reviewer checks them"); the values above are derived from its
input and rules.

## Files

| File | What it is |
|---|---|
| `go.mod` | Module `github.com/danielx2d4144/advent-of-workflow/challenge-06`, `github.com/dapr/go-sdk v1.16.0` (the Dapr 1.19-era SDK, same as Challenges 01–05). `go mod tidy` (13 Dec 2026) verified deps against the module cache; `go.sum` is identical to Challenge 03's. |
| `activities.go` | Types + the pure functions `testTubeAttempt` (read the count, add one, save it; error on the first `failFirst` attempts, succeed on the next), `orderReplacement` (error `supplier closed` when the supplier is closed), `buildReport` (total attempts, worn in input order, failed order recorded), plus the `attemptStore` interface, its Dapr state-store implementation, and the thin Dapr activity wrappers `TestTube` and `OrderReplacement`. |
| `workflow.go` | `BankWorkflow`: fan out one `test-tube` per tube (with the retry policy), fan in, then `order-replacement` with NO retry policy, catching its failure into the report. |
| `main.go` | Registers workflow + activities, starts the worker, schedules one instance `bank-B-3-run-1` with the fixed input, waits, prints. |
| `activities_test.go` | Unit tests for the pure functions + the full chain, with an in-memory store standing in for the Dapr state store. No Dapr needed. |

## How the retry policy + state store work (what the reviewer checks)

1. `test-tube` has a **retry policy declared through the SDK
   where the workflow schedules it**: `workflow.WithActivity-
   RetryPolicy(testTubeRetryPolicy)` — maximum attempts 5 (the
   issue requires at least 3, or T1 and T5 never pass), first
   retry interval 1 s, backoff coefficient 2.0, maximum interval
   10 s, retry timeout 60 s. Checked in the source.
2. Retries belong to the runtime. **No retry loop is written in
   the activity or around the activity call in the workflow.**
   Each runtime retry re-invokes `test-tube`, which re-reads the
   count from the state store — that is how a flickering tube
   passes on a later attempt.
3. `test-tube` keeps its attempt count in a **Dapr state store**,
   through the Dapr state API (`GetState` / `SaveState` on the
   `statestore` store `dapr init` provides), keyed by the
   workflow instance ID and the tube ID (`<instanceID>:<tubeID>`).
   A counter kept in memory starts again from zero when the app
   restarts; the state store is the whole point. The activity
   context does not give the activity the instance ID, so the
   workflow passes it in the `test-tube` input, exactly as the
   issue allows.
4. `order-replacement` is given **no retry policy**, and the
   workflow **catches its failure** and records it in the report
   instead of retrying it or failing the whole workflow. The Go
   SDK has no way to mark an activity error as non-retryable, so
   the activity throws a dedicated error type
   (`SupplierClosedError`, message `supplier closed`) and relies
   on the call having no retry policy — exactly what the issue
   allows for SDKs with no such mechanism.
5. The fan-out schedules every activity first and collects the
   tasks, then waits for them together. Waiting for each activity
   inside the loop that schedules it is sequential and does not
   pass.

**SDK notes (verified against the installed SDK, durabletask-go
v0.15.1):** `workflow.RetryPolicy{MaxAttempts, InitialRetry-
Interval, BackoffCoefficient, MaxRetryInterval, RetryTimeout}`
with `workflow.WithActivityRetryPolicy(policy)` as a
`CallActivity` option; `workflow.WorkflowContext.ID()` returns
the instance ID; `dapr.NewClient()` (go-sdk client) gives the
Dapr client for `GetState` / `SaveState` from inside an activity.

No database (other than the state store), no HTTP call, no
hard-coded attempts or worn list anywhere.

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
cd challenge-06
go mod tidy
go test ./...         # expect: all tests pass
go vet ./...

# 3. Live run
dapr run --app-id vacuum-tube-failure -- go run .
# Watch in the dashboard: Workflows -> instance bank-B-3-run-1 ->
# Event History must show the six test-tube activities running in
# parallel and the workflow completing. (Whether the retries show
# depends on the SDK; the reviewer checks the retry policy and the
# state store in the source, not in the screenshot.)
# Printed output must show totalAttempts: 11, wornCount: 3,
# worn [T1 T3 T5], and the failed order with reason
# "supplier closed".
#
# Give EVERY live run a new instance ID (edit main.go): a reused
# ID finds the attempt counts of the earlier run in the state
# store and gives the wrong numbers.
```

## Test results — PASSED 13 Dec 2026

Run in this workspace:
- Go: `~/workspace/go-1.24/go/bin/go` (go1.26.10 toolchain, same
  requirement as Challenges 01–05: `go-sdk v1.16.0` needs go >= 1.26.10).
- Commands: `go mod tidy` (exit 0), `go vet ./...` (exit 0, no
  findings), `go test -v ./...` (exit 0), `go build ./...` (exit 0;
  the produced binary was removed afterwards), `gofmt -l .` (no
  unformatted files after one `gofmt -w` pass).
- **8/8 tests PASS, 0 failed**
  (`ok github.com/danielx2d4144/advent-of-workflow/challenge-06 0.012s`).
- No code changes were needed after the format pass — the logic
  passed as written on the first run.

```
=== RUN   TestTestTubeAttempt_FlickersThenPasses
--- PASS: TestTestTubeAttempt_FlickersThenPasses (0.00s)
=== RUN   TestTestTubeAttempt_NoFlickerPassesFirstTime
--- PASS: TestTestTubeAttempt_NoFlickerPassesFirstTime (0.00s)
=== RUN   TestTestTubeAttempt_CountKeyedByInstanceAndTube
--- PASS: TestTestTubeAttempt_CountKeyedByInstanceAndTube (0.00s)
=== RUN   TestOrderReplacement_ClosedSupplierFails
--- PASS: TestOrderReplacement_ClosedSupplierFails (0.00s)
=== RUN   TestOrderReplacement_OpenSupplierSucceeds
--- PASS: TestOrderReplacement_OpenSupplierSucceeds (0.00s)
=== RUN   TestBuildReport_FixedInput
--- PASS: TestBuildReport_FixedInput (0.00s)
=== RUN   TestBuildReport_NoFailureHasNoFailedOrder
--- PASS: TestBuildReport_NoFailureHasNoFailedOrder (0.00s)
=== RUN   TestAttemptKey
--- PASS: TestAttemptKey (0.00s)
PASS
ok      github.com/danielx2d4144/advent-of-workflow/challenge-06    0.012s
```

This confirms the full chain on the fixed input: 11 total attempts,
worn [T1 T3 T5], wornCount 3, failed order recorded with reason
"supplier closed". These are unit tests of the pure functions only,
with an in-memory store standing in for the Dapr state store — they
do not prove a live Dapr run works, and they do not prove the retry
policy or the state store actually work in Dapr (that is visible
only in the live run — see below).

## Live-run status — NOT ATTEMPTED YET

Same position as Challenges 01–05 (13 Dec 2026):

- Go: **installed** — Go 1.24.0 at `~/workspace/go-1.24`
  (toolchain auto-upgraded to go1.26.10, same as Challenges 01–05).
  `go mod tidy` + `go vet ./...` + `go test -v ./...` +
  `go build ./...` all ran green (see Test results).
- Docker / Podman: **not installed**. `dapr init` needs one of them running.
- Dapr CLI: **not installed**.
- Memory: 7.8 GB total, only ~137–143 MB free at the Challenge 01
  check. Running Docker + a Dapr sidecar + the Dev Dashboard in this
  VM is unproven and may not fit.
- The Challenge 06 issue text was fetched live from the public repo
  via the GitHub API (issue #13, created 2026-12-11). Nothing was
  registered, forked, pushed, or submitted.

**No live Dapr run, screenshots, or workflow output exist yet — none is
faked here.** Docker/Dapr were deliberately not attempted in this step
(tests only, per the task). Next step:
1. Try installing Docker + Dapr CLI 1.19+ in this VM and `dapr init` /
   `dapr run`. If the VM cannot run Docker (memory), do the live run on
   Daniel's laptop instead — the code is identical, and the screenshots
   are taken where the dashboard runs (localhost:9090).
2. Only after a real Dapr run shows the six test-tube activities in
   parallel and the workflow completing may this be submitted.

## Screenshots needed for submission

**One screenshot** — this challenge is partly code-inspected. The
screenshot shows the parallel `test-tube` activities and the workflow
completing; the retry policy, the absence of one on
`order-replacement`, and the attempt count in the state store are
checked in the source, not in the screenshot. Screenshot the **Event
History** in the Dapr Dev Dashboard on your own machine at
http://localhost:9090: open the Workflows page, click instance
`bank-B-3-run-1`, scroll down to the Event History table. A partial
screenshot is accepted if a history does not fit on one screen.
Workflow/activity names in it must match the source: `BankWorkflow`,
`TestTube`, `OrderReplacement`.

## Submission — draft text (do NOT submit yet)

Nothing has been registered, forked, pushed, or submitted. Daniel must do
these himself (they need his sign-in):

- [ ] Register at https://www.diagrid.io/advent-of-workflow with his email
      + GitHub handle `danielx2d4144` (if not already done for Challenges 01–05).
- [ ] Fork `diagrid-labs/advent-of-workflow` to `danielx2d4144/advent-of-workflow`
      (public until results, 13 Jan 2027) and put this `challenge-06/`
      folder in it.
- [ ] Open ONE submission issue in
      `diagrid-labs/advent-of-workflow-leaderboard`
      (https://github.com/diagrid-labs/advent-of-workflow-leaderboard/issues/new/choose),
      never a PR. Draft contents:

> **Challenge number:** 06 — Vacuum Tube Failure
>
> **Link to my work:** `https://github.com/danielx2d4144/advent-of-workflow/tree/main/challenge-06`
> (directory link, not just the repo root — update the branch/path if different)
>
> **Workflow output:**
> ```
> <paste the full printed output for instance bank-B-3-run-1 — it must
>  include totalAttempts: 11, wornCount: 3 and the failed order with
>  reason "supplier closed">
> ```
>
> **Screenshots:** Event History table from the Dapr Dev Dashboard
> (Workflows → instance `bank-B-3-run-1`, showing the six test-tube
> activities in parallel and the workflow completing).
>
> **Numbers to report:** `totalAttempts: 11`, `wornCount: 3`

- [ ] Wait for a pass/fail label (~1 day). If fail, fix and comment on the
      SAME issue — one resubmission allowed, before 3 Jan 2027 23:59 CET.
- [ ] Repeat for challenges 07–12 (tracker: `../README.md`).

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
  Same versions as Challenges 01–05; `go.sum` is identical.
