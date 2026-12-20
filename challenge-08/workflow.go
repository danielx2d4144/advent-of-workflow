package main

import (
	"time"

	"github.com/dapr/durabletask-go/workflow"
)

// StageWorkflow is the Challenge 08 child workflow: one launch
// stage. It does no real work — it returns its stage name and
// `complete`, exactly as the issue specifies. It is a full
// workflow instance of its own, with its own instance ID and its
// own history; stages run as activities do not pass.
func StageWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var input StageInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}
	return completeStage(input.Stage), nil
}

// LaunchWorkflow is the Challenge 08 parent workflow: child
// workflows + durable timers + external event.
//
//	child workflow: stage 1
//	  -> durable timer (holdSeconds)
//	  -> child workflow: stage 2
//	  -> durable timer (holdSeconds)
//	  -> child workflow: stage 3
//	  -> wait for `go-no-go` external event
//	     go    -> child workflow: ignite -> launched
//	     no-go -> scrubbed (no ignite)
//
// The stages run strictly one after another: each child workflow
// is awaited before the hold timer is created, and the timer is
// awaited before the next stage starts. The hold is
// ctx.CreateTimer — a durable timer recorded in the history, not
// a sleep — so pausing (suspending) the instance during a hold
// holds the countdown, and resuming lets it carry on. There is
// no timer after the last stage: the parent goes straight to
// waiting for the decision.
//
// The decision wait is ctx.WaitForExternalEvent("go-no-go", -1):
// wait indefinitely, no timeout smuggled in. The operator sends
// the decision through the API's raise-event endpoint.
//
// Child instance IDs are "<parent instance ID>-<stage>":
// deterministic on replay (the parent ID never changes), and
// unique per launch — a rerun gets a new parent ID, so its stage
// children never collide with the original run's children.
func LaunchWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var input LaunchInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}
	if err := validateLaunchInput(input); err != nil {
		return nil, err
	}

	completed := make([]StageResult, 0, len(input.Stages)+1)
	for i, stage := range input.Stages {
		if i > 0 {
			// The hold between stages: a durable timer.
			if err := ctx.CreateTimer(time.Duration(input.HoldSeconds) * time.Second).Await(nil); err != nil {
				return nil, err
			}
		}
		result, err := runStage(ctx, input.MissionID, stage)
		if err != nil {
			return nil, err
		}
		completed = append(completed, result)
	}

	// Wait for the flight director's decision.
	var event GoNoGoEvent
	if err := ctx.WaitForExternalEvent(GoNoGoEventName, -1).Await(&event); err != nil {
		return nil, err
	}
	if err := validateDecision(event.Decision); err != nil {
		return nil, err
	}
	if event.Decision == DecisionNoGo {
		return buildLaunchResult(input.MissionID, StatusScrubbed, event.Decision, completed), nil
	}

	ignite, err := runStage(ctx, input.MissionID, IgniteStage)
	if err != nil {
		return nil, err
	}
	completed = append(completed, ignite)
	return buildLaunchResult(input.MissionID, StatusLaunched, event.Decision, completed), nil
}

// runStage runs one stage as a child workflow and returns what
// the child returned. Every stage, `ignite` included, goes
// through here — there is no other way a stage runs.
func runStage(ctx *workflow.WorkflowContext, missionID, stage string) (StageResult, error) {
	var result StageResult
	err := ctx.CallChildWorkflow(StageWorkflow,
		workflow.WithChildWorkflowInput(StageInput{MissionID: missionID, Stage: stage}),
		workflow.WithChildWorkflowInstanceID(ctx.ID()+"-"+stage)).Await(&result)
	return result, err
}
