package simulation

import (
	"encoding/binary"
	"reflect"
	"testing"
)

func injuryTestSeed(i int) (seed [32]byte) {
	binary.BigEndian.PutUint64(seed[:], uint64(i))
	return seed
}

func TestGenerateAbsencesMissingHistoryUsesBaseline(t *testing.T) {
	const seasons = 4096
	roster := []AvailabilityPlayer{
		{ID: "qb", Role: "QB"}, {ID: "rb", Role: "RB"},
		{ID: "wr1", Role: "WR1"}, {ID: "wr2", Role: "WR2"}, {ID: "te", Role: "TE"}, {ID: "k", Role: "K"},
		{ID: "dst", Role: "D/ST", InjuryWeeks: Games, ReportedWeeks: Games},
	}
	var empty, qb, rb int
	for i := range seasons {
		absences, err := GenerateAbsences(injuryTestSeed(i), roster)
		if err != nil {
			t.Fatal(err)
		}
		if len(absences) == 0 {
			empty++
		}
		var qbMissed, rbMissed bool
		for _, a := range absences {
			switch a.PlayerID {
			case "qb":
				qbMissed = true
			case "rb":
				rbMissed = true
			case "dst":
				t.Fatalf("D/ST should never generate an absence: %+v", a)
			}
		}
		if qbMissed {
			qb++
		}
		if rbMissed {
			rb++
		}
	}
	t.Logf("%d seeds: healthy %d, QB event %d, RB event %d", seasons, empty, qb, rb)
	if empty < seasons/5 || empty > 2*seasons/5 || qb < seasons/10 || qb > seasons/5 || rb < seasons/5 || rb > seasons/3 {
		t.Fatal("missing-history frequencies outside provisional game-design ranges")
	}
}

func TestGenerateAbsencesHistoricalEvidence(t *testing.T) {
	var baseline, moderate, strong int
	for i := range 2048 {
		seed := injuryTestSeed(i)
		generate := func(injuries, reports int) []Absence {
			t.Helper()
			got, err := GenerateAbsences(seed, []AvailabilityPlayer{{ID: "qb", Role: "QB", InjuryWeeks: injuries, ReportedWeeks: reports}})
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		base, sparse, noSignal := generate(0, 0), generate(3, 3), generate(0, 17)
		if !reflect.DeepEqual(base, sparse) || !reflect.DeepEqual(base, noSignal) {
			t.Fatalf("seed %d: sparse evidence or absent positive signal changed baseline", i)
		}
		mid, high := generate(4, 12), generate(12, 12)
		if len(base) > 0 {
			baseline++
		}
		if len(mid) > 0 {
			moderate++
		}
		if len(high) > 0 {
			strong++
		}
		if (len(base) > 0 && (len(mid) == 0 || mid[0].FirstMissed > base[0].FirstMissed)) ||
			(len(mid) > 0 && (len(high) == 0 || high[0].FirstMissed > mid[0].FirstMissed)) {
			t.Fatalf("seed %d: more positive evidence delayed the first onset", i)
		}
	}
	t.Logf("2048 seeds: baseline %d, moderate %d, strong %d", baseline, moderate, strong)
	if !(baseline < moderate && moderate < strong) {
		t.Fatal("stronger evidence did not increase season event frequency")
	}
}

func TestGenerateAbsencesDurationsProduceValidTimelines(t *testing.T) {
	roster := []AvailabilityPlayer{{ID: "rb", Role: "RB", InjuryWeeks: 17, ReportedWeeks: 17}}
	var count [5]int
	var extendsSeason bool
	for i := range 4096 {
		absences, err := GenerateAbsences(injuryTestSeed(i), roster)
		if err != nil {
			t.Fatal(err)
		}
		timeline, err := BuildAvailability(absences)
		if err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
		var missed int
		for _, a := range absences {
			if a.Duration < 1 || a.Duration > 4 {
				t.Fatalf("invalid duration: %+v", a)
			}
			count[a.Duration]++
			missed += min(a.Duration, Games+1-a.FirstMissed)
			extendsSeason = extendsSeason || a.FirstMissed+a.Duration-1 > Games
		}
		for _, players := range timeline {
			missed -= len(players)
		}
		if missed != 0 {
			t.Fatalf("seed %d: season timeline omitted or added missed games", i)
		}
	}
	t.Logf("durations (1–4 games): %v", count[1:])
	if !(count[1] > count[2] && count[2] > count[3] && count[3] > count[4] && count[4] > 0) || !extendsSeason {
		t.Fatal("expected decreasing duration frequencies and some absences extending beyond Game 17")
	}
}

func TestGenerateAbsencesReplaysIndependentOfRosterOrder(t *testing.T) {
	a := AvailabilityPlayer{ID: "a", Role: "WR1", InjuryWeeks: 17, ReportedWeeks: 17}
	b := AvailabilityPlayer{ID: "b", Role: "WR2", InjuryWeeks: 17, ReportedWeeks: 17}
	generate := func(seed [32]byte, roster ...AvailabilityPlayer) []Absence {
		t.Helper()
		out, err := GenerateAbsences(seed, roster)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for i := range 256 {
		seed := injuryTestSeed(i)
		got := generate(seed, a, b)
		if !reflect.DeepEqual(got, generate(seed, a, b)) || !reflect.DeepEqual(got, generate(seed, b, a)) {
			t.Fatalf("seed %d: replay changed with roster order", i)
		}
		for j := 1; j < len(got); j++ {
			prev, next := got[j-1], got[j]
			if prev.FirstMissed > next.FirstMissed || (prev.FirstMissed == next.FirstMissed && prev.PlayerID >= next.PlayerID) {
				t.Fatalf("seed %d: absences out of chronological order: %v", i, got)
			}
		}
	}
}

func TestGenerateAbsencesDrawsAreIsolatedByPlayer(t *testing.T) {
	a := AvailabilityPlayer{ID: "a", Role: "WR", InjuryWeeks: 17, ReportedWeeks: 17}
	b := AvailabilityPlayer{ID: "b", Role: "WR", InjuryWeeks: 17, ReportedWeeks: 17}
	var different bool
	for i := range 256 {
		seed := injuryTestSeed(i)
		got, err := GenerateAbsences(seed, []AvailabilityPlayer{a, b})
		if err != nil {
			t.Fatal(err)
		}
		var left, right []Absence
		for _, absence := range got {
			switch absence.PlayerID {
			case a.ID:
				left = append(left, absence)
			case b.ID:
				absence.PlayerID = a.ID
				right = append(right, absence)
			}
		}
		alone, err := GenerateAbsences(seed, []AvailabilityPlayer{a})
		if err != nil || !reflect.DeepEqual(left, alone) {
			t.Fatalf("seed %d: adding another player changed player a's timeline: %v", i, err)
		}
		different = different || !reflect.DeepEqual(left, right)
	}
	if !different {
		t.Fatal("different player IDs shared the same draws")
	}
}

func TestGenerateAbsencesRejectsInvalidRoster(t *testing.T) {
	valid := AvailabilityPlayer{ID: "qb", Role: "QB"}
	for name, player := range map[string]AvailabilityPlayer{
		"duplicate ID":            valid,
		"blank ID":                {ID: " 	", Role: "QB"},
		"unknown role":            {ID: "other", Role: "OT"},
		"negative reports":        {ID: "other", Role: "QB", ReportedWeeks: -1},
		"negative injury weeks":   {ID: "other", Role: "QB", InjuryWeeks: -1},
		"injuries exceed reports": {ID: "other", Role: "QB", InjuryWeeks: 2, ReportedWeeks: 1},
		"reports exceed season":   {ID: "other", Role: "QB", ReportedWeeks: Games + 1},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := GenerateAbsences(injuryTestSeed(0), []AvailabilityPlayer{valid, player})
			if err == nil || len(got) != 0 {
				t.Fatalf("expected error and no partial timeline, got %v, %v", got, err)
			}
		})
	}
}
