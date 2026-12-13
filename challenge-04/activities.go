// Package main implements Advent of Workflow Challenge 04:
// "Reindeer Telemetry Array" — continue-as-new.
//
// One Dapr workflow monitors a reindeer. Each generation runs
// exactly one cycle: read the telemetry, check it against the
// thresholds, record any alerts, then either stop (flight-ready
// or cycle budget reached) or wait a durable timer and continue
// as new with the next cycle number and the alerts so far:
//
//	read-telemetry -> thresholds? -> flight-ready: stop
//	                                budget reached: stop
//	                                otherwise: timer, continue-as-new
//
// Nothing is hard-coded: the readings come from the telemetry
// table in the read-telemetry activity, the alerts come from the
// thresholds, and the stop/continue decision comes from the
// reading and the cycle budget.
package main

import (
	"fmt"

	"github.com/dapr/durabletask-go/workflow"
)

// MonitorInput is the workflow input — and the state carried into
// each continue-as-new generation. The first run starts at cycle 1
// with no alerts.
type MonitorInput struct {
	Reindeer    string  `json:"reindeer"`
	Cycle       int     `json:"cycle"`
	CycleBudget int     `json:"cycleBudget"`
	Alerts      []Alert `json:"alerts"`
}

// TelemetryInput is the input to read-telemetry: which reindeer,
// which cycle.
type TelemetryInput struct {
	Reindeer string `json:"reindeer"`
	Cycle    int    `json:"cycle"`
}

// Telemetry is one row of the reindeer's telemetry table.
type Telemetry struct {
	Cycle          int  `json:"cycle"`
	HeartRate      int  `json:"heartRate"`
	HarnessTension int  `json:"harnessTension"`
	FlightReady    bool `json:"flightReady"`
}

// Alert is one tripped threshold: { "cycle", "metric", "value" }.
type Alert struct {
	Cycle  int    `json:"cycle"`
	Metric string `json:"metric"`
	Value  int    `json:"value"`
}

// Result is the workflow output: how many cycles ran across all
// generations, every alert raised, and how the monitor stopped.
type Result struct {
	Reindeer   string  `json:"reindeer"`
	CyclesRun  int     `json:"cyclesRun"`
	AlertCount int     `json:"alertCount"`
	Alerts     []Alert `json:"alerts"`
	Status     string  `json:"status"`
}

// Stop statuses, named by the issue.
const (
	StatusFlightReady     = "flight-ready"
	StatusBudgetExhausted = "budget-exhausted"
)

// Thresholds from the issue: a heartRate above 85 raises an alert,
// and so does a harnessTension above 400. "Above" is strict —
// exactly 85 or exactly 400 trips nothing.
const (
	heartRateThreshold      = 85
	harnessTensionThreshold = 400
)

// telemetryTable is Comet's telemetry, exactly as printed in the
// issue. Only cycles 1–4 exist: Comet is flight-ready at cycle 4,
// so the monitor stops there and never asks for cycle 5.
var telemetryTable = map[int]Telemetry{
	1: {Cycle: 1, HeartRate: 62, HarnessTension: 310, FlightReady: false},
	2: {Cycle: 2, HeartRate: 91, HarnessTension: 320, FlightReady: false},
	3: {Cycle: 3, HeartRate: 70, HarnessTension: 455, FlightReady: false},
	4: {Cycle: 4, HeartRate: 66, HarnessTension: 300, FlightReady: true},
}

// readTelemetry is the pure logic of read-telemetry: return that
// row of the reindeer's telemetry table. The table covers Comet
// only — any other reindeer, or a cycle with no row, is an error,
// never an invented reading.
func readTelemetry(input TelemetryInput) (Telemetry, error) {
	if input.Reindeer != "Comet" {
		return Telemetry{}, fmt.Errorf("read-telemetry: no telemetry table for reindeer %q (want %q)", input.Reindeer, "Comet")
	}
	reading, ok := telemetryTable[input.Cycle]
	if !ok {
		return Telemetry{}, fmt.Errorf("read-telemetry: no telemetry row for cycle %d", input.Cycle)
	}
	return reading, nil
}

// checkThresholds returns the alerts one reading trips: heartRate
// above 85, harnessTension above 400. A reading that trips
// neither returns no alerts.
func checkThresholds(reading Telemetry) []Alert {
	var alerts []Alert
	if reading.HeartRate > heartRateThreshold {
		alerts = append(alerts, Alert{Cycle: reading.Cycle, Metric: "heartRate", Value: reading.HeartRate})
	}
	if reading.HarnessTension > harnessTensionThreshold {
		alerts = append(alerts, Alert{Cycle: reading.Cycle, Metric: "harnessTension", Value: reading.HarnessTension})
	}
	return alerts
}

// evaluateCycle is the pure decision for one generation: take the
// input that generation started with and the reading it just took,
// and decide what happens next. It returns exactly one of:
//
//   - result (non-nil): the monitor stops here — flight-ready, or
//     the cycle budget is reached. CyclesRun is the cycle just run:
//     one cycle per generation, starting at 1, so the cycle number
//     is the count of cycles run.
//   - next (non-nil): the input for the next generation — the next
//     cycle number, carrying the alerts so far.
//
// The order is the issue's order: flight-ready is checked before
// the budget, so a flight-ready reading on the budget cycle still
// stops as flight-ready.
func evaluateCycle(input MonitorInput, reading Telemetry) (next *MonitorInput, result *Result) {
	alerts := append(append([]Alert{}, input.Alerts...), checkThresholds(reading)...)

	if reading.FlightReady {
		return nil, &Result{
			Reindeer:   input.Reindeer,
			CyclesRun:  input.Cycle,
			AlertCount: len(alerts),
			Alerts:     alerts,
			Status:     StatusFlightReady,
		}
	}
	if input.Cycle == input.CycleBudget {
		return nil, &Result{
			Reindeer:   input.Reindeer,
			CyclesRun:  input.Cycle,
			AlertCount: len(alerts),
			Alerts:     alerts,
			Status:     StatusBudgetExhausted,
		}
	}

	nextInput := MonitorInput{
		Reindeer:    input.Reindeer,
		Cycle:       input.Cycle + 1,
		CycleBudget: input.CycleBudget,
		Alerts:      alerts,
	}
	return &nextInput, nil
}

// ReadTelemetry is the Dapr activity for read-telemetry. It is a
// thin wrapper around readTelemetry: it reads the reindeer and
// cycle and returns that row of the telemetry table. It calls no
// database, HTTP endpoint or other service — it works only from
// the table.
func ReadTelemetry(ctx workflow.ActivityContext) (any, error) {
	var input TelemetryInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}
	return readTelemetry(input)
}
