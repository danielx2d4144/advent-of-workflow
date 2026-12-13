package main

import (
	"context"
	"fmt"
	"log"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

// Fixed Challenge 05 input (from issue #12 of diagrid-labs/advent-of-workflow).
var challengePlan = PlanInput{
	PlanID: "PLAN-24",
	Districts: []DistrictInput{
		{District: "north-ridge", Households: 120},
		{District: "glacier-bay", Households: 75},
		{District: "aurora-flats", Households: 210},
	},
}

func main() {
	// Register both workflows and the three activities. Names in
	// the Event History screenshots come from these registrations,
	// so they must match the source: PlanWorkflow,
	// DistrictWorkflow, LoadRoster, AllocateCapacity, SealManifest.
	r := workflow.NewRegistry()
	r.AddWorkflow(PlanWorkflow)
	r.AddWorkflow(DistrictWorkflow)
	r.AddActivity(LoadRoster)
	r.AddActivity(AllocateCapacity)
	r.AddActivity(SealManifest)

	client, err := dapr.NewWorkflowClient()
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := client.StartWorker(ctx, r); err != nil {
		log.Fatal(err)
	}

	// One parent instance. Expected: three children (north-ridge
	// 3 loads, glacier-bay 2, aurora-flats 5), totalSleighLoads 10,
	// totalHouseholds 405.
	instanceID := "plan-PLAN-24"
	id, err := client.ScheduleWorkflow(ctx, "PlanWorkflow",
		workflow.WithInstanceID(instanceID),
		workflow.WithInput(challengePlan))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("workflow instance:", id)

	metadata, err := client.WaitForWorkflowCompletion(ctx, id, workflow.WithFetchPayloads(true))
	if err != nil {
		log.Fatal(err)
	}

	// Print the workflow status and output. This is the text to
	// paste into the submission issue.
	fmt.Println(metadata.String())
}
