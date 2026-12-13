package main

import (
	"reflect"
	"testing"
)

// These tests exercise the pure functions only — no Dapr sidecar,
// no Docker, no network. They are the offline check that the
// capacity maths, the manifest IDs, and the parent's totals are
// right before any live run.
//
// The child workflows themselves cannot be unit-tested offline:
// starting a child needs the Dapr orchestrator. What these tests
// do prove is everything the children and the parent decide — the
// full chain for every district and the station-wide totals,
// computed from the fixed input and the issue's rules, not
// hard-coded. The live run (see README.md) is what proves the
// children actually run as child workflows in Dapr.
//
// Run with:
//   go test ./...
// Expected: all tests pass. If any fails, do NOT submit.

var fixedPlan = PlanInput{
	PlanID: "PLAN-24",
	Districts: []DistrictInput{
		{District: "north-ridge", Households: 120},
		{District: "glacier-bay", Households: 75},
		{District: "aurora-flats", Households: 210},
	},
}

func TestLoadRoster(t *testing.T) {
	// load-roster returns the district's household count.
	for _, d := range fixedPlan.Districts {
		if got := loadRoster(d); got != d.Households {
			t.Fatalf("loadRoster(%s) = %d, want %d", d.District, got, d.Households)
		}
	}
}

func TestAllocateCapacity(t *testing.T) {
	// Households divided by 50, rounded up.
	for households, want := range map[int]int{
		0: 0, 1: 1, 49: 1, 50: 1, 51: 2,
		75: 2, 100: 2, 120: 3, 200: 4, 210: 5,
	} {
		got, err := allocateCapacity(households)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("allocateCapacity(%d) = %d, want %d", households, got, want)
		}
	}
}

func TestAllocateCapacity_NegativeErrors(t *testing.T) {
	if _, err := allocateCapacity(-1); err == nil {
		t.Fatal("negative households: expected an error, got none")
	}
}

func TestSealManifest(t *testing.T) {
	// seal-manifest returns MAN-<district>.
	for _, d := range []string{"north-ridge", "glacier-bay", "aurora-flats"} {
		if got := sealManifest(d); got != "MAN-"+d {
			t.Fatalf("sealManifest(%q) = %q, want %q", d, got, "MAN-"+d)
		}
	}
}

func TestPlanDistrict_FixedDistricts(t *testing.T) {
	// Each district's chain: 120 -> 3 loads, 75 -> 2, 210 -> 5.
	want := []DistrictPlan{
		{District: "north-ridge", Households: 120, SleighLoads: 3, ManifestID: "MAN-north-ridge"},
		{District: "glacier-bay", Households: 75, SleighLoads: 2, ManifestID: "MAN-glacier-bay"},
		{District: "aurora-flats", Households: 210, SleighLoads: 5, ManifestID: "MAN-aurora-flats"},
	}
	for i, d := range fixedPlan.Districts {
		got, err := planDistrict(d)
		if err != nil {
			t.Fatal(err)
		}
		if got != want[i] {
			t.Fatalf("planDistrict(%s) = %+v, want %+v", d.District, got, want[i])
		}
	}
}

func TestCombinePlan_FixedInput(t *testing.T) {
	// The parent's totals come from the children: 405 households,
	// 10 sleigh loads, districts in input order.
	plans := []DistrictPlan{
		{District: "north-ridge", Households: 120, SleighLoads: 3, ManifestID: "MAN-north-ridge"},
		{District: "glacier-bay", Households: 75, SleighLoads: 2, ManifestID: "MAN-glacier-bay"},
		{District: "aurora-flats", Households: 210, SleighLoads: 5, ManifestID: "MAN-aurora-flats"},
	}
	got := combinePlan("PLAN-24", plans)
	want := PlanResult{
		PlanID:           "PLAN-24",
		Districts:        plans,
		TotalHouseholds:  405,
		TotalSleighLoads: 10,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("combinePlan = %+v, want %+v", got, want)
	}
}

func TestFullChain_FixedInput(t *testing.T) {
	// The whole station-wide plan, end to end through the pure
	// functions: each district planned, then combined.
	// totalSleighLoads 10, totalHouseholds 405.
	plans := make([]DistrictPlan, 0, len(fixedPlan.Districts))
	for _, d := range fixedPlan.Districts {
		plan, err := planDistrict(d)
		if err != nil {
			t.Fatal(err)
		}
		plans = append(plans, plan)
	}
	got := combinePlan(fixedPlan.PlanID, plans)
	if got.TotalSleighLoads != 10 {
		t.Fatalf("totalSleighLoads = %d, want 10 (3 + 2 + 5)", got.TotalSleighLoads)
	}
	if got.TotalHouseholds != 405 {
		t.Fatalf("totalHouseholds = %d, want 405 (120 + 75 + 210)", got.TotalHouseholds)
	}
	if len(got.Districts) != 3 || got.Districts[0].District != "north-ridge" ||
		got.Districts[1].District != "glacier-bay" || got.Districts[2].District != "aurora-flats" {
		t.Fatalf("districts out of input order: %+v", got.Districts)
	}
}
