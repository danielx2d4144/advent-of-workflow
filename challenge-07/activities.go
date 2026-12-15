// Package main implements Advent of Workflow Challenge 07:
// "Sleigh Bay Rollback" — compensation (the saga pattern),
// combined with task chaining and activity retry policies.
//
// A Dapr workflow books a sleigh run as a chain of four
// reservations, strictly in sequence: toy stock, a wrapping
// line, a sleigh bay, then a pilot. Every reservation activity
// has a retry policy declared where the workflow schedules it,
// because the booking systems are flaky. For this input the
// pilot is unavailable, so assign-pilot throws on every attempt
// and its retries run out. Only then does the workflow
// compensate: it runs one release activity per completed
// reservation, in reverse order of completion, and finishes in
// an explicit compensated state instead of failing:
//
//	reserve-stock (retry policy)
//	  -> reserve-wrapping-line (retry policy)
//	  -> reserve-sleigh-bay (retry policy)
//	  -> assign-pilot (retry policy, fails permanently)
//	  -> release-sleigh-bay -> release-wrapping-line
//	     -> release-stock -> compensated result
//
// The lesson is the boundary between the two mechanisms: a
// transient failure is retried, and an exhausted retry triggers
// compensation. Nothing is hard-coded: the completed steps come
// from the activity results, the compensations come from the
// completed steps in reverse order, and compensationsRun is the
// count of the compensations that ran.
package main

import (
	"fmt"

	"github.com/dapr/durabletask-go/workflow"
)

// BookingInput is the workflow's fixed input.
type BookingInput struct {
	BookingID      string `json:"bookingId"`
	Toy            string `json:"toy"`
	Quantity       int    `json:"quantity"`
	WrappingLine   string `json:"wrappingLine"`
	SleighBay      string `json:"sleighBay"`
	Pilot          string `json:"pilot"`
	PilotAvailable bool   `json:"pilotAvailable"`
}

// ReservationInput is the input to a reservation activity. It
// carries the whole booking because each reservation needs a
// different piece of it.
type ReservationInput struct {
	BookingID    string `json:"bookingId"`
	Toy          string `json:"toy"`
	Quantity     int    `json:"quantity"`
	WrappingLine string `json:"wrappingLine"`
	SleighBay    string `json:"sleighBay"`
	Pilot        string `json:"pilot"`
}

// ReservationResult is what a reservation activity returns.
type ReservationResult struct {
	Step      string `json:"step"`
	BookingID string `json:"bookingId"`
	Detail    string `json:"detail"`
}

// AssignPilotInput is the input to assign-pilot: the reservation
// input plus the pilot's availability, which lives in the booking
// input. The embedded ReservationInput flattens into the same
// JSON object, so the workflow passes one flat input.
type AssignPilotInput struct {
	ReservationInput
	PilotAvailable bool `json:"pilotAvailable"`
}

// ReleaseInput is the input to a release (compensation) activity.
type ReleaseInput struct {
	BookingID string `json:"bookingId"`
	Step      string `json:"step"`
}

// ReleaseResult is what a release activity returns.
type ReleaseResult struct {
	Compensation string `json:"compensation"`
	BookingID    string `json:"bookingId"`
	ReleasedStep string `json:"releasedStep"`
}

// BookingResult is the workflow output. Status is "booked" when
// all four reservations succeed, and "compensated" when a later
// step failed for good and the completed reservations were
// released. FailedStep names the step that failed, CompletedSteps
// the steps that completed (in the order they ran), and
// Compensations the release activities that ran (in the order
// they ran). CompensationsRun counts the compensations that ran.
type BookingResult struct {
	BookingID        string   `json:"bookingId"`
	Status           string   `json:"status"`
	FailedStep       string   `json:"failedStep,omitempty"`
	CompletedSteps   []string `json:"completedSteps"`
	Compensations    []string `json:"compensations"`
	CompensationsRun int      `json:"compensationsRun"`
}

// reservationSteps is the chain, in order. The names are the
// activity names the issue fixes.
var reservationSteps = []string{
	"reserve-stock",
	"reserve-wrapping-line",
	"reserve-sleigh-bay",
	"assign-pilot",
}

// compensationFor maps a completed reservation step to the
// release activity that undoes it. assign-pilot has no
// compensation: it never completes for this input, so there is
// nothing to release.
func compensationFor(step string) (string, bool) {
	switch step {
	case "reserve-stock":
		return "release-stock", true
	case "reserve-wrapping-line":
		return "release-wrapping-line", true
	case "reserve-sleigh-bay":
		return "release-sleigh-bay", true
	default:
		return "", false
	}
}

// compensationsFor computes the compensations for the completed
// steps: one per completed reservation, in reverse order of
// completion. This is the pure logic the workflow follows — the
// count it returns is compensationsRun.
func compensationsFor(completed []string) []string {
	compensations := make([]string, 0, len(completed))
	for i := len(completed) - 1; i >= 0; i-- {
		if release, ok := compensationFor(completed[i]); ok {
			compensations = append(compensations, release)
		}
	}
	return compensations
}

// reserveStock is the pure logic of reserve-stock: it succeeds
// for this input and reserves the toy stock.
func reserveStock(input ReservationInput) (ReservationResult, error) {
	return ReservationResult{
		Step:      "reserve-stock",
		BookingID: input.BookingID,
		Detail:    fmt.Sprintf("%d x %s reserved", input.Quantity, input.Toy),
	}, nil
}

// reserveWrappingLine is the pure logic of reserve-wrapping-line:
// it succeeds for this input and books the wrapping line.
func reserveWrappingLine(input ReservationInput) (ReservationResult, error) {
	return ReservationResult{
		Step:      "reserve-wrapping-line",
		BookingID: input.BookingID,
		Detail:    fmt.Sprintf("wrapping line %s reserved", input.WrappingLine),
	}, nil
}

// reserveSleighBay is the pure logic of reserve-sleigh-bay: it
// succeeds for this input and books the sleigh bay.
func reserveSleighBay(input ReservationInput) (ReservationResult, error) {
	return ReservationResult{
		Step:      "reserve-sleigh-bay",
		BookingID: input.BookingID,
		Detail:    fmt.Sprintf("sleigh bay %s reserved", input.SleighBay),
	}, nil
}

// PilotUnavailableError is the error assign-pilot throws when the
// pilot is not available. It is a permanent failure for this
// input: every attempt throws it, so the activity's retries run
// out. It is a dedicated type so the failure is unmistakable in
// the source and in the workflow result.
type PilotUnavailableError struct {
	Pilot string
}

func (e *PilotUnavailableError) Error() string {
	return fmt.Sprintf("pilot %s unavailable", e.Pilot)
}

// assignPilot is the pure logic of assign-pilot: it throws an
// error on every attempt when the pilot is unavailable, and
// succeeds when the pilot is available.
//
// There is NO retry loop here, in the activity or in the
// workflow: retries belong to the runtime (the retry policy on
// the activity call). Each runtime retry re-invokes this
// function, which throws again — that is how the retries run
// out, and only then does the workflow compensate.
func assignPilot(input ReservationInput, pilotAvailable bool) (ReservationResult, error) {
	if !pilotAvailable {
		return ReservationResult{}, &PilotUnavailableError{Pilot: input.Pilot}
	}
	return ReservationResult{
		Step:      "assign-pilot",
		BookingID: input.BookingID,
		Detail:    fmt.Sprintf("pilot %s assigned", input.Pilot),
	}, nil
}

// releaseReservation is the pure logic of a release activity: it
// releases the reservation the named step made. The step must be
// one that completed — the workflow only calls a release for a
// completed step, in reverse order of completion.
func releaseReservation(input ReleaseInput) (ReleaseResult, error) {
	release, ok := compensationFor(input.Step)
	if !ok {
		return ReleaseResult{}, fmt.Errorf("no compensation for step %q", input.Step)
	}
	return ReleaseResult{
		Compensation: release,
		BookingID:    input.BookingID,
		ReleasedStep: input.Step,
	}, nil
}

// buildResult is the pure logic of the workflow's final step. The
// workflow finishes in an explicit state with a result, never
// just failing: "booked" when every reservation succeeded, and
// "compensated" when a step failed for good. compensationsRun is
// computed from the compensations that ran — it is not
// hard-coded, and it is zero when nothing was compensated.
func buildResult(bookingID, status, failedStep string, completed, compensations []string) BookingResult {
	if completed == nil {
		completed = []string{}
	}
	if compensations == nil {
		compensations = []string{}
	}
	return BookingResult{
		BookingID:        bookingID,
		Status:           status,
		FailedStep:       failedStep,
		CompletedSteps:   completed,
		Compensations:    compensations,
		CompensationsRun: len(compensations),
	}
}

// reservationInput builds the per-activity input from the booking.
func reservationInput(input BookingInput) ReservationInput {
	return ReservationInput{
		BookingID:    input.BookingID,
		Toy:          input.Toy,
		Quantity:     input.Quantity,
		WrappingLine: input.WrappingLine,
		SleighBay:    input.SleighBay,
		Pilot:        input.Pilot,
	}
}

// The Dapr activities below are thin wrappers around the pure
// functions above. They call no database, HTTP endpoint or other
// service — they work from the input alone, exactly as the issue
// requires.

// ReserveStock is the Dapr activity for reserve-stock.
func ReserveStock(ctx workflow.ActivityContext) (any, error) {
	var input ReservationInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}
	return reserveStock(input)
}

// ReserveWrappingLine is the Dapr activity for
// reserve-wrapping-line.
func ReserveWrappingLine(ctx workflow.ActivityContext) (any, error) {
	var input ReservationInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}
	return reserveWrappingLine(input)
}

// ReserveSleighBay is the Dapr activity for reserve-sleigh-bay.
func ReserveSleighBay(ctx workflow.ActivityContext) (any, error) {
	var input ReservationInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}
	return reserveSleighBay(input)
}

// AssignPilot is the Dapr activity for assign-pilot. It needs the
// pilot's availability, which lives in the booking input, so the
// workflow passes it in the activity input.
func AssignPilot(ctx workflow.ActivityContext) (any, error) {
	var input AssignPilotInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}
	return assignPilot(input.ReservationInput, input.PilotAvailable)
}

// ReleaseStock is the Dapr activity for release-stock.
func ReleaseStock(ctx workflow.ActivityContext) (any, error) {
	var input ReleaseInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}
	return releaseReservation(input)
}

// ReleaseWrappingLine is the Dapr activity for
// release-wrapping-line.
func ReleaseWrappingLine(ctx workflow.ActivityContext) (any, error) {
	var input ReleaseInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}
	return releaseReservation(input)
}

// ReleaseSleighBay is the Dapr activity for release-sleigh-bay.
func ReleaseSleighBay(ctx workflow.ActivityContext) (any, error) {
	var input ReleaseInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}
	return releaseReservation(input)
}
