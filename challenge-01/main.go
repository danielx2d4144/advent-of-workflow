package main

import (
	"context"
	"fmt"
	"log"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

// Fixed Challenge 01 input (from issue #8 of diagrid-labs/advent-of-workflow).
var challengeLetter = Letter{
	LetterID: "L-0042",
	Child:    "Ada",
	Text:     "Dear Santa, I would like a Bicycle, a Chemistry Set and a puppy. Love, Ada",
}

func main() {
	// Register the workflow and its three activities. Names in the
	// Event History screenshot come from these registrations, so they
	// must match the source: LetterWorkflow, ExtractWishes,
	// CheckNiceList, AssignGift.
	r := workflow.NewRegistry()
	r.AddWorkflow(LetterWorkflow)
	r.AddActivity(ExtractWishes)
	r.AddActivity(CheckNiceList)
	r.AddActivity(AssignGift)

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
	id, err := client.ScheduleWorkflow(ctx, "LetterWorkflow",
		workflow.WithInstanceID("letter-L-0042"),
		workflow.WithInput(challengeLetter))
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
	// into the submission issue. It must show niceScore 92 and
	// gift code GIFT-BIK-0042, wishes [BIK CHM PUP].
	fmt.Println(metadata.String())
}
