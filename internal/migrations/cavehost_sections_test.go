package migrations_test

import (
	"context"
	"testing"

	"github.com/H4fizWasabie/cave-lms/internal/migrations"
	"github.com/H4fizWasabie/cave-lms/internal/testutil"
)

// Migration 00170 leaves a Deployment free to show several sheets again, each with the blocks Cave built from it, because a page
// is one section per shown sheet (ADR 0031, amended). 00169 still ticks one of a Deployment's several before it.
func TestADeploymentMayShowSeveralSheetsAgainTheBlocksOnEachSheet(t *testing.T) {
	ctx := context.Background()
	db, _ := testutil.NewDatabase(t)
	if err := migrations.DownTo(ctx, db, 168); err != nil {
		t.Fatal(err)
	}
	var learner, id int64
	if err := db.QueryRow(`INSERT INTO learners (name, username, email, password_hash) VALUES ('Ada', 'ada', 'ada@example.invalid', 'x') RETURNING id`).
		Scan(&learner); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO deployments (learner_id, name) VALUES ($1, 'jualan-ada') RETURNING id`, learner).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO cavehost_deployments (deployment_id, spreadsheet_id) VALUES ($1, 'abc')`, id); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"Jahitan", "Bakery"} {
		if _, err := db.Exec(`INSERT INTO cavehost_sheets (deployment_id, name, position, ticked, rows_key, confirmed_at)
			VALUES ($1, $2, $3, true, 'rows-' || $2, now())`, id, name, i); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	// 00169 ticks one of the two, as it does on any Deployment with several; 00170 lets a second be shown again.
	if _, err := db.Exec(`UPDATE cavehost_sheets SET ticked = true WHERE deployment_id = $1`, id); err != nil {
		t.Fatalf("a second sheet cannot be shown again after 00170: %v", err)
	}
	// Each section keeps its own blocks, and the Deployment's single config is gone.
	if _, err := db.Exec(`UPDATE cavehost_sheets SET config = '{"blocks":[]}' WHERE name = 'Bakery'`); err != nil {
		t.Errorf("a sheet does not keep its own blocks: %v", err)
	}
	if _, err := db.Exec(`UPDATE cavehost_deployments SET config = '{}'`); err == nil {
		t.Errorf("the Deployment still holds a single config")
	}
}
