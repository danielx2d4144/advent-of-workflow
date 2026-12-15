package main

import (
	"time"

	"github.com/dapr/durabletask-go/workflow"
)

// reservationRetryPolicy is the retry policy for every
// reservation activity, declared where the workflow schedules
// the activity — exactly where the issue requires it. It allows
// 5 attempts, with a 1 s first retry interval, a backoff
// coefficient of 2, and a 10 s maximum interval. The retry
// timeout bounds the whole retry run.
//
// Retries belong to the runtime: no retry loop is written in
// the activity or around the activity call in the workflow.
// A failure that goes away on a retry is not a reason to undo
// anything — compensation starts only when a CallActivity
// returns an error, which the runtime does only after the
// policy gives up. Compensating on the first failure does not
// pass, and this workflow never does.
var reservationRetryPolicy = &workflow.RetryPolicy{
	MaxAttempts:          5,
	InitialRetryInterval: 1 * time.Second,
	BackoffCoefficient:   2.0,
	MaxRetryInterval:     10 * time.Second,
	RetryTimeout:         60 * time.Second,
}

// releaseActivityFor returns the Dapr activity that undoes a
// completed reservation step, so the workflow can call the
// release activities in reverse order of completion.
func releaseActivityFor(step string) any {
	switch step {
	case "reserve-stock":
		return ReleaseStock
	case "reserve-wrapping-line":
		return ReleaseWrappingLine
	case "reserve-sleigh-bay":
		return ReleaseSleighBay
	default:
		return nil
	}
}

// SleighBayWorkflow is the Challenge 07 orchestrator: task
// chaining + activity retry policies + compensation (the saga
// pattern).
//
//	reserve-stock (retry policy)
//	  -> reserve-wrapping-line (retry policy)
//	  -> reserve-sleigh-bay (retry policy)
//	  -> assign-pilot (retry policy)
//	     succeeds -> booked result
//	     retries exhausted -> compensate: release each completed
//	       step, in reverse order of completion -> compensated
//	       result
//
// The four reservations run strictly in sequence: each step is
// awaited before the next is scheduled. The workflow keeps the
// list of steps that completed, so compensation covers only
// those steps — never a step that never completed — and runs
// them last one first, each as its own activity. The workflow
// then finishes in an explicit compensated state with a result
// naming the failed step, the completed steps and the
// compensations in the order they ran. It does not just fail.
func SleighBayWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var input BookingInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}
	booking := reservationInput(input)

	// The steps that completed, in the order they ran.
	completed := make([]string, 0, len(reservationSteps))

	// Step 1: reserve-stock, with the retry policy.
	var stock ReservationResult
	if err := ctx.CallActivity(ReserveStock,
		workflow.WithActivityInput(booking),
		workflow.WithActivityRetryPolicy(reservationRetryPolicy)).Await(&stock); err != nil {
		return compensate(ctx, input.BookingID, "reserve-stock", completed)
	}
	completed = append(completed, stock.Step)

	// Step 2: reserve-wrapping-line, with the retry policy.
	var wrapping ReservationResult
	if err := ctx.CallActivity(ReserveWrappingLine,
		workflow.WithActivityInput(booking),
		workflow.WithActivityRetryPolicy(reservationRetryPolicy)).Await(&wrapping); err != nil {
		return compensate(ctx, input.BookingID, "reserve-wrapping-line", completed)
	}
	completed = append(completed, wrapping.Step)

	// Step 3: reserve-sleigh-bay, with the retry policy.
	var bay ReservationResult
	if err := ctx.CallActivity(ReserveSleighBay,
		workflow.WithActivityInput(booking),
		workflow.WithActivityRetryPolicy(reservationRetryPolicy)).Await(&bay); err != nil {
		return compensate(ctx, input.BookingID, "reserve-sleigh-bay", completed)
	}
	completed = append(completed, bay.Step)

	// Step 4: assign-pilot, with the retry policy. For this
	// input the pilot is unavailable, so the activity throws on
	// every attempt and the runtime retries until the policy
	// gives up. Only then does this call return an error, and
	// only then does the workflow compensate.
	var pilot ReservationResult
	if err := ctx.CallActivity(AssignPilot,
		workflow.WithActivityInput(AssignPilotInput{
			ReservationInput: booking,
			PilotAvailable:   input.PilotAvailable,
		}),
		workflow.WithActivityRetryPolicy(reservationRetryPolicy)).Await(&pilot); err != nil {
		return compensate(ctx, input.BookingID, "assign-pilot", completed)
	}
	completed = append(completed, pilot.Step)

	// All four reservations succeeded: the booking is booked,
	// nothing is compensated.
	return buildResult(input.BookingID, "booked", "", completed, nil), nil
}

// compensate runs one release activity per completed step, in
// reverse order of completion, and returns the compensated
// result naming the failed step, the completed steps and the
// compensations in the order they ran. compensationsRun is the
// count of the release activities that ran.
func compensate(ctx *workflow.WorkflowContext, bookingID, failedStep string, completed []string) (any, error) {
	compensations := make([]string, 0, len(completed))
	for i := len(completed) - 1; i >= 0; i-- {
		step := completed[i]
		var released ReleaseResult
		if err := ctx.CallActivity(releaseActivityFor(step),
			workflow.WithActivityInput(ReleaseInput{
				BookingID: bookingID,
				Step:      step,
			})).Await(&released); err != nil {
			return nil, err
		}
		compensations = append(compensations, released.Compensation)
	}
	return buildResult(bookingID, "compensated", failedStep, completed, compensations), nil
}
