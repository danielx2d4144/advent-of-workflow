package main

import (
	"time"

	"github.com/dapr/durabletask-go/workflow"
)

// verdictTimeout is the durable timer the `verdict` event is raced
// against. The issue lets the builder pick anything between ten
// seconds and two minutes ("it does not change the numbers").
// 30 seconds is easy to demo: long enough to raise the event by
// hand for run A, short enough that run B finishes quickly.
//
// This is a constant duration handed to CreateTimer — not a sleep,
// not a clock read. The orchestrator stays deterministic and
// replay-safe.
const verdictTimeout = 30 * time.Second

// NiceListWorkflow is the Challenge 03 orchestrator: external event
// + durable timer.
//
//	score-conduct -> band? -> naughty/nice: verdict is the band, done
//	                       -> grey: wait for `verdict`, raced
//	                                against a durable timer
//
// The race is the SDK's own primitives, exactly as the issue
// requires:
//
//   - ctx.WaitForExternalEvent("verdict", -1): the SDK's
//     wait-for-external-event call. The -1 timeout means "wait
//     indefinitely" — the timeout is NOT smuggled in here, because
//     the timeout must be a separate durable timer the reviewer
//     can see in the Event History.
//   - ctx.CreateTimer(verdictTimeout): a durable timer created
//     through the SDK.
//   - ctx.Select(eventTask, timerTask): blocks until the first of
//     the two completes and returns its index. Whichever happens
//     first wins. If both complete in the same replayed batch,
//     Select's tie-break (lowest index wins) gives the operator's
//     event the win — a verdict that arrived is used, not thrown
//     away.
//
// There is no polling loop and no sleep anywhere in the workflow
// or the activity. If the app stops while the workflow waits, the
// wait carries on when it restarts: both the event wait and the
// timer are durable, recorded in the workflow history.
func NiceListWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var input ChildInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}

	// Step 1: score the deeds. The score comes from this activity.
	var scored Scored
	if err := ctx.CallActivity(ScoreConduct, workflow.WithActivityInput(input)).Await(&scored); err != nil {
		return nil, err
	}

	// Only the grey band waits. A clear naughty/nice score ends
	// here, with the band itself as the verdict.
	if scored.Band != BandGrey {
		return resolveVerdict(scored, scored.Band, DecidedByScore)
	}

	// Grey band: race the operator's verdict against the timer.
	eventTask := ctx.WaitForExternalEvent("verdict", -1)
	timerTask := ctx.CreateTimer(verdictTimeout)

	winner, err := ctx.Select(eventTask, timerTask)
	if err != nil {
		return nil, err
	}

	if winner == 0 {
		// The verdict arrived first: use the operator's verdict.
		var event VerdictEvent
		if err := eventTask.Await(&event); err != nil {
			return nil, err
		}
		return resolveVerdict(scored, event.Verdict, DecidedByOperator)
	}

	// The timer fired first: apply the default verdict (nice —
	// the benefit of the doubt) and carry on. The losing event
	// task is not re-waited: this workflow ends here, so there is
	// no later Select it could hang (see the SDK's note on losing
	// WaitForExternalEvent tasks — it matters only when the same
	// event name is waited on again, which this workflow never does).
	if err := timerTask.Await(nil); err != nil {
		return nil, err
	}
	return resolveVerdict(scored, DefaultVerdict, DecidedByTimeout)
}
