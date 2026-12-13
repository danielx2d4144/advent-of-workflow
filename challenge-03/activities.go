// Package main implements Advent of Workflow Challenge 03:
// "The Nice List Terminal" — external event + durable timer.
//
// One Dapr workflow scores a child's deeds. If the score lands in
// the grey band (40–60 inclusive) the workflow waits for a human
// verdict, raced against a durable timer:
//
//	score-conduct -> grey? -> wait for `verdict` event, raced
//	                         against a durable timer (30s)
//	                         event wins  -> operator's verdict
//	                         timer wins  -> default verdict (nice)
//
// Scores outside the grey band never wait: the band itself is the
// verdict. Nothing is hard-coded: the score is the sum of the deed
// points from the score-conduct activity, the band comes from the
// score, and the gift budget comes from the verdict.
package main

import (
	"fmt"

	"github.com/dapr/durabletask-go/workflow"
)

// Deed is one deed from the fixed challenge input.
type Deed struct {
	Deed   string `json:"deed"`
	Points int    `json:"points"`
}

// ChildInput is the fixed challenge input.
type ChildInput struct {
	ChildID string `json:"childId"`
	Child   string `json:"child"`
	Deeds   []Deed `json:"deeds"`
}

// Scored is the output of score-conduct: the summed score plus the
// band it falls in, carried forward with the child identity.
type Scored struct {
	ChildID string `json:"childId"`
	Child   string `json:"child"`
	Score   int    `json:"score"`
	Band    string `json:"band"`
}

// VerdictEvent is the payload of the `verdict` external event:
// { "verdict": "nice" } or { "verdict": "naughty" }.
type VerdictEvent struct {
	Verdict string `json:"verdict"`
}

// Result is the workflow output: the score, the band, the verdict,
// who decided it, and the gift budget.
type Result struct {
	ChildID    string `json:"childId"`
	Child      string `json:"child"`
	Score      int    `json:"score"`
	Band       string `json:"band"`
	Verdict    string `json:"verdict"`
	DecidedBy  string `json:"decidedBy"`
	GiftBudget int    `json:"giftBudget"`
}

// Bands, verdicts and deciders. The issue names the bands
// ("naughty", "grey", "nice"), the verdicts ("nice", "naughty")
// and the deciders ("operator", "timeout"). "score" is this
// app's decider for a run that never waits: the band itself
// decides, so no operator and no timer is involved.
const (
	BandNaughty = "naughty"
	BandGrey    = "grey"
	BandNice    = "nice"

	VerdictNice    = "nice"
	VerdictNaughty = "naughty"

	// DefaultVerdict is applied when the timer fires before any
	// verdict arrives: the benefit of the doubt, per the issue.
	DefaultVerdict = VerdictNice

	DecidedByScore    = "score"
	DecidedByOperator = "operator"
	DecidedByTimeout  = "timeout"
)

// bandForScore maps a score to its band, per the issue's table:
// below 40 naughty, 40–60 inclusive grey, above 60 nice.
func bandForScore(score int) string {
	switch {
	case score < 40:
		return BandNaughty
	case score <= 60:
		return BandGrey
	default:
		return BandNice
	}
}

// scoreConduct is the pure logic of score-conduct: return the sum
// of the deed points, plus the band that sum falls in.
func scoreConduct(input ChildInput) Scored {
	total := 0
	for _, deed := range input.Deeds {
		total += deed.Points
	}
	return Scored{
		ChildID: input.ChildID,
		Child:   input.Child,
		Score:   total,
		Band:    bandForScore(total),
	}
}

// giftBudgetForVerdict maps a verdict to its gift budget, per the
// issue: 100 for a nice verdict, 0 for a naughty one. Any other
// verdict is an error, never a silently invented budget.
func giftBudgetForVerdict(verdict string) (int, error) {
	switch verdict {
	case VerdictNice:
		return 100, nil
	case VerdictNaughty:
		return 0, nil
	default:
		return 0, fmt.Errorf("gift budget: unknown verdict %q (want %q or %q)", verdict, VerdictNice, VerdictNaughty)
	}
}

// resolveVerdict is the pure logic shared by all three ways a run
// can end: it takes the scored result, the verdict that won, and
// who decided it, and builds the workflow output. The budget is
// computed from the verdict, never hard-coded per run.
func resolveVerdict(scored Scored, verdict string, decidedBy string) (Result, error) {
	budget, err := giftBudgetForVerdict(verdict)
	if err != nil {
		return Result{}, err
	}
	return Result{
		ChildID:    scored.ChildID,
		Child:      scored.Child,
		Score:      scored.Score,
		Band:       scored.Band,
		Verdict:    verdict,
		DecidedBy:  decidedBy,
		GiftBudget: budget,
	}, nil
}

// ScoreConduct is the Dapr activity for score-conduct. It is a thin
// wrapper around scoreConduct: it reads the ChildInput and returns
// the Scored sum + band. It calls no database, HTTP endpoint or
// other service — it works only from the input.
func ScoreConduct(ctx workflow.ActivityContext) (any, error) {
	var input ChildInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}
	return scoreConduct(input), nil
}
