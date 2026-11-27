package nfldata

import (
	"os"
	"strings"
	"testing"
)

func TestSourceSchema(t *testing.T) {
	for _, tc := range []struct{ csv, err string }{
		{"id,name,extra\n1,A,x\n", ""},
		{"name,extra,id\nA,x,1\n", ""},
		{"id,new_name\n1,A\n", "missing column"},
		{"id,name,id\n1,A,2\n", "duplicate column"},
		{"id,name\n1\n", "wrong number of fields"},
	} {
		tab, err := readTable(strings.NewReader(tc.csv), "id name")
		if tc.err == "" {
			if err != nil || len(tab) != 1 || tab[0]["name"] != "A" {
				t.Fatalf("%q: %v %v", tc.csv, tab, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), tc.err) {
			t.Fatalf("%q: %v, want %s", tc.csv, err, tc.err)
		}
	}
}

func TestSourceFixtures(t *testing.T) {
	for path, columns := range map[string]string{"games.csv": scheduleColumns, "player.csv": playerColumns, "team.csv": teamColumns} {
		f, err := os.Open("testdata/" + path)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := readTable(f, columns)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		for _, year := range []string{"2000", "2025"} {
			found := false
			for _, r := range rows {
				if r["season"] == year {
					found = true
				}
			}
			if !found {
				t.Errorf("%s: missing %s fixture", path, year)
			}
		}
	}
}
