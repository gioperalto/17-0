package catalog

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var buf2022 = TeamKey{2022, "BUF"}

func contextFixture() SeasonContextArtifact {
	row := SeasonContext{Season: 2022, Franchise: "BUF", CompletedGames: 16}
	for _, rival := range []string{"MIA", "NE", "NYJ"} {
		for _, side := range []string{"home", "away"} {
			row.Opponents = append(row.Opponents, OpponentContext{rival, side, -10, 17})
		}
	}
	for _, opp := range strings.Fields("CIN BAL CLE PIT KC TEN LA GB MIN DET CHI") {
		games := 17
		if opp == "CIN" {
			games = 16
		}
		row.Opponents = append(row.Opponents, OpponentContext{opp, "", 0, games})
	}
	row.Leadership = LeadershipSummary{
		Owners:    []LeadershipStint{{Name: "Owner", Title: "Owner", Source: "https://example.org/owner", FirstWeek: 1, LastWeek: 18, Games: 16}},
		Personnel: []LeadershipStint{{FirstWeek: 1, LastWeek: 18, Games: 16}},
		Coaches:   []LeadershipStint{{Name: "Coach", FirstWeek: 1, LastWeek: 18, Games: 16}},
	}
	return SeasonContextArtifact{Version: 1, Seasons: []SeasonContext{row}}
}

func contextJSON(t *testing.T, a SeasonContextArtifact) []byte {
	t.Helper()
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func contextGzip(t *testing.T, raw []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func writeContext(t *testing.T, data []byte) (string, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "context.json.gz")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path, fmt.Sprintf("%x", sha256.Sum256(data))
}

func TestLoadSeasonContext(t *testing.T) {
	artifact := contextFixture()
	path, pin := writeContext(t, contextGzip(t, contextJSON(t, artifact)))
	idx, err := LoadSeasonContext(path, pin, []TeamKey{buf2022})
	if err != nil {
		t.Fatal(err)
	}
	got, ok := idx.Lookup(buf2022)
	if !ok || !reflect.DeepEqual(got, artifact.Seasons[0]) {
		t.Fatalf("context changed during load: %+v, %t", got, ok)
	}
	got.Opponents[0].Opponent = "MUTATED"
	got.Leadership.Owners[0].Name = "MUTATED"
	got.Leadership.Personnel[0].Name = "MUTATED"
	got.Leadership.Coaches[0].Name = "MUTATED"
	again, _ := idx.Lookup(buf2022)
	if !reflect.DeepEqual(again, artifact.Seasons[0]) {
		t.Fatal("lookup exposed index data")
	}
	if _, ok := idx.Lookup(TeamKey{2001, "BUF"}); ok {
		t.Fatal("unexpected context for pre-realignment season")
	}
}

func TestLoadSeasonContextRejectsInvalidRows(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		mutate     func(*SeasonContextArtifact)
	}{
		{"version", "unsupported version", func(a *SeasonContextArtifact) { a.Version = 3 }},
		{"duplicate", "duplicate context", func(a *SeasonContextArtifact) { a.Seasons = append(a.Seasons, a.Seasons[0]) }},
		{"season", "invalid key", func(a *SeasonContextArtifact) { a.Seasons[0].Season = 2001 }},
		{"future season", "invalid key", func(a *SeasonContextArtifact) { a.Seasons[0].Season = 2026 }},
		{"alias", "invalid key", func(a *SeasonContextArtifact) { a.Seasons[0].Franchise = "OAK" }},
		{"row denominator", "completed games", func(a *SeasonContextArtifact) { a.Seasons[0].CompletedGames = 17 }},
		{"slot count", "17 opponent slots", func(a *SeasonContextArtifact) { a.Seasons[0].Opponents = a.Seasons[0].Opponents[:16] }},
		{"self", "invalid opponent", func(a *SeasonContextArtifact) { a.Seasons[0].Opponents[0].Opponent = "BUF" }},
		{"opponent alias", "invalid opponent", func(a *SeasonContextArtifact) { a.Seasons[0].Opponents[0].Opponent = "OAK" }},
		{"designation", "invalid designation", func(a *SeasonContextArtifact) { a.Seasons[0].Opponents[0].Designation = "neutral" }},
		{"duplicate home", "duplicate slot", func(a *SeasonContextArtifact) { a.Seasons[0].Opponents[1].Designation = "home" }},
		{"duplicate undesignated", "duplicate slot", func(a *SeasonContextArtifact) { a.Seasons[0].Opponents[8] = a.Seasons[0].Opponents[7] }},
		{"unpaired away", "incomplete home/away pair", func(a *SeasonContextArtifact) { a.Seasons[0].Opponents[0].Designation = "" }},
		{"opponent denominator", "completed games", func(a *SeasonContextArtifact) { a.Seasons[0].Opponents[6].CompletedGames = 17 }},
		{"conflicting margins", "inconsistent margin", func(a *SeasonContextArtifact) { a.Seasons[0].Opponents[0].PointDifferential++ }},
		{"missing role", "owners", func(a *SeasonContextArtifact) { a.Seasons[0].Leadership.Owners = nil }},
		{"incomplete role", "personnel covers", func(a *SeasonContextArtifact) { a.Seasons[0].Leadership.Personnel[0].Games-- }},
		{"impossible weeks", "invalid coaches stint", func(a *SeasonContextArtifact) { a.Seasons[0].Leadership.Coaches[0].LastWeek = 19 }},
		{"overlap", "invalid coaches stint", func(a *SeasonContextArtifact) {
			a.Seasons[0].Leadership.Coaches = []LeadershipStint{{Name: "A", FirstWeek: 1, LastWeek: 9, Games: 8}, {Name: "B", FirstWeek: 9, LastWeek: 18, Games: 8}}
		}},
		{"unnamed interim", "invalid coaches stint evidence", func(a *SeasonContextArtifact) {
			a.Seasons[0].Leadership.Coaches[0].Name = ""
			a.Seasons[0].Leadership.Coaches[0].Interim = true
		}},
		{"unsourced interim", "invalid coaches stint evidence", func(a *SeasonContextArtifact) { a.Seasons[0].Leadership.Coaches[0].Interim = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := contextFixture()
			tc.mutate(&a)
			assertContextRejected(t, contextGzip(t, contextJSON(t, a)), tc.want)
		})
	}
}

func TestLoadSeasonContextRejectsMalformedJSON(t *testing.T) {
	raw := string(contextJSON(t, contextFixture()))
	for _, tc := range []struct{ name, raw, want string }{
		{"unknown nested field", strings.Replace(raw, `"designation":"home"`, `"designation":"home","site":"somewhere"`, 1), "unknown field"},
		{"second document", raw + `{}`, "unexpected data"},
		{"missing margin", strings.Replace(raw, `"point_differential":0,`, ``, 1), "missing point differential"},
		{"null margin", strings.Replace(raw, `"point_differential":0`, `"point_differential":null`, 1), "missing point differential"},
	} {
		t.Run(tc.name, func(t *testing.T) { assertContextRejected(t, contextGzip(t, []byte(tc.raw)), tc.want) })
	}
}

func TestLoadSeasonContextRejectsInvalidGzip(t *testing.T) {
	valid := contextGzip(t, contextJSON(t, contextFixture()))
	corrupt := bytes.Clone(valid)
	corrupt[len(corrupt)-8] ^= 1 // CRC trailer, not a bad release pin.
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"not gzip", []byte("not compressed"), "gzip:"},
		{"truncated", valid[:len(valid)-1], "unexpected EOF"},
		{"bad CRC", corrupt, "invalid checksum"},
		{"trailing garbage", append(bytes.Clone(valid), 'x'), "trailing data"},
		{"second member", append(bytes.Clone(valid), contextGzip(t, nil)...), "trailing data"},
		{"compressed limit", make([]byte, maxContextGzipBytes+1), "size limit"},
		{"decompressed limit", contextGzip(t, bytes.Repeat([]byte{' '}, maxContextJSONBytes+1)), "decompressed JSON exceeds size limit"},
	} {
		t.Run(tc.name, func(t *testing.T) { assertContextRejected(t, tc.data, tc.want) })
	}
}

func TestLoadSeasonContextRequiresTrustedPin(t *testing.T) {
	// An incorrect pin must be rejected before attempting to decode gzip.
	path, pin := writeContext(t, []byte("not compressed"))
	for _, tc := range []struct{ pin, want string }{
		{"", "64-digit"}, {"not a SHA-256", "64-digit"}, {strings.Repeat("0", len(pin)), "checksum mismatch"},
	} {
		idx, err := LoadSeasonContext(path, tc.pin, []TeamKey{buf2022})
		if idx != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("wanted no index and %q, got %v", tc.want, err)
		}
	}
}

func assertContextRejected(t *testing.T, data []byte, want string) {
	t.Helper()
	path, pin := writeContext(t, data)
	idx, err := LoadSeasonContext(path, pin, []TeamKey{buf2022})
	if idx != nil || err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("wanted no index and error containing %q, got index=%t err=%v", want, idx != nil, err)
	}
}

func TestLoadSeasonContextRequiresPlayableCoverage(t *testing.T) {
	path, pin := writeContext(t, contextGzip(t, contextJSON(t, contextFixture())))
	idx, err := LoadSeasonContext(path, pin, []TeamKey{buf2022, {2022, "CIN"}})
	if idx != nil || err == nil || !strings.Contains(err.Error(), "missing playable context: 2022 CIN") {
		t.Fatalf("got index %v, err %v", idx, err)
	}
}
