# Advent of Workflow — Challenge 02: Assembly Bay Seven

**Status 12 Dec 2026: code written, `go mod tidy` done, all 9 unit tests PASS.**
Live Dapr run NOT attempted yet (Docker/Dapr CLI not installed — out of
scope for this step, see "Live-run status"). No submission made.

- Challenge: https://github.com/diagrid-labs/advent-of-workflow — issue #9
- Pattern: fan-out / fan-in — one `manufacture` activity per toy, all
  scheduled together, then the manifest built from their results
- Fixed input: crate `CR-7`, toys
  `[TRAIN, DOLL, KITE, ROBOT, YOYO, DRUM]`
- Expected outcome (worked out from the rules, not hard-coded):
  6 toys, 5 built, defective **`YOYO`**, `totalWeightGrams` **5000**

## Hand-worked calculation (from the published catalogue)

| Toy | Weight (g) | Defective? | Counted? |
|---|---|---|---|
| TRAIN | 1200 | no | yes |
| DOLL | 450 | no | yes |
| KITE | 300 | no | yes |
| ROBOT | 2100 | no | yes |
| YOYO | 80 | **yes** | **no** |
| DRUM | 950 | no | yes |

`totalWeightGrams = 1200 + 450 + 300 + 2100 + 950 = 5000`.
YOYO's 80 g is **not** counted — the manifest sums only the toys that
are not defective. Defective toys, in input order: `[YOYO]`.
Six toys in the crate, five built.

This matches the issue's own stated expected value (`totalWeightGrams:
5000`, defective `YOYO`) — the summary in the plan was correct and
the issue text confirms it, so the issue was followed.

## Files

| File | What it is |
|---|---|
| `go.mod` | Module `github.com/danielx2d4144/advent-of-workflow/challenge-02`, `github.com/dapr/go-sdk v1.16.0` (the Dapr 1.19-era SDK, same as Challenge 01). `go mod tidy` (12 Dec 2026) verified deps against the module cache; `go.sum` unchanged from Challenge 01's. |
| `activities.go` | Types + toy catalogue + the pure functions `manufacture` and `buildManifest`, plus the thin Dapr activity wrapper `Manufacture`. |
| `workflow.go` | `CrateWorkflow`: fan-out (schedule all `Manufacture` activities, collecting their tasks) then fan-in (await all tasks together, build the manifest from their results). Deterministic — only `CallActivity` + `Await`. |
| `main.go` | Registers workflow + activity, starts the worker, schedules one run (`crate-CR-7`) with the fixed input, waits, prints the output. |
| `activities_test.go` | Unit tests for the pure functions + the full chain. No Dapr needed. |

## How the fan-out / fan-in works (what the reviewer checks)

1. `Manufacture` takes **one toy code**, looks it up in the catalogue
   (`TRAIN 1200, DOLL 450, KITE 300, ROBOT 2100, DRUM 950, BLOCKS 600,
   PUZZLE 350, YOYO 80 defective`), returns the toy, its weight and
   whether it is defective. A defective toy is a **result, not an
   error** — the activity never throws for one. Unknown toy code =
   error, never an invented weight.
2. The workflow's **first loop only schedules**: one `CallActivity`
   per toy, collecting the returned tasks, awaiting none of them — so
   all six `manufacture` activities are scheduled together and run
   at the same time. A loop that schedules one activity and waits for
   it before scheduling the next would be a sequential chain and does
   NOT pass (the issue says so explicitly).
3. The **second loop awaits all of the tasks together**, in the order
   they were scheduled, so the results stay in input order.
4. `buildManifest` then builds the manifest **from those activity
   results only** — it never looks at the catalogue, so the weight
   cannot be recomputed or hard-coded in the workflow. It counts
   every toy, lists defective toys in input order, and sums the
   weight of the non-defective toys. Wrong result count or results
   out of input order = error.

**SDK note:** durabletask-go v0.15.1 (the Dapr 1.19-era SDK used here)
provides no `WhenAll` combinator — verified in the module cache
(`~/workspace/.gopath/pkg/mod/github.com/dapr/durabletask-go@v0.15.1`).
Schedule-all-then-await-all in two separate loops is the SDK's
fan-out/fan-in pattern, and it is what the issue describes ("schedule
all the `manufacture` activities first and collect the tasks they
return, then wait for all of those tasks together").

No database, no HTTP call, no hard-coded total or defective list
anywhere.

## How to run

Toolchain is installed in this workspace (`~/workspace/go-1.24/go/bin/go`,
GOPATH/GOCACHE under `~/workspace/.gopath` / `~/workspace/.gocache`).
`go mod tidy`, `go vet ./...` and `go test ./...` are done (see Test
results). Live run still needs Docker + Dapr — see "Live-run status".

```bash
# 1. One-time setup (needs Docker or Podman running)
dapr --version        # must be 1.19+
dapr init
diagrid-dev-dashboard # http://localhost:9090, separate terminal

# 2. Build + offline tests (no Dapr needed for the tests)
cd challenge-02
go mod tidy
go test ./...         # expect: all tests pass
go vet ./...

# 3. Live run
dapr run --app-id assembly-bay-seven -- go run .
# Watch in the dashboard: Workflows -> instance crate-CR-7 ->
# Event History must show six Manufacture activities scheduled
# together, before any of them completes. Screenshot that part
# of the table.
# Printed output must show totalWeightGrams 5000, 6 toys, 5 built,
# defective [YOYO].
```

## Test results — PASSED 12 Dec 2026

Run in this workspace:
- Go: `~/workspace/go-1.24/go/bin/go` (go1.24.0; `go mod tidy` /
  `go test` auto-used the go1.26.10 toolchain required by
  `go-sdk v1.16.0`, same as Challenge 01).
- Commands: `go mod tidy` (exit 0), `go vet ./...` (exit 0, no
  findings), `go test -v ./...` (exit 0), `go build ./...` (exit 0;
  the produced binary was removed afterwards).
- **9/9 tests PASS, 0 failed**
  (`ok github.com/danielx2d4144/advent-of-workflow/challenge-02 0.013s`).
- No code changes were needed — the code passed as written on the
  first run.

```
=== RUN   TestManufacture_EachToyWeightAndDefective
--- PASS: TestManufacture_EachToyWeightAndDefective (0.00s)
=== RUN   TestManufacture_DefectiveIsResultNotError
--- PASS: TestManufacture_DefectiveIsResultNotError (0.00s)
=== RUN   TestManufacture_UnknownToyErrors
--- PASS: TestManufacture_UnknownToyErrors (0.00s)
=== RUN   TestBuildManifest_FixedInput
--- PASS: TestBuildManifest_FixedInput (0.00s)
=== RUN   TestBuildManifest_DefectiveOrderIsInputOrder
--- PASS: TestBuildManifest_DefectiveOrderIsInputOrder (0.00s)
=== RUN   TestBuildManifest_NoDefective
--- PASS: TestBuildManifest_NoDefective (0.00s)
=== RUN   TestBuildManifest_WrongResultCountErrors
--- PASS: TestBuildManifest_WrongResultCountErrors (0.00s)
=== RUN   TestBuildManifest_ResultsOutOfOrderErrors
--- PASS: TestBuildManifest_ResultsOutOfOrderErrors (0.00s)
=== RUN   TestFullChain_FixedInput
--- PASS: TestFullChain_FixedInput (0.00s)
PASS
ok      github.com/danielx2d4144/advent-of-workflow/challenge-02    0.013s
```

This confirms the full chain on the fixed input: `totalWeightGrams`
5000, defective `[YOYO]`, 6 toys, 5 built. These are unit tests of
the pure functions only — they do not prove a live Dapr run works,
and they do not prove the activities actually ran in parallel (that
is a Dapr concern, visible only in the Event History — see below).

## Live-run status — NOT ATTEMPTED YET

Same position as Challenge 01 (12 Dec 2026):

- Go: **installed** — Go 1.24.0 at `~/workspace/go-1.24`
  (toolchain auto-upgraded to go1.26.x during `go mod tidy`, same as
  Challenge 01). `go mod tidy` + `go vet ./...` + `go test -v ./...`
  + `go build ./...` all ran green (see Test results).
- Docker / Podman: **not installed**. `dapr init` needs one of them running.
- Dapr CLI: **not installed**.
- Memory: 7.8 GB total, only ~137–143 MB free at the Challenge 01
  check. Running Docker + a Dapr sidecar + the Dev Dashboard in this
  VM is unproven and may not fit.
- The Challenge 02 issue text was fetched live from the public repo
  via the GitHub API (issue #9, created 2026-12-03). Nothing was
  registered, forked, pushed, or submitted.

**No live Dapr run, screenshot, or workflow output exists yet — none is
faked here.** Docker/Dapr were deliberately not attempted in this step
(tests only, per the task). Next step:
1. Try installing Docker + Dapr CLI 1.19+ in this VM and `dapr init` /
   `dapr run`. If the VM cannot run Docker (memory), do the live run on
   Daniel's laptop instead — the code is identical, and the screenshot is
   taken where the dashboard runs (localhost:9090).
2. Only after a real Dapr run shows all six `Manufacture` activities
   scheduled together in the Event History may this be submitted.

## Screenshot needed for submission

Screenshot the **Event History** in the Dapr Dev Dashboard on your own
machine at http://localhost:9090: open the Workflows page, click
instance `crate-CR-7`, scroll down to the Event History table, and
capture the part where the six `Manufacture` activities are
**scheduled together, before any of them completes** — that is what a
fan-out looks like, and it is what the issue says proves this
challenge. Partial screenshot is accepted if the whole history does
not fit on one screen. Workflow/activity names in it must match the
source: `CrateWorkflow`, `Manufacture`.

## Submission — draft text (do NOT submit yet)

Nothing has been registered, forked, pushed, or submitted. Daniel must do
these himself (they need his sign-in):

- [ ] Register at https://www.diagrid.io/advent-of-workflow with his email
      + GitHub handle `danielx2d4144` (if not already done for Challenge 01).
- [ ] Fork `diagrid-labs/advent-of-workflow` to `danielx2d4144/advent-of-workflow`
      (public until results, 13 Jan 2027) and put this `challenge-02/`
      folder in it.
- [ ] Open ONE submission issue in
      `diagrid-labs/advent-of-workflow-leaderboard`
      (https://github.com/diagrid-labs/advent-of-workflow-leaderboard/issues/new/choose),
      never a PR. Draft contents:

> **Challenge number:** 02 — Assembly Bay Seven
>
> **Link to my work:** `https://github.com/danielx2d4144/advent-of-workflow/tree/main/challenge-02`
> (directory link, not just the repo root — update the branch/path if different)
>
> **Workflow output:**
> ```
> <paste the full printed output here — it must include
>  totalWeightGrams: 5000, totalToys: 6, builtToys: 5
>  and defectiveToys: [YOYO]>
> ```
>
> **Screenshot:** Event History table from the Dapr Dev Dashboard
> (Workflows → instance `crate-CR-7`), showing the six `Manufacture`
> activities scheduled together, before any of them completes.
>
> **Number to report:** `totalWeightGrams: 5000`

- [ ] Wait for a pass/fail label (~1 day). If fail, fix and comment on the
      SAME issue — one resubmission allowed, before 3 Jan 2027 23:59 CET.
- [ ] Repeat for challenges 03–12 (tracker: `../README.md`).

## API notes (verified against the installed SDK, and compiled by `go test` on 12 Dec 2026)

- Dapr Go SDK v1.19 docs + `pkg.go.dev/github.com/dapr/durabletask-go/workflow`
  confirm: `dapr.NewWorkflowClient()`, `workflow.NewRegistry()`,
  `r.AddWorkflow` / `r.AddActivity`, `client.StartWorker(ctx, r)`,
  `client.ScheduleWorkflow(ctx, name, workflow.WithInstanceID(...), workflow.WithInput(...))`,
  `client.WaitForWorkflowCompletion(ctx, id, workflow.WithFetchPayloads(true))`,
  `ctx.CallActivity(fn, workflow.WithActivityInput(...))` returning a
  `workflow.Task`, `task.Await(&out)`, and `ctx.GetInput(&v)` on both
  `WorkflowContext` and `ActivityContext`.
- Fan-out/fan-in in durabletask-go v0.15.1: there is **no `WhenAll`**
  combinator in the SDK (checked in the module cache). The pattern is
  schedule-all-`CallActivity`-calls-first collecting the `Task`s, then
  `Await` each one — exactly what `CrateWorkflow` does.
- `go-sdk v1.16.0` is the Dapr 1.19-era SDK (durabletask-go v0.15.1).
  Same versions as Challenge 01; `go.sum` is identical.
