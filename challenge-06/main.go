package main

import (
	"context"
	"fmt"
	"log"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

// Fixed Challenge 06 input (from issue #13 of diagrid-labs/advent-of-workflow).
var challengeBank = BankInput{
	BankID: "B-3",
	Tubes: []TubeInput{
		{TubeID: "T1", FailFirst: 2},
		{TubeID: "T2", FailFirst: 0},
		{TubeID: "T3", FailFirst: 1},
		{TubeID: "T4", FailFirst: 0},
		{TubeID: "T5", FailFirst: 2},
		{TubeID: "T6", FailFirst: 0},
	},
	Supplier: "closed",
}

func main() {
	// Register the workflow and its activities. Names in the Event
	// History screenshots come from these registrations, so they
	// must match the source: BankWorkflow, TestTube,
	// OrderReplacement.
	r := workflow.NewRegistry()
	r.AddWorkflow(BankWorkflow)
	r.AddActivity(TestTube)
	r.AddActivity(OrderReplacement)

	client, err := dapr.NewWorkflowClient()
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := client.StartWorker(ctx, r); err != nil {
		log.Fatal(err)
	}

	// One instance. Give every run a new instance ID: a reused ID
	// finds the attempt counts of the earlier run in the state
	// store and gives the wrong numbers. Expected: every tube
	// passes, totalAttempts 11, worn [T1 T3 T5], wornCount 3, and
	// the replacement order fails with "supplier closed" and is
	// recorded — the workflow completes.
	instanceID := "bank-B-3-run-1"
	id, err := client.ScheduleWorkflow(ctx, "BankWorkflow",
		workflow.WithInstanceID(instanceID),
		workflow.WithInput(challengeBank))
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
