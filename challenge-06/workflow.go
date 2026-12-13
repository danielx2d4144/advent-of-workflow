package main

import (
	"time"

	"github.com/dapr/durabletask-go/workflow"
)

// testTubeRetryPolicy is the retry policy for test-tube, declared
// where the workflow schedules the activity — exactly where the
// issue requires it. It allows 5 attempts (the issue requires at
// least 3, or T1 and T5 never pass), with a 1 s first retry
// interval, a backoff coefficient of 2, and a 10 s maximum
// interval. The retry timeout bounds the whole retry run.
//
// Retries belong to the runtime: no retry loop is written in the
// activity or around the activity call in the workflow.
var testTubeRetryPolicy = &workflow.RetryPolicy{
	MaxAttempts:          5,
	InitialRetryInterval: 1 * time.Second,
	BackoffCoefficient:   2.0,
	MaxRetryInterval:     10 * time.Second,
	RetryTimeout:         60 * time.Second,
}

// BankWorkflow is the Challenge 06 orchestrator: fan-out / fan-in
// with a retry policy, plus a state store, plus a caught
// non-retryable failure.
//
//	fan out one test-tube per tube (retry policy)
//	  -> wait for all together -> order-replacement
//	     (NO retry policy) -> catch its failure -> bank report
//
// The fan-out schedules every activity first and collects the
// tasks, then waits for them together: waiting for each activity
// inside the loop that schedules it would be sequential and does
// not pass.
//
// order-replacement is deliberately given NO retry policy, and
// its error is caught: the workflow records the failed order in
// the report and completes, instead of retrying it or failing
// the whole workflow.
func BankWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var input BankInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}

	// Step 1: fan out one test-tube per tube, each with the retry
	// policy. The instance ID is passed in the input (the activity
	// context does not provide it) so the attempt count is keyed
	// by instance ID + tube ID.
	tasks := make([]workflow.Task, 0, len(input.Tubes))
	for _, tube := range input.Tubes {
		tasks = append(tasks, ctx.CallActivity(TestTube,
			workflow.WithActivityInput(TestTubeInput{
				InstanceID: ctx.ID(),
				TubeID:     tube.TubeID,
				FailFirst:  tube.FailFirst,
			}),
			workflow.WithActivityRetryPolicy(testTubeRetryPolicy)))
	}

	// Step 2: fan in — wait for all of them together, in input
	// order, so the report lists the tubes in input order.
	results := make([]TubeResult, 0, len(input.Tubes))
	for _, task := range tasks {
		var result TubeResult
		if err := task.Await(&result); err != nil {
			return nil, err
		}
		results = append(results, result)
	}

	// Step 3: order-replacement, with NO retry policy. It fails
	// (the supplier is closed); catch the failure and record it.
	var orderErr error
	worn := make([]string, 0)
	for _, result := range results {
		if result.Attempts > 1 {
			worn = append(worn, result.TubeID)
		}
	}
	if err := ctx.CallActivity(OrderReplacement, workflow.WithActivityInput(OrderInput{
		Worn:     worn,
		Supplier: input.Supplier,
	})).Await(nil); err != nil {
		orderErr = err
	}

	return buildReport(input.BankID, results, orderErr), nil
}
