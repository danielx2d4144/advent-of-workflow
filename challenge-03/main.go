package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

// Fixed Challenge 03 input (from issue #10 of diagrid-labs/advent-of-workflow).
var challengeChild = ChildInput{
	ChildID: "C-104",
	Child:   "Bo",
	Deeds: []Deed{
		{Deed: "shared sledge", Points: 20},
		{Deed: "fed reindeer", Points: 15},
		{Deed: "snowball at elf", Points: -10},
		{Deed: "tidied workshop", Points: 25},
	},
}

// runOne schedules one instance, waits for it to complete, and
// prints its output. Used for run B (no event raised); run A
// schedules its instance inline so it can raise the event first.
func runOne(ctx context.Context, client *workflow.Client, instanceID string) error {
	id, err := client.ScheduleWorkflow(ctx, "NiceListWorkflow",
		workflow.WithInstanceID(instanceID),
		workflow.WithInput(challengeChild))
	if err != nil {
		return err
	}
	fmt.Println("workflow instance:", id)

	metadata, err := client.WaitForWorkflowCompletion(ctx, id, workflow.WithFetchPayloads(true))
	if err != nil {
		return err
	}

	// Print the workflow status and output. This is the text to
	// paste into the submission issue.
	fmt.Println(metadata.String())
	return nil
}

func main() {
	// Register the workflow and its activity. Names in the Event
	// History screenshots come from these registrations, so they
	// must match the source: NiceListWorkflow, ScoreConduct.
	// The `verdict` event name is the literal string in
	// workflow.go, not a registration.
	r := workflow.NewRegistry()
	r.AddWorkflow(NiceListWorkflow)
	r.AddActivity(ScoreConduct)

	client, err := dapr.NewWorkflowClient()
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := client.StartWorker(ctx, r); err != nil {
		log.Fatal(err)
	}

	// Run A: raise the `verdict` event with {"verdict": "naughty"}
	// before the 30s timer fires. Expected: score 50, band grey,
	// verdict naughty, decidedBy operator, giftBudget 0.
	//
	// The short sleep below is in main (client code), not in the
	// workflow: it just gives the instance a moment to start and
	// reach its wait. It is not needed for correctness — an event
	// raised before the workflow starts waiting is buffered by the
	// durable-task backend and consumed when the wait is reached.
	runAID := "nice-list-C-104-A"
	idA, err := client.ScheduleWorkflow(ctx, "NiceListWorkflow",
		workflow.WithInstanceID(runAID),
		workflow.WithInput(challengeChild))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("run A workflow instance:", idA)
	time.Sleep(3 * time.Second)
	if err := client.RaiseEvent(ctx, idA, "verdict",
		workflow.WithEventPayload(VerdictEvent{Verdict: VerdictNaughty})); err != nil {
		log.Fatal(err)
	}
	fmt.Println("run A: raised verdict event {\"verdict\": \"naughty\"}")
	metadataA, err := client.WaitForWorkflowCompletion(ctx, idA, workflow.WithFetchPayloads(true))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("--- run A output ---")
	fmt.Println(metadataA.String())

	// Run B: raise nothing and let the timer fire. Expected:
	// score 50, band grey, verdict nice (the default), decidedBy
	// timeout, giftBudget 100. This takes ~30s (the timer).
	if err := runOne(ctx, client, "nice-list-C-104-B"); err != nil {
		log.Fatal(err)
	}
}
