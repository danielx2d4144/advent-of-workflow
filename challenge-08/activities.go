// Package main implements Advent of Workflow Challenge 08:
// "Mission Control" — async HTTP API + workflow management API,
// combined with child workflows, durable timers and an external
// event.
//
// A parent workflow runs each launch stage as a child workflow,
// one after another, with a durable timer (the hold) between
// stages. After the last stage it waits for the `go-no-go`
// external event: on `go` it runs a final `ignite` child workflow
// and finishes `launched`; on `no-go` it finishes `scrubbed`
// without igniting. In front of the workflow sits an HTTP API
// (api.go) that starts a launch without waiting for it and exposes
// every management operation for one instance: status, pause
// (suspend), resume, terminate, raise the `go-no-go` event,
// purge and rerun.
//
// The stage child workflows do no real work: each returns its
// stage name and `complete`. Nothing calls a database or another
// service.
package main

import "fmt"

// LaunchInput is the fixed challenge input (issue #15).
type LaunchInput struct {
	MissionID   string   `json:"missionId"`
	Stages      []string `json:"stages"`
	HoldSeconds int      `json:"holdSeconds"`
}

// StageInput is what the parent hands one stage child workflow.
type StageInput struct {
	MissionID string `json:"missionId"`
	Stage     string `json:"stage"`
}

// StageResult is what a stage child workflow returns:
// { "stage", "status": "complete" }.
type StageResult struct {
	Stage  string `json:"stage"`
	Status string `json:"status"`
}

// GoNoGoEvent is the payload of the `go-no-go` external event.
type GoNoGoEvent struct {
	Decision string `json:"decision"`
}

// LaunchResult is the parent workflow's output. StagesCompleted
// counts the stage child workflows that completed, `ignite`
// included — it is counted from the stage results the children
// returned, never hard-coded.
type LaunchResult struct {
	MissionID       string        `json:"missionId"`
	Status          string        `json:"status"`
	Decision        string        `json:"decision"`
	Stages          []StageResult `json:"stages"`
	StagesCompleted int           `json:"stagesCompleted"`
}

// The two decisions and the two final states, named once.
const (
	DecisionGo      = "go"
	DecisionNoGo    = "no-go"
	StatusLaunched  = "launched"
	StatusScrubbed  = "scrubbed"
	StageComplete   = "complete"
	IgniteStage     = "ignite"
	GoNoGoEventName = "go-no-go"
)

// validateLaunchInput checks a launch input before it is
// scheduled (and again inside the workflow, so a bad input can
// never run): a mission ID, at least one stage, no empty stage
// names, and a non-negative hold.
func validateLaunchInput(input LaunchInput) error {
	if input.MissionID == "" {
		return fmt.Errorf("missionId is required")
	}
	if len(input.Stages) == 0 {
		return fmt.Errorf("stages must not be empty")
	}
	for _, stage := range input.Stages {
		if stage == "" {
			return fmt.Errorf("stage names must not be empty")
		}
	}
	if input.HoldSeconds < 0 {
		return fmt.Errorf("holdSeconds %d is negative", input.HoldSeconds)
	}
	return nil
}

// completeStage is the pure logic of a stage child workflow: the
// stage does no real work, it returns its name and `complete`.
func completeStage(stage string) StageResult {
	return StageResult{Stage: stage, Status: StageComplete}
}

// validateDecision checks a `go-no-go` payload: the decision is
// exactly `go` or `no-go`.
func validateDecision(decision string) error {
	if decision != DecisionGo && decision != DecisionNoGo {
		return fmt.Errorf("decision %q is not %q or %q", decision, DecisionGo, DecisionNoGo)
	}
	return nil
}

// buildLaunchResult assembles the parent output from the stage
// results the child workflows actually returned.
// stagesCompleted is len(stages) — the count of completed stage
// child workflows, `ignite` included when it ran.
func buildLaunchResult(missionID, status, decision string, stages []StageResult) LaunchResult {
	if stages == nil {
		stages = []StageResult{}
	}
	return LaunchResult{
		MissionID:       missionID,
		Status:          status,
		Decision:        decision,
		Stages:          stages,
		StagesCompleted: len(stages),
	}
}

// runLaunch is the pure shape of the whole launch, with the
// durable timers and the external-event wait taken out: run the
// stages in order, then ignite only on `go`. The workflow
// (workflow.go) runs the same sequence for real — stages as
// child workflows, a durable timer between them, and the
// decision arriving as the `go-no-go` external event. The unit
// tests drive this function for the go / no-go outcomes.
func runLaunch(input LaunchInput, decision string) (LaunchResult, error) {
	if err := validateLaunchInput(input); err != nil {
		return LaunchResult{}, err
	}
	if err := validateDecision(decision); err != nil {
		return LaunchResult{}, err
	}
	completed := make([]StageResult, 0, len(input.Stages)+1)
	for _, stage := range input.Stages {
		completed = append(completed, completeStage(stage))
	}
	if decision == DecisionNoGo {
		return buildLaunchResult(input.MissionID, StatusScrubbed, decision, completed), nil
	}
	completed = append(completed, completeStage(IgniteStage))
	return buildLaunchResult(input.MissionID, StatusLaunched, decision, completed), nil
}
