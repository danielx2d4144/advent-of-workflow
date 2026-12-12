package main

import (
	"github.com/dapr/durabletask-go/workflow"
)

// LetterWorkflow is the Challenge 01 orchestrator: task chaining.
//
// It calls exactly three activities, in order, each handed what the
// previous one produced:
//
//	extract-wishes -> check-nice-list -> assign-gift
//
// The orchestrator is deterministic: it does no I/O, reads no clock
// and makes no random choices — it only schedules activities and
// awaits their results. That is what lets Dapr replay it safely.
func LetterWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var letter Letter
	if err := ctx.GetInput(&letter); err != nil {
		return nil, err
	}

	// Step 1: extract the wish codes from the letter.
	var wishes Wishes
	if err := ctx.CallActivity(ExtractWishes, workflow.WithActivityInput(letter)).Await(&wishes); err != nil {
		return nil, err
	}

	// Step 2: score the child, carrying the wishes forward.
	// Input is the output of step 1 — the wishes are NOT re-extracted here.
	var scored Scored
	if err := ctx.CallActivity(CheckNiceList, workflow.WithActivityInput(wishes)).Await(&scored); err != nil {
		return nil, err
	}

	// Step 3: assign the gift from the wishes + score of step 2.
	var gift GiftAssignment
	if err := ctx.CallActivity(AssignGift, workflow.WithActivityInput(scored)).Await(&gift); err != nil {
		return nil, err
	}

	return gift, nil
}
