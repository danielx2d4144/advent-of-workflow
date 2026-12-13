package main

import (
	"github.com/dapr/durabletask-go/workflow"
)

// CrateWorkflow is the Challenge 02 orchestrator: fan-out / fan-in.
//
// It schedules one `manufacture` activity per toy, all of them
// together, and only builds the crate manifest once every one of
// them has finished:
//
//	fan out: one Manufacture activity per toy in the crate
//	fan in:  wait for all of them, then build the manifest
//	        from their results
//
// This is genuine fan-out, not a sequential chain: the first loop
// ONLY schedules — it collects the tasks the CallActivity calls
// return and awaits none of them. The second loop then waits for
// all of those tasks together. A loop that schedules one activity
// and waits for it before scheduling the next would be a sequential
// chain, and the issue says that does not pass.
//
// Note: durabletask-go v0.15.1 (the Dapr 1.19-era SDK used here)
// provides no WhenAll combinator, so schedule-all-then-await-all
// in two separate loops is the SDK's fan-out/fan-in pattern.
//
// The orchestrator is deterministic: it does no I/O, reads no clock
// and makes no random choices — it only schedules activities, awaits
// their results, and hands those results to buildManifest. The
// manifest is built from the activity outputs, never recomputed from
// the catalogue inside the workflow.
func CrateWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var crate Crate
	if err := ctx.GetInput(&crate); err != nil {
		return nil, err
	}

	// Fan-out: schedule one Manufacture activity per toy. Nothing is
	// awaited in this loop — all six activities are scheduled
	// together and run at the same time.
	tasks := make([]workflow.Task, 0, len(crate.Toys))
	for _, toy := range crate.Toys {
		tasks = append(tasks, ctx.CallActivity(Manufacture, workflow.WithActivityInput(toy)))
	}

	// Fan-in: wait for all of the scheduled tasks together, in the
	// order they were scheduled, so the results stay in input order.
	results := make([]ManufacturedToy, 0, len(crate.Toys))
	for _, task := range tasks {
		var result ManufacturedToy
		if err := task.Await(&result); err != nil {
			return nil, err
		}
		results = append(results, result)
	}

	// Build the manifest from the activity results only.
	manifest, err := buildManifest(crate, results)
	if err != nil {
		return nil, err
	}
	return manifest, nil
}
