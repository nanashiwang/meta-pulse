package chat

import (
	"context"
	"database/sql"
	"errors"

	"github.com/apache/answer/pkg/uid"
)

func topicAction(ctx context.Context, tx *sql.Tx, user string, r Room, c Command) error {
	id := questionID(c.QuestionID)
	if c.Op == "read_topic" && c.QuestionID == "" {
		id = "0"
	} // global high-water mark
	if id == "" {
		return ErrInvalid
	}
	if id != "0" && c.Op != "unwatch" {
		var exists bool
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM question q WHERE q.id=? AND `+visiblePost, id).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalid
		}
		if err != nil {
			return err
		}
	}
	var err error
	switch c.Op {
	case "watch":
		_, err = tx.ExecContext(ctx, `INSERT IGNORE INTO metar_chat_topic_watch(user_id,question_id,since_seq) VALUES(?,?,?)`, user, id, r.Seq)
	case "unwatch":
		_, err = tx.ExecContext(ctx, `DELETE FROM metar_chat_topic_watch WHERE user_id=? AND question_id=?`, user, id)
	case "read_topic":
		if c.Seq < 1 || c.Seq > r.Seq {
			return ErrInvalid
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO metar_chat_topic_read(user_id,question_id,read_seq) VALUES(?,?,?) ON DUPLICATE KEY UPDATE read_seq=GREATEST(read_seq,?)`, user, id, c.Seq, c.Seq)
	}
	return err
}

type TopicNotice struct {
	ID      string `json:"question_id"`
	Title   string `json:"title"`
	Kind    string `json:"kind"`
	Seq     int64  `json:"seq"`
	Through int64  `json:"through_seq"`
	Sender  string `json:"sender"`
	At      int64  `json:"created_at"`
}
type Notices struct {
	Count int64         `json:"count"`
	Items []TopicNotice `json:"items"`
}

// Pull subscriptions on read, never fan out a room message to every member.
// One item per question; prefer direct replies/mentions over ordinary updates.
func (s *Store) TopicNotices(ctx context.Context, user string) (Notices, error) {
	out := Notices{Items: []TopicNotice{}}
	tx, err := s.beginRead(ctx, user)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	r, err := room(ctx, tx, user, LobbyID, "")
	if err != nil {
		return out, err
	}
	var seen int64
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(read_seq),0) FROM metar_chat_topic_read WHERE user_id=? AND question_id=0`, user).Scan(&seen); err != nil {
		return out, err
	}
	rows, err := tx.QueryContext(ctx, `WITH candidates AS (
  SELECT seq FROM metar_chat_topic_notice WHERE user_id=? AND room_id=? AND seq>?
  UNION SELECT t.seq FROM metar_chat_topic_watch w JOIN metar_chat_topic t ON t.question_id=w.question_id AND t.room_id=? AND t.seq>w.since_seq WHERE w.user_id=? AND t.seq>?
 ), unread AS (
  SELECT t.question_id,q.title,t.seq,m.created_at,COALESCE(NULLIF(u.display_name,''),u.username) AS sender,COALESCE(n.kind,'watch') AS kind,
   MAX(t.seq) OVER(PARTITION BY t.question_id) AS through_seq,
   ROW_NUMBER() OVER(PARTITION BY t.question_id ORDER BY CASE WHEN n.kind IN ('reply','mention') THEN 1 ELSE 0 END DESC,t.seq DESC) AS pos
  FROM candidates c JOIN metar_chat_topic t ON t.seq=c.seq AND t.room_id=?
  JOIN metar_chat_message m ON m.room_id=t.room_id AND m.seq=t.seq AND m.removed=0 AND m.sender_id<>?
  JOIN question q ON q.id=t.question_id JOIN `+"`user`"+` u ON u.id=m.sender_id
  LEFT JOIN metar_chat_topic_notice n ON n.room_id=t.room_id AND n.seq=t.seq AND n.user_id=?
  LEFT JOIN metar_chat_topic_read d ON d.question_id=t.question_id AND d.user_id=?
  WHERE t.seq>COALESCE(d.read_seq,0) AND `+visiblePost+` AND NOT EXISTS (SELECT 1 FROM metar_chat_block b WHERE (b.user_id=? AND b.target_id=m.sender_id) OR (b.target_id=? AND b.user_id=m.sender_id))
 ) SELECT question_id,title,seq,through_seq,created_at,sender,kind,COUNT(*) OVER() FROM unread WHERE pos=1 ORDER BY through_seq DESC LIMIT 20`, user, r.ID, seen, r.ID, user, seen, r.ID, user, user, user, user, user)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var v TopicNotice
		if err = rows.Scan(&v.ID, &v.Title, &v.Seq, &v.Through, &v.At, &v.Sender, &v.Kind, &out.Count); err != nil {
			return out, err
		}
		v.ID = uid.EnShortID(v.ID)
		out.Items = append(out.Items, v)
	}
	return out, rows.Err()
}
