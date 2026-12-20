package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dapr/durabletask-go/api"
	"github.com/dapr/durabletask-go/workflow"
)

// fakeWorkflowClient records every management call the API
// makes, so the handlers are testable without Dapr. Note what
// is NOT here: no WaitForWorkflowCompletion — the start handler
// cannot wait for the launch even if it wanted to.
type fakeWorkflowClient struct {
	scheduledName string
	scheduleCalls int
	fetchedID     string
	suspendedID   string
	resumedID     string
	terminatedID  string
	raisedID      string
	raisedEvent   string
	purgedID      string
	rerunID       string
	rerunEventID  uint32
	fetchErr      error
}

func (f *fakeWorkflowClient) ScheduleWorkflow(_ context.Context, name string, _ ...workflow.NewWorkflowOptions) (string, error) {
	f.scheduledName = name
	f.scheduleCalls++
	return "mission-XMAS-26-run-1", nil
}

func (f *fakeWorkflowClient) FetchWorkflowMetadata(_ context.Context, id string, _ ...workflow.FetchWorkflowMetadataOptions) (*workflow.WorkflowMetadata, error) {
	f.fetchedID = id
	if f.fetchErr != nil {
		return nil, f.fetchErr
	}
	return &workflow.WorkflowMetadata{
		InstanceId:    id,
		Name:          "LaunchWorkflow",
		RuntimeStatus: api.RUNTIME_STATUS_RUNNING,
	}, nil
}

func (f *fakeWorkflowClient) SuspendWorkflow(_ context.Context, id, _ string, _ ...workflow.SuspendOptions) error {
	f.suspendedID = id
	return nil
}

func (f *fakeWorkflowClient) ResumeWorkflow(_ context.Context, id, _ string, _ ...workflow.ResumeOptions) error {
	f.resumedID = id
	return nil
}

func (f *fakeWorkflowClient) TerminateWorkflow(_ context.Context, id string, _ ...workflow.TerminateOptions) error {
	f.terminatedID = id
	return nil
}

func (f *fakeWorkflowClient) RaiseEvent(_ context.Context, id, eventName string, _ ...workflow.RaiseEventOptions) error {
	f.raisedID = id
	f.raisedEvent = eventName
	return nil
}

func (f *fakeWorkflowClient) PurgeWorkflowState(_ context.Context, id string, _ ...workflow.PurgeOptions) error {
	f.purgedID = id
	return nil
}

func (f *fakeWorkflowClient) RerunWorkflowFromEvent(_ context.Context, id string, eventID uint32, _ ...workflow.RerunOptions) (string, error) {
	f.rerunID = id
	f.rerunEventID = eventID
	return "mission-XMAS-26-rerun-1", nil
}

func doRequest(t *testing.T, handler http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.ContentLength = int64(len(body))
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var decoded map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("%s %s: response is not JSON: %q", method, path, rec.Body.String())
	}
	return rec.Code, decoded
}

func TestAPIStart_ReturnsImmediatelyWithStatusURL(t *testing.T) {
	fake := &fakeWorkflowClient{}
	code, body := doRequest(t, newMissionAPI(fake), "POST", "/missions", "")
	if code != http.StatusAccepted {
		t.Fatalf("start status = %d, want 202; body %v", code, body)
	}
	if body["instanceId"] != "mission-XMAS-26-run-1" {
		t.Fatalf("instanceId = %v", body["instanceId"])
	}
	if body["statusUrl"] != "/missions/mission-XMAS-26-run-1" {
		t.Fatalf("statusUrl = %v", body["statusUrl"])
	}
	if fake.scheduleCalls != 1 || fake.scheduledName != "LaunchWorkflow" {
		t.Fatalf("scheduled %q x%d, want LaunchWorkflow x1", fake.scheduledName, fake.scheduleCalls)
	}
}

func TestAPIStart_RejectsInvalidInput(t *testing.T) {
	fake := &fakeWorkflowClient{}
	handler := newMissionAPI(fake)
	// Negative hold and malformed JSON are both 400, and
	// nothing is scheduled for either.
	if code, _ := doRequest(t, handler, "POST", "/missions", `{"holdSeconds":-5}`); code != http.StatusBadRequest {
		t.Fatalf("negative hold status = %d, want 400", code)
	}
	if code, _ := doRequest(t, handler, "POST", "/missions", `{not json`); code != http.StatusBadRequest {
		t.Fatalf("malformed JSON status = %d, want 400", code)
	}
	if fake.scheduleCalls != 0 {
		t.Fatalf("scheduled %d launches for invalid input, want 0", fake.scheduleCalls)
	}
}

func TestAPIStatus(t *testing.T) {
	fake := &fakeWorkflowClient{}
	code, body := doRequest(t, newMissionAPI(fake), "GET", "/missions/mission-XMAS-26-run-1", "")
	if code != http.StatusOK {
		t.Fatalf("status code = %d, want 200", code)
	}
	if body["runtimeStatus"] != "RUNNING" || body["name"] != "LaunchWorkflow" {
		t.Fatalf("status body = %v", body)
	}
	if fake.fetchedID != "mission-XMAS-26-run-1" {
		t.Fatalf("fetched %q", fake.fetchedID)
	}
}

func TestAPIManagementEndpoints(t *testing.T) {
	fake := &fakeWorkflowClient{}
	handler := newMissionAPI(fake)
	id := "mission-XMAS-26-run-1"
	for _, action := range []string{"pause", "resume", "terminate", "purge"} {
		code, body := doRequest(t, handler, "POST", "/missions/"+id+"/"+action, "")
		if code != http.StatusOK || body["action"] != action {
			t.Fatalf("%s: code %d body %v", action, code, body)
		}
	}
	if fake.suspendedID != id || fake.resumedID != id ||
		fake.terminatedID != id || fake.purgedID != id {
		t.Fatalf("management calls not recorded: %+v", fake)
	}
}

func TestAPIGoNoGo(t *testing.T) {
	fake := &fakeWorkflowClient{}
	handler := newMissionAPI(fake)
	code, body := doRequest(t, handler, "POST",
		"/missions/mission-XMAS-26-run-1/go-no-go", `{"decision":"go"}`)
	if code != http.StatusOK || body["decision"] != "go" {
		t.Fatalf("go-no-go: code %d body %v", code, body)
	}
	if fake.raisedID != "mission-XMAS-26-run-1" || fake.raisedEvent != "go-no-go" {
		t.Fatalf("raised %q on %q", fake.raisedEvent, fake.raisedID)
	}
	// A decision that is neither go nor no-go never reaches
	// the workflow.
	fake.raisedEvent = ""
	if code, _ := doRequest(t, handler, "POST",
		"/missions/mission-XMAS-26-run-1/go-no-go", `{"decision":"maybe"}`); code != http.StatusBadRequest {
		t.Fatalf("bad decision status = %d, want 400", code)
	}
	if fake.raisedEvent != "" {
		t.Fatal("bad decision was raised on the workflow")
	}
}

func TestAPIRerun(t *testing.T) {
	fake := &fakeWorkflowClient{}
	handler := newMissionAPI(fake)
	code, body := doRequest(t, handler, "POST",
		"/missions/mission-XMAS-26-run-1/rerun",
		`{"eventId":5,"newInstanceId":"mission-XMAS-26-rerun-1"}`)
	if code != http.StatusAccepted {
		t.Fatalf("rerun status = %d, want 202; body %v", code, body)
	}
	if body["instanceId"] != "mission-XMAS-26-rerun-1" ||
		body["statusUrl"] != "/missions/mission-XMAS-26-rerun-1" {
		t.Fatalf("rerun body = %v", body)
	}
	if fake.rerunID != "mission-XMAS-26-run-1" || fake.rerunEventID != 5 {
		t.Fatalf("rerun called with %q event %d", fake.rerunID, fake.rerunEventID)
	}
}

func TestAPIRerun_EventZeroAcceptedMissingRejected(t *testing.T) {
	fake := &fakeWorkflowClient{}
	handler := newMissionAPI(fake)
	// eventId 0 is a real rerun point (the first child
	// workflow), so it must not be treated as "missing".
	if code, _ := doRequest(t, handler, "POST",
		"/missions/mission-XMAS-26-run-1/rerun", `{"eventId":0}`); code != http.StatusAccepted {
		t.Fatalf("rerun eventId 0 status = %d, want 202", code)
	}
	if code, _ := doRequest(t, handler, "POST",
		"/missions/mission-XMAS-26-run-1/rerun", `{}`); code != http.StatusBadRequest {
		t.Fatalf("rerun without eventId status = %d, want 400", code)
	}
}

func TestAPIStatus_NotFoundAfterPurge(t *testing.T) {
	fake := &fakeWorkflowClient{fetchErr: errors.New("no such instance exists")}
	code, _ := doRequest(t, newMissionAPI(fake), "GET", "/missions/mission-XMAS-26-run-1", "")
	if code != http.StatusNotFound {
		t.Fatalf("purged instance status = %d, want 404", code)
	}
}
