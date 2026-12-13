package main

import (
	"github.com/dapr/durabletask-go/workflow"
)

// DistrictWorkflow is the Challenge 05 child workflow: it plans
// one district. It runs the three activities as a chain, in the
// issue's order:
//
//	load-roster -> allocate-capacity -> seal-manifest
//
// Each activity is scheduled as an activity (not a plain function
// call), so the child's history shows all three, and the district's
// numbers come from the activities — the child never re-reads the
// input to compute them itself.
func DistrictWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var input DistrictInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}

	// Step 1: load-roster returns the district's household count.
	var households int
	if err := ctx.CallActivity(LoadRoster, workflow.WithActivityInput(input)).Await(&households); err != nil {
		return nil, err
	}

	// Step 2: allocate-capacity works out the sleigh loads from
	// that household count.
	var loads int
	if err := ctx.CallActivity(AllocateCapacity, workflow.WithActivityInput(households)).Await(&loads); err != nil {
		return nil, err
	}

	// Step 3: seal-manifest returns the district's manifest ID.
	var manifest string
	if err := ctx.CallActivity(SealManifest, workflow.WithActivityInput(input.District)).Await(&manifest); err != nil {
		return nil, err
	}

	return DistrictPlan{
		District:    input.District,
		Households:  households,
		SleighLoads: loads,
		ManifestID:  manifest,
	}, nil
}

// PlanWorkflow is the Challenge 05 parent workflow: it plans
// delivery for several districts, each as a child workflow.
//
//	parent -> one child workflow per district
//	       -> wait for all children -> station-wide plan
//
// The children are started with the SDK's call-child-workflow
// method, exactly as the issue requires:
//
//   - ctx.CallChildWorkflow(DistrictWorkflow, ...) starts a full
//     workflow instance of its own, with its own instance ID
//     ("district-<district>") and its own history.
//   - Every child is started first and the tasks collected, then
//     the parent waits for all of them together — no district is
//     planned by an activity called from the parent, or by a plain
//     function.
//   - The totals come from what the children returned
//     (combinePlan), in input order — the parent never computes
//     them from its own input.
func PlanWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var input PlanInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}

	// Start one child workflow per district, collecting the tasks.
	tasks := make([]workflow.Task, 0, len(input.Districts))
	for _, district := range input.Districts {
		tasks = append(tasks, ctx.CallChildWorkflow(DistrictWorkflow,
			workflow.WithChildWorkflowInput(district),
			workflow.WithChildWorkflowInstanceID("district-"+district.District)))
	}

	// Wait for all the children, in input order, and collect what
	// each returned.
	plans := make([]DistrictPlan, 0, len(input.Districts))
	for _, task := range tasks {
		var plan DistrictPlan
		if err := task.Await(&plan); err != nil {
			return nil, err
		}
		plans = append(plans, plan)
	}

	return combinePlan(input.PlanID, plans), nil
}
