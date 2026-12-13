package main

import (
	"context"
	"fmt"
	"log"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

// Fixed Challenge 02 input (from issue #9 of diagrid-labs/advent-of-workflow).
var challengeCrate = Crate{
	CrateID: "CR-7",
	Toys:    []string{"TRAIN", "DOLL", "KITE", "ROBOT", "YOYO", "DRUM"},
}

func main() {
	// Register the workflow and its one activity. Names in the
	// Event History screenshot come from these registrations, so they
	// must match the source: CrateWorkflow, Manufacture.
	r := workflow.NewRegistry()
	r.AddWorkflow(CrateWorkflow)
	r.AddActivity(Manufacture)

	client, err := dapr.NewWorkflowClient()
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := client.StartWorker(ctx, r); err != nil {
		log.Fatal(err)
	}

	// Start one workflow instance with the fixed input.
	id, err := client.ScheduleWorkflow(ctx, "CrateWorkflow",
		workflow.WithInstanceID("crate-CR-7"),
		workflow.WithInput(challengeCrate))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("workflow instance:", id)

	// Wait for it to complete, fetching the output payload.
	metadata, err := client.WaitForWorkflowCompletion(ctx, id, workflow.WithFetchPayloads(true))
	if err != nil {
		log.Fatal(err)
	}

	// Print the workflow status and output. This is the text to paste
	// into the submission issue. It must show totalWeightGrams 5000,
	// six toys, five built, and YOYO listed as defective.
	fmt.Println(metadata.String())
}
