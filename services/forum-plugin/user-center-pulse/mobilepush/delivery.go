package mobilepush

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Only hints are expendable. Answer remains the durable inbox. Bound both
// lookbacks: Answer has an indexed user_id and PK but no created_at index;
// chat has an index on room.updated_at and a (room_id,seq) message PK.
const maxAge = 10 * time.Minute
const batchSize = 32

var errSealedDevice = errors.New("invalid registration envelope")

// Answer 1.7.1: inbox, normal and unread are all 1. Achievement (2) rows can
// be edited in place. They and email-channel settings are not mobile events.
// Match the web alert allowlist on the stored action, never translated text
// or msg_type (which also groups edits with replies). Guard the JSON input
// itself: SQL predicate order is not guaranteed for legacy TEXT rows. Filter
// before MAX(seq) and again at claim time without returning content to Go.
const inboxSource = ` FROM (
    SELECT user_id,0 AS room_id,id AS seq,UNIX_TIMESTAMP(created_at) AS occurred
    FROM notification
    WHERE id>(SELECT GREATEST(COALESCE(MAX(id),0),4096)-4096 FROM notification)
      AND type=1 AND is_read=1 AND status=1 AND created_at>=FROM_UNIXTIME(?)
      AND CAST(JSON_UNQUOTE(JSON_EXTRACT(IF(JSON_VALID(content),content,'{}'),
                                        '$.notification_action')) AS BINARY) IN (
          'notification.action.reply_to_you', 'notification.action.comment_question',
          'notification.action.comment_answer', 'notification.action.mention_you',
          'notification.action.answer_the_question', 'notification.action.accept_answer'
      )
) e JOIN metar_mobile_push_device d ON d.user_id=e.user_id AND d.notifications=1 `

// Coalesce to the latest private-room tail. A lobby post, invitation, prior
// membership, recall, own message or blocked contact cannot qualify. Neither
// message bodies nor native notification content are ever selected.
const chatSource = ` FROM (
    SELECT m.user_id,r.id AS room_id,msg.seq,msg.created_at AS occurred
    FROM metar_chat_room r
    JOIN metar_chat_member m ON m.room_id=r.id
    JOIN metar_chat_message msg ON msg.room_id=r.id AND msg.seq=r.seq
    JOIN user sender ON sender.id=msg.sender_id AND sender.status=1 AND sender.mail_status=1
    WHERE r.updated_at>=? AND r.kind IN ('direct','group') AND r.closed=0
      AND m.state='active' AND m.unread_count>0 AND msg.seq>=m.since_seq AND msg.seq>m.read_seq
      AND msg.removed=0 AND msg.sender_id<>m.user_id
      AND NOT EXISTS (SELECT 1 FROM metar_chat_block WHERE user_id=m.user_id AND target_id=msg.sender_id)
      AND NOT EXISTS (SELECT 1 FROM metar_chat_block WHERE user_id=msg.sender_id AND target_id=m.user_id)
) e JOIN metar_mobile_push_device d ON d.user_id=e.user_id AND d.chat=1 `

const eligible = ` JOIN user u ON u.id=d.user_id AND u.status=1 AND u.mail_status=1
    LEFT JOIN metar_mobile_push_stream s ON s.device_id=d.id AND s.room_id=e.room_id
    WHERE d.expires_at>? AND e.occurred BETWEEN ? AND ? AND e.seq>0
      AND (s.device_id IS NULL OR e.seq>s.through_seq OR
           (e.seq=s.through_seq AND s.retry_at>0 AND s.retry_at<=? AND s.attempts<3)) `

type candidate struct {
	device, room, seq int64
}

type delivery struct {
	candidate
	attempt         int
	tokenHash       []byte
	platform, token string
}

type outcome struct {
	invalidToken bool
	retryAfter   time.Duration
	unavailable  bool
}

type sendFunc func(context.Context, delivery) outcome

func (s *store) pending(ctx context.Context, source string) ([]candidate, error) {
	now := s.now().Unix()
	since := now - int64(maxAge/time.Second)
	rows, err := s.db.QueryContext(ctx, `SELECT /*+ MAX_EXECUTION_TIME(1200) */ d.id,e.room_id,MAX(e.seq)`+source+eligible+`
        GROUP BY d.id,e.room_id ORDER BY MAX(e.occurred),d.id,e.room_id LIMIT ?`, since, now, since, now, now, batchSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []candidate
	for rows.Next() {
		var item candidate
		if err = rows.Scan(&item.device, &item.room, &item.seq); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Fixed China Standard Time. [-1,-1] disables; equal valid hours mute all day.
func quiet(at int64, start, end int) bool {
	if start == -1 && end == -1 {
		return false
	}
	hour := time.Unix(at, 0).UTC().Add(8 * time.Hour).Hour()
	if start < end {
		return hour >= start && hour < end
	}
	return hour >= start || hour < end
}

// Claim an alert durably *before* attempting any outbound I/O. Multiple
// processes and retries share this fence. FCM has no exactly-once API: after
// an ambiguous outcome, prefer losing a hint to duplicating a private alert.
func (s *store) claim(ctx context.Context, source string, item candidate) (*delivery, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	d := &delivery{candidate: item}
	var user int64
	var sealed, installation []byte
	var start, end int
	err = tx.QueryRowContext(ctx, `SELECT user_id,installation,platform,token_box,token_hash,quiet_start,quiet_end
        FROM metar_mobile_push_device WHERE id=? FOR UPDATE`, item.device).Scan(&user, &installation, &d.platform, &sealed, &d.tokenHash, &start, &end)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Recheck the current account, preferences, membership, block lists,
	// visibility, unread state and stream fence after waiting on the device.
	now := s.now().Unix()
	since := now - int64(maxAge/time.Second)
	var occurred int64
	err = tx.QueryRowContext(ctx, `SELECT /*+ MAX_EXECUTION_TIME(750) */ e.occurred,IF(s.through_seq=e.seq,s.attempts,0)`+source+eligible+`
        AND d.id=? AND e.room_id=? AND e.seq=?`, since, now, since, now, now, item.device, item.room, item.seq).Scan(&occurred, &d.attempt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d.attempt++
	// Suppress both delayed quiet-period events and attempts that would
	// arrive during quiet hours. Consume without touching Answer read state.
	muted := quiet(occurred, start, end) || quiet(now, start, end)
	_, err = tx.ExecContext(ctx, `INSERT INTO metar_mobile_push_stream(device_id,room_id,through_seq,attempts,retry_at) VALUES(?,?,?,?,0)
        ON DUPLICATE KEY UPDATE through_seq=?,attempts=?,retry_at=0`, item.device, item.room, item.seq, d.attempt, item.seq, d.attempt)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if muted {
		return nil, nil
	}
	// A bad envelope fails closed for this device only. Its hint is consumed,
	// so one corrupt record cannot starve healthy devices every cycle.
	raw, err := s.box.Open(nil, nil, sealed, tokenAAD(user, d.platform, installation))
	if err != nil {
		return nil, errSealedDevice
	}
	d.token = string(raw)
	return d, nil
}

func (s *store) finish(ctx context.Context, d *delivery, result outcome) error {
	if result.invalidToken {
		// A delayed UNREGISTERED response cannot revoke a rotated token.
		_, err := s.db.ExecContext(ctx, `DELETE FROM metar_mobile_push_device WHERE id=? AND token_hash=?`, d.device, d.tokenHash)
		return err
	}
	if result.retryAfter > 0 && d.attempt < 3 {
		retry := s.now().Add(result.retryAfter).Unix()
		_, err := s.db.ExecContext(ctx, `UPDATE metar_mobile_push_stream SET retry_at=? WHERE device_id=? AND room_id=? AND through_seq=? AND attempts=?`, retry, d.device, d.room, d.seq, d.attempt)
		return err
	}
	return nil
}

func (s *store) batch(ctx context.Context, send sendFunc) (time.Duration, error) {
	now := s.now().Unix()
	if _, err := s.db.ExecContext(ctx, `DELETE FROM metar_mobile_push_device WHERE expires_at<=? LIMIT 100`, now); err != nil {
		return 0, err
	}
	// With no outstanding consent, do not scan either forum source.
	var active bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM metar_mobile_push_device WHERE expires_at>?)`, now).Scan(&active); err != nil || !active {
		return 0, err
	}
	var sourceErr error
	for _, source := range []string{inboxSource, chatSource} {
		items, err := s.pending(ctx, source)
		if err != nil {
			// The other source need not be installed/healthy for this one.
			if source != chatSource || !mysqlError(err, 1146) {
				sourceErr = err
			}
			continue
		}
		for _, item := range items {
			d, err := s.claim(ctx, source, item)
			if errors.Is(err, errSealedDevice) {
				sourceErr = err
				continue
			}
			if err != nil {
				return 0, err
			}
			if d == nil {
				continue
			}
			result := send(ctx, *d) // no database transaction or pool slot held
			if err = s.finish(ctx, d, result); err != nil {
				return 0, err
			}
			if result.unavailable {
				return result.retryAfter, errUnavailable
			}
		}
	}
	return 0, sourceErr
}
