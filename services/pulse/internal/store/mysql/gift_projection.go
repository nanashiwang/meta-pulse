package mysql

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/nanashiwang/meta-pulse/internal/ports"
	"time"
)

type GiftProjection struct{ DB *sql.DB }

func (g GiftProjection) GiftUsage(ctx context.Context, user uint64) (string, *int64, bool, error) {
	d := time.Now().In(time.FixedZone("Asia/Shanghai", 28800)).AddDate(0, 0, -1).Format("2006-01-02")
	if _, e := g.DB.ExecContext(ctx, "INSERT INTO pulse_gift_usage(user_id,day,verified_at) VALUES(?,?,UNIX_TIMESTAMP()) ON DUPLICATE KEY UPDATE verified_at=UNIX_TIMESTAMP()", user, d); e != nil {
		return d, nil, false, e
	}
	var q *int64
	var ready bool
	e := g.DB.QueryRowContext(ctx, "SELECT recorded,ready FROM pulse_gift_usage WHERE user_id=? AND day=?", user, d).Scan(&q, &ready)
	return d, q, ready, e
}
func (g GiftProjection) GiftPaid(ctx context.Context, user, round uint64) (ports.GiftPayment, error) {
	if round == ports.NewYear2027Round {
		return g.newYearPayment(ctx, user)
	}
	var status ports.GiftPayment
	e := g.DB.QueryRowContext(ctx, "SELECT COALESCE(g.status='settled',0),d.tickets FROM pulse_gift_delivery d LEFT JOIN pulse_reward_grant g ON g.grant_id=d.grant_id AND g.user_id=d.user_id WHERE d.user_id=? AND d.round_id=?", user, round).Scan(&status.Flash, &status.Tickets)
	if e == sql.ErrNoRows {
		return ports.GiftPayment{}, nil
	}
	return status, e
}

// A settled flag alone is not proof of a particular order. Use the immutable
// definition (not today's rate) and verify the exact grant, recipient and order.
func (g GiftProjection) newYearPayment(ctx context.Context, user uint64) (ports.GiftPayment, error) {
	o := ports.GiftOrder{Round: ports.NewYear2027Round}
	var action, prize string
	err := g.DB.QueryRowContext(ctx, `SELECT o.forum_user,o.actor,o.flash,o.tickets,g.action_id,p.reward_key
    FROM pulse_gift_order o
    JOIN pulse_gift_delivery d ON d.round_id=o.round_id AND d.user_id=o.user_id AND d.tickets=0
    JOIN pulse_reward_grant g ON g.grant_id=d.grant_id AND g.user_id=o.user_id
    JOIN pulse_reward_definition p ON p.id=g.reward_definition_id AND p.period_id=g.period_id
      AND p.config_version=g.config_version AND p.reward_type=g.reward_type AND p.amount=g.amount
    WHERE o.round_id=? AND o.user_id=? AND g.status='settled' AND g.trigger_type='gift'
      AND g.reward_type='newapi_quota' AND g.amount>0 AND g.source_ref=g.grant_id`,
		o.Round, user).Scan(&o.Forum, &o.Actor, &o.Flash, &o.Tickets, &action, &prize)
	if errors.Is(err, sql.ErrNoRows) {
		return ports.GiftPayment{}, nil
	}
	if err != nil {
		return ports.GiftPayment{}, err
	}
	if !o.ValidPrizes() || o.Forum == 0 || o.Actor == 0 ||
		action != fmt.Sprintf("limited-gift:%d:%d", o.Round, user) || prize != fmt.Sprintf("checkin-%03d", o.Flash) {
		return ports.GiftPayment{}, ports.ErrConflict
	}
	// Correlate with the byte-identical, canonical Forum projection. This digest
	// is not a credential, and the payment projection never reaches the browser.
	body, err := json.Marshal(map[string]any{"user": user, "round": o.Round, "forum": o.Forum, "actor": o.Actor, "flash": o.Flash, "tickets": o.Tickets})
	if err != nil {
		return ports.GiftPayment{}, err
	}
	return ports.GiftPayment{Flash: true, PacketReceipt: fmt.Sprintf("%x", sha256.Sum256(body))}, nil
}

func (g GiftProjection) QueueGift(ctx context.Context, user uint64, v ports.GiftOrder) error {
	if user == 0 || v.Round == 0 || v.Forum == 0 || v.Actor == 0 || !v.ValidPrizes() {
		return errors.New("invalid receipt")
	}
	if _, e := g.DB.ExecContext(ctx, "INSERT INTO pulse_gift_order(round_id,user_id,forum_user,actor,flash,tickets) VALUES(?,?,?,?,?,?) ON DUPLICATE KEY UPDATE round_id=round_id", v.Round, user, v.Forum, v.Actor, v.Flash, v.Tickets); e != nil {
		return e
	}
	var stored ports.GiftOrder
	e := g.DB.QueryRowContext(ctx, "SELECT round_id,forum_user,actor,flash,tickets FROM pulse_gift_order WHERE round_id=? AND user_id=?", v.Round, user).Scan(&stored.Round, &stored.Forum, &stored.Actor, &stored.Flash, &stored.Tickets)
	if e == nil && stored != v {
		return errors.New("receipt changed")
	}
	return e
}
