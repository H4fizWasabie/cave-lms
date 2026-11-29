package migrations_test

import (
	"context"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/migrations"
	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

// Migration 00169 leaves each CaveHost Deployment one ticked sheet, the earliest confirmed (the first in the list when none
// is confirmed), and the database then refuses a second.
func TestADeploymentWithSeveralTickedSheetsKeepsTheEarliestConfirmedAndTheDatabaseRefusesTwo(t *testing.T) {
	ctx := context.Background()
	db, _ := testutil.NewDatabase(t)
	if err := migrations.DownTo(ctx, db, 168); err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	var learner int64
	if err := db.QueryRow(`INSERT INTO learners (name, username, email, password_hash) VALUES ('Ada', 'ada', 'ada@example.invalid', 'x') RETURNING id`).Scan(&learner); err != nil {
		t.Fatal(err)
	}
	// deployment makes a CaveHost Deployment with sheets (name, position, confirmed days ago or 0 for unconfirmed), all ticked.
	deployment := func(name string, sheets ...[3]any) {
		t.Helper()
		var id int64
		if err := db.QueryRow(`INSERT INTO deployments (learner_id, name) VALUES ($1, $2) RETURNING id`, learner, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO cavehost_deployments (deployment_id, spreadsheet_id) VALUES ($1, 'abc')`, id)
		for _, s := range sheets {
			exec(`INSERT INTO cavehost_sheets (deployment_id, name, position, ticked, rows_key, confirmed_at)
				SELECT $1::bigint, $2::text, $3::int, true, CASE WHEN $4::int > 0 THEN 'rows-' || $1::text || '-' || $2::text END,
					CASE WHEN $4::int > 0 THEN now() - make_interval(days => $4::int) END`, id, s[0], s[1], s[2])
		}
	}
	deployment("later-first", [3]any{"Sales", 0, 1}, [3]any{"Staff", 1, 5}, [3]any{"Cost", 2, 0}) // Staff was confirmed first
	deployment("none-confirmed", [3]any{"Sales", 0, 0}, [3]any{"Staff", 1, 0})
	deployment("one", [3]any{"Sales", 0, 2})

	if err := migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"later-first": "Staff", "none-confirmed": "Sales", "one": "Sales"} {
		var got []string
		rows, err := db.Query(`SELECT sh.name FROM cavehost_sheets sh JOIN deployments dep ON dep.id = sh.deployment_id
			WHERE dep.name = $1 AND sh.ticked`, name)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				t.Fatal(err)
			}
			got = append(got, n)
		}
		rows.Close()
		if len(got) != 1 || got[0] != want {
			t.Errorf("%s keeps %v ticked, want only %s", name, got, want)
		}
	}
	if _, err := db.Exec(`UPDATE cavehost_sheets SET ticked = true WHERE name = 'Cost'`); err == nil {
		t.Errorf("the database let a second sheet of a Deployment be ticked")
	}
}
