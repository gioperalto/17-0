package main

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
)

func TestFranchiseRatingsDisclosure(t *testing.T) {
	gameFixture(t)
	idx, err := catalog.Load("", os.Getenv("CATALOG_SEED_PATH"), os.Getenv("CATALOG_SEED_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	api, err := newGameAPI(idx)
	if err != nil {
		t.Fatal(err)
	}
	api.franchiseRatingInputs = make(map[catalog.TeamKey]franchiseRatingInputs)
	for _, key := range idx.Keys() {
		coach := 60.0
		if key.Season == 2003 {
			coach = 80
		}
		api.franchiseRatingInputs[key] = franchiseRatingInputs{ownership: 50, coaching: coach, ownershipEstimated: true}
	}
	mux := http.NewServeMux()
	registerGame(mux, api)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	for _, mode := range []string{"standard", "pro"} {
		t.Run(mode, func(t *testing.T) {
			check := func(v map[string]json.RawMessage, complete bool) {
				t.Helper()
				if v["results"] != nil {
					t.Fatal("rating inputs must not activate season results")
				}
				payload, _, _ := strings.Cut(gameToken(t, v), ".")
				decoded, err := tokenEncoding.DecodeString(payload)
				if err != nil || strings.Contains(string(decoded), "franchise_ratings") || strings.Contains(string(decoded), "ownership") {
					t.Fatal("ratings must stay out of the continuation token")
				}
				if mode == "pro" && !complete {
					if v["franchise_ratings"] != nil {
						t.Fatal("Pro disclosed ratings before the seventh pick")
					}
					return
				}
				var pair gamePair
				var got gameFranchiseRatings
				if err := json.Unmarshal(v["franchise"], &pair); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(v["franchise_ratings"], &got); err != nil {
					t.Fatal(err)
				}
				want := gameFranchiseRatings{Ownership: 45 + 55*(20.0/45), Talent: 45 + 55*(30.0/34.5), Coaching: 45 + 55*(28.0/43), OwnershipEstimated: true}
				if pair.Season == 2003 {
					want.Coaching = 100
				}
				want.Overall = (20*want.Ownership + 35*want.Talent + 45*want.Coaching) / 100
				if math.Abs(got.Overall-want.Overall) > 1e-9 || math.Abs(got.Ownership-want.Ownership) > 1e-9 ||
					math.Abs(got.Talent-want.Talent) > 1e-9 || math.Abs(got.Coaching-want.Coaching) > 1e-9 ||
					got.OwnershipEstimated != want.OwnershipEstimated || got.CoachingEstimated != want.CoachingEstimated {
					t.Fatalf("ratings for %+v: got %+v, want %+v", pair, got, want)
				}
			}
			v, _ := postGame(t, srv.URL, "start", map[string]string{"mode": mode}, 200)
			check(v, false)
			for _, control := range []string{"franchise_team", "franchise_year", "player_year", "player_team"} {
				before := string(v["franchise_ratings"])
				v, _ = postGame(t, srv.URL, "reroll", action(v, "control", control), 200)
				check(v, false)
				if mode == "standard" && control == "franchise_year" && before == string(v["franchise_ratings"]) {
					t.Fatal("Franchise Year reroll did not refresh ratings")
				}
				if mode == "standard" && strings.HasPrefix(control, "player_") && before != string(v["franchise_ratings"]) {
					t.Fatal("Player Draw reroll changed the selected Franchise's ratings")
				}
			}
			for i, slot := range gameSlots {
				v, _ = postGame(t, srv.URL, "pick", action(v, "slot", slot.name), 200)
				check(v, i == len(gameSlots)-1)
			}
		})
	}
}
