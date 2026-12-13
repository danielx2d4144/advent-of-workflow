// Package main implements Advent of Workflow Challenge 05:
// "The District Relay" — child workflows.
//
// A parent workflow plans delivery for several districts, running
// each district's plan as a child workflow — a full workflow
// instance of its own, with its own instance ID and its own
// history. Each child runs a short chain of three activities for
// its district:
//
//	load-roster -> allocate-capacity -> seal-manifest
//
// The parent waits for all the children to finish, then builds
// the station-wide plan. Nothing is hard-coded: each district's
// numbers come from its child, and the totals come from what the
// children returned — never from the parent re-reading the input.
package main

import (
	"fmt"

	"github.com/dapr/durabletask-go/workflow"
)

// DistrictInput is one district from the fixed challenge input.
type DistrictInput struct {
	District   string `json:"district"`
	Households int    `json:"households"`
}

// PlanInput is the parent workflow's fixed input.
type PlanInput struct {
	PlanID    string          `json:"planId"`
	Districts []DistrictInput `json:"districts"`
}

// DistrictPlan is what one child workflow returns for its district.
type DistrictPlan struct {
	District    string `json:"district"`
	Households  int    `json:"households"`
	SleighLoads int    `json:"sleighLoads"`
	ManifestID  string `json:"manifestId"`
}

// PlanResult is the parent workflow's output: the station-wide plan.
type PlanResult struct {
	PlanID           string         `json:"planId"`
	Districts        []DistrictPlan `json:"districts"`
	TotalHouseholds  int            `json:"totalHouseholds"`
	TotalSleighLoads int            `json:"totalSleighLoads"`
}

// householdsPerLoad is the capacity of one sleigh load, from the
// issue: loads are the households divided by 50, rounded up.
const householdsPerLoad = 50

// loadRoster is the pure logic of load-roster: return the
// district's household count.
func loadRoster(input DistrictInput) int {
	return input.Households
}

// allocateCapacity is the pure logic of allocate-capacity: the
// households divided by 50, rounded up. Integer arithmetic does
// the rounding: (h + 49) / 50.
func allocateCapacity(households int) (int, error) {
	if households < 0 {
		return 0, fmt.Errorf("allocate-capacity: households %d is negative", households)
	}
	return (households + householdsPerLoad - 1) / householdsPerLoad, nil
}

// sealManifest is the pure logic of seal-manifest: MAN-<district>.
func sealManifest(district string) string {
	return "MAN-" + district
}

// planDistrict is the pure chain for one district, in the issue's
// order: load-roster, then allocate-capacity, then seal-manifest.
func planDistrict(input DistrictInput) (DistrictPlan, error) {
	households := loadRoster(input)
	loads, err := allocateCapacity(households)
	if err != nil {
		return DistrictPlan{}, err
	}
	return DistrictPlan{
		District:    input.District,
		Households:  households,
		SleighLoads: loads,
		ManifestID:  sealManifest(input.District),
	}, nil
}

// combinePlan is the pure logic of the parent's final step: list
// the districts in input order and sum the households and the
// sleigh loads from what the children returned.
func combinePlan(planID string, plans []DistrictPlan) PlanResult {
	result := PlanResult{PlanID: planID, Districts: plans}
	for _, plan := range plans {
		result.TotalHouseholds += plan.Households
		result.TotalSleighLoads += plan.SleighLoads
	}
	return result
}

// LoadRoster is the Dapr activity for load-roster. It is a thin
// wrapper around loadRoster: it reads the district input and
// returns the district's household count. It calls no database,
// HTTP endpoint or other service — it works only from the input.
func LoadRoster(ctx workflow.ActivityContext) (any, error) {
	var input DistrictInput
	if err := ctx.GetInput(&input); err != nil {
		return nil, err
	}
	return loadRoster(input), nil
}

// AllocateCapacity is the Dapr activity for allocate-capacity. It
// is a thin wrapper around allocateCapacity: it reads a household
// count and returns the sleigh loads that count needs.
func AllocateCapacity(ctx workflow.ActivityContext) (any, error) {
	var households int
	if err := ctx.GetInput(&households); err != nil {
		return nil, err
	}
	return allocateCapacity(households)
}

// SealManifest is the Dapr activity for seal-manifest. It is a
// thin wrapper around sealManifest: it reads a district name and
// returns its manifest ID.
func SealManifest(ctx workflow.ActivityContext) (any, error) {
	var district string
	if err := ctx.GetInput(&district); err != nil {
		return nil, err
	}
	return sealManifest(district), nil
}
