package main

import (
	"reflect"
	"testing"
)

// These tests exercise the pure functions only — no Dapr sidecar,
// no Docker, no network. They are the offline check that the
// scoring, banding, verdict and budget logic is right before any
// live run.
//
// The workflow's race itself (WaitForExternalEvent vs CreateTimer
// via Select) cannot be unit-tested offline: it needs the Dapr
// orchestrator. What these tests do prove is everything the race
// decides between — both endings, computed from the fixed input
// and the issue's rules, not hard-coded per run. The live run
// (see README.md) is what proves the race works in Dapr.
//
// Run with:
//   go test ./...
// Expected: all tests pass. If any fails, do NOT submit.

var fixedInput = ChildInput{
	ChildID: "C-104",
	Child:   "Bo",
	Deeds: []Deed{
		{Deed: "shared sledge", Points: 20},
		{Deed: "fed reindeer", Points: 15},
		{Deed: "snowball at elf", Points: -10},
		{Deed: "tidied workshop", Points: 25},
	},
}

func TestScoreConduct_FixedInput(t *testing.T) {
	// 20 + 15 - 10 + 25 = 50, which is in the grey band (40–60).
	got := scoreConduct(fixedInput)
	if got.Score != 50 {
		t.Fatalf("score = %d, want 50 (20 + 15 - 10 + 25)", got.Score)
	}
	if got.Band != BandGrey {
		t.Fatalf("band = %q, want %q", got.Band, BandGrey)
	}
	if got.Child != "Bo" || got.ChildID != "C-104" {
		t.Fatalf("identity carried forward wrong: %+v", got)
	}
}

func TestBandForScore_Boundaries(t *testing.T) {
	// The issue's table: below 40 naughty, 40–60 inclusive grey,
	// above 60 nice. Both edges of the grey band are inclusive.
	for score, want := range map[int]string{
		-5: BandNaughty,
		0:  BandNaughty,
		39: BandNaughty,
		40: BandGrey,
		50: BandGrey,
		60: BandGrey,
		61: BandNice,
		90: BandNice,
	} {
		if got := bandForScore(score); got != want {
			t.Fatalf("bandForScore(%d) = %q, want %q", score, got, want)
		}
	}
}

func TestScoreConduct_EmptyDeeds(t *testing.T) {
	got := scoreConduct(ChildInput{ChildID: "C-999", Child: "Cy"})
	if got.Score != 0 || got.Band != BandNaughty {
		t.Fatalf("empty deeds: got score %d band %q, want 0 naughty", got.Score, got.Band)
	}
}

func TestGiftBudgetForVerdict(t *testing.T) {
	if got, err := giftBudgetForVerdict(VerdictNice); err != nil || got != 100 {
		t.Fatalf("nice: budget = %d, err = %v, want 100, nil", got, err)
	}
	if got, err := giftBudgetForVerdict(VerdictNaughty); err != nil || got != 0 {
		t.Fatalf("naughty: budget = %d, err = %v, want 0, nil", got, err)
	}
}

func TestGiftBudgetForVerdict_UnknownVerdictErrors(t *testing.T) {
	for _, bad := range []string{"", "maybe", "NICE", "grey"} {
		if _, err := giftBudgetForVerdict(bad); err == nil {
			t.Fatalf("verdict %q: expected an error, got none (must not invent a budget)", bad)
		}
	}
}

func TestResolveVerdict_OperatorNaughty_RunA(t *testing.T) {
	// Run A: the operator's naughty verdict wins the race.
	got, err := resolveVerdict(scoreConduct(fixedInput), VerdictNaughty, DecidedByOperator)
	if err != nil {
		t.Fatal(err)
	}
	want := Result{ChildID: "C-104", Child: "Bo", Score: 50, Band: BandGrey,
		Verdict: VerdictNaughty, DecidedBy: DecidedByOperator, GiftBudget: 0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("run A result = %+v, want %+v", got, want)
	}
}

func TestResolveVerdict_TimeoutDefaultNice_RunB(t *testing.T) {
	// Run B: the timer fires, so the default verdict (nice) applies.
	got, err := resolveVerdict(scoreConduct(fixedInput), DefaultVerdict, DecidedByTimeout)
	if err != nil {
		t.Fatal(err)
	}
	if DefaultVerdict != VerdictNice {
		t.Fatalf("default verdict = %q, want %q (benefit of the doubt)", DefaultVerdict, VerdictNice)
	}
	want := Result{ChildID: "C-104", Child: "Bo", Score: 50, Band: BandGrey,
		Verdict: VerdictNice, DecidedBy: DecidedByTimeout, GiftBudget: 100}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("run B result = %+v, want %+v", got, want)
	}
}

func TestResolveVerdict_NonGreyBandsNeedNoWait(t *testing.T) {
	// A clear score ends with the band itself as the verdict and
	// decider "score" — no operator, no timer.
	nice, err := resolveVerdict(scoreConduct(ChildInput{ChildID: "C-1", Child: "Ada",
		Deeds: []Deed{{Deed: "helped", Points: 75}}}), BandNice, DecidedByScore)
	if err != nil {
		t.Fatal(err)
	}
	if nice.Score != 75 || nice.Band != BandNice || nice.Verdict != VerdictNice ||
		nice.DecidedBy != DecidedByScore || nice.GiftBudget != 100 {
		t.Fatalf("nice run = %+v, want score 75 / nice / score / 100", nice)
	}

	naughty, err := resolveVerdict(scoreConduct(ChildInput{ChildID: "C-2", Child: "Cy",
		Deeds: []Deed{{Deed: "prank", Points: 20}}}), BandNaughty, DecidedByScore)
	if err != nil {
		t.Fatal(err)
	}
	if naughty.Score != 20 || naughty.Band != BandNaughty || naughty.Verdict != VerdictNaughty ||
		naughty.DecidedBy != DecidedByScore || naughty.GiftBudget != 0 {
		t.Fatalf("naughty run = %+v, want score 20 / naughty / score / 0", naughty)
	}
}

func TestResolveVerdict_InvalidVerdictErrors(t *testing.T) {
	if _, err := resolveVerdict(scoreConduct(fixedInput), "maybe", DecidedByOperator); err == nil {
		t.Fatal("expected an error for an unknown operator verdict, got none")
	}
}

func TestFullChain_FixedInput_RunA(t *testing.T) {
	// The whole run-A path, end to end through the pure functions:
	// score the fixed input, then apply the operator's verdict.
	scored := scoreConduct(fixedInput)
	got, err := resolveVerdict(scored, VerdictNaughty, DecidedByOperator)
	if err != nil {
		t.Fatal(err)
	}
	if got.Score != 50 || got.Band != BandGrey || got.Verdict != VerdictNaughty ||
		got.DecidedBy != DecidedByOperator || got.GiftBudget != 0 {
		t.Fatalf("full chain run A = %+v, want 50 / grey / naughty / operator / 0", got)
	}
}

func TestFullChain_FixedInput_RunB(t *testing.T) {
	// The whole run-B path: score the fixed input, then apply the
	// default verdict as the timer would.
	scored := scoreConduct(fixedInput)
	got, err := resolveVerdict(scored, DefaultVerdict, DecidedByTimeout)
	if err != nil {
		t.Fatal(err)
	}
	if got.Score != 50 || got.Band != BandGrey || got.Verdict != VerdictNice ||
		got.DecidedBy != DecidedByTimeout || got.GiftBudget != 100 {
		t.Fatalf("full chain run B = %+v, want 50 / grey / nice / timeout / 100", got)
	}
}
