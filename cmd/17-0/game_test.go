package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
)

func gameFixture(t *testing.T) http.Handler {
	t.Helper()
	c := catalog.Catalog{Version: 1}
	for _, year := range []int{2002, 2003} {
		for code, name := range map[string]string{"BUF": "Buffalo Bills", "MIA": "Miami Dolphins"} {
			team := catalog.Team{Season: year, Franchise: code, Name: name, Roles: map[string][]catalog.Candidate{}}
			for _, role := range []string{"QB", "RB", "WR", "TE", "K", "D/ST"} {
				rating := 80.0
				id := code + role
				if role == "D/ST" {
					id = "D/ST:" + code
				}
				p := catalog.Candidate{ID: id, Name: id + "-candidate", Games: 10, Average: 12.5, Floor: 5, Ceiling: 20, Rating: &rating, OverallRank: 1}
				team.Roles[role] = []catalog.Candidate{p}
				if role == "WR" {
					p.ID += "-alt"
					p.Name += "-alt"
					p.OverallRank++
					team.Roles[role] = append(team.Roles[role], p)
				}
			}
			c.Teams = append(c.Teams, team)
		}
	}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "catalog.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RAILWAY_VOLUME_MOUNT_PATH", "")
	t.Setenv("CATALOG_SEED_PATH", path)
	t.Setenv("CATALOG_SEED_SHA256", fmt.Sprintf("%x", sha256.Sum256(raw)))
	return startupHandler()
}

func postGame(t *testing.T, host, path string, data any, status int) (map[string]json.RawMessage, string) {
	t.Helper()
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, host+"/api/draft/"+path, strings.NewReader(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", host)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != status {
		t.Fatalf("%s: got %d, want %d: %s", path, res.StatusCode, status, raw)
	}
	for _, name := range []string{"Set-Cookie", "Access-Control-Allow-Origin"} {
		if res.Header.Get(name) != "" {
			t.Fatalf("unexpected %s", name)
		}
	}
	if res.Header.Get("Cache-Control") != "no-store" || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("unexpected headers: %v", res.Header)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	return obj, string(raw)
}

func TestGameStartVisibility(t *testing.T) {
	srv := httptest.NewServer(gameFixture(t))
	defer srv.Close()
	for _, mode := range []string{"standard", "pro"} {
		t.Run(mode, func(t *testing.T) {
			obj, raw := postGame(t, srv.URL, "start", map[string]string{"mode": mode}, http.StatusOK)
			if string(obj["mode"]) != fmt.Sprintf("%q", mode) || len(obj["token"]) == 0 || len(obj["draw"]) == 0 {
				t.Fatal("missing initial state")
			}
			if mode == "pro" && (obj["previews"] != nil || strings.Contains(raw, "candidate") || strings.Contains(raw, "average")) {
				t.Fatal("Pro start exposed candidate details")
			}
			if mode == "standard" && (!strings.Contains(string(obj["previews"]), "candidate") || !strings.Contains(string(obj["previews"]), `"average":12.5`)) {
				t.Fatal("Standard did not preview candidate stats")
			}
		})
	}
}
