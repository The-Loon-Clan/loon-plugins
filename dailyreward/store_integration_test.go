//go:build integration

package dailyreward

import (
	"context"
	"errors"
	"testing"

	"github.com/jmoiron/sqlx"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
	"github.com/the-loon-clan/loon-plugins/pluginapi/pgtest"
)

func testStore(t *testing.T) *PGStore {
	t.Helper()
	return NewPGStore(pgtest.SchemaDB(t, "dailyreward_store_test", migrations))
}

// Migration 002 back-fills each member's current run as claimed days: a
// streak of N ending on last_claim IS those N days. Re-running it (the
// migration is idempotent) over a row written after the schema exists is the
// same statement prod ran over its existing rows.
func TestMigrationBackfillsTheCurrentRun(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if err := s.db.WithTx(ctx, func(tx *sqlx.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO daily_rewards (user_id, last_claim, streak, longest, total_claims)
			VALUES (1, '2026-12-09', 3, 5, 9), (2, NULL, 0, 0, 0)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	sql002, err := migrations.ReadFile("migrations/002_history.sql")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // twice: idempotent
		if err := s.db.WithTx(ctx, func(tx *sqlx.Tx) error {
			_, err := tx.ExecContext(ctx, string(sql002))
			return err
		}); err != nil {
			t.Fatalf("re-run 002: %v", err)
		}
	}
	days, first, err := s.Days(ctx, 1, "2026-12-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	if first != "2026-12-07" || len(days) != 3 || days["2026-12-08"] != "claim" {
		t.Errorf("backfill: first %q days %v", first, days)
	}
	if _, first, _ := s.Days(ctx, 2, "2026-12-01", "2026-12-31"); first != "" {
		t.Errorf("a member who never claimed got history from %q", first)
	}
}

// A claim writes its day; a fill spends a card, writes its day, and re-derives
// the run and the best from the history.
func TestClaimAndFill(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	const u = int64(7)
	for _, d := range [][2]string{{"2026-12-05", "2026-12-04"}, {"2026-12-06", "2026-12-05"}, {"2026-12-08", "2026-12-07"}} {
		if _, _, ok, err := s.Claim(ctx, u, d[0], d[1]); err != nil || !ok {
			t.Fatalf("claim %s: %v %v", d[0], ok, err)
		}
	}
	if st, _ := s.Get(ctx, u); st.Streak != 1 || st.Longest != 2 {
		t.Fatalf("before fill: %+v", st)
	}
	if err := s.Fill(ctx, u, "2026-12-07", "2026-12-10", 30); !errors.Is(err, refuseNoCards) {
		t.Fatalf("fill with no cards = %v, want nocards", err)
	}
	if held, err := s.AddCards(ctx, u, 2, 20); err != nil || held != 2 {
		t.Fatalf("add cards: %d %v", held, err)
	}
	if err := s.Fill(ctx, u, "2026-12-07", "2026-12-10", 30); err != nil {
		t.Fatalf("fill: %v", err)
	}
	st, _ := s.Get(ctx, u)
	if st.Streak != 4 || st.Longest != 4 || st.Cards != 1 || st.LastClaim != "2026-12-08" || st.TotalClaims != 3 {
		t.Errorf("after fill: %+v (want streak 4, best 4, 1 card, last 12-08, claims unchanged at 3)", st)
	}
	days, _, _ := s.Days(ctx, u, "2026-12-01", "2026-12-31")
	if days["2026-12-07"] != "card" || days["2026-12-05"] != "claim" {
		t.Errorf("history = %v", days)
	}
	if err := s.Fill(ctx, u, "2026-12-07", "2026-12-10", 30); !errors.Is(err, refuseKept) {
		t.Errorf("second fill of one day = %v, want kept", err)
	}
	if err := s.Fill(ctx, u, "2026-12-04", "2026-12-10", 30); !errors.Is(err, refuseTooEarly) {
		t.Errorf("fill before the history = %v, want beforestart", err)
	}
	// Yesterday filled, then today's claim continues the run.
	if err := s.Fill(ctx, u, "2026-12-09", "2026-12-10", 30); err != nil {
		t.Fatal(err)
	}
	if streak, _, _, _ := s.Claim(ctx, u, "2026-12-10", "2026-12-09"); streak != 6 {
		t.Errorf("claim after filling yesterday: streak %d, want 6", streak)
	}
}

func TestAddCardsLimitAndSettings(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if _, err := s.AddCards(ctx, 9, 3, 3); err != nil {
		t.Fatal(err)
	}
	_, err := s.AddCards(ctx, 9, 1, 3)
	var r pluginapi.StoreRefusal
	if !errors.As(err, &r) {
		t.Errorf("over the limit = %v, want a refusal the buyer reads", err)
	}
	if st, _ := s.Get(ctx, 9); st.Cards != 3 {
		t.Errorf("cards = %d after a refused pack, want 3", st.Cards)
	}
	if err := s.SaveSetting(ctx, "fill_window_days", "7"); err != nil {
		t.Fatal(err)
	}
	if cfg, err := s.Settings(ctx); err != nil || cfg.FillWindow != 7 || cfg.MaxCards != defaultConfig().MaxCards {
		t.Errorf("settings = %+v %v", cfg, err)
	}
}
