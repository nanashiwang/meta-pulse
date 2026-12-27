package chat

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"

	"github.com/apache/answer/pkg/uid"
)

// A topic is an index into the one member lobby, never a second chat room or
// a public copy of its messages. Question titles and visibility stay in Answer.
type Topic struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Count    int64  `json:"count"`
	Speakers int64  `json:"speakers"`
	Watching bool   `json:"watching"`
	Owner    bool   `json:"owner"`
}

const visiblePost = "q.status IN (1,2) AND q.`show`=1"

var postID = regexp.MustCompile(`^[a-zA-Z0-9]{1,19}$`)
var legacyPost = regexp.MustCompile(`(?:^|\n)↗ [^\n\r]{1,240} /questions/([a-zA-Z0-9]{1,19})$`)
var mention = regexp.MustCompile(`(?:^|\s)@([a-zA-Z0-9_-]{1,50})\b`)

func questionID(raw string) string {
	if !postID.MatchString(raw) {
		return ""
	}
	id := uid.DeShortID(raw)
	if !validID(id) || (raw != id && uid.EnShortID(id) != raw) {
		return ""
	}
	return id
}

func marks(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }

// Only migrate the historical attachment format, not adjacent messages, URL
// substrings or anything sent after the cut-over. One bounded page per read;
// concurrent readers can skip a batch rather than block behind the importer.
func (s *Store) importPage(ctx context.Context, user string) error {
	tx, err := s.beginRead(ctx, user)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var room string
	var last, end int64
	err = tx.QueryRowContext(ctx, `SELECT i.room_id,i.last_seq,i.through_seq FROM metar_chat_topic_import i JOIN metar_chat_room r ON r.id=i.room_id WHERE r.kind='lobby' AND r.pair_key='site:lobby' AND r.closed=0 AND i.last_seq<i.through_seq FOR UPDATE OF i SKIP LOCKED`).Scan(&room, &last, &end)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if end-last > 500 {
		end = last + 500
	}
	rows, err := tx.QueryContext(ctx, `SELECT seq,body FROM metar_chat_message WHERE room_id=? AND seq>? AND seq<=? AND removed=0 AND body LIKE '%↗ %/questions/%'`, room, last, end)
	if err != nil {
		return err
	}
	links := map[int64]string{}
	for rows.Next() {
		var seq int64
		var body string
		if err = rows.Scan(&seq, &body); err != nil {
			rows.Close()
			return err
		}
		if m := legacyPost.FindStringSubmatch(body); m != nil {
			if id := questionID(m[1]); id != "" {
				links[seq] = id
			}
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for seq, id := range links {
		if _, err = tx.ExecContext(ctx, `INSERT IGNORE INTO metar_chat_topic(room_id,seq,question_id,legacy) SELECT ?,?,q.id,1 FROM question q WHERE q.id=? AND `+visiblePost, room, seq, id); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE metar_chat_topic_import SET last_seq=? WHERE room_id=?", end, room); err != nil {
		return err
	}
	return tx.Commit()
}

func linkTopic(ctx context.Context, tx *sql.Tx, user, room string, seq int64, c Command) error {
	if c.QuestionID == "" && c.ReplyTo == 0 {
		return nil
	}
	id := questionID(c.QuestionID)
	recipients := map[string]string{}
	if c.ReplyTo != 0 {
		var parent, sender string
		err := tx.QueryRowContext(ctx, `SELECT t.question_id,m.sender_id FROM metar_chat_topic t JOIN metar_chat_message m USING(room_id,seq) WHERE t.room_id=? AND t.seq=? AND m.removed=0`, room, c.ReplyTo).Scan(&parent, &sender)
		if errors.Is(err, sql.ErrNoRows) || (c.QuestionID != "" && id != parent) {
			return ErrInvalid
		}
		if err != nil {
			return err
		}
		id = parent
		recipients[sender] = "reply"
	}
	if id == "" {
		return ErrInvalid
	}
	var author string
	err := tx.QueryRowContext(ctx, "SELECT q.user_id FROM question q WHERE q.id=? AND "+visiblePost+" FOR SHARE", id).Scan(&author)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalid
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO metar_chat_topic(room_id,seq,question_id,reply_to) VALUES (?,?,?,?)`, room, seq, id, c.ReplyTo); err != nil {
		return err
	}
	// Tell the author once when the topic is opened, not on each ordinary post.
	if c.ReplyTo == 0 {
		var earlier bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM metar_chat_topic t JOIN metar_chat_message m USING(room_id,seq) WHERE t.question_id=? AND t.room_id=? AND t.seq<? AND m.removed=0)`, id, room, seq).Scan(&earlier); err != nil {
			return err
		}
		if !earlier {
			recipients[author] = "share"
		}
	}
	for _, name := range mention.FindAllStringSubmatch(c.Body, 5) {
		var target string
		err = tx.QueryRowContext(ctx, "SELECT id FROM `user` WHERE username=? AND status=1 AND mail_status=1", name[1]).Scan(&target)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if recipients[target] != "reply" {
			recipients[target] = "mention"
		}
	}
	delete(recipients, user)
	for target, kind := range recipients {
		if _, err = tx.ExecContext(ctx, `INSERT INTO metar_chat_topic_notice(user_id,room_id,seq,kind) VALUES(?,?,?,?)`, target, room, seq, kind); err != nil {
			return err
		}
	}
	return nil
}

func attachTopics(ctx context.Context, tx *sql.Tx, room string, msgs []Message) error {
	args := []any{room}
	bySeq := map[int64]*Message{}
	for i := range msgs {
		args = append(args, msgs[i].Seq)
		bySeq[msgs[i].Seq] = &msgs[i]
	}
	rows, err := tx.QueryContext(ctx, `SELECT t.seq,t.reply_to,t.legacy,COALESCE(q.id,0),COALESCE(q.title,'') FROM metar_chat_topic t LEFT JOIN question q ON q.id=t.question_id AND `+visiblePost+` WHERE t.room_id=? AND t.seq IN (`+marks(len(msgs))+`)`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var seq, parent int64
		var id, title string
		var legacy bool
		if err = rows.Scan(&seq, &parent, &legacy, &id, &title); err != nil {
			return err
		}
		m := bySeq[seq]
		if m.Removed {
			continue
		}
		if legacy {
			m.Body = legacyPost.ReplaceAllString(m.Body, "")
		}
		if id != "0" {
			m.QuestionID = uid.EnShortID(id)
			m.QuestionTitle = title
			m.ReplyTo = parent
		}
	}
	return rows.Err()
}

func loadTopic(ctx context.Context, tx *sql.Tx, user, id, room string) (*Topic, error) {
	t := &Topic{ID: uid.EnShortID(id)}
	err := tx.QueryRowContext(ctx, `SELECT q.title,q.user_id=?,EXISTS(SELECT 1 FROM metar_chat_topic_watch w WHERE w.user_id=? AND w.question_id=q.id) FROM question q WHERE q.id=? AND `+visiblePost, user, user, id).Scan(&t.Title, &t.Owner, &t.Watching)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvalid
	}
	if err != nil {
		return nil, err
	}
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*),COUNT(DISTINCT m.sender_id) FROM metar_chat_topic t JOIN metar_chat_message m USING(room_id,seq) WHERE t.question_id=? AND t.room_id=? AND m.removed=0`, id, room).Scan(&t.Count, &t.Speakers)
	return t, err
}

func (s *Store) TopicHistory(ctx context.Context, user, raw string, before, after, version int64) (History, error) {
	id := questionID(raw)
	if id == "" || version < -1 || (version >= 0 && (before != 0 || after != 0)) {
		return History{}, ErrInvalid
	}
	if version < 0 && before == 0 && after == 0 {
		if err := s.importPage(ctx, user); err != nil {
			return History{}, err
		}
	}
	return s.history(ctx, user, LobbyID, before, after, version, id)
}

func (s *Store) TopicCounts(ctx context.Context, user string, ids []string) (map[string]int64, error) {
	if len(ids) == 0 || len(ids) > 50 {
		return nil, ErrInvalid
	}
	args := make([]any, 0, len(ids))
	keys := map[string]string{}
	for _, raw := range ids {
		id := questionID(raw)
		if id == "" {
			return nil, ErrInvalid
		}
		args = append(args, id)
		keys[id] = raw
	}
	if err := s.importPage(ctx, user); err != nil {
		return nil, err
	}
	tx, err := s.beginRead(ctx, user)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT t.question_id,COUNT(*) FROM metar_chat_topic t JOIN metar_chat_room r ON r.id=t.room_id AND r.kind='lobby' AND r.pair_key='site:lobby' AND r.closed=0 JOIN metar_chat_message m ON m.room_id=t.room_id AND m.seq=t.seq AND m.removed=0 JOIN question q ON q.id=t.question_id WHERE `+visiblePost+` AND t.question_id IN (`+marks(len(ids))+`) GROUP BY t.question_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var id string
		var n int64
		if err = rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[keys[id]] = n
	}
	return out, rows.Err()
}
