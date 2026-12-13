package main

import (
	"time"

	"github.com/dapr/durabletask-go/workflow"
)

// cycleInterval is the durable timer between cycles. The issue
// lets the builder pick it ("a few seconds is easy to demo, and
// it does not change the numbers"). 5 seconds keeps the demo
// quick: four cycles, three waits, about 15 seconds of waiting.
//
// This is a duration handed to CreateTimer — not a sleep, not a
// clock read. The orchestrator stays deterministic and replay-safe.
const cycleInterval = 5 * time.Second

// MonitorWorkflow is the Challenge 04 orchestrator: continue-as-new.
//
//	one cycle per generation:
//	  read-telemetry -> thresholds? -> flight-ready: stop
//	                                   budget reached: stop
//	                                   otherwise: durable timer,
//	                                                continue-as-new
//
// The continue-as-new is the SDK's own primitive, exactly as the
// issue requires:
//
//   - ctx.ContinueAsNew(nextInput): the workflow restarts itself
//     as a fresh instance with the same instance ID, carrying the
//     next cycle number and the alerts so far as input, and its old
//     history is discarded. Each generation holds only its own
//     cycle — one reading, then either stop or continue as new.
//   - ctx.CreateTimer(cycleInterval): a durable timer created
//     through the SDK. No sleep, no delay, no polling loop anywhere
//     in the workflow or the activity.
//
// The monitor has an exit condition and stops by itself:
// flight-ready, or the cycle budget. It never loops forever, and
// no generation ever runs more than one cycle.
func MonitorWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var input MonitorInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}

	// Step 1: read this cycle's telemetry. The reading comes
	// from this activity.
	var reading Telemetry
	if err := ctx.CallActivity(ReadTelemetry, workflow.WithActivityInput(TelemetryInput{
		Reindeer: input.Reindeer,
		Cycle:    input.Cycle,
	})).Await(&reading); err != nil {
		return nil, err
	}

	// Step 2: the pure decision — stop, or carry on.
	next, result := evaluateCycle(input, reading)
	if result != nil {
		return result, nil
	}

	// Step 3: wait the interval on a durable timer, then restart
	// as a fresh generation with the next cycle and the alerts so
	// far. ContinueAsNew marks this generation to restart; the
	// workflow function returns afterwards and the runtime starts
	// the new generation under the same instance ID.
	if err := ctx.CreateTimer(cycleInterval).Await(nil); err != nil {
		return nil, err
	}
	ctx.ContinueAsNew(*next)
	return nil, nil
}
