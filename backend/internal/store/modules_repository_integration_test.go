//go:build integration

package store_test

import (
	"context"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/testutil"
)

func TestModulesRepositoryNameMigration(t *testing.T) {
	testutil.SkipIfUnavailable(t)
	ctx := context.Background()
	dbURL, drop := testutil.CreateIsolatedDatabase(t, testutil.DatabaseAdminURL())
	defer drop()
	st, err := store.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	// Back to the state of an installation from before the rename.
	const oldRepo, newRepo = "Aelion-Solutions/aelion-cloud-plugins", "Aelion-Solutions/aelion-aero-modules"
	if _, err := st.Pool.Exec(ctx, `DELETE FROM goose_db_version WHERE version_id >= 12`); err != nil {
		t.Fatal(err)
	}
	stored := map[string]string{
		"aero.githubRepo":          "Aelion-Solutions/aelion-aero",
		"plugins.signs.githubRepo": oldRepo,
		"plugins.party.githubRepo": oldRepo,
		"plugins.npcs.githubRepo":  oldRepo,
		"plugins.proxy.githubRepo": "someone/aelion-cloud-plugins",
	}
	for key, value := range stored {
		if _, err := st.Pool.Exec(ctx, `INSERT INTO system_settings (id, key, value, type, category) VALUES ($1, $1, $2, 'string', 'aero')`, key, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"aero.githubRepo":          "Aelion-Solutions/aelion-aero",
		"plugins.signs.githubRepo": newRepo,
		"plugins.party.githubRepo": newRepo,
		"plugins.npcs.githubRepo":  newRepo,
		"plugins.proxy.githubRepo": "someone/aelion-cloud-plugins",
	}
	for key, value := range want {
		row, err := st.Queries.GetSetting(ctx, key)
		if err != nil || row.Value != value {
			t.Errorf("%s = %q, want %q (%v)", key, row.Value, value, err)
		}
	}
}
