package creators

import "testing"

// Called from TestCreatorsMySQL with the same initially empty, isolated schema.
func testMilestones(t *testing.T, s *Store) {
	t.Helper()
	ctx := t.Context()
	exec := func(query string) {
		t.Helper()
		if _, err := s.db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	check := func() *Milestones {
		t.Helper()
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		m := milestones(ctx, tx, "1")
		if m == nil {
			t.Fatal("missing core creator milestones")
		}
		return m
	}
	exec(`ALTER TABLE question ADD COLUMN collection_count INT NOT NULL DEFAULT 0, ADD COLUMN accepted_answer_id BIGINT NOT NULL DEFAULT 0`)
	exec(`UPDATE question SET collection_count=IF(id=11,100,IF(id=13,500,0)),accepted_answer_id=IF(id=15,101,IF(id=16,104,0))`)
	m := check()
	if m.Posts != 2 || m.Accepted != 1 || m.Collections != 100 || m.Columns != 0 || m.Projects != nil {
		t.Fatalf("unexpected public milestones: %+v", m)
	}
	exec(`CREATE TABLE metar_market_item(author_id BIGINT,question_id BIGINT,status VARCHAR(20),live_json JSON)`)
	exec(`INSERT INTO metar_market_item VALUES (1,11,'live','{"kind":"project","relation":"self"}'),(1,12,'live','{"kind":"project","relation":"recommendation"}'),(1,12,'archived','{"kind":"project","relation":"self"}'),(1,12,'live','{"kind":"idea"}'),(1,13,'live','{"kind":"project","relation":"self"}'),(1,15,'live','{"kind":"project","relation":"self"}')`)
	m = check()
	if m.Projects == nil || *m.Projects != 1 {
		t.Fatal("expected exactly one reviewed project")
	}
	exec(`UPDATE question SET collection_count=0,accepted_answer_id=0`)
	m = check()
	if m.Accepted != 0 || m.Collections != 0 {
		t.Fatal("withdrawn acceptance and bookmark still counted")
	}
}
