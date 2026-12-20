# Advent of Workflow — Challenge 08: Mission Control

**Status 15 Dec 2026: code written, all 16 unit tests PASS,
`go vet` clean, and the full live sequence run for real against
Dapr 1.19.1 (see "Live-run evidence"). Not pushed yet.** No
submission made. Dashboard screenshots were NOT obtained (see
"What remains") — the event-history evidence below was captured
before the purge instead, and nothing was faked.

- Challenge: https://github.com/diagrid-labs/advent-of-workflow — issue #15
  (fetched live from the public repo, 15 Dec 2026; drops 15 Dec 2026,
  submissions close 3 Jan 2027 23:59 CET)
- Pattern: async HTTP API + workflow management API, combined with
  child workflows, durable timers and an external event
- Fixed input: mission `XMAS-26`; stages
  `["fuel", "align-gyros", "warm-engines"]`; `holdSeconds` 30
- Expected outcome (worked out from the rules, not hard-coded):
  the launch ends **launched**, `stagesCompleted` **4** — the
  three stages plus `ignite`, which counts. On `no-go` it would
  end **scrubbed** with `stagesCompleted` 3 and no ignite.

## Hand-worked calculation (from the issue's input and rules)

| Step | Result | Why |
|---|---|---|
| child workflow `fuel` | `{stage: fuel, status: complete}` | stage 1 of 3 |
| durable timer | 30 s hold | between stages |
| child workflow `align-gyros` | complete | stage 2 of 3 |
| durable timer | 30 s hold | between stages |
| child workflow `warm-engines` | complete | stage 3 of 3 |
| wait `go-no-go` event | decision `go` | sent through the API |
| child workflow `ignite` | complete | only on `go` |
| finish | `launched`, `stagesCompleted` 4 | 3 stages + ignite, ignite included per the issue |

## Files

| File | What it is |
|---|---|
| `go.mod` | Module `github.com/danielx2d4144/advent-of-workflow/challenge-08`, `github.com/dapr/go-sdk v1.16.0` / `durabletask-go v0.15.1` (same as Challenges 01–07). `go mod tidy` done 15 Dec 2026; `go.sum` is identical to Challenge 07's. |
| `activities.go` | Types + pure logic: `validateLaunchInput`, `completeStage` (returns `{stage, status: "complete"}`), `validateDecision`, `buildLaunchResult` (`stagesCompleted` counted from the stage results the children returned), `runLaunch` (the pure go/no-go shape the tests drive). No activities are registered — stages are child workflows, not activities. |
| `workflow.go` | `LaunchWorkflow` (parent) and `StageWorkflow` (every stage child, `ignite` included). Stages run one after another as child workflows with a `ctx.CreateTimer(holdSeconds)` durable timer between them, then `ctx.WaitForExternalEvent("go-no-go", -1)`; `go` runs the `ignite` child and finishes `launched`, `no-go` finishes `scrubbed`. Child instance IDs are `<parent ID>-<stage>`, so a rerun's children never collide with the original's. |
| `api.go` | The HTTP API in front of the workflow (below). Start is the async pattern: schedule, return 202 with instance ID + status URL, never wait. Rerun goes through the SDK workflow client (`RerunWorkflowFromEvent`) because it is not in Dapr's workflow HTTP API. |
| `main.go` | Registers `LaunchWorkflow` + `StageWorkflow`, starts the worker, serves the API on `APP_PORT` (default 8080). |
| `activities_test.go` | Pure-logic tests: go path (`launched`, `stagesCompleted` 4), no-go path (`scrubbed`, 3, no ignite), stage result shape, counting, validation. No Dapr needed. |
| `api_test.go` | Handler tests against a fake workflow client: start returns 202 + status URL immediately (the fake has no wait method — the handler cannot wait), invalid input is 400 and schedules nothing, status/pause/resume/terminate/purge/go-no-go/rerun each call the client, rerun `eventId: 0` is accepted and a missing `eventId` is 400, a purged instance's status is 404. |

## The API

| Endpoint | What it does |
|---|---|
| `POST /missions` | Start. Optional body `{instanceId, missionId, stages, holdSeconds}`; empty body uses the fixed challenge input. Returns **202** `{instanceId, missionId, statusUrl}` straight away — it does not wait for the launch. |
| `GET /missions/{id}` | Status: runtime status, input, and output once finished. 404 once purged. |
| `POST /missions/{id}/pause` | Pause (suspend; `/suspend` is an alias). |
| `POST /missions/{id}/resume` | Resume a paused instance. |
| `POST /missions/{id}/terminate` | Terminate the instance. |
| `POST /missions/{id}/go-no-go` | Raise the `go-no-go` event, body `{"decision":"go"}` or `{"decision":"no-go"}` (anything else is 400). |
| `POST /missions/{id}/purge` | Purge the instance state, child workflows included. |
| `POST /missions/{id}/rerun` | Rerun a finished instance from a chosen event, body `{"eventId":N, "newInstanceId":..., "newChildInstanceId":...}`. Returns 202 with the new instance ID + status URL. Only a scheduled activity, a created timer or a created child workflow is a valid rerun point; any other event ID is rejected by the runtime, and the instance must have finished. |

Rerun in Go: the installed SDK **does** support it —
`workflow.Client.RerunWorkflowFromEvent(ctx, id, eventID, opts...)`
in durabletask-go v0.15.1 (`workflow/client.go`), with
`WithRerunNewInstanceID` / `WithRerunNewChildInstanceID` options
(`workflow/api.go`). The endpoint calls it through the SDK
workflow client, exactly as the issue directs.

## How to run

```bash
go test ./...        # 16 tests, no Dapr needed
go vet ./...

# With Dapr (app-id mission-control, actor state store component):
dapr run --app-id mission-control --app-port 8080 -- go run .
# then drive it with the calls in the next section
```

## Live-run evidence (15 Dec 2026)

Run for real in the Muse workspace, reusing the 14 Dec slim-Dapr
setup (Dapr CLI/runtime 1.19.1, no Docker, in-memory actor state
store, placement/scheduler pinned to 127.0.0.1). App-id
`mission-control`, API on port 18080. The exact ordered API
calls made — this is the sequence for the submission form's
"Anything the reviewer should know" field:

1. `POST /missions` `{"instanceId":"mission-XMAS-26-run-1","missionId":"XMAS-26","stages":["fuel","align-gyros","warm-engines"],"holdSeconds":30}` → **202** `{"instanceId":"mission-XMAS-26-run-1","missionId":"XMAS-26","statusUrl":"/missions/mission-XMAS-26-run-1"}` (returned immediately, launch still running)
2. `GET /missions/mission-XMAS-26-run-1` → 200, `runtimeStatus: RUNNING`
3. `POST /missions/mission-XMAS-26-run-1/pause` (during the first 30 s hold) → 200; status then `SUSPENDED`
4. `POST /missions/mission-XMAS-26-run-1/resume` → 200; status `RUNNING` again
5. waited for the stages/holds to finish (status checked while waiting), then `POST /missions/mission-XMAS-26-run-1/go-no-go` `{"decision":"go"}` → 200
6. `GET /missions/mission-XMAS-26-run-1` → `COMPLETED`, output below. Event history captured at this point, before any purge.
7. `POST /missions/mission-XMAS-26-run-1/rerun` `{"eventId":6,"newInstanceId":"mission-XMAS-26-rerun-1","newChildInstanceId":"mission-XMAS-26-rerun-1-ignite"}` → **202** (event 6 is the `ignite` ChildWorkflowCreated event; child-created events were fuel 0, align-gyros 2, warm-engines 4, ignite 6)
8. `GET /missions/mission-XMAS-26-rerun-1` → `COMPLETED`, same output. Rerun event history captured before purge.
9. Terminate proof on a separate throwaway instance (terminating the main launch would end it): `POST /missions` `{"instanceId":"mission-XMAS-26-terminate-check",...}` → 202, `POST /missions/mission-XMAS-26-terminate-check/terminate` → 200, status `TERMINATED`.
10. `POST /missions/mission-XMAS-26-run-1/purge` → 200, `POST /missions/mission-XMAS-26-rerun-1/purge` → 200, `POST /missions/mission-XMAS-26-terminate-check/purge` → 200. Afterwards `GET /missions/mission-XMAS-26-run-1` → **404** `no such instance exists`, and `dapr workflow list` shows no workflows for `mission-control`.

Original output (and the rerun's — identical):

```json
{"missionId":"XMAS-26","status":"launched","decision":"go","stages":[{"stage":"fuel","status":"complete"},{"stage":"align-gyros","status":"complete"},{"stage":"warm-engines","status":"complete"},{"stage":"ignite","status":"complete"}],"stagesCompleted":4}
```

Event history (original and rerun, 28 events each): ExecutionStarted
`LaunchWorkflow` → ChildWorkflowCreated/Completed `StageWorkflow`
(fuel, eventId 0) → TimerCreated (eventId 1, 30 s hold) →
ExecutionSuspended → ExecutionResumed → TimerFired →
ChildWorkflowCreated/Completed (align-gyros, eventId 2) →
TimerCreated (eventId 3) → TimerFired → ChildWorkflowCreated/
Completed (warm-engines, eventId 4) → EventRaised `go-no-go`
payload `{"decision":"go"}` → ChildWorkflowCreated/Completed
(ignite, eventId 6; the rerun's carries
`rerunParent=mission-XMAS-26-run-1`) → ExecutionCompleted.
Workflow names in the history (`LaunchWorkflow`, `StageWorkflow`)
match the registrations in `main.go`.

Evidence files (captured before the purge, in
`~/workspace/proactivity/dapr-live-run/logs/challenge-08/`):
`api-sequence.log` (every call, timestamped, with responses),
`01-start.json` … `19-status-after-purge.json` (per-call
responses), `workflow-history-wide-original.txt` /
`workflow-history-json-original.json`,
`workflow-history-wide-rerun.txt` /
`workflow-history-json-rerun.json`,
`workflow-history-wide-original-ignite-child.txt`,
`workflow-list-before-purge.txt`,
`workflow-list-before-purge-with-rerun.txt`,
`workflow-list-after-purge.txt`, `dapr-workflow-api-*.json`,
plus `run.log` / `app.log` / `sidecar.log`. Driver:
`~/workspace/proactivity/dapr-live-run/run-live-challenge-08.sh`
+ `challenge-08-driver.py`. All Dapr processes were killed after
the run (verified).

## What remains

1. **Push approval** — nothing is pushed; this directory is
   local only, like Challenge 07 before it.
2. **Dashboard screenshots** — the issue requires two Dev
   Dashboard Event History screenshots (original + rerun) taken
   before the purge. This run used the in-memory state store,
   which a separate dashboard process cannot read (same
   limitation as Challenges 01–07), and the instances have been
   purged, so the screenshots cannot come from this run. Before
   submitting, either rerun the same sequence with a
   dashboard-readable state store and screenshot both histories
   before purging, or confirm the leaderboard accepts the
   `dapr workflow history` evidence instead.
3. **Leaderboard submission** — one submission issue with the
   repo link, the two screenshots, the pasted output above
   (`stagesCompleted` 4, `launched`), and the ordered call
   sequence in the notes field. Submissions close
   3 Jan 2027 23:59 CET.
