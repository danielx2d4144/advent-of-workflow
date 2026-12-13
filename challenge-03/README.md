# Advent of Workflow — Challenge 03: The Nice List Terminal

**Status 13 Dec 2026: code written, `go mod tidy` done, all 11 unit tests PASS.**
Live Dapr run NOT attempted yet (Docker/Dapr CLI not installed — out of
scope for this step, see "Live-run status"). No submission made.

- Challenge: https://github.com/diagrid-labs/advent-of-workflow — issue #10
  (fetched live from the public repo via the GitHub API, 13 Dec 2026;
  created 2026-12-05; drops 5 Dec 2026, submissions close 3 Jan 2027 23:59 CET)
- Pattern: external event + durable timer — the workflow waits for a
  human `verdict` event, raced against a durable timer
- Fixed input: child `C-104`, Bo, deeds shared sledge +20, fed reindeer
  +15, snowball at elf −10, tidied workshop +25
- Expected outcome (worked out from the rules, not hard-coded):
  score **50**, band **grey** (40–60 inclusive), Run A verdict **naughty**
  by the **operator**, `giftBudget` **0**; Run B verdict **nice** (the
  default) by the **timeout**, `giftBudget` **100**

## Hand-worked calculation (from the issue's input and rules)

| Deed | Points |
|---|---|
| shared sledge | +20 |
| fed reindeer | +15 |
| snowball at elf | −10 |
| tidied workshop | +25 |
| **Total** | **50** |

`score = 20 + 15 − 10 + 25 = 50`.

Band table from the issue: below 40 naughty, 40–60 inclusive grey,
above 60 nice. **50 is grey**, so both runs wait for a verdict.

| Run | What happens | Verdict | Decided by | giftBudget |
|---|---|---|---|---|
| A | operator raises `{ "verdict": "naughty" }` before the timer fires | naughty | operator | **0** (naughty → 0) |
| B | nothing raised, timer fires | nice (default — benefit of the doubt) | timeout | **100** (nice → 100) |

This re-verifies the earlier plan's numbers (Run A 0, Run B 100) against
the official issue text — the plan was correct, and the issue was
followed, not the plan. The issue does not print the answers ("they are
not printed here, and the reviewer checks them"); the values above are
derived from its input and rules.

## Files

| File | What it is |
|---|---|
| `go.mod` | Module `github.com/danielx2d4144/advent-of-workflow/challenge-03`, `github.com/dapr/go-sdk v1.16.0` (the Dapr 1.19-era SDK, same as Challenges 01–02). `go mod tidy` (13 Dec 2026) verified deps against the module cache; `go.sum` is identical to Challenge 02's. |
| `activities.go` | Types + the pure functions `scoreConduct` (sums deed points, assigns the band), `bandForScore`, `giftBudgetForVerdict` (nice 100, naughty 0, anything else an error), and `resolveVerdict` (builds the workflow output from a scored result + the winning verdict + who decided it), plus the thin Dapr activity wrapper `ScoreConduct`. |
| `workflow.go` | `NiceListWorkflow`: calls `score-conduct`, returns at once if the band is not grey, otherwise races `WaitForExternalEvent("verdict", -1)` against `CreateTimer(30s)` with `ctx.Select`. Timeout is 30 s — inside the issue's suggested 10 s–2 min range, and it does not change the numbers. |
| `main.go` | Registers workflow + activity, starts the worker, runs Run A (schedules `nice-list-C-104-A`, raises the naughty verdict after 3 s, waits, prints) then Run B (schedules `nice-list-C-104-B`, raises nothing, waits ~30 s for the timer, prints). |
| `activities_test.go` | Unit tests for the pure functions + the full chain for both runs. No Dapr needed. |

## How the event + timer race works (what the reviewer checks)

1. `ScoreConduct` takes the child input, returns the summed score and
   band. It calls no database, HTTP endpoint or other service. The
   score comes from this activity — it is never hard-coded.
2. Only the grey band waits. A clear naughty/nice score ends at once,
   with the band itself as the verdict and `decidedBy: "score"`.
3. The wait is the SDK's **wait-for-external-event** call,
   `ctx.WaitForExternalEvent("verdict", -1)`. The `-1` means "wait
   indefinitely" — the timeout is deliberately NOT passed here, so
   the timeout is a separate, visible durable timer rather than a
   hidden parameter of the event wait.
4. The timeout is a **durable timer created through the SDK**,
   `ctx.CreateTimer(30 * time.Second)`. No sleep, no delay, no
   polling loop anywhere in the workflow or the activity.
5. `ctx.Select(eventTask, timerTask)` blocks until the first of the
   two completes and returns its index — whichever happens first
   wins. If both complete in the same replayed batch, Select's
   tie-break (lowest index wins) gives the operator's event the win.
6. Event wins → the operator's verdict is used (`decidedBy:
   "operator"`). Timer wins → the default verdict `nice` is applied
   (`decidedBy: "timeout"`). Either way the gift budget is computed
   from the verdict (nice 100, naughty 0), never hard-coded per run.
7. Both waits are durable: if the app stops while the workflow
   waits, the wait carries on when it restarts.

**SDK notes (verified against the installed SDK, durabletask-go
v0.15.1):** `WaitForExternalEvent(eventName, timeout)` is
`WaitForSingleEvent` under the hood; a negative timeout waits
indefinitely, and a task that loses a `Select` stays queued for its
event name — that only matters if the same event name is waited on
again, which this workflow never does (it ends after the race), so
the losing task is safely left behind. `CreateTimer(...).Await(nil)`
is the SDK's own idiom for awaiting a timer (used in the SDK's
tests). `client.RaiseEvent(ctx, id, "verdict",
workflow.WithEventPayload(...))` exists on the `*workflow.Client`
returned by `dapr.NewWorkflowClient()`.

No database, no HTTP call, no hard-coded score or budget anywhere.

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
cd challenge-03
go mod tidy
go test ./...         # expect: all tests pass
go vet ./...

# 3. Live run (takes ~35 s: run A finishes at once, run B waits out
#    the 30 s timer — the event is raised by main.go itself, so no
#    separate dapr CLI / curl step is needed)
dapr run --app-id nice-list-terminal -- go run .
# Watch in the dashboard: Workflows -> instance nice-list-C-104-A ->
# Event History must show the `verdict` event arriving;
# instance nice-list-C-104-B -> Event History must show the timer
# firing. Screenshot BOTH histories.
# Printed output must show, for run A: score 50, grey, naughty,
# operator, giftBudget 0; for run B: score 50, grey, nice, timeout,
# giftBudget 100.
```

Raising the event by hand instead (if main.go's built-in raise is ever
removed) also works — the issue allows the Dapr CLI, the workflow HTTP
API, the SDK client, or an app endpoint. The event payload is
`{ "verdict": "naughty" }` (or `"nice"`) on instance
`nice-list-C-104-A`, and it must arrive before the 30 s timer fires.

## Test results — PASSED 13 Dec 2026

Run in this workspace:
- Go: `~/workspace/go-1.24/go/bin/go` (go1.26.10 toolchain, same
  requirement as Challenges 01–02: `go-sdk v1.16.0` needs go >= 1.26.10).
- Commands: `go mod tidy` (exit 0), `go vet ./...` (exit 0, no
  findings), `go test -v ./...` (exit 0), `go build ./...` (exit 0;
  the produced binary was removed afterwards), `gofmt -l .` (no
  unformatted files).
- **11/11 tests PASS, 0 failed**
  (`ok github.com/danielx2d4144/advent-of-workflow/challenge-03 0.015s`).
- No code changes were needed — the code passed as written on the
  first run.

```
=== RUN   TestScoreConduct_FixedInput
--- PASS: TestScoreConduct_FixedInput (0.00s)
=== RUN   TestBandForScore_Boundaries
--- PASS: TestBandForScore_Boundaries (0.00s)
=== RUN   TestScoreConduct_EmptyDeeds
--- PASS: TestScoreConduct_EmptyDeeds (0.00s)
=== RUN   TestGiftBudgetForVerdict
--- PASS: TestGiftBudgetForVerdict (0.00s)
=== RUN   TestGiftBudgetForVerdict_UnknownVerdictErrors
--- PASS: TestGiftBudgetForVerdict_UnknownVerdictErrors (0.00s)
=== RUN   TestResolveVerdict_OperatorNaughty_RunA
--- PASS: TestResolveVerdict_OperatorNaughty_RunA (0.00s)
=== RUN   TestResolveVerdict_TimeoutDefaultNice_RunB
--- PASS: TestResolveVerdict_TimeoutDefaultNice_RunB (0.00s)
=== RUN   TestResolveVerdict_NonGreyBandsNeedNoWait
--- PASS: TestResolveVerdict_NonGreyBandsNeedNoWait (0.00s)
=== RUN   TestResolveVerdict_InvalidVerdictErrors
--- PASS: TestResolveVerdict_InvalidVerdictErrors (0.00s)
=== RUN   TestFullChain_FixedInput_RunA
--- PASS: TestFullChain_FixedInput_RunA (0.00s)
=== RUN   TestFullChain_FixedInput_RunB
--- PASS: TestFullChain_FixedInput_RunB (0.00s)
PASS
ok      github.com/danielx2d4144/advent-of-workflow/challenge-03    0.015s
```

This confirms both endings on the fixed input: Run A 50 / grey /
naughty / operator / giftBudget 0, Run B 50 / grey / nice / timeout /
giftBudget 100. These are unit tests of the pure functions only —
they do not prove a live Dapr run works, and they do not prove the
event-vs-timer race actually happens in Dapr (that is visible only
in the Event History — see below).

## Live-run status — NOT ATTEMPTED YET

Same position as Challenges 01–02 (13 Dec 2026):

- Go: **installed** — Go 1.24.0 at `~/workspace/go-1.24`
  (toolchain auto-upgraded to go1.26.10, same as Challenges 01–02).
  `go mod tidy` + `go vet ./...` + `go test -v ./...` +
  `go build ./...` all ran green (see Test results).
- Docker / Podman: **not installed**. `dapr init` needs one of them running.
- Dapr CLI: **not installed**.
- Memory: 7.8 GB total, only ~137–143 MB free at the Challenge 01
  check. Running Docker + a Dapr sidecar + the Dev Dashboard in this
  VM is unproven and may not fit.
- The Challenge 03 issue text was fetched live from the public repo
  via the GitHub API (issue #10, created 2026-12-05). Nothing was
  registered, forked, pushed, or submitted.

**No live Dapr run, screenshots, or workflow output exist yet — none is
faked here.** Docker/Dapr were deliberately not attempted in this step
(tests only, per the task). Next step:
1. Try installing Docker + Dapr CLI 1.19+ in this VM and `dapr init` /
   `dapr run`. If the VM cannot run Docker (memory), do the live run on
   Daniel's laptop instead — the code is identical, and the screenshots
   are taken where the dashboard runs (localhost:9090).
2. Only after real Dapr runs show the `verdict` event arriving in Run
   A's Event History and the timer firing in Run B's may this be
   submitted.

## Screenshots needed for submission

**Two screenshots, one per run** — this challenge is
dashboard-provable and the issue requires both. Screenshot the **Event
History** in the Dapr Dev Dashboard on your own machine at
http://localhost:9090: open the Workflows page, click the instance ID,
scroll down to the Event History table:

- Run A, instance `nice-list-C-104-A`: the history must show the
  `verdict` event arriving (how the wait ended).
- Run B, instance `nice-list-C-104-B`: the history must show the
  timer firing (how the wait ended).

A partial screenshot is accepted if a history does not fit on one
screen, as long as it shows how the wait ended. Workflow/activity
names in them must match the source: `NiceListWorkflow`,
`ScoreConduct`, event `verdict`.

## Submission — draft text (do NOT submit yet)

Nothing has been registered, forked, pushed, or submitted. Daniel must do
these himself (they need his sign-in):

- [ ] Register at https://www.diagrid.io/advent-of-workflow with his email
      + GitHub handle `danielx2d4144` (if not already done for Challenges 01–02).
- [ ] Fork `diagrid-labs/advent-of-workflow` to `danielx2d4144/advent-of-workflow`
      (public until results, 13 Jan 2027) and put this `challenge-03/`
      folder in it.
- [ ] Open ONE submission issue in
      `diagrid-labs/advent-of-workflow-leaderboard`
      (https://github.com/diagrid-labs/advent-of-workflow-leaderboard/issues/new/choose),
      never a PR. Draft contents:

> **Challenge number:** 03 — The Nice List Terminal
>
> **Link to my work:** `https://github.com/danielx2d4144/advent-of-workflow/tree/main/challenge-03`
> (directory link, not just the repo root — update the branch/path if different)
>
> **Workflow output — run A (operator's verdict):**
> ```
> <paste the full printed output for instance nice-list-C-104-A — it must
>  include score: 50, band: grey, verdict: naughty,
>  decidedBy: operator and giftBudget: 0>
> ```
>
> **Workflow output — run B (timer fired, default verdict):**
> ```
> <paste the full printed output for instance nice-list-C-104-B — it must
>  include score: 50, band: grey, verdict: nice,
>  decidedBy: timeout and giftBudget: 100>
> ```
>
> **Screenshots:** Event History tables from the Dapr Dev Dashboard
> (Workflows → instance `nice-list-C-104-A`, showing the `verdict`
> event arriving; and instance `nice-list-C-104-B`, showing the timer
> firing).
>
> **Numbers to report:** `giftBudget: 0` (run A), `giftBudget: 100` (run B)

- [ ] Wait for a pass/fail label (~1 day). If fail, fix and comment on the
      SAME issue — one resubmission allowed, before 3 Jan 2027 23:59 CET.
- [ ] Repeat for challenges 04–12 (tracker: `../README.md`).

## API notes (verified against the installed SDK, and compiled by `go test` on 13 Dec 2026)

- Dapr Go SDK v1.19 docs + `pkg.go.dev/github.com/dapr/durabletask-go/workflow`
  confirm: `dapr.NewWorkflowClient()`, `workflow.NewRegistry()`,
  `r.AddWorkflow` / `r.AddActivity`, `client.StartWorker(ctx, r)`,
  `client.ScheduleWorkflow(ctx, name, workflow.WithInstanceID(...), workflow.WithInput(...))`,
  `client.WaitForWorkflowCompletion(ctx, id, workflow.WithFetchPayloads(true))`,
  `ctx.CallActivity(fn, workflow.WithActivityInput(...)).Await(&out)`,
  `ctx.WaitForExternalEvent("verdict", -1)` (negative timeout = wait
  indefinitely), `ctx.CreateTimer(delay)` (durable timer),
  `ctx.Select(tasks...)` (returns the index of the first task to
  complete; lowest index wins a tie), and `client.RaiseEvent(ctx, id,
  eventName, workflow.WithEventPayload(...))` to raise the event.
- `go-sdk v1.16.0` is the Dapr 1.19-era SDK (durabletask-go v0.15.1).
  Same versions as Challenges 01–02; `go.sum` is identical.
