package main

import (
	"errors"
	"reflect"
	"testing"
)

// These tests exercise the pure functions only — no Dapr sidecar,
// no Docker, no network, no state store. They are the offline
// check that the reservation chain, the permanent pilot failure,
// the reverse-order compensation, and the report maths are right
// before any live run.
//
// The retry policy itself cannot be unit-tested offline: retries
// are driven by the Dapr orchestrator. What these tests do prove
// is everything the retries decide — the pilot throws on every
// attempt when the pilot is unavailable, simulated by calling
// assignPilot once per attempt exactly as the runtime would, and
// compensation runs only after the attempts are exhausted. The
// live run (see README.md) is what proves the retry policy
// actually works in Dapr.
//
// Run with:
//   go test ./...
// Expected: all tests pass. If any fails, do NOT submit.

var fixedBooking = BookingInput{
	BookingID:      "BK-12",
	Toy:            "TRAIN",
	Quantity:       40,
	WrappingLine:   "WL-2",
	SleighBay:      "BAY-4",
	Pilot:          "Rudolph",
	PilotAvailable: false,
}

// runChain simulates the workflow on the pure functions: the
// four reservations in sequence, then — only if a step fails —
// the compensations for the completed steps, in reverse order
// of completion. It returns the result buildResult would
// produce, and the number of pilot attempts made.
func runChain(t *testing.T, input BookingInput) (BookingResult, int) {
	t.Helper()
	booking := reservationInput(input)
	completed := make([]string, 0, len(reservationSteps))

	stock, err := reserveStock(booking)
	if err != nil {
		return buildResult(input.BookingID, "compensated", "reserve-stock", completed, compensationsFor(completed)), 0
	}
	completed = append(completed, stock.Step)

	wrapping, err := reserveWrappingLine(booking)
	if err != nil {
		return buildResult(input.BookingID, "compensated", "reserve-wrapping-line", completed, compensationsFor(completed)), 0
	}
	completed = append(completed, wrapping.Step)

	bay, err := reserveSleighBay(booking)
	if err != nil {
		return buildResult(input.BookingID, "compensated", "reserve-sleigh-bay", completed, compensationsFor(completed)), 0
	}
	completed = append(completed, bay.Step)

	// assign-pilot: the runtime retries until the policy gives
	// up (5 attempts). Every attempt throws while the pilot is
	// unavailable, so the loop runs the full policy out.
	attempts := 0
	var pilotErr error
	var pilot ReservationResult
	for attempts < reservationRetryPolicy.MaxAttempts {
		attempts++
		pilot, pilotErr = assignPilot(booking, input.PilotAvailable)
		if pilotErr == nil {
			break
		}
	}
	if pilotErr != nil {
		// Retries exhausted: only now compensate.
		return buildResult(input.BookingID, "compensated", "assign-pilot", completed, compensationsFor(completed)), attempts
	}
	completed = append(completed, pilot.Step)
	return buildResult(input.BookingID, "booked", "", completed, nil), attempts
}

func TestReserveStock_Succeeds(t *testing.T) {
	got, err := reserveStock(reservationInput(fixedBooking))
	if err != nil {
		t.Fatal(err)
	}
	if got != (ReservationResult{Step: "reserve-stock", BookingID: "BK-12", Detail: "40 x TRAIN reserved"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestReserveWrappingLine_Succeeds(t *testing.T) {
	got, err := reserveWrappingLine(reservationInput(fixedBooking))
	if err != nil {
		t.Fatal(err)
	}
	if got.Step != "reserve-wrapping-line" || got.Detail != "wrapping line WL-2 reserved" {
		t.Fatalf("got %+v", got)
	}
}

func TestReserveSleighBay_Succeeds(t *testing.T) {
	got, err := reserveSleighBay(reservationInput(fixedBooking))
	if err != nil {
		t.Fatal(err)
	}
	if got.Step != "reserve-sleigh-bay" || got.Detail != "sleigh bay BAY-4 reserved" {
		t.Fatalf("got %+v", got)
	}
}

func TestAssignPilot_ThrowsOnEveryAttemptWhenUnavailable(t *testing.T) {
	// The pilot is unavailable: every attempt throws, so the
	// retries run out. The error is the dedicated type, and its
	// message names the pilot.
	for attempt := 1; attempt <= reservationRetryPolicy.MaxAttempts; attempt++ {
		_, err := assignPilot(reservationInput(fixedBooking), false)
		if err == nil {
			t.Fatalf("attempt %d: expected an error, got none", attempt)
		}
		if err.Error() != "pilot Rudolph unavailable" {
			t.Fatalf("attempt %d: error = %q, want %q", attempt, err.Error(), "pilot Rudolph unavailable")
		}
		var unavailableErr *PilotUnavailableError
		if !errors.As(err, &unavailableErr) {
			t.Fatalf("attempt %d: error type = %T, want *PilotUnavailableError", attempt, err)
		}
	}
}

func TestAssignPilot_SucceedsWhenAvailable(t *testing.T) {
	got, err := assignPilot(reservationInput(fixedBooking), true)
	if err != nil {
		t.Fatal(err)
	}
	if got.Step != "assign-pilot" || got.Detail != "pilot Rudolph assigned" {
		t.Fatalf("got %+v", got)
	}
}

func TestCompensationsFor_ReverseOrderOfCompletion(t *testing.T) {
	// Three steps completed, in order: the compensations run
	// last one first, one per completed step.
	got := compensationsFor([]string{"reserve-stock", "reserve-wrapping-line", "reserve-sleigh-bay"})
	want := []string{"release-sleigh-bay", "release-wrapping-line", "release-stock"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("compensations = %v, want %v", got, want)
	}
}

func TestCompensationsFor_OnlyCompletedSteps(t *testing.T) {
	// Compensation covers only the steps that completed: a step
	// that never completed (assign-pilot) gets no release, and
	// an empty completed list compensates nothing.
	if got := compensationsFor([]string{"reserve-stock"}); !reflect.DeepEqual(got, []string{"release-stock"}) {
		t.Fatalf("one completed step: compensations = %v, want [release-stock]", got)
	}
	if got := compensationsFor(nil); len(got) != 0 {
		t.Fatalf("no completed steps: compensations = %v, want []", got)
	}
}

func TestCompensationFor_NoCompensationForPilot(t *testing.T) {
	// assign-pilot never completes for this input, so there is
	// nothing to release for it.
	if _, ok := compensationFor("assign-pilot"); ok {
		t.Fatal("assign-pilot must have no compensation")
	}
}

func TestReleaseReservation_ReleasesCompletedStep(t *testing.T) {
	got, err := releaseReservation(ReleaseInput{BookingID: "BK-12", Step: "reserve-sleigh-bay"})
	if err != nil {
		t.Fatal(err)
	}
	if got != (ReleaseResult{Compensation: "release-sleigh-bay", BookingID: "BK-12", ReleasedStep: "reserve-sleigh-bay"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestReleaseReservation_UnknownStepFails(t *testing.T) {
	if _, err := releaseReservation(ReleaseInput{BookingID: "BK-12", Step: "assign-pilot"}); err == nil {
		t.Fatal("expected an error for a step with no compensation, got none")
	}
}

func TestBuildResult_CompensatedFixedInput(t *testing.T) {
	// The whole booking, end to end through the pure functions:
	// the first three reservations succeed, assign-pilot throws
	// on all 5 attempts so its retries run out, and only then
	// the three compensations run in reverse order. The booking
	// ends compensated, not failed: failed step assign-pilot,
	// completed [reserve-stock reserve-wrapping-line
	// reserve-sleigh-bay], compensations [release-sleigh-bay
	// release-wrapping-line release-stock], compensationsRun 3.
	got, attempts := runChain(t, fixedBooking)
	if attempts != reservationRetryPolicy.MaxAttempts {
		t.Fatalf("pilot attempts = %d, want %d (retries exhausted)", attempts, reservationRetryPolicy.MaxAttempts)
	}
	want := BookingResult{
		BookingID:        "BK-12",
		Status:           "compensated",
		FailedStep:       "assign-pilot",
		CompletedSteps:   []string{"reserve-stock", "reserve-wrapping-line", "reserve-sleigh-bay"},
		Compensations:    []string{"release-sleigh-bay", "release-wrapping-line", "release-stock"},
		CompensationsRun: 3,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("result = %+v, want %+v", got, want)
	}
}

func TestBuildResult_BookedWhenPilotAvailable(t *testing.T) {
	// When the pilot is available, nothing fails and nothing is
	// compensated: the booking is booked, compensationsRun 0.
	available := fixedBooking
	available.PilotAvailable = true
	got, _ := runChain(t, available)
	want := BookingResult{
		BookingID:        "BK-12",
		Status:           "booked",
		CompletedSteps:   []string{"reserve-stock", "reserve-wrapping-line", "reserve-sleigh-bay", "assign-pilot"},
		Compensations:    []string{},
		CompensationsRun: 0,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("result = %+v, want %+v", got, want)
	}
}

func TestBuildResult_CompensationsRunCountsCompensations(t *testing.T) {
	// compensationsRun is computed from the compensations that
	// ran, not hard-coded: two compensations give 2, none gives 0.
	got := buildResult("BK-12", "compensated", "assign-pilot",
		[]string{"reserve-stock", "reserve-wrapping-line"},
		[]string{"release-wrapping-line", "release-stock"})
	if got.CompensationsRun != 2 {
		t.Fatalf("compensationsRun = %d, want 2", got.CompensationsRun)
	}
	if got := buildResult("BK-12", "booked", "", []string{"reserve-stock"}, nil); got.CompensationsRun != 0 {
		t.Fatalf("compensationsRun = %d, want 0", got.CompensationsRun)
	}
}
