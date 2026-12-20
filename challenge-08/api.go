package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/dapr/durabletask-go/workflow"
)

// workflowClient is the slice of the SDK workflow client the API
// uses. *workflow.Client (from dapr.NewWorkflowClient) satisfies
// it; the unit tests substitute a fake, so the handlers are
// testable without Dapr.
type workflowClient interface {
	ScheduleWorkflow(ctx context.Context, workflow string, opts ...workflow.NewWorkflowOptions) (string, error)
	FetchWorkflowMetadata(ctx context.Context, id string, opts ...workflow.FetchWorkflowMetadataOptions) (*workflow.WorkflowMetadata, error)
	SuspendWorkflow(ctx context.Context, id, reason string, opts ...workflow.SuspendOptions) error
	ResumeWorkflow(ctx context.Context, id, reason string, opts ...workflow.ResumeOptions) error
	TerminateWorkflow(ctx context.Context, id string, opts ...workflow.TerminateOptions) error
	RaiseEvent(ctx context.Context, id, eventName string, opts ...workflow.RaiseEventOptions) error
	PurgeWorkflowState(ctx context.Context, id string, opts ...workflow.PurgeOptions) error
	RerunWorkflowFromEvent(ctx context.Context, id string, eventID uint32, opts ...workflow.RerunOptions) (string, error)
}

// missionAPI is the HTTP API in front of the launch workflow:
// the async HTTP API pattern for start, and one management
// endpoint per operation for a single instance.
//
//	POST /missions                     start (returns immediately)
//	GET  /missions/{id}                status
//	POST /missions/{id}/pause          pause (suspend)
//	POST /missions/{id}/resume         resume
//	POST /missions/{id}/terminate      terminate
//	POST /missions/{id}/go-no-go       raise the go-no-go event
//	POST /missions/{id}/purge          purge
//	POST /missions/{id}/rerun          rerun from a chosen event
type missionAPI struct {
	client workflowClient
}

func newMissionAPI(client workflowClient) http.Handler {
	api := &missionAPI{client: client}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /missions", api.start)
	mux.HandleFunc("GET /missions/{id}", api.status)
	mux.HandleFunc("POST /missions/{id}/pause", api.pause)
	mux.HandleFunc("POST /missions/{id}/suspend", api.pause)
	mux.HandleFunc("POST /missions/{id}/resume", api.resume)
	mux.HandleFunc("POST /missions/{id}/terminate", api.terminate)
	mux.HandleFunc("POST /missions/{id}/go-no-go", api.goNoGo)
	mux.HandleFunc("POST /missions/{id}/purge", api.purge)
	mux.HandleFunc("POST /missions/{id}/rerun", api.rerun)
	return mux
}

// startRequest is the optional start body. With no body (or an
// empty one) the fixed challenge input is used and the instance
// ID is derived from the mission ID.
type startRequest struct {
	InstanceID string `json:"instanceId,omitempty"`
	LaunchInput
}

// start schedules the launch workflow and returns straight away
// with the instance ID and a status URL — the async HTTP API
// pattern. It does NOT wait for the launch to finish: there is
// no WaitForWorkflowCompletion (or any wait) on this path.
func (a *missionAPI) start(w http.ResponseWriter, r *http.Request) {
	input := challengeLaunch
	instanceID := ""
	if r.ContentLength != 0 {
		var req startRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		instanceID = req.InstanceID
		// Any field the caller set overrides the fixed input.
		if req.MissionID != "" {
			input.MissionID = req.MissionID
		}
		if len(req.Stages) > 0 {
			input.Stages = req.Stages
		}
		if req.HoldSeconds != 0 {
			input.HoldSeconds = req.HoldSeconds
		}
	}
	if err := validateLaunchInput(input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if instanceID == "" {
		instanceID = "mission-" + input.MissionID + "-run-1"
	}
	id, err := a.client.ScheduleWorkflow(r.Context(), "LaunchWorkflow",
		workflow.WithInstanceID(instanceID),
		workflow.WithInput(input))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	// 202 Accepted: the launch is running, check the status URL.
	writeJSON(w, http.StatusAccepted, map[string]any{
		"instanceId": id,
		"missionId":  input.MissionID,
		"statusUrl":  "/missions/" + id,
	})
}

// status returns the instance's runtime status, with its input
// and (once finished) its output payload.
func (a *missionAPI) status(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	metadata, err := a.client.FetchWorkflowMetadata(r.Context(), id,
		workflow.WithFetchPayloads(true))
	if err != nil {
		// A purged (or never-started) instance is a 404, not a
		// server fault.
		if strings.Contains(err.Error(), "no such instance") {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	body := map[string]any{
		"instanceId":    metadata.InstanceId,
		"name":          metadata.Name,
		"runtimeStatus": metadata.String(),
		"statusUrl":     "/missions/" + id,
	}
	if metadata.CreatedAt != nil {
		body["createdAt"] = metadata.CreatedAt.AsTime()
	}
	if metadata.LastUpdatedAt != nil {
		body["lastUpdatedAt"] = metadata.LastUpdatedAt.AsTime()
	}
	if metadata.Input != nil && metadata.Input.Value != "" {
		body["input"] = json.RawMessage(metadata.Input.Value)
	}
	if metadata.Output != nil && metadata.Output.Value != "" {
		body["output"] = json.RawMessage(metadata.Output.Value)
	}
	writeJSON(w, http.StatusOK, body)
}

// pause suspends the instance: it stops processing events (the
// hold timer included) until resumed.
func (a *missionAPI) pause(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := a.client.SuspendWorkflow(r.Context(), id, "paused by flight director"); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"instanceId": id, "action": "pause", "statusUrl": "/missions/" + id,
	})
}

// resume resumes a paused (suspended) instance.
func (a *missionAPI) resume(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := a.client.ResumeWorkflow(r.Context(), id, "resumed by flight director"); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"instanceId": id, "action": "resume", "statusUrl": "/missions/" + id,
	})
}

// terminate stops the instance for good.
func (a *missionAPI) terminate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := a.client.TerminateWorkflow(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"instanceId": id, "action": "terminate", "statusUrl": "/missions/" + id,
	})
}

// goNoGo raises the `go-no-go` external event with the
// operator's decision: { "decision": "go" } or
// { "decision": "no-go" }.
func (a *missionAPI) goNoGo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var event GoNoGoEvent
	if err := decodeJSON(r, &event); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := validateDecision(event.Decision); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := a.client.RaiseEvent(r.Context(), id, GoNoGoEventName,
		workflow.WithEventPayload(event)); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"instanceId": id, "action": "go-no-go", "decision": event.Decision,
		"statusUrl": "/missions/" + id,
	})
}

// purge deletes the instance's state (child workflows included).
// After a purge the instance is gone from the Dev Dashboard, so
// screenshots/evidence are taken before this is called.
func (a *missionAPI) purge(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := a.client.PurgeWorkflowState(r.Context(), id,
		workflow.WithRecursivePurge(true)); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"instanceId": id, "action": "purge",
	})
}

// rerunRequest is the rerun body: the event to rerun from, and
// optionally the new instance ID (and the new child instance ID
// when rerunning from a created-child-workflow event).
type rerunRequest struct {
	EventID            *uint32 `json:"eventId"`
	NewInstanceID      string  `json:"newInstanceId,omitempty"`
	NewChildInstanceID string  `json:"newChildInstanceId,omitempty"`
}

// rerun starts a finished instance again from a chosen event in
// its history. Rerun is not in Dapr's workflow HTTP API, so this
// endpoint calls it through the SDK workflow client
// (RerunWorkflowFromEvent), exactly as the issue directs. Only
// a scheduled activity, a created timer or a created child
// workflow can be a rerun point — any other event ID is
// rejected by the runtime as not found, and the instance has to
// have finished first. The endpoint returns immediately with
// the new instance ID and its status URL.
func (a *missionAPI) rerun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req rerunRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.EventID == nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("eventId is required"))
		return
	}
	opts := []workflow.RerunOptions{}
	if req.NewInstanceID != "" {
		opts = append(opts, workflow.WithRerunNewInstanceID(req.NewInstanceID))
	}
	if req.NewChildInstanceID != "" {
		opts = append(opts, workflow.WithRerunNewChildInstanceID(req.NewChildInstanceID))
	}
	newID, err := a.client.RerunWorkflowFromEvent(r.Context(), id, *req.EventID, opts...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"instanceId":   newID,
		"rerunFrom":    id,
		"rerunEventId": *req.EventID,
		"statusUrl":    "/missions/" + newID,
	})
}

func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"error": err.Error()})
}
