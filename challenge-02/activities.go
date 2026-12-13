// Package main implements Advent of Workflow Challenge 02:
// "Assembly Bay Seven" — fan-out / fan-in (parallel manufacture).
//
// One Dapr workflow, one `manufacture` activity per toy, all scheduled
// together, then a fan-in that combines their results into a crate
// manifest. The activity is a plain function working from the toy
// catalogue below — no database, no HTTP call, no other service.
//
// The manifest counts every toy in the crate, lists the defective
// toys in input order, and sums the weight of the toys that are NOT
// defective. A defective toy is a result, not an error: `manufacture`
// never throws for one.
package main

import (
	"fmt"

	"github.com/dapr/durabletask-go/workflow"
)

// Crate is the fixed challenge input.
type Crate struct {
	CrateID string   `json:"crateId"`
	Toys    []string `json:"toys"`
}

// ManufacturedToy is the output of one `manufacture` activity: the
// toy, its weight in grams, and whether it is defective.
type ManufacturedToy struct {
	Toy         string `json:"toy"`
	WeightGrams int    `json:"weightGrams"`
	Defective   bool   `json:"defective"`
}

// CrateManifest is the workflow output.
type CrateManifest struct {
	CrateID          string   `json:"crateId"`
	TotalToys        int      `json:"totalToys"`
	BuiltToys        int      `json:"builtToys"`
	DefectiveToys    []string `json:"defectiveToys"`
	TotalWeightGrams int      `json:"totalWeightGrams"`
}

// toyCatalogue is the whole toy catalogue from the challenge issue.
// Weight is in grams; only YOYO is defective.
var toyCatalogue = map[string]ManufacturedToy{
	"TRAIN":  {Toy: "TRAIN", WeightGrams: 1200, Defective: false},
	"DOLL":   {Toy: "DOLL", WeightGrams: 450, Defective: false},
	"KITE":   {Toy: "KITE", WeightGrams: 300, Defective: false},
	"ROBOT":  {Toy: "ROBOT", WeightGrams: 2100, Defective: false},
	"DRUM":   {Toy: "DRUM", WeightGrams: 950, Defective: false},
	"BLOCKS": {Toy: "BLOCKS", WeightGrams: 600, Defective: false},
	"PUZZLE": {Toy: "PUZZLE", WeightGrams: 350, Defective: false},
	"YOYO":   {Toy: "YOYO", WeightGrams: 80, Defective: true},
}

// manufacture is the pure logic of the `manufacture` activity: look
// one toy code up in the catalogue and return the toy, its weight and
// whether it is defective. A defective toy is returned normally —
// it is a result, not an error. An unknown toy code is an error:
// the catalogue is the whole truth and no weight may be invented.
func manufacture(toy string) (ManufacturedToy, error) {
	result, ok := toyCatalogue[toy]
	if !ok {
		return ManufacturedToy{}, fmt.Errorf("manufacture: unknown toy code %q", toy)
	}
	return result, nil
}

// buildManifest is the pure fan-in logic: build the crate manifest
// from the finished `manufacture` activity results. It works ONLY
// from those results — it never looks at the catalogue, so the
// weight cannot be recomputed or hard-coded here.
//
// `results` must be in the same order as `crate.Toys` (the workflow
// awaits the tasks in the order it scheduled them, so they are).
// The defective list keeps that input order, and the weight sums
// only the toys that are not defective.
func buildManifest(crate Crate, results []ManufacturedToy) (CrateManifest, error) {
	if len(results) != len(crate.Toys) {
		return CrateManifest{}, fmt.Errorf(
			"build-manifest: got %d manufacture results for %d toys in crate %q",
			len(results), len(crate.Toys), crate.CrateID)
	}
	manifest := CrateManifest{
		CrateID:       crate.CrateID,
		TotalToys:     len(crate.Toys),
		DefectiveToys: []string{},
	}
	for i, result := range results {
		if result.Toy != crate.Toys[i] {
			return CrateManifest{}, fmt.Errorf(
				"build-manifest: result %d is toy %q, expected %q (results out of input order)",
				i, result.Toy, crate.Toys[i])
		}
		if result.Defective {
			manifest.DefectiveToys = append(manifest.DefectiveToys, result.Toy)
			continue
		}
		manifest.BuiltToys++
		manifest.TotalWeightGrams += result.WeightGrams
	}
	return manifest, nil
}

// Manufacture is the Dapr activity: one toy per call. It is a thin
// wrapper around manufacture — it reads one toy code as its input
// and returns that toy's weight and defective flag.
func Manufacture(ctx workflow.ActivityContext) (any, error) {
	var toy string
	if err := ctx.GetInput(&toy); err != nil {
		return nil, err
	}
	return manufacture(toy)
}
