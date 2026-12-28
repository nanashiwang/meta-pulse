package chat

import (
	"context"
	"database/sql"
	"errors"
)

// An opt-in account closure request, not a deletion or an admin command. The
// designated reviewer is selected from live Answer administrators. Never let
// an app-provided username or a public ranking decide where the request goes.
func (s *Store) requestClosure(ctx context.Context, tx *sql.Tx, actor string, c Command, now int64) (Result, error) {
	if c.RoomID != "" || c.Target != "" || c.Body != "" || c.Title != "" || c.Seq != 0 || len(c.Members) > 0 || c.ReportID != "" {
		return Result{}, ErrInvalid
	}
	choices := map[string]string{"delete": "删除我的公开内容", "anonymize": "匿名保留我的公开内容"}
	choice, ok := choices[c.Reason]
	if !ok {
		return Result{}, ErrInvalid
	}
	var reviewer string
	err := tx.QueryRowContext(ctx, `SELECT u.id FROM `+"`user`"+` u JOIN user_role_rel a ON a.user_id=u.id AND a.role_id=2
  WHERE u.status=1 AND u.mail_status=1 AND u.id<>?
   AND (SELECT COUNT(*) FROM user_role_rel rr WHERE rr.user_id=u.id)=1
   AND NOT EXISTS (SELECT 1 FROM metar_chat_block b WHERE (b.user_id=? AND b.target_id=u.id) OR (b.target_id=? AND b.user_id=u.id))
  ORDER BY u.id LIMIT 1 FOR SHARE`, actor, actor, actor).Scan(&reviewer)
	if errors.Is(err, sql.ErrNoRows) {
		return Result{}, ErrForbidden
	}
	if err != nil {
		return Result{}, err
	}
	if err = admin(ctx, tx, reviewer); err != nil {
		return Result{}, err
	}
	// Only one request per day, with exact command retries served by the normal
	// transaction receipt before reaching here. No extra PII or account mutation.
	var previous int64
	err = tx.QueryRowContext(ctx, `SELECT requested_at FROM metar_chat_closure_request WHERE user_id=?`, actor).Scan(&previous)
	if err == nil && now-previous < 86400 {
		return Result{}, ErrLimit
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Result{}, err
	}
	dm, err := s.create(ctx, tx, actor, Command{Op: "direct", Target: reviewer}, now)
	if err != nil {
		return Result{}, err
	}
	var pair int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM metar_chat_room r JOIN metar_chat_member m ON r.id=m.room_id WHERE r.id=? AND r.kind='direct' AND r.closed=0 AND m.state='active' AND m.user_id IN (?,?)`, dm.RoomID, actor, reviewer).Scan(&pair); err != nil {
		return Result{}, err
	}
	if pair != 2 {
		return Result{}, ErrForbidden
	}
	sent, err := s.apply(ctx, tx, actor, Command{Op: "send", RoomID: dm.RoomID, Body: "【账号注销申请】我申请注销本社区账号，并希望" + choice + "。请按隐私政策核验身份并在这里回复处理结果。"}, now)
	if err != nil {
		return Result{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO metar_chat_closure_request(user_id,requested_at) VALUES(?,?) ON DUPLICATE KEY UPDATE requested_at=?`, actor, now, now)
	return sent, err
}
