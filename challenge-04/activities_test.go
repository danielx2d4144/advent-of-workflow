package main

import (
	"reflect"
	"testing"
)

// These tests exercise the pure functions only — no Dapr sidecar,
// no Docker, no network. They are the offline check that the
// telemetry table, the thresholds, and the stop/continue decision
// are right before any live run.
//
// The continue-as-new itself cannot be unit-tested offline: it
// needs the Dapr orchestrator. What these tests do prove is
// everything the monitor decides — the full chain across all four
// cycles, computed from the fixed input and the issue's rules, not
// hard-coded. The live run (see README.md) is what proves the
// continue-as-new restart works in Dapr.
//
// Run with:
//   go test ./...
// Expected: all tests pass. If any fails, do NOT submit.

var fixedMonitor = MonitorInput{
	Reindeer:    "Comet",
	Cycle:       1,
	CycleBudget: 6,
	Alerts:      []Alert{},
}

func TestReadTelemetry_FixedTable(t *testing.T) {
	// Comet's telemetry table, exactly as printed in the issue.
	want := map[int]Telemetry{
		1: {Cycle: 1, HeartRate: 62, HarnessTension: 310, FlightReady: false},
		2: {Cycle: 2, HeartRate: 91, HarnessTension: 320, FlightReady: false},
		3: {Cycle: 3, HeartRate: 70, HarnessTension: 455, FlightReady: false},
		4: {Cycle: 4, HeartRate: 66, HarnessTension: 300, FlightReady: true},
	}
	for cycle, wantReading := range want {
		got, err := readTelemetry(TelemetryInput{Reindeer: "Comet", Cycle: cycle})
		if err != nil {
			t.Fatal(err)
		}
		if got != wantReading {
			t.Fatalf("cycle %d: got %+v, want %+v", cycle, got, wantReading)
		}
	}
}

func TestReadTelemetry_UnknownCycleErrors(t *testing.T) {
	// No row exists past cycle 4, and no table exists for any
	// other reindeer: both must error, never invent a reading.
	if _, err := readTelemetry(TelemetryInput{Reindeer: "Comet", Cycle: 5}); err == nil {
		t.Fatal("cycle 5: expected an error, got none")
	}
	if _, err := readTelemetry(TelemetryInput{Reindeer: "Dasher", Cycle: 1}); err == nil {
		t.Fatal("reindeer Dasher: expected an error, got none")
	}
}

func TestCheckThresholds(t *testing.T) {
	// Cycle 1 trips nothing; cycle 2 trips heartRate only; cycle 3
	// trips harnessTension only; cycle 4 trips nothing.
	cases := map[int][]Alert{
		1: nil,
		2: {{Cycle: 2, Metric: "heartRate", Value: 91}},
		3: {{Cycle: 3, Metric: "harnessTension", Value: 455}},
		4: nil,
	}
	for cycle, want := range cases {
		reading, err := readTelemetry(TelemetryInput{Reindeer: "Comet", Cycle: cycle})
		if err != nil {
			t.Fatal(err)
		}
		if got := checkThresholds(reading); !reflect.DeepEqual(got, want) {
			t.Fatalf("cycle %d alerts = %+v, want %+v", cycle, got, want)
		}
	}
}

func TestCheckThresholds_Boundaries(t *testing.T) {
	// "Above" is strict: exactly 85 / exactly 400 trips nothing,
	// one above trips.
	if got := checkThresholds(Telemetry{Cycle: 9, HeartRate: 85, HarnessTension: 400}); len(got) != 0 {
		t.Fatalf("85/400: got %+v, want no alerts", got)
	}
	got := checkThresholds(Telemetry{Cycle: 9, HeartRate: 86, HarnessTension: 401})
	want := []Alert{{Cycle: 9, Metric: "heartRate", Value: 86}, {Cycle: 9, Metric: "harnessTension", Value: 401}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("86/401: got %+v, want %+v", got, want)
	}
}

func TestEvaluateCycle_ContinuesAsNew(t *testing.T) {
	// Cycle 2 is not flight-ready and not the budget: the monitor
	// carries on with cycle 3 and the alert so far.
	reading, err := readTelemetry(TelemetryInput{Reindeer: "Comet", Cycle: 2})
	if err != nil {
		t.Fatal(err)
	}
	input := MonitorInput{Reindeer: "Comet", Cycle: 2, CycleBudget: 6, Alerts: []Alert{}}
	next, result := evaluateCycle(input, reading)
	if result != nil {
		t.Fatalf("cycle 2: expected continue-as-new, got stop %+v", result)
	}
	want := &MonitorInput{Reindeer: "Comet", Cycle: 3, CycleBudget: 6,
		Alerts: []Alert{{Cycle: 2, Metric: "heartRate", Value: 91}}}
	if !reflect.DeepEqual(next, want) {
		t.Fatalf("next input = %+v, want %+v", next, want)
	}
}

func TestEvaluateCycle_BudgetExhausted(t *testing.T) {
	// A cycle that is not flight-ready and equals the budget stops
	// as budget-exhausted — the monitor's second exit condition.
	reading := Telemetry{Cycle: 6, HeartRate: 70, HarnessTension: 300, FlightReady: false}
	input := MonitorInput{Reindeer: "Comet", Cycle: 6, CycleBudget: 6, Alerts: []Alert{}}
	next, result := evaluateCycle(input, reading)
	if next != nil {
		t.Fatalf("budget cycle: expected stop, got continue-as-new %+v", next)
	}
	if result == nil || result.Status != StatusBudgetExhausted || result.CyclesRun != 6 {
		t.Fatalf("budget cycle: got %+v, want status budget-exhausted, cyclesRun 6", result)
	}
}

func TestEvaluateCycle_FlightReadyBeatsBudget(t *testing.T) {
	// The issue checks flight-ready first: a flight-ready reading
	// on the budget cycle still stops as flight-ready.
	reading := Telemetry{Cycle: 6, HeartRate: 66, HarnessTension: 300, FlightReady: true}
	input := MonitorInput{Reindeer: "Comet", Cycle: 6, CycleBudget: 6, Alerts: []Alert{}}
	_, result := evaluateCycle(input, reading)
	if result == nil || result.Status != StatusFlightReady {
		t.Fatalf("flight-ready on budget cycle: got %+v, want status flight-ready", result)
	}
}

// simulateMonitor runs the workflow's per-generation logic without
// Dapr: one cycle per generation, carrying the next input forward
// until the monitor stops. It is the offline stand-in for the
// continue-as-new chain.
func simulateMonitor(input MonitorInput) (*Result, error) {
	for {
		reading, err := readTelemetry(TelemetryInput{Reindeer: input.Reindeer, Cycle: input.Cycle})
		if err != nil {
			return nil, err
		}
		next, result := evaluateCycle(input, reading)
		if result != nil {
			return result, nil
		}
		input = *next
	}
}

func TestFullChain_FixedInput(t *testing.T) {
	// The whole monitor, end to end through the pure functions:
	// cycle 1 clean, cycle 2 heartRate 91 alert, cycle 3
	// harnessTension 455 alert, cycle 4 flight-ready, stop.
	// cyclesRun 4, alertCount 2, status flight-ready.
	got, err := simulateMonitor(fixedMonitor)
	if err != nil {
		t.Fatal(err)
	}
	want := &Result{
		Reindeer:   "Comet",
		CyclesRun:  4,
		AlertCount: 2,
		Alerts: []Alert{
			{Cycle: 2, Metric: "heartRate", Value: 91},
			{Cycle: 3, Metric: "harnessTension", Value: 455},
		},
		Status: StatusFlightReady,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("full chain = %+v, want %+v", got, want)
	}
}
