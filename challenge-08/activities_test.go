package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

// fixedLaunch is the issue #15 input, exactly as printed.
var fixedLaunch = LaunchInput{
	MissionID:   "XMAS-26",
	Stages:      []string{"fuel", "align-gyros", "warm-engines"},
	HoldSeconds: 30,
}

func TestFixedInputMatchesIssue(t *testing.T) {
	if !reflect.DeepEqual(challengeLaunch, fixedLaunch) {
		t.Fatalf("challengeLaunch = %+v, want %+v", challengeLaunch, fixedLaunch)
	}
}

func TestRunLaunch_GoLaunchesWithFourStages(t *testing.T) {
	// go: fuel, align-gyros, warm-engines, then ignite.
	// stagesCompleted counts ignite, so 3 + 1 = 4.
	got, err := runLaunch(fixedLaunch, DecisionGo)
	if err != nil {
		t.Fatal(err)
	}
	want := LaunchResult{
		MissionID: "XMAS-26",
		Status:    "launched",
		Decision:  "go",
		Stages: []StageResult{
			{Stage: "fuel", Status: "complete"},
			{Stage: "align-gyros", Status: "complete"},
			{Stage: "warm-engines", Status: "complete"},
			{Stage: "ignite", Status: "complete"},
		},
		StagesCompleted: 4,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("result = %+v, want %+v", got, want)
	}
}

func TestRunLaunch_NoGoScrubsWithoutIgnite(t *testing.T) {
	// no-go: the three stages complete, ignite never runs.
	got, err := runLaunch(fixedLaunch, DecisionNoGo)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusScrubbed || got.StagesCompleted != 3 {
		t.Fatalf("result = %+v, want scrubbed with stagesCompleted 3", got)
	}
	for _, stage := range got.Stages {
		if stage.Stage == IgniteStage {
			t.Fatalf("ignite ran on no-go: %+v", got)
		}
	}
}

func TestCompleteStage_ResultShape(t *testing.T) {
	// The child workflow returns { "stage", "status": "complete" }
	// — exactly those two JSON fields.
	data, err := json.Marshal(completeStage("fuel"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"stage":"fuel","status":"complete"}` {
		t.Fatalf("stage result JSON = %s", data)
	}
}

func TestBuildLaunchResult_CountsStages(t *testing.T) {
	// stagesCompleted is counted from the stage results, not
	// hard-coded: two results give 2, none gives 0.
	two := buildLaunchResult("XMAS-26", StatusScrubbed, DecisionNoGo,
		[]StageResult{completeStage("fuel"), completeStage("align-gyros")})
	if two.StagesCompleted != 2 {
		t.Fatalf("stagesCompleted = %d, want 2", two.StagesCompleted)
	}
	if none := buildLaunchResult("XMAS-26", StatusScrubbed, DecisionNoGo, nil); none.StagesCompleted != 0 {
		t.Fatalf("stagesCompleted = %d, want 0", none.StagesCompleted)
	}
}

func TestValidateLaunchInput(t *testing.T) {
	if err := validateLaunchInput(fixedLaunch); err != nil {
		t.Fatalf("fixed input rejected: %v", err)
	}
	bad := []LaunchInput{
		{Stages: []string{"fuel"}, HoldSeconds: 30},                       // no missionId
		{MissionID: "XMAS-26", HoldSeconds: 30},                           // no stages
		{MissionID: "XMAS-26", Stages: []string{""}, HoldSeconds: 30},     // empty stage
		{MissionID: "XMAS-26", Stages: []string{"fuel"}, HoldSeconds: -1}, // negative hold
	}
	for _, input := range bad {
		if err := validateLaunchInput(input); err == nil {
			t.Fatalf("input %+v accepted, want error", input)
		}
	}
}

func TestValidateDecision(t *testing.T) {
	for _, decision := range []string{DecisionGo, DecisionNoGo} {
		if err := validateDecision(decision); err != nil {
			t.Fatalf("decision %q rejected: %v", decision, err)
		}
	}
	for _, decision := range []string{"", "maybe", "GO", "abort"} {
		if err := validateDecision(decision); err == nil {
			t.Fatalf("decision %q accepted, want error", decision)
		}
	}
}

func TestRunLaunch_RejectsBadDecision(t *testing.T) {
	if _, err := runLaunch(fixedLaunch, "maybe"); err == nil {
		t.Fatal("runLaunch accepted decision \"maybe\"")
	}
}
