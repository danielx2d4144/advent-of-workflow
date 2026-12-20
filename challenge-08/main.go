package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

// Fixed Challenge 08 input (from issue #15 of
// diagrid-labs/advent-of-workflow).
var challengeLaunch = LaunchInput{
	MissionID:   "XMAS-26",
	Stages:      []string{"fuel", "align-gyros", "warm-engines"},
	HoldSeconds: 30,
}

func main() {
	// Register the workflows. Names in the Event History
	// screenshots come from these registrations, so they must
	// match the source: LaunchWorkflow (parent) and
	// StageWorkflow (every stage child, ignite included).
	r := workflow.NewRegistry()
	r.AddWorkflow(LaunchWorkflow)
	r.AddWorkflow(StageWorkflow)

	client, err := dapr.NewWorkflowClient()
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := client.StartWorker(ctx, r); err != nil {
		log.Fatal(err)
	}

	// Serve the Mission Control HTTP API. The operator drives
	// one launch through it: start, status, pause, resume,
	// go-no-go, (complete), rerun, purge. Port from APP_PORT,
	// default 8080.
	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("mission control API listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, newMissionAPI(client)))
}
