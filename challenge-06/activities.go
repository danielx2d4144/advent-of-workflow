// Package main implements Advent of Workflow Challenge 06:
// "Vacuum Tube Failure" — activity retry policies + Dapr state store.
//
// A Dapr workflow tests a bank of vacuum tubes in parallel and
// survives the tubes that flicker. Each `test-tube` activity has
// a retry policy declared where the workflow schedules it, and
// keeps its attempt count in a Dapr state store, so the count
// survives an app restart. After the fan-in, one more activity,
// `order-replacement`, runs with NO retry policy: it fails with
// an error that is not worth retrying, and the workflow catches
// that failure and records it in the report instead of failing:
//
//	fan out test-tube (retry policy) -> fan in
//	  -> order-replacement (no retry policy, fails, caught)
//	  -> bank report
//
// The contrast is the lesson: a retry policy is for failures
// that go away, not a blanket for every call. Nothing is
// hard-coded: the attempts come from the state store, the worn
// tubes come from the attempts, and the report comes from the
// activity results.
package main

import (
	"context"
	"fmt"
	"strconv"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

// stateStoreName is the Dapr state store `dapr init` already
// provides (Redis, named `statestore`).
const stateStoreName = "statestore"

// TubeInput is one tube from the fixed challenge input.
type TubeInput struct {
	TubeID    string `json:"tubeId"`
	FailFirst int    `json:"failFirst"`
}

// BankInput is the workflow's fixed input.
type BankInput struct {
	BankID   string      `json:"bankId"`
	Tubes    []TubeInput `json:"tubes"`
	Supplier string      `json:"supplier"`
}

// TestTubeInput is the input to test-tube. It carries the workflow
// instance ID because the activity context does not give the
// activity the instance ID (the issue allows passing it in):
// the attempt count is keyed by instance ID + tube ID, so a
// second run starts from zero.
type TestTubeInput struct {
	InstanceID string `json:"instanceId"`
	TubeID     string `json:"tubeId"`
	FailFirst  int    `json:"failFirst"`
}

// TubeResult is what test-tube returns when a tube passes.
type TubeResult struct {
	TubeID   string `json:"tubeId"`
	Attempts int    `json:"attempts"`
}

// OrderInput is the input to order-replacement.
type OrderInput struct {
	Worn     []string `json:"worn"`
	Supplier string   `json:"supplier"`
}

// FailedOrder records a replacement order that failed.
type FailedOrder struct {
	Worn   []string `json:"worn"`
	Reason string   `json:"reason"`
}

// BankReport is the workflow output.
type BankReport struct {
	BankID        string       `json:"bankId"`
	TotalAttempts int          `json:"totalAttempts"`
	Worn          []string     `json:"worn"`
	WornCount     int          `json:"wornCount"`
	FailedOrder   *FailedOrder `json:"failedOrder,omitempty"`
}

// attemptStore is the attempt count for one tube, kept in a Dapr
// state store. The interface keeps the pure logic testable
// without a sidecar; the Dapr implementation is below.
type attemptStore interface {
	getAttempts(ctx context.Context, key string) (int, error)
	saveAttempts(ctx context.Context, key string, attempts int) error
}

// daprAttemptStore is the attemptStore backed by the Dapr state
// API, through the go-sdk client.
type daprAttemptStore struct {
	client dapr.Client
}

func (s *daprAttemptStore) getAttempts(ctx context.Context, key string) (int, error) {
	item, err := s.client.GetState(ctx, stateStoreName, key, nil)
	if err != nil {
		return 0, err
	}
	if item == nil || len(item.Value) == 0 {
		return 0, nil
	}
	count, err := strconv.Atoi(string(item.Value))
	if err != nil {
		return 0, fmt.Errorf("state store: attempt count for %q is not a number: %q", key, string(item.Value))
	}
	return count, nil
}

func (s *daprAttemptStore) saveAttempts(ctx context.Context, key string, attempts int) error {
	return s.client.SaveState(ctx, stateStoreName, key, []byte(strconv.Itoa(attempts)), nil)
}

// attemptKey is the state-store key for a tube's attempt count:
// the workflow instance ID and the tube ID, so a second run
// starts from zero.
func attemptKey(instanceID, tubeID string) string {
	return instanceID + ":" + tubeID
}

// testTubeAttempt is the pure logic of test-tube, with the state
// store injected: read the count, add one and save it, then throw
// an error on the tube's first `failFirst` attempts and succeed
// on the next, returning { tubeId, attempts }.
//
// There is NO retry loop here, in the activity or in the workflow:
// retries belong to the runtime (the retry policy on the activity
// call). Each runtime retry re-invokes this function, which
// re-reads the count from the state store — that is how a
// flickering tube passes on a later attempt.
func testTubeAttempt(ctx context.Context, store attemptStore, input TestTubeInput) (TubeResult, error) {
	key := attemptKey(input.InstanceID, input.TubeID)
	attempts, err := store.getAttempts(ctx, key)
	if err != nil {
		return TubeResult{}, err
	}
	attempts++
	if err := store.saveAttempts(ctx, key, attempts); err != nil {
		return TubeResult{}, err
	}
	if attempts <= input.FailFirst {
		return TubeResult{}, fmt.Errorf("tube %s flickered on attempt %d", input.TubeID, attempts)
	}
	return TubeResult{TubeID: input.TubeID, Attempts: attempts}, nil
}

// SupplierClosedError is the dedicated error type for a failed
// replacement order. The Go SDK has no way to mark an activity
// error as non-retryable, so the workflow relies on the call
// having no retry policy (exactly what the issue allows for SDKs
// with no such mechanism) — and this type makes the failure
// unmistakable in the source.
type SupplierClosedError struct {
	Worn []string
}

func (e *SupplierClosedError) Error() string { return "supplier closed" }

// orderReplacement is the pure logic of order-replacement: when
// the supplier is `closed`, it throws an error with the message
// `supplier closed`. Any other supplier succeeds (no order is
// placed in this challenge's input — the supplier is closed).
func orderReplacement(input OrderInput) error {
	if input.Supplier == "closed" {
		return &SupplierClosedError{Worn: input.Worn}
	}
	return nil
}

// buildReport is the pure logic of the workflow's final step:
// totalAttempts is the sum of every tube's attempts; a tube that
// needed more than one attempt is worn, listed in input order;
// a failed replacement order is recorded with its reason, and
// the workflow completes rather than failing.
func buildReport(bankID string, results []TubeResult, orderErr error) BankReport {
	report := BankReport{BankID: bankID}
	for _, result := range results {
		report.TotalAttempts += result.Attempts
		if result.Attempts > 1 {
			report.Worn = append(report.Worn, result.TubeID)
		}
	}
	report.WornCount = len(report.Worn)
	if orderErr != nil {
		report.FailedOrder = &FailedOrder{Worn: report.Worn, Reason: orderErr.Error()}
	}
	return report
}

// TestTube is the Dapr activity for test-tube. It is a thin
// wrapper around testTubeAttempt: it reads the instance ID, tube
// ID and failFirst count, and runs one attempt against the Dapr
// state store. It calls no database, HTTP endpoint or other
// service except the state store — the count lives there, not in
// memory, so it survives an app restart.
func TestTube(ctx workflow.ActivityContext) (any, error) {
	var input TestTubeInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}
	client, err := dapr.NewClient()
	if err != nil {
		return nil, err
	}
	// Deliberately no client.Close(): NewClient returns the SDK's
	// shared connection, and closing it here kills the workflow
	// worker for every later activity (found in the live run).
	return testTubeAttempt(ctx.Context(), &daprAttemptStore{client: client}, input)
}

// OrderReplacement is the Dapr activity for order-replacement. It
// is a thin wrapper around orderReplacement.
func OrderReplacement(ctx workflow.ActivityContext) (any, error) {
	var input OrderInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}
	return nil, orderReplacement(input)
}
