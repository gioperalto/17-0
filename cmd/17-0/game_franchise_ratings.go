package main

import (
	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
)

type franchiseRatingInputs struct {
	ownership, coaching                   float64
	ownershipEstimated, coachingEstimated bool
}

type gameFranchiseRatings struct {
	Overall            float64 `json:"overall"`
	Ownership          float64 `json:"ownership"`
	Talent             float64 `json:"talent"`
	Coaching           float64 `json:"coaching"`
	OwnershipEstimated bool    `json:"ownership_estimated"`
	CoachingEstimated  bool    `json:"coaching_estimated"`
}

func (api *gameAPI) franchiseRatings(key catalog.TeamKey) *gameFranchiseRatings {
	input, ok := api.franchiseRatingInputs[key]
	if !ok {
		return nil
	}
	talent, ok := draft.FranchiseTalent(api.index, key)
	if !ok {
		return nil
	}
	scores, ok := draft.FranchiseRatingsForDisplay(input.ownership, talent, input.coaching)
	if !ok {
		return nil
	}
	return &gameFranchiseRatings{
		Overall: scores.Overall, Ownership: scores.Ownership, Talent: scores.Talent, Coaching: scores.Coaching,
		OwnershipEstimated: input.ownershipEstimated, CoachingEstimated: input.coachingEstimated,
	}
}
