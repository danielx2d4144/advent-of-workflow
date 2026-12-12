// Package main implements Advent of Workflow Challenge 01:
// "The Pneumatic Letter Tube" — task chaining.
//
// One Dapr workflow, three activities, strictly in sequence:
//   extract-wishes -> check-nice-list -> assign-gift
//
// Each activity works only from the output of the one before it.
// Nothing is hard-coded: the wish codes come from a catalogue lookup,
// the nice-list score from a child lookup table, and the gift code is
// computed from the wishes + score the previous activities produced.
package main

import (
	"fmt"
	"strings"

	"github.com/dapr/durabletask-go/workflow"
)

// Letter is the fixed challenge input.
type Letter struct {
	LetterID string `json:"letterId"`
	Child    string `json:"child"`
	Text     string `json:"text"`
}

// Wishes is the output of extract-wishes: the letter's wish codes,
// in catalogue order, carried forward with the letter identity.
type Wishes struct {
	LetterID string   `json:"letterId"`
	Child    string   `json:"child"`
	Wishes   []string `json:"wishes"`
}

// Scored is the output of check-nice-list: the wishes plus the
// child's nice-list score, carried forward to gift assignment.
type Scored struct {
	LetterID  string   `json:"letterId"`
	Child     string   `json:"child"`
	Wishes    []string `json:"wishes"`
	NiceScore int      `json:"niceScore"`
}

// GiftAssignment is the workflow output.
type GiftAssignment struct {
	LetterID  string   `json:"letterId"`
	Child     string   `json:"child"`
	Wishes    []string `json:"wishes"`
	NiceScore int      `json:"niceScore"`
	GiftCode  string   `json:"giftCode"`
}

// catalogue is scanned IN ORDER: the wish codes are returned in
// catalogue order, not in the order the words appear in the letter.
var catalogue = []struct {
	keyword string
	code    string
}{
	{"bicycle", "BIK"},
	{"chemistry set", "CHM"},
	{"kite", "KIT"},
	{"puppy", "PUP"},
}

// niceList is the whole nice-list lookup. No other scores exist.
var niceList = map[string]int{
	"Ada": 92,
	"Bo":  50,
	"Cy":  31,
}

// extractWishes is the pure logic of extract-wishes: return the code
// for every catalogue keyword that appears in the letter text,
// ignoring case, in catalogue order.
func extractWishes(letter Letter) Wishes {
	lower := strings.ToLower(letter.Text)
	codes := []string{}
	for _, entry := range catalogue {
		if strings.Contains(lower, entry.keyword) {
			codes = append(codes, entry.code)
		}
	}
	return Wishes{LetterID: letter.LetterID, Child: letter.Child, Wishes: codes}
}

// checkNiceList is the pure logic of check-nice-list: look the child
// up in the table and carry the wishes forward unchanged. An unknown
// child is an error, never an invented score.
func checkNiceList(w Wishes) (Scored, error) {
	score, ok := niceList[w.Child]
	if !ok {
		return Scored{}, fmt.Errorf("check-nice-list: unknown child %q", w.Child)
	}
	return Scored{LetterID: w.LetterID, Child: w.Child, Wishes: w.Wishes, NiceScore: score}, nil
}

// digitsOnly strips everything that is not a digit, e.g. "L-0042" -> "0042".
func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// assignGift is the pure logic of assign-gift: score >= 70 earns
// GIFT-<first wish>-<digits of letterId>, otherwise
// COAL-<digits of letterId>. It works only from the Scored input
// produced by check-nice-list.
func assignGift(s Scored) (GiftAssignment, error) {
	if len(s.Wishes) == 0 {
		return GiftAssignment{}, fmt.Errorf("assign-gift: no wishes to assign a gift for")
	}
	digits := digitsOnly(s.LetterID)
	var code string
	if s.NiceScore >= 70 {
		code = "GIFT-" + s.Wishes[0] + "-" + digits
	} else {
		code = "COAL-" + digits
	}
	return GiftAssignment{
		LetterID: s.LetterID, Child: s.Child, Wishes: s.Wishes,
		NiceScore: s.NiceScore, GiftCode: code,
	}, nil
}

// ExtractWishes is the Dapr activity for step 1. It is a thin wrapper
// around extractWishes: it reads the Letter input and returns Wishes.
func ExtractWishes(ctx workflow.ActivityContext) (any, error) {
	var letter Letter
	if err := ctx.GetInput(&letter); err != nil {
		return nil, err
	}
	return extractWishes(letter), nil
}

// CheckNiceList is the Dapr activity for step 2. It reads the Wishes
// output of step 1 (not the original letter) and returns Scored.
func CheckNiceList(ctx workflow.ActivityContext) (any, error) {
	var wishes Wishes
	if err := ctx.GetInput(&wishes); err != nil {
		return nil, err
	}
	return checkNiceList(wishes)
}

// AssignGift is the Dapr activity for step 3. It reads the Scored
// output of step 2 and returns the GiftAssignment.
func AssignGift(ctx workflow.ActivityContext) (any, error) {
	var scored Scored
	if err := ctx.GetInput(&scored); err != nil {
		return nil, err
	}
	return assignGift(scored)
}
