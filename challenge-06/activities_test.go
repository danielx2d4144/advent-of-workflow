package main

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

// These tests exercise the pure functions only — no Dapr sidecar,
// no Docker, no network, no state store. They are the offline
// check that the attempt counting, the worn list, the failed
// order, and the report maths are right before any live run.
//
// The retry policy itself cannot be unit-tested offline: retries
// are driven by the Dapr orchestrator. What these tests do prove
// is everything the retries decide — the attempt counts the
// runtime produces, simulated by calling testTubeAttempt once per
// attempt against an in-memory store, exactly as the runtime
// would. The live run (see README.md) is what proves the retry
// policy and the state store actually work in Dapr.
//
// Run with:
//   go test ./...
// Expected: all tests pass. If any fails, do NOT submit.

// memoryStore is the in-memory attemptStore used by the tests —
// the offline stand-in for the Dapr state store.
type memoryStore struct {
	counts map[string]int
}

func (s *memoryStore) getAttempts(_ context.Context, key string) (int, error) {
	return s.counts[key], nil
}

func (s *memoryStore) saveAttempts(_ context.Context, key string, attempts int) error {
	s.counts[key] = attempts
	return nil
}

// runTube simulates the runtime retrying test-tube until it
// passes: one call per attempt, each re-reading the count from
// the store.
func runTube(t *testing.T, store *memoryStore, input TestTubeInput) TubeResult {
	t.Helper()
	for {
		result, err := testTubeAttempt(context.Background(), store, input)
		if err == nil {
			return result
		}
	}
}

var fixedBank = BankInput{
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

func TestTestTubeAttempt_FlickersThenPasses(t *testing.T) {
	// T1 fails its first 2 attempts and passes on the 3rd, with
	// the count surviving across attempts in the store.
	store := &memoryStore{counts: map[string]int{}}
	input := TestTubeInput{InstanceID: "bank-B-3-run-1", TubeID: "T1", FailFirst: 2}

	if _, err := testTubeAttempt(context.Background(), store, input); err == nil {
		t.Fatal("attempt 1: expected a flicker error, got none")
	}
	if _, err := testTubeAttempt(context.Background(), store, input); err == nil {
		t.Fatal("attempt 2: expected a flicker error, got none")
	}
	got, err := testTubeAttempt(context.Background(), store, input)
	if err != nil {
		t.Fatal(err)
	}
	if got != (TubeResult{TubeID: "T1", Attempts: 3}) {
		t.Fatalf("attempt 3: got %+v, want {T1 3}", got)
	}
}

func TestTestTubeAttempt_NoFlickerPassesFirstTime(t *testing.T) {
	// T2 never flickers: it passes on the first attempt.
	store := &memoryStore{counts: map[string]int{}}
	got, err := testTubeAttempt(context.Background(), store,
		TestTubeInput{InstanceID: "bank-B-3-run-1", TubeID: "T2", FailFirst: 0})
	if err != nil {
		t.Fatal(err)
	}
	if got != (TubeResult{TubeID: "T2", Attempts: 1}) {
		t.Fatalf("got %+v, want {T2 1}", got)
	}
}

func TestTestTubeAttempt_CountKeyedByInstanceAndTube(t *testing.T) {
	// The count is keyed by instance ID + tube ID: a new run
	// starts from zero, and two tubes do not share a count.
	store := &memoryStore{counts: map[string]int{}}
	runTube(t, store, TestTubeInput{InstanceID: "run-1", TubeID: "T1", FailFirst: 2})
	if got := store.counts["run-1:T1"]; got != 3 {
		t.Fatalf("run-1:T1 count = %d, want 3", got)
	}
	got, err := testTubeAttempt(context.Background(), store,
		TestTubeInput{InstanceID: "run-2", TubeID: "T1", FailFirst: 2})
	if err == nil {
		t.Fatalf("run-2 first attempt: expected a flicker error, got %+v", got)
	}
	if store.counts["run-2:T1"] != 1 {
		t.Fatalf("run-2:T1 count = %d, want 1 (fresh run starts from zero)", store.counts["run-2:T1"])
	}
}

func TestOrderReplacement_ClosedSupplierFails(t *testing.T) {
	// The supplier is closed: the error message is exactly
	// "supplier closed", and it is the dedicated error type.
	err := orderReplacement(OrderInput{Worn: []string{"T1", "T3", "T5"}, Supplier: "closed"})
	if err == nil {
		t.Fatal("expected an error, got none")
	}
	if err.Error() != "supplier closed" {
		t.Fatalf("error = %q, want %q", err.Error(), "supplier closed")
	}
	var closedErr *SupplierClosedError
	if !errors.As(err, &closedErr) {
		t.Fatalf("error type = %T, want *SupplierClosedError", err)
	}
}

func TestOrderReplacement_OpenSupplierSucceeds(t *testing.T) {
	if err := orderReplacement(OrderInput{Worn: []string{"T1"}, Supplier: "open"}); err != nil {
		t.Fatalf("open supplier: expected no error, got %v", err)
	}
}

func TestBuildReport_FixedInput(t *testing.T) {
	// The whole bank, end to end through the pure functions:
	// every tube passes (T1 3 attempts, T2 1, T3 2, T4 1, T5 3,
	// T6 1), totalAttempts 11, worn [T1 T3 T5], wornCount 3, and
	// the failed order recorded with reason "supplier closed".
	store := &memoryStore{counts: map[string]int{}}
	results := make([]TubeResult, 0, len(fixedBank.Tubes))
	for _, tube := range fixedBank.Tubes {
		results = append(results, runTube(t, store, TestTubeInput{
			InstanceID: "bank-B-3-run-1", TubeID: tube.TubeID, FailFirst: tube.FailFirst,
		}))
	}
	orderErr := orderReplacement(OrderInput{Worn: []string{"T1", "T3", "T5"}, Supplier: "closed"})
	got := buildReport(fixedBank.BankID, results, orderErr)
	want := BankReport{
		BankID:        "B-3",
		TotalAttempts: 11,
		Worn:          []string{"T1", "T3", "T5"},
		WornCount:     3,
		FailedOrder:   &FailedOrder{Worn: []string{"T1", "T3", "T5"}, Reason: "supplier closed"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("report = %+v, want %+v", got, want)
	}
}

func TestBuildReport_NoFailureHasNoFailedOrder(t *testing.T) {
	// When the order succeeds, the report has no failed order.
	got := buildReport("B-3", []TubeResult{{TubeID: "T2", Attempts: 1}}, nil)
	if got.FailedOrder != nil {
		t.Fatalf("failed order = %+v, want nil", got.FailedOrder)
	}
	if got.TotalAttempts != 1 || got.WornCount != 0 {
		t.Fatalf("report = %+v, want totalAttempts 1, wornCount 0", got)
	}
}

func TestAttemptKey(t *testing.T) {
	if got := attemptKey("bank-B-3-run-1", "T1"); got != "bank-B-3-run-1:T1" {
		t.Fatalf("attemptKey = %q, want %q", got, "bank-B-3-run-1:T1")
	}
}
