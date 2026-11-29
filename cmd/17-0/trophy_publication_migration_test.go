package main

import (
	"context"
	"testing"
)

func TestPostgresTrophyPublicationPreservesPrivateV3Imports(t *testing.T) {
	dsn := accountTestDSN(t)
	before, mux := accountTestOpen(t, dsn)
	handle, cookie := socialTestPlayer(t, mux)
	// Reconstruct the immediately preceding schema in the isolated test DB.
	if _, err := before.db.Exec(`
		ALTER TABLE player_trophies DROP COLUMN browser_published_at;
		DELETE FROM account_schema_version WHERE version = 4;`); err != nil {
		t.Fatal(err)
	}
	if _, err := before.db.Exec(`INSERT INTO player_trophies (player_id, achievement_id, verified_at)
		SELECT id, 'sixteen', NULL FROM players WHERE handle = $1
		UNION ALL SELECT id, 'perfect', now() FROM players WHERE handle = $1`, handle); err != nil {
		t.Fatal(err)
	}
	after, mux := accountTestOpen(t, dsn)
	if err := migrateSocial(context.Background(), after.db); err != nil {
		t.Fatal(err)
	}
	registerSocial(mux, after, nil)
	profile := h2hRequest[struct{ Badges []publicBadge }](t, mux, "GET", "/api/h2h/profiles/"+handle, nil, nil, 200)
	if len(profile.Badges) != 1 || profile.Badges[0].ID != "perfect" || profile.Badges[0].Source != "server" {
		t.Fatalf("public badges after upgrade: %+v", profile.Badges)
	}
	private := h2hRequest[[]struct{ ID, Source string }](t, mux, "GET", "/api/identity/trophies?handle="+handle, nil, cookie, 200)
	for _, badge := range private {
		if badge.ID == "sixteen" && badge.Source == "legacy" {
			return
		}
	}
	t.Fatal("private import was lost during upgrade")
}
