package events

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Greeting is public, self-service and independent of the one-day roster.
// The two unique identities, not a client nonce or a time bucket, define one entry.
const GreetingCents int64 = 2027

func GreetingOpens() time.Time  { return time.Date(2027, 1, 1, 0, 0, 0, 0, giftZone) }
func GreetingCloses() time.Time { return GreetingOpens().AddDate(0, 0, 7) }

var greetingDDL = fmt.Sprintf(`CREATE TABLE IF NOT EXISTS metar_greeting_2027 (
    user_id BIGINT UNSIGNED PRIMARY KEY CHECK (user_id>0),
    external_id BIGINT UNSIGNED NOT NULL UNIQUE CHECK (external_id>0),
    amount_cents INT UNSIGNED NOT NULL CHECK (amount_cents=%d),
    claimed_ms BIGINT NOT NULL CHECK (claimed_ms>=%d AND claimed_ms<%d),
    paid_ms BIGINT NULL,
    INDEX outstanding(paid_ms,user_id)
) ENGINE=InnoDB`, GreetingCents, GreetingOpens().UnixMilli(), GreetingCloses().UnixMilli())

type GreetingState struct {
	Phase        string           `json:"phase"`
	ServerTimeMS int64            `json:"server_time_ms"`
	AmountCents  int64            `json:"amount_cents,omitempty"`
	First        *NewYearDelivery `json:"-"`
}

func GreetingAt(now time.Time) GreetingState {
	state := GreetingState{ServerTimeMS: now.UnixMilli(), Phase: "login"}
	if now.Before(GreetingOpens()) {
		state.Phase = "waiting"
	} else if !now.Before(GreetingCloses()) {
		state.Phase = "closed"
	}
	return state
}

// Read-only visits, including mail previews, never register a participant. On a
// click lock the current account and binding together, then check the time again.
func (s *Store) Greeting(ctx context.Context, user string, participate bool) (GreetingState, error) {
	state := GreetingAt(s.Now())
	if user == "" || state.Phase == "waiting" {
		return state, nil
	}
	if !newYearID(user) {
		return GreetingState{}, ErrForbidden
	}
	var q queryer = s.DB
	var tx *sql.Tx
	var err error
	lock := ""
	if participate && state.Phase != "closed" {
		tx, err = s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			return GreetingState{}, err
		}
		defer tx.Rollback()
		// Serialize the click before reading the receipt, even when it does not yet exist.
		var id string
		err = tx.QueryRowContext(ctx, `SELECT id FROM user WHERE id=CAST(? AS UNSIGNED) FOR UPDATE`, user).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return GreetingState{}, ErrForbidden
		}
		if err != nil {
			return GreetingState{}, err
		}
		q, lock = tx, " FOR SHARE"
	}
	var active, paid bool
	var binding, guard, recipient string
	var amount int64
	err = q.QueryRowContext(ctx, `SELECT u.status=1 AND u.mail_status=1,
        COALESCE(b.external_id,''),COALESCE(b.meta_pulse_external_id_guard,''),
        COALESCE(p.external_id,0), COALESCE(p.amount_cents,0), p.paid_ms IS NOT NULL
        FROM user u LEFT JOIN user_external_login b ON b.user_id=u.id
          AND b.meta_pulse_user_id_guard=u.id AND CAST(b.provider AS BINARY)='pulse_user_center'
        LEFT JOIN metar_greeting_2027 p ON p.user_id=u.id WHERE u.id=CAST(? AS UNSIGNED)`+lock, user).
		Scan(&active, &binding, &guard, &recipient, &amount, &paid)
	if errors.Is(err, sql.ErrNoRows) {
		return GreetingState{}, ErrForbidden
	}
	if err != nil {
		return GreetingState{}, err
	}
	state = GreetingAt(s.Now())
	switch {
	case state.Phase == "waiting":
	case !active:
		state.Phase = "unavailable"
	case recipient != "0":
		if recipient != binding || guard != binding || !newYearID(binding) || amount != GreetingCents {
			return GreetingState{}, ErrConflict
		}
		state.Phase = "pending"
		if paid {
			state.Phase = "paid"
			state.AmountCents = amount
		}
	case state.Phase == "closed":
	case binding == "" && guard == "":
		state.Phase = "unbound"
	case binding != guard || !newYearID(binding):
		state.Phase = "unavailable"
	case tx == nil:
		state.Phase = "open"
	default:
		if _, err = tx.ExecContext(ctx, `INSERT INTO metar_greeting_2027(user_id,external_id,amount_cents,claimed_ms) VALUES(?,?,?,?)`, user, binding, GreetingCents, state.ServerTimeMS); err != nil {
			return GreetingState{}, err
		}
		if err = tx.Commit(); err != nil {
			return GreetingState{}, err
		}
		state.Phase = "pending"
		state.First = &NewYearDelivery{Actor: user, UserID: user, ExternalID: binding, AmountCents: GreetingCents}
	}
	return state, nil
}

func (s *Store) PendingGreetings(ctx context.Context, after string, limit int) ([]NewYearDelivery, error) {
	if after == "" {
		after = "0"
	} else if !newYearID(after) {
		return nil, ErrInvalid
	}
	if limit < 1 || limit > 100 {
		return nil, ErrInvalid
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT user_id,external_id,amount_cents FROM metar_greeting_2027
        WHERE paid_ms IS NULL AND user_id>CAST(? AS UNSIGNED) AND amount_cents=?
        AND claimed_ms>=? AND claimed_ms<? ORDER BY user_id LIMIT ?`, after, GreetingCents, GreetingOpens().UnixMilli(), GreetingCloses().UnixMilli(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []NewYearDelivery
	for rows.Next() {
		var v NewYearDelivery
		if err = rows.Scan(&v.UserID, &v.ExternalID, &v.AmountCents); err != nil {
			return nil, err
		}
		v.Actor = v.UserID
		list = append(list, v)
	}
	return list, rows.Err()
}

func (s *Store) ConfirmGreeting(ctx context.Context, v NewYearDelivery) error {
	if !newYearID(v.UserID) || !newYearID(v.ExternalID) || v.Actor != v.UserID || v.AmountCents != GreetingCents {
		return ErrInvalid
	}
	result, err := s.DB.ExecContext(ctx, `UPDATE metar_greeting_2027 SET paid_ms=? WHERE user_id=? AND external_id=? AND amount_cents=? AND paid_ms IS NULL`, s.Now().UnixMilli(), v.UserID, v.ExternalID, GreetingCents)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 1 {
		return err
	}
	var done bool
	err = s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM metar_greeting_2027 WHERE user_id=? AND external_id=? AND amount_cents=? AND paid_ms IS NOT NULL)`, v.UserID, v.ExternalID, GreetingCents).Scan(&done)
	if err != nil {
		return err
	}
	if !done {
		return ErrConflict
	}
	return nil
}
