package main

import (
	"context"
	"fmt"
	"log"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

// Fixed Challenge 04 input (from issue #11 of diagrid-labs/advent-of-workflow).
var challengeMonitor = MonitorInput{
	Reindeer:    "Comet",
	Cycle:       1,
	CycleBudget: 6,
	Alerts:      []Alert{},
}

func main() {
	// Register the workflow and its activity. Names in the Event
	// History screenshots come from these registrations, so they
	// must match the source: MonitorWorkflow, ReadTelemetry.
	r := workflow.NewRegistry()
	r.AddWorkflow(MonitorWorkflow)
	r.AddActivity(ReadTelemetry)

	client, err := dapr.NewWorkflowClient()
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := client.StartWorker(ctx, r); err != nil {
		log.Fatal(err)
	}

	// One instance, starting at cycle 1. Expected: the monitor
	// runs 4 cycles (flight-ready at cycle 4), raises 2 alerts
	// (cycle 2 heartRate 91, cycle 3 harnessTension 455) and
	// stops with status flight-ready. This takes ~15s (three
	// 5s timers between the four cycles).
	instanceID := "telemetry-comet"
	id, err := client.ScheduleWorkflow(ctx, "MonitorWorkflow",
		workflow.WithInstanceID(instanceID),
		workflow.WithInput(challengeMonitor))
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
