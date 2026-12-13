package main

import (
	"reflect"
	"testing"
)

// These tests exercise the pure activity / fan-in logic only — no
// Dapr sidecar, no Docker, no network. They are the offline check
// that the manufacture catalogue, the defective handling and the
// manifest aggregation are right before any live run.
//
// Run with:
//   go test ./...
// Expected: all tests pass. If any fails, do NOT submit.

func TestManufacture_EachToyWeightAndDefective(t *testing.T) {
	// The whole catalogue, straight from the challenge issue.
	cases := []struct {
		toy       string
		weight    int
		defective bool
	}{
		{"TRAIN", 1200, false},
		{"DOLL", 450, false},
		{"KITE", 300, false},
		{"ROBOT", 2100, false},
		{"DRUM", 950, false},
		{"BLOCKS", 600, false},
		{"PUZZLE", 350, false},
		{"YOYO", 80, true},
	}
	for _, tc := range cases {
		got, err := manufacture(tc.toy)
		if err != nil {
			t.Fatalf("manufacture(%q): unexpected error: %v", tc.toy, err)
		}
		if got.WeightGrams != tc.weight {
			t.Errorf("manufacture(%q) weight = %d, want %d", tc.toy, got.WeightGrams, tc.weight)
		}
		if got.Defective != tc.defective {
			t.Errorf("manufacture(%q) defective = %v, want %v", tc.toy, got.Defective, tc.defective)
		}
		if got.Toy != tc.toy {
			t.Errorf("manufacture(%q) toy = %q, want %q", tc.toy, got.Toy, tc.toy)
		}
	}
}

func TestManufacture_DefectiveIsResultNotError(t *testing.T) {
	// YOYO is defective — that is a result, not an error. The
	// activity must never throw for a defective toy.
	got, err := manufacture("YOYO")
	if err != nil {
		t.Fatalf("manufacture(YOYO) must not error for a defective toy: %v", err)
	}
	if !got.Defective || got.WeightGrams != 80 {
		t.Fatalf("manufacture(YOYO) = %+v, want defective=true, weight 80", got)
	}
}

func TestManufacture_UnknownToyErrors(t *testing.T) {
	if _, err := manufacture("SPACESHIP"); err == nil {
		t.Fatal("expected an error for an unknown toy code, got none (must not invent a weight)")
	}
}

func TestBuildManifest_FixedInput(t *testing.T) {
	// The fixed crate, manufactured in input order — exactly what
	// the workflow's fan-in hands buildManifest.
	results := []ManufacturedToy{
		{Toy: "TRAIN", WeightGrams: 1200, Defective: false},
		{Toy: "DOLL", WeightGrams: 450, Defective: false},
		{Toy: "KITE", WeightGrams: 300, Defective: false},
		{Toy: "ROBOT", WeightGrams: 2100, Defective: false},
		{Toy: "YOYO", WeightGrams: 80, Defective: true},
		{Toy: "DRUM", WeightGrams: 950, Defective: false},
	}
	got, err := buildManifest(challengeCrate, results)
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalToys != 6 {
		t.Errorf("totalToys = %d, want 6", got.TotalToys)
	}
	if got.BuiltToys != 5 {
		t.Errorf("builtToys = %d, want 5", got.BuiltToys)
	}
	if !reflect.DeepEqual(got.DefectiveToys, []string{"YOYO"}) {
		t.Errorf("defectiveToys = %v, want [YOYO]", got.DefectiveToys)
	}
	// Hand-worked: 1200 + 450 + 300 + 2100 + 950 = 5000.
	// YOYO (80 g) is defective, so its weight is NOT counted.
	if got.TotalWeightGrams != 5000 {
		t.Errorf("totalWeightGrams = %d, want 5000", got.TotalWeightGrams)
	}
	if got.CrateID != "CR-7" {
		t.Errorf("crateId = %q, want %q", got.CrateID, "CR-7")
	}
}

func TestBuildManifest_DefectiveOrderIsInputOrder(t *testing.T) {
	// Two defective toys: the list must keep input order, and
	// neither defective weight may be counted.
	crate := Crate{CrateID: "CR-9", Toys: []string{"YOYO", "TRAIN", "YOYO", "DOLL"}}
	results := []ManufacturedToy{
		{Toy: "YOYO", WeightGrams: 80, Defective: true},
		{Toy: "TRAIN", WeightGrams: 1200, Defective: false},
		{Toy: "YOYO", WeightGrams: 80, Defective: true},
		{Toy: "DOLL", WeightGrams: 450, Defective: false},
	}
	got, err := buildManifest(crate, results)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.DefectiveToys, []string{"YOYO", "YOYO"}) {
		t.Errorf("defectiveToys = %v, want [YOYO YOYO] in input order", got.DefectiveToys)
	}
	if got.TotalWeightGrams != 1650 {
		t.Errorf("totalWeightGrams = %d, want 1650 (1200 + 450)", got.TotalWeightGrams)
	}
	if got.TotalToys != 4 || got.BuiltToys != 2 {
		t.Errorf("totalToys/builtToys = %d/%d, want 4/2", got.TotalToys, got.BuiltToys)
	}
}

func TestBuildManifest_NoDefective(t *testing.T) {
	crate := Crate{CrateID: "CR-1", Toys: []string{"BLOCKS", "PUZZLE"}}
	results := []ManufacturedToy{
		{Toy: "BLOCKS", WeightGrams: 600, Defective: false},
		{Toy: "PUZZLE", WeightGrams: 350, Defective: false},
	}
	got, err := buildManifest(crate, results)
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalWeightGrams != 950 {
		t.Errorf("totalWeightGrams = %d, want 950 (600 + 350)", got.TotalWeightGrams)
	}
	if len(got.DefectiveToys) != 0 {
		t.Errorf("defectiveToys = %v, want empty", got.DefectiveToys)
	}
	if got.BuiltToys != 2 {
		t.Errorf("builtToys = %d, want 2", got.BuiltToys)
	}
}

func TestBuildManifest_WrongResultCountErrors(t *testing.T) {
	// Fewer results than toys: the manifest must not be built from
	// an incomplete fan-in.
	_, err := buildManifest(challengeCrate, []ManufacturedToy{
		{Toy: "TRAIN", WeightGrams: 1200, Defective: false},
	})
	if err == nil {
		t.Fatal("expected an error for a mismatched result count, got none")
	}
}

func TestBuildManifest_ResultsOutOfOrderErrors(t *testing.T) {
	// Results must line up with the input order; a shuffled fan-in
	// is a bug, not something to silently accept.
	results := []ManufacturedToy{
		{Toy: "DOLL", WeightGrams: 450, Defective: false},
		{Toy: "TRAIN", WeightGrams: 1200, Defective: false},
		{Toy: "KITE", WeightGrams: 300, Defective: false},
		{Toy: "ROBOT", WeightGrams: 2100, Defective: false},
		{Toy: "YOYO", WeightGrams: 80, Defective: true},
		{Toy: "DRUM", WeightGrams: 950, Defective: false},
	}
	if _, err := buildManifest(challengeCrate, results); err == nil {
		t.Fatal("expected an error for results out of input order, got none")
	}
}

func TestFullChain_FixedInput(t *testing.T) {
	// The whole fan-out/fan-in, function by function, exactly as the
	// workflow runs it: manufacture each toy, then build the
	// manifest from the results. (The parallel scheduling itself is
	// a Dapr concern and is only proven by a live run.)
	results := make([]ManufacturedToy, 0, len(challengeCrate.Toys))
	for _, toy := range challengeCrate.Toys {
		result, err := manufacture(toy)
		if err != nil {
			t.Fatalf("manufacture(%q): %v", toy, err)
		}
		results = append(results, result)
	}
	manifest, err := buildManifest(challengeCrate, results)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.TotalWeightGrams != 5000 {
		t.Fatalf("totalWeightGrams = %d, want 5000", manifest.TotalWeightGrams)
	}
	if !reflect.DeepEqual(manifest.DefectiveToys, []string{"YOYO"}) {
		t.Fatalf("defectiveToys = %v, want [YOYO]", manifest.DefectiveToys)
	}
	if manifest.TotalToys != 6 || manifest.BuiltToys != 5 {
		t.Fatalf("totalToys/builtToys = %d/%d, want 6/5", manifest.TotalToys, manifest.BuiltToys)
	}
}
