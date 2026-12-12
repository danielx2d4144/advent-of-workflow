package main

import (
	"reflect"
	"testing"
)

// These tests exercise the three pure activity functions only — no
// Dapr sidecar, no Docker, no network. They are the offline check
// that the chaining logic is right before any live run.
//
// STATUS 12 Dec 2026: NOT RUN. `go` is not installed in this
// workspace and the Go toolchain download was not extracted, pending
// an explicit go-ahead (see README.md, "Live-run status"). Run with:
//   go test ./...
// Expected: all tests pass. If any fails, do NOT submit.

func TestExtractWishes_FixedInput(t *testing.T) {
	got := extractWishes(Letter{
		LetterID: "L-0042",
		Child:    "Ada",
		Text:     "Dear Santa, I would like a Bicycle, a Chemistry Set and a puppy. Love, Ada",
	})
	// Catalogue order (bicycle, chemistry set, puppy), not letter order.
	want := []string{"BIK", "CHM", "PUP"}
	if !reflect.DeepEqual(got.Wishes, want) {
		t.Fatalf("wishes = %v, want %v", got.Wishes, want)
	}
	if got.Child != "Ada" || got.LetterID != "L-0042" {
		t.Fatalf("identity carried forward wrong: %+v", got)
	}
}

func TestExtractWishes_CatalogueOrderNotLetterOrder(t *testing.T) {
	// "puppy" appears first in the text, "bicycle" last — the codes
	// must still come back in catalogue order.
	got := extractWishes(Letter{
		LetterID: "L-0001", Child: "Bo",
		Text: "a puppy and a bicycle please",
	})
	want := []string{"BIK", "PUP"}
	if !reflect.DeepEqual(got.Wishes, want) {
		t.Fatalf("wishes = %v, want %v (catalogue order)", got.Wishes, want)
	}
}

func TestExtractWishes_CaseInsensitiveAndPhrase(t *testing.T) {
	got := extractWishes(Letter{
		LetterID: "L-0002", Child: "Cy",
		Text: "I want a CHEMISTRY SET and a Kite",
	})
	want := []string{"CHM", "KIT"}
	if !reflect.DeepEqual(got.Wishes, want) {
		t.Fatalf("wishes = %v, want %v", got.Wishes, want)
	}
}

func TestCheckNiceList_AdaScores92(t *testing.T) {
	got, err := checkNiceList(Wishes{
		LetterID: "L-0042", Child: "Ada", Wishes: []string{"BIK", "CHM", "PUP"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.NiceScore != 92 {
		t.Fatalf("niceScore = %d, want 92", got.NiceScore)
	}
	// Wishes are carried forward unchanged, not re-extracted.
	if !reflect.DeepEqual(got.Wishes, []string{"BIK", "CHM", "PUP"}) {
		t.Fatalf("wishes changed by check-nice-list: %v", got.Wishes)
	}
}

func TestCheckNiceList_OtherChildren(t *testing.T) {
	for child, want := range map[string]int{"Bo": 50, "Cy": 31} {
		got, err := checkNiceList(Wishes{LetterID: "L-0000", Child: child, Wishes: []string{"KIT"}})
		if err != nil {
			t.Fatal(err)
		}
		if got.NiceScore != want {
			t.Fatalf("%s niceScore = %d, want %d", child, got.NiceScore, want)
		}
	}
}

func TestCheckNiceList_UnknownChildErrors(t *testing.T) {
	if _, err := checkNiceList(Wishes{LetterID: "L-0000", Child: "Zoe", Wishes: []string{"KIT"}}); err == nil {
		t.Fatal("expected an error for an unknown child, got none (must not invent a score)")
	}
}

func TestAssignGift_NiceChildGetsGift(t *testing.T) {
	got, err := assignGift(Scored{
		LetterID: "L-0042", Child: "Ada",
		Wishes: []string{"BIK", "CHM", "PUP"}, NiceScore: 92,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.GiftCode != "GIFT-BIK-0042" {
		t.Fatalf("giftCode = %q, want %q", got.GiftCode, "GIFT-BIK-0042")
	}
	if got.NiceScore != 92 {
		t.Fatalf("niceScore = %d, want 92", got.NiceScore)
	}
}

func TestAssignGift_LowScoreGetsCoal(t *testing.T) {
	// Bo scores 50 (< 70): first wish is KIT, but a low score means coal.
	got, err := assignGift(Scored{
		LetterID: "L-0001", Child: "Bo",
		Wishes: []string{"KIT"}, NiceScore: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.GiftCode != "COAL-0001" {
		t.Fatalf("giftCode = %q, want %q", got.GiftCode, "COAL-0001")
	}
}

func TestAssignGift_NoWishesErrors(t *testing.T) {
	if _, err := assignGift(Scored{
		LetterID: "L-0000", Child: "Ada", Wishes: nil, NiceScore: 92,
	}); err == nil {
		t.Fatal("expected an error when there are no wishes, got none (must not index wishes[0])")
	}
}

func TestFullChain_FixedInput(t *testing.T) {
	// The whole chain, function by function, exactly as the workflow
	// runs it: extract -> nice-list -> gift.
	wishes := extractWishes(challengeLetter)
	scored, err := checkNiceList(wishes)
	if err != nil {
		t.Fatal(err)
	}
	gift, err := assignGift(scored)
	if err != nil {
		t.Fatal(err)
	}
	if gift.NiceScore != 92 || gift.GiftCode != "GIFT-BIK-0042" {
		t.Fatalf("chain result = niceScore %d, gift %q; want 92 and GIFT-BIK-0042",
			gift.NiceScore, gift.GiftCode)
	}
	if !reflect.DeepEqual(gift.Wishes, []string{"BIK", "CHM", "PUP"}) {
		t.Fatalf("chain wishes = %v, want [BIK CHM PUP]", gift.Wishes)
	}
}
