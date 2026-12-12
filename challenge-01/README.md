# Advent of Workflow — Challenge 01: The Pneumatic Letter Tube

**Status 12 Dec 2026: code written, `go mod tidy` done, all 10 unit tests PASS.**
Live Dapr run NOT attempted yet (Docker/Dapr CLI not installed — out of
scope for this step, see "Live-run status"). No submission made.

- Challenge: https://github.com/diagrid-labs/advent-of-workflow — issue #8
- Pattern: task chaining — one workflow, three activities in sequence
- Fixed input: letter `L-0042`, child Ada —
  "Dear Santa, I would like a Bicycle, a Chemistry Set and a puppy. Love, Ada"
- Expected outcome (worked out from the rules, not hard-coded):
  wishes `[BIK CHM PUP]`, `niceScore` **92**, gift code **GIFT-BIK-0042**

## Files

| File | What it is |
|---|---|
| `go.mod` | Module `github.com/danielx2d4144/advent-of-workflow/challenge-01`, `github.com/dapr/go-sdk v1.16.0` (the Dapr 1.19-era SDK). `go mod tidy` (12 Dec 2026) resolved deps, generated `go.sum`, and bumped the go directive to 1.26.10 — `go-sdk v1.16.0` requires go >= 1.26.10, so the toolchain auto-downloaded go1.26.12 / go1.26.10. |
| `activities.go` | Types + lookup tables (catalogue, nice-list) + the three pure functions `extractWishes`, `checkNiceList`, `assignGift`, plus thin Dapr activity wrappers `ExtractWishes`, `CheckNiceList`, `AssignGift`. |
| `workflow.go` | `LetterWorkflow`: calls the three activities in order, each handed what the previous one produced. Deterministic — only `CallActivity`. |
| `main.go` | Registers workflow + activities, starts the worker, schedules one run (`letter-L-0042`) with the fixed input, waits, prints the output. |
| `activities_test.go` | Unit tests for the three pure functions + the full chain. No Dapr needed. |

## How the chaining works (what the reviewer checks)

1. `ExtractWishes` reads the `Letter`, returns `Wishes` — codes in
   **catalogue order** (bicycle BIK, chemistry set CHM, kite KIT, puppy PUP),
   case-insensitive, phrase match for "chemistry set".
2. `CheckNiceList` reads the `Wishes` output of step 1 (it does **not**
   re-extract anything), looks the child up (`Ada: 92, Bo: 50, Cy: 31`),
   returns `Scored` with the wishes carried forward unchanged.
   Unknown child = error, never an invented score.
3. `AssignGift` reads the `Scored` output of step 2. Score ≥ 70 →
   `GIFT-<first wish>-<digits of letterId>`; otherwise `COAL-<digits>`.
   No wishes = error, never an index panic.

No database, no HTTP call, no hard-coded score or gift anywhere.

## How to run

Toolchain is now installed in this workspace (`~/workspace/go-1.24/go/bin/go`,
GOPATH/GOCACHE under `~/workspace/.gopath` / `~/workspace/.gocache`).
`go mod tidy` and `go test ./...` are done (see Test results). Live run
still needs Docker + Dapr — see "Live-run status".

```bash
# 1. One-time setup (needs Docker or Podman running)
dapr --version        # must be 1.19+
dapr init
diagrid-dev-dashboard # http://localhost:9090, separate terminal

# 2. Build + offline tests (no Dapr needed for the tests)
cd challenge-01
go mod tidy
go test ./...         # expect: all tests pass
go vet ./...

# 3. Live run
dapr run --app-id letter-tube -- go run .
# Watch in the dashboard: Workflows -> instance letter-L-0042 ->
# Event History must show ExtractWishes, CheckNiceList, AssignGift,
# each once, in order. Screenshot that table.
# Printed output must show niceScore 92 and GIFT-BIK-0042.
```

## Test results — PASSED 12 Dec 2026

Run in this workspace (Daniel approved: "Yes, install Go and run the tests here"):
- Go installed from `/tmp/go1.24.0.linux-amd64.tar.gz`, extracted to
  `~/workspace/go-1.24` (`go version go1.24.0 linux/amd64`); `go mod tidy`
  then auto-downloaded the go1.26 toolchain required by `go-sdk v1.16.0`.
- Command: `go mod tidy` (exit 0), then `go test -v ./...` (exit 0).
- **10/10 tests PASS, 0 failed** (`ok github.com/danielx2d4144/advent-of-workflow/challenge-01 0.012s`).
- No code changes were needed — the code passed as written on the first run.

```
=== RUN   TestExtractWishes_FixedInput
--- PASS: TestExtractWishes_FixedInput (0.00s)
=== RUN   TestExtractWishes_CatalogueOrderNotLetterOrder
--- PASS: TestExtractWishes_CatalogueOrderNotLetterOrder (0.00s)
=== RUN   TestExtractWishes_CaseInsensitiveAndPhrase
--- PASS: TestExtractWishes_CaseInsensitiveAndPhrase (0.00s)
=== RUN   TestCheckNiceList_AdaScores92
--- PASS: TestCheckNiceList_AdaScores92 (0.00s)
=== RUN   TestCheckNiceList_OtherChildren
--- PASS: TestCheckNiceList_OtherChildren (0.00s)
=== RUN   TestCheckNiceList_UnknownChildErrors
--- PASS: TestCheckNiceList_UnknownChildErrors (0.00s)
=== RUN   TestAssignGift_NiceChildGetsGift
--- PASS: TestAssignGift_NiceChildGetsGift (0.00s)
=== RUN   TestAssignGift_LowScoreGetsCoal
--- PASS: TestAssignGift_LowScoreGetsCoal (0.00s)
=== RUN   TestAssignGift_NoWishesErrors
--- PASS: TestAssignGift_NoWishesErrors (0.00s)
=== RUN   TestFullChain_FixedInput
--- PASS: TestFullChain_FixedInput (0.00s)
PASS
ok      github.com/danielx2d4144/advent-of-workflow/challenge-01    0.012s
```

This confirms the full chain on the fixed input: wishes `[BIK CHM PUP]`,
`niceScore` 92, gift `GIFT-BIK-0042`. These are unit tests of the pure
functions only — they do not prove a live Dapr run works (see below).

## Live-run status — NOT ATTEMPTED YET

Update 12 Dec 2026 (Daniel approved installing Go and running tests here):

- Go: **installed** — Go 1.24.0 extracted to `~/workspace/go-1.24`
  (toolchain auto-upgraded to go1.26.x during `go mod tidy`, see above).
  `go mod tidy` + `go test -v ./...` both ran green (see Test results).
- Docker / Podman: **not installed**. `dapr init` needs one of them running.
- Dapr CLI: **not installed**.
- Memory: 7.8 GB total, only ~137–143 MB free at check time. Running
  Docker + a Dapr sidecar + the Dev Dashboard in this VM is unproven
  and may not fit.
- A read-only clone of `diagrid-labs/advent-of-workflow` was made to
  `/tmp/advent-of-workflow` for reference. Its files were **not** copied
  into this project and must not be used as the submission — this
  `challenge-01/` folder is Daniel's own code, written from the
  challenge brief in `../advent-challenge-01-plan.md`.

**No live Dapr run, screenshot, or workflow output exists yet — none is
faked here.** Docker/Dapr were deliberately not attempted in this step
(tests only, per the task). Next step:
1. Try installing Docker + Dapr CLI 1.19+ in this VM and `dapr init` /
   `dapr run`. If the VM cannot run Docker (memory), do the live run on
   Daniel's laptop instead — the code is identical, and the screenshot is
   taken where the dashboard runs (localhost:9090).
2. Only after a real Dapr run shows all three activities in the Event
   History may this be submitted.

## Submission — draft text (do NOT submit yet)

Nothing has been registered, forked, pushed, or submitted. Daniel must do
these himself (they need his sign-in):

- [ ] Register at https://www.diagrid.io/advent-of-workflow with his email
      + GitHub handle `danielx2d4144`.
- [ ] Fork `diagrid-labs/advent-of-workflow` to `danielx2d4144/advent-of-workflow`
      (public until results, 13 Jan 2027) and put this `challenge-01/`
      folder in it.
- [ ] Open ONE submission issue in
      `diagrid-labs/advent-of-workflow-leaderboard`
      (https://github.com/diagrid-labs/advent-of-workflow-leaderboard/issues/new/choose),
      never a PR. Draft contents:

> **Challenge number:** 01 — The Pneumatic Letter Tube
>
> **Link to my work:** `https://github.com/danielx2d4144/advent-of-workflow/tree/main/challenge-01`
> (directory link, not just the repo root — update the branch/path if different)
>
> **Workflow output:**
> ```
> <paste the full printed output here — it must include niceScore: 92,
>  wishes [BIK CHM PUP] and gift code GIFT-BIK-0042>
> ```
>
> **Screenshot:** Event History table from the Dapr Dev Dashboard
> (Workflows → instance `letter-L-0042`), showing `ExtractWishes`,
> `CheckNiceList`, `AssignGift` each once, in order.
>
> **Number to report:** `niceScore: 92`

- [ ] Wait for a pass/fail label (~1 day). If fail, fix and comment on the
      SAME issue — one resubmission allowed, before 3 Jan 2027 23:59 CET.
- [ ] Repeat for challenges 02–12 (tracker: `../README.md`).

## API notes (verified against docs, and compiled by `go test` on 12 Dec 2026)

- Dapr Go SDK v1.19 docs + `pkg.go.dev/github.com/dapr/durabletask-go/workflow`
  confirm: `dapr.NewWorkflowClient()`, `workflow.NewRegistry()`,
  `r.AddWorkflow` / `r.AddActivity`, `client.StartWorker(ctx, r)`,
  `client.ScheduleWorkflow(ctx, name, workflow.WithInstanceID(...), workflow.WithInput(...))`,
  `client.WaitForWorkflowCompletion(ctx, id, workflow.WithFetchPayloads(true))`,
  `ctx.CallActivity(fn, workflow.WithActivityInput(...)).Await(&out)`,
  and `ctx.GetInput(&v)` on both `WorkflowContext` and `ActivityContext`.
- `go-sdk v1.16.0` is the Dapr 1.19-era SDK (durabletask-go v0.15.0).
  If `go mod tidy` resolves a newer compatible version, prefer what it
  resolves and update `go.mod` accordingly — then re-check the API names above.
