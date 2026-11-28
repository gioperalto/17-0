package catalog

import (
	"bytes"
	"strings"
	"testing"
)

func TestLoadRatedSeasonContext(t *testing.T) {
	artifact := contextFixture()
	artifact.Version = 2
	artifact.Seasons[0].RatingInputs = &SeasonRatingInputs{Ownership: 0, Coaching: 50, CoachingEstimated: true}
	path, pin := writeContext(t, contextGzip(t, contextJSON(t, artifact)))
	idx, err := LoadSeasonContext(path, pin, []TeamKey{buf2022})
	if err != nil {
		t.Fatal(err)
	}
	row, ok := idx.Lookup(buf2022)
	if !ok || row.RatingInputs == nil || *row.RatingInputs != *artifact.Seasons[0].RatingInputs {
		t.Fatalf("ratings lost during load: %+v", row.RatingInputs)
	}
	row.RatingInputs.Ownership = 100
	again, _ := idx.Lookup(buf2022)
	if again.RatingInputs == nil || again.RatingInputs.Ownership != 0 {
		t.Fatal("ratings lookup exposed immutable index state")
	}
}

func TestLoadRatedSeasonContextRejectsMissingOrInvalidRatings(t *testing.T) {
	artifact := contextFixture()
	artifact.Version = 2
	artifact.Seasons[0].RatingInputs = &SeasonRatingInputs{Ownership: 0, Coaching: 50, CoachingEstimated: true}
	valid := contextJSON(t, artifact)
	for _, tc := range []struct{ name, from, to string }{
		{"absent set", `,"rating_inputs":{"ownership":0,"coaching":50,"ownership_estimated":false,"coaching_estimated":true}`, ``},
		{"null score", `"ownership":0`, `"ownership":null`},
		{"missing score", `"ownership":0,`, ``},
		{"high score", `"coaching":50`, `"coaching":101`},
		{"missing estimate flag", `"ownership_estimated":false,`, ``},
		{"null estimate flag", `"ownership_estimated":false`, `"ownership_estimated":null`},
		{"legacy version with scores", `"version":2`, `"version":1`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := bytes.Replace(valid, []byte(tc.from), []byte(tc.to), 1)
			if bytes.Equal(raw, valid) {
				t.Fatal("fixture did not change")
			}
			path, pin := writeContext(t, contextGzip(t, raw))
			if idx, err := LoadSeasonContext(path, pin, []TeamKey{buf2022}); idx != nil || err == nil || !strings.Contains(err.Error(), "rating inputs") {
				t.Fatalf("expected rating input rejection, got %v, %v", idx, err)
			}
		})
	}
}
