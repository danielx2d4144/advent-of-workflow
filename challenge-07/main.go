package main

import (
	"context"
	"fmt"
	"log"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

// Fixed Challenge 07 input (from issue #14 of diagrid-labs/advent-of-workflow).
var challengeBooking = BookingInput{
	BookingID:      "BK-12",
	Toy:            "TRAIN",
	Quantity:       40,
	WrappingLine:   "WL-2",
	SleighBay:      "BAY-4",
	Pilot:          "Rudolph",
	PilotAvailable: false,
}

func main() {
	// Register the workflow and its activities. Names in the Event
	// History screenshots come from these registrations, so they
	// must match the source: SleighBayWorkflow, ReserveStock,
	// ReserveWrappingLine, ReserveSleighBay, AssignPilot,
	// ReleaseStock, ReleaseWrappingLine, ReleaseSleighBay.
	r := workflow.NewRegistry()
	r.AddWorkflow(SleighBayWorkflow)
	r.AddActivity(ReserveStock)
	r.AddActivity(ReserveWrappingLine)
	r.AddActivity(ReserveSleighBay)
	r.AddActivity(AssignPilot)
	r.AddActivity(ReleaseStock)
	r.AddActivity(ReleaseWrappingLine)
	r.AddActivity(ReleaseSleighBay)

	client, err := dapr.NewWorkflowClient()
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := client.StartWorker(ctx, r); err != nil {
		log.Fatal(err)
	}

	// One instance. Give every run a new instance ID. Expected:
	// the first three reservations succeed, assign-pilot fails
	// and is retried by the runtime until the policy gives up,
	// then the workflow runs release-sleigh-bay,
	// release-wrapping-line and release-stock, and completes
	// with a compensated result: failed step assign-pilot,
	// completed [reserve-stock reserve-wrapping-line
	// reserve-sleigh-bay], compensations [release-sleigh-bay
	// release-wrapping-line release-stock], compensationsRun 3.
	instanceID := "booking-BK-12-run-1"
	id, err := client.ScheduleWorkflow(ctx, "SleighBayWorkflow",
		workflow.WithInstanceID(instanceID),
		workflow.WithInput(challengeBooking))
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
