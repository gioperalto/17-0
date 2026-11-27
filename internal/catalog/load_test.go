package catalog

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func draftFixture() Catalog {
	t := Team{Season: 2000, Franchise: "BUF", Name: "Buffalo Bills", Roles: map[string][]Candidate{}}
	for _, role := range roles {
		t.Roles[role] = []Candidate{{ID: role + "1", Name: "Starter", Games: 3, OverallRank: 1, Rating: new(float64)}}
	}
	t.Roles["D/ST"][0].ID = "D/ST:BUF"
	t.Roles["WR"] = append(t.Roles["WR"], Candidate{ID: "WR2", Name: "Alternate", Games: 1, OverallRank: 2, Rating: new(float64), Fallback: true})
	return Catalog{Version: 1, Teams: []Team{t}}
}

func seedFixture(t *testing.T, c Catalog) (string, string) {
	t.Helper()
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	path := filepath.Join(t.TempDir(), "seed.json")
	putFile(t, path, data)
	return path, fmt.Sprintf("%x", sha256.Sum256(data))
}

func putFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func getFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestLoadSeedIndexesOrderedCandidatesAndProtectsCopies(t *testing.T) {
	fixture := draftFixture()
	fixture.Teams[0].Roles["WR"][0].Injury = &InjuryEvidence{StatRows: 3, Reports: 1, Statuses: map[string]int{"Out": 1}}
	fixture.Teams[0].Season = 2009
	seed, pin := seedFixture(t, fixture)
	idx, err := Load("", seed, pin)
	if err != nil {
		t.Fatal(err)
	}
	key := TeamKey{Season: 2009, Franchise: "BUF"}
	keys := idx.Keys()
	team, ok := idx.Team(key)
	if !reflect.DeepEqual(keys, []TeamKey{key}) || !ok || !reflect.DeepEqual(team, fixture.Teams[0]) {
		t.Fatalf("unexpected lookup: %v, %+v, %v", keys, team, ok)
	}
	keys[0].Season = 0
	wr := team.Roles["WR"]
	wr[0].Name = "changed"
	*wr[0].Rating = 100
	wr[0].Injury.Statuses["Out"] = 99
	delete(team.Roles, "QB")
	got := idx.Candidates(key, "WR")
	if !reflect.DeepEqual(got, fixture.Teams[0].Roles["WR"]) || len(idx.Candidates(key, "QB")) != 1 || idx.Keys()[0] != key {
		t.Fatalf("caller mutated the index: %+v", got)
	}
	if _, ok := idx.Team(TeamKey{}); ok || idx.Candidates(key, "unknown") != nil {
		t.Fatal("unknown team/role matched")
	}
}

func TestLoadCandidateIDSize(t *testing.T) {
	for _, tc := range []struct {
		name, id string
		valid    bool
	}{
		{"at_limit", strings.Repeat("é", 64), true},
		{"over_limit", strings.Repeat("é", 64) + "x", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := draftFixture()
			c.Teams[0].Roles["QB"][0].ID = tc.id
			seed, pin := seedFixture(t, c)
			idx, err := Load("", seed, pin)
			if tc.valid {
				if err != nil || idx.Candidates(TeamKey{Season: 2000, Franchise: "BUF"}, "QB")[0].ID != tc.id {
					t.Fatalf("ID at size limit did not round-trip: %v", err)
				}
			} else if idx != nil || err == nil || !strings.Contains(err.Error(), "candidate ID exceeds") {
				t.Fatalf("Load returned index=%t, error=%v; want candidate ID size error", idx != nil, err)
			}
		})
	}
}

func TestLoadRejectsInvalidSeed(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		mutate     func(*Catalog)
	}{
		{"version", "catalog version", func(c *Catalog) { c.Version++ }},
		{"empty", "no teams", func(c *Catalog) { c.Teams = nil }},
		{"duplicate team", "duplicate team", func(c *Catalog) { c.Teams = append(c.Teams, c.Teams[0]) }},
		{"bad franchise", "identity", func(c *Catalog) { c.Teams[0].Franchise = "NY" }},
		{"missing role", "role depth", func(c *Catalog) { delete(c.Teams[0].Roles, "QB") }},
		{"insufficient WR depth", "role depth", func(c *Catalog) { c.Teams[0].Roles["WR"] = c.Teams[0].Roles["WR"][:1] }},
		{"unknown role", "unknown role", func(c *Catalog) { c.Teams[0].Roles["FB"] = nil }},
		{"duplicate player", "duplicate candidate", func(c *Catalog) { c.Teams[0].Roles["RB"][0].ID = "QB1" }},
		{"invalid games", "summary", func(c *Catalog) { c.Teams[0].Roles["QB"][0].Games = 17 }},
		{"invalid rating", "rating", func(c *Catalog) { *c.Teams[0].Roles["QB"][0].Rating = 101 }},
		{"invalid injury counts", "injury", func(c *Catalog) {
			c.Teams[0].Season = 2009
			c.Teams[0].Roles["QB"][0].Injury = &InjuryEvidence{StatRows: 3, Reports: 18}
		}},
		{"fallback out of order", "order", func(c *Catalog) { w := c.Teams[0].Roles["WR"]; w[0], w[1] = w[1], w[0] }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := draftFixture()
			tc.mutate(&c)
			path, pin := seedFixture(t, c)
			if idx, err := Load("", path, pin); idx != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load = %v, %v; want error containing %q", idx, err, tc.want)
			}
		})
	}
	path, pin := seedFixture(t, draftFixture())
	for _, bad := range []string{"", "abc", strings.Repeat("0", 64)} {
		if idx, err := Load("", path, bad); idx != nil || err == nil || !strings.Contains(err.Error(), "checksum") {
			t.Fatalf("accepted bad pin %q: %v, %v", bad, idx, err)
		}
	}
	for _, data := range [][]byte{[]byte(`{"version":1,"typo":5,"teams":[]}`), append(getFile(t, path), []byte(`{}`)...)} {
		putFile(t, path, data)
		if idx, err := Load("", path, fmt.Sprintf("%x", sha256.Sum256(data))); idx != nil || err == nil {
			t.Fatalf("accepted invalid JSON: %v, %v", idx, err)
		}
	}
	putFile(t, path, append(getFile(t, path), ' '))
	if idx, err := Load("", path, pin); idx != nil || err == nil {
		t.Fatalf("accepted modified bytes: %v, %v", idx, err)
	}
}

func TestLoadSeedsAndRecoversWithoutClobber(t *testing.T) {
	mount := t.TempDir()
	active := filepath.Join(mount, "catalog.json")
	seed, pin := seedFixture(t, draftFixture())
	if _, err := Load(mount, "", ""); err == nil {
		t.Fatal("empty volume without seed accepted")
	}
	if _, err := Load(mount, seed, pin); err != nil {
		t.Fatal(err)
	}
	old := getFile(t, active)
	info, err := os.Stat(active)
	if err != nil {
		t.Fatal(err)
	}
	newRelease := draftFixture()
	newRelease.Teams[0].Roles["QB"][0].Name = "Replacement"
	newSeed, newPin := seedFixture(t, newRelease)
	if _, err := Load(mount, newSeed, newPin); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(active)
	if err != nil || !os.SameFile(info, after) || !info.ModTime().Equal(after.ModTime()) || !reflect.DeepEqual(old, getFile(t, active)) {
		t.Fatalf("valid volume file was rewritten: %v", err)
	}

	// Change a checksum digit while leaving valid JSON and payload intact.
	damaged := strings.Replace(string(old), pin, strings.Repeat("0", 64), 1)
	if damaged == string(old) {
		t.Fatal("mounted file does not contain the seed digest")
	}
	putFile(t, active, []byte(damaged))
	if _, err := Load(mount, newSeed, pin); err == nil || string(getFile(t, active)) != damaged {
		t.Fatalf("corrupt file was accepted or clobbered with an invalid seed: %v", err)
	}
	if _, err := Load(mount, newSeed, newPin); err != nil {
		t.Fatal(err)
	}
	key := TeamKey{Season: 2000, Franchise: "BUF"}
	idx, err := Load(mount, "", "")
	if err != nil || idx.Candidates(key, "QB")[0].Name != "Replacement" {
		t.Fatalf("recovery failed: %v", err)
	}

	// Restore the previous validated snapshot atomically and restart with the
	// newer seed. The valid rollback stays active rather than reseeding.
	backup := filepath.Join(mount, "previous.json")
	putFile(t, backup, old)
	if err := os.Rename(backup, active); err != nil {
		t.Fatal(err)
	}
	idx, err = Load(mount, newSeed, newPin)
	if err != nil || idx.Candidates(key, "QB")[0].Name != "Starter" || !reflect.DeepEqual(old, getFile(t, active)) {
		t.Fatalf("rollback failed: %v", err)
	}
	entries, err := os.ReadDir(mount)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary files leaked: %v, %v", entries, err)
	}
}

func TestLoadLegacyRequiresExactPinAndDoesNotRewrite(t *testing.T) {
	mount := t.TempDir()
	active := filepath.Join(mount, "catalog.json")
	seed, pin := seedFixture(t, draftFixture())
	raw := getFile(t, seed)
	putFile(t, active, raw)
	if _, err := Load(mount, "", ""); err == nil {
		t.Fatal("raw mounted file without a trusted checksum accepted")
	}
	if _, err := Load(mount, "", pin); err != nil || !reflect.DeepEqual(getFile(t, active), raw) {
		t.Fatalf("trusted legacy file failed or was rewritten: %v", err)
	}
}

func TestLoadRejectsSeedInsideMount(t *testing.T) {
	mount := t.TempDir()
	seed, pin := seedFixture(t, draftFixture())
	inside := filepath.Join(mount, "seed.json")
	putFile(t, inside, getFile(t, seed))
	alias := filepath.Join(t.TempDir(), "seed.json")
	if err := os.Symlink(inside, alias); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{inside, alias} {
		if _, err := Load(mount, path, pin); err == nil || !strings.Contains(err.Error(), "outside the catalog mount") {
			t.Fatalf("accepted in-volume seed: %v", err)
		}
	}
	if _, err := os.Lstat(filepath.Join(mount, "catalog.json")); !os.IsNotExist(err) {
		t.Fatalf("mounted catalog should not exist: %v", err)
	}
}

func TestLoadRejectsCaseAliasedSeedInsideMount(t *testing.T) {
	root := t.TempDir()
	mount := filepath.Join(root, "Volume")
	inside := filepath.Join(mount, "nested")
	if err := os.MkdirAll(inside, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "vOLUME", "nested")
	if _, err := os.Stat(alias); os.IsNotExist(err) {
		t.Skip("filesystem is case-sensitive")
	} else if err != nil {
		t.Fatal(err)
	}
	seed, pin := seedFixture(t, draftFixture())
	putFile(t, filepath.Join(inside, "seed.json"), getFile(t, seed))
	if _, err := Load(mount, filepath.Join(alias, "seed.json"), pin); err == nil || !strings.Contains(err.Error(), "outside the catalog mount") {
		t.Fatalf("accepted aliased in-volume seed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(mount, "catalog.json")); !os.IsNotExist(err) {
		t.Fatalf("mounted catalog should not exist: %v", err)
	}
}

func TestWriteSnapshotCleansTempFileOnRenameFailure(t *testing.T) {
	mount := t.TempDir()
	active := filepath.Join(mount, "catalog.json")
	if err := os.Mkdir(active, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeSnapshot(active, snapshot{}); err == nil {
		t.Fatal("replaced a directory with a snapshot file")
	}
	entries, err := os.ReadDir(mount)
	if err != nil || len(entries) != 1 || entries[0].Name() != "catalog.json" || !entries[0].IsDir() {
		t.Fatalf("directory changed or temporary file leaked: %v, %v", entries, err)
	}
}
