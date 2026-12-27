package creators

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// Answer 1.7.1 defines user.follow in config and activity, but its generic
// controller decodes typed content IDs. A user.id is AUTO_INCREMENT, not a
// typed ID. Use that same activity and counter with the actual member key.
func follow(ctx context.Context, tx *sql.Tx, actor, username string, want bool) error {
	var target string
	if err := tx.QueryRowContext(ctx, "SELECT id FROM `user` WHERE username=? AND status=1 AND mail_status=1 FOR UPDATE", username).Scan(&target); err != nil {
		return missing(err)
	}
	if target == actor {
		return ErrForbidden
	}
	var kind int
	if err := tx.QueryRowContext(ctx, "SELECT id FROM config WHERE `key`='user.follow'").Scan(&kind); err != nil {
		return err
	}
	var row string
	var cancelled int
	err := tx.QueryRowContext(ctx, `SELECT id,cancelled FROM activity WHERE user_id=? AND object_id=? AND activity_type=? ORDER BY cancelled,id LIMIT 1 FOR UPDATE`, actor, target, kind).Scan(&row, &cancelled)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if !want {
			return nil
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO activity(created_at,updated_at,user_id,object_id,original_object_id,activity_type,cancelled,`rank`,has_rank) VALUES(NOW(),NOW(),?,?,?,?,0,0,0)", actor, target, target, kind)
	case err != nil:
		return err
	case (cancelled == 0) == want:
		return nil
	case want:
		_, err = tx.ExecContext(ctx, `UPDATE activity SET cancelled=0,updated_at=NOW() WHERE id=?`, row)
	default:
		_, err = tx.ExecContext(ctx, `UPDATE activity SET cancelled=1,cancelled_at=NOW(),updated_at=NOW() WHERE user_id=? AND object_id=? AND activity_type=? AND cancelled=0`, actor, target, kind)
	}
	if err != nil {
		return err
	}
	delta := -1
	if want {
		delta = 1
	}
	_, err = tx.ExecContext(ctx, "UPDATE `user` SET follow_count=GREATEST(0,follow_count+?) WHERE id=?", delta, target)
	return err
}

func saveColumn(ctx context.Context, tx *sql.Tx, actor string, c Command) (string, error) {
	var err error
	column := c.Column
	if column != "" {
		var version int64
		err = tx.QueryRowContext(ctx, `SELECT version FROM metar_creator_column WHERE id=? AND user_id=? FOR UPDATE`, column, actor).Scan(&version)
		if err != nil {
			return "", missing(err)
		}
		if version != c.Version {
			return "", ErrConflict
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM metar_creator_post WHERE column_id=?`, column); err != nil {
			return "", err
		}
		if c.Op == "delete_column" {
			if _, err = tx.ExecContext(ctx, `DELETE FROM metar_creator_subscription WHERE column_id=?`, column); err != nil {
				return "", err
			}
			_, err = tx.ExecContext(ctx, `DELETE FROM metar_creator_column WHERE id=? AND user_id=?`, column, actor)
			return column, err
		}
		_, err = tx.ExecContext(ctx, `UPDATE metar_creator_column SET name=?,description=?,version=version+1 WHERE id=?`, c.Name, c.Description, column)
	} else {
		var count int
		if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM metar_creator_column WHERE user_id=?`, actor).Scan(&count); err != nil {
			return "", err
		}
		if count >= MaxColumns {
			return "", ErrLimit
		}
		column, err = inserted(tx.ExecContext(ctx, `INSERT INTO metar_creator_column(user_id,name,description,version) VALUES(?,?,?,1)`, actor, c.Name, c.Description))
	}
	if err != nil {
		return "", err
	}
	if err = ensureOwned(ctx, tx, actor, c.Posts, false); err != nil {
		return "", err
	}
	if len(c.Posts) > 0 {
		args := make([]any, 0, len(c.Posts)*3)
		for i, v := range c.Posts {
			args = append(args, column, v, i)
		}
		values := strings.TrimSuffix(strings.Repeat("(?,?,?),", len(c.Posts)), ",")
		_, err = tx.ExecContext(ctx, `INSERT INTO metar_creator_post(column_id,question_id,position) VALUES `+values, args...)
	}
	return column, err
}

func subscribe(ctx context.Context, tx *sql.Tx, actor, column string, want bool) error {
	var owner string
	err := tx.QueryRowContext(ctx, "SELECT c.user_id FROM metar_creator_column c JOIN `user` u ON u.id=c.user_id WHERE c.id=? AND "+member+" FOR SHARE", column).Scan(&owner)
	if err != nil {
		return missing(err)
	}
	if actor == owner {
		return ErrForbidden
	}
	if want {
		_, err = tx.ExecContext(ctx, `INSERT INTO metar_creator_subscription(user_id,column_id) VALUES(?,?) ON DUPLICATE KEY UPDATE column_id=column_id`, actor, column)
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM metar_creator_subscription WHERE user_id=? AND column_id=?`, actor, column)
	}
	return err
}

// collection_group.default_group: 1 = Answer default, 2 = member-created.
// Do not change bookmark membership, its timestamp or question counts here.
func defaultFolder(ctx context.Context, tx *sql.Tx, actor string) (string, error) {
	var folder string
	err := tx.QueryRowContext(ctx, `SELECT id FROM collection_group WHERE user_id=? AND default_group=1 ORDER BY id LIMIT 1 FOR UPDATE`, actor).Scan(&folder)
	if errors.Is(err, sql.ErrNoRows) {
		return inserted(tx.ExecContext(ctx, `INSERT INTO collection_group(user_id,name,default_group) VALUES(?,'default',1)`, actor))
	}
	return folder, err
}
func organize(ctx context.Context, tx *sql.Tx, actor string, c Command) (string, error) {
	var err error
	if c.Folder != "" {
		var kind int
		err = tx.QueryRowContext(ctx, `SELECT default_group FROM collection_group WHERE user_id=? AND id=? FOR UPDATE`, actor, c.Folder).Scan(&kind)
		if err != nil {
			return "", missing(err)
		}
		if kind != 2 && !(kind == 1 && c.Op == "move") {
			return "", ErrForbidden
		}
	}
	switch c.Op {
	case "create_folder", "rename_folder":
		_, err = defaultFolder(ctx, tx, actor)
		if err != nil {
			return "", err
		}
		var total, duplicates int
		err = tx.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(name=? AND id<>?),0) FROM collection_group WHERE user_id=?`, c.Name, zero(c.Folder), actor).Scan(&total, &duplicates)
		if err != nil {
			return "", err
		}
		if duplicates > 0 {
			return "", ErrConflict
		}
		if c.Op == "create_folder" {
			if total >= MaxFolders {
				return "", ErrLimit
			}
			return inserted(tx.ExecContext(ctx, `INSERT INTO collection_group(user_id,name,default_group) VALUES(?,?,2)`, actor, c.Name))
		}
		_, err = tx.ExecContext(ctx, `UPDATE collection_group SET name=?,updated_at=NOW() WHERE user_id=? AND id=?`, c.Name, actor, c.Folder)
	case "delete_folder":
		dest, e := defaultFolder(ctx, tx, actor)
		if e != nil {
			return "", e
		}
		if _, err = tx.ExecContext(ctx, `UPDATE collection SET user_collection_group_id=? WHERE user_id=? AND user_collection_group_id=?`, dest, actor, c.Folder); err != nil {
			return "", err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM collection_group WHERE user_id=? AND id=? AND default_group=2`, actor, c.Folder)
	case "move":
		var row sql.Result
		row, err = tx.ExecContext(ctx, `UPDATE collection SET user_collection_group_id=? WHERE user_id=? AND id=? AND user_collection_group_id=?`, c.Folder, actor, c.Bookmark, c.From)
		if err == nil {
			n, e := row.RowsAffected()
			if e != nil {
				return "", e
			}
			if n != 1 {
				return "", ErrConflict
			}
		}
	default:
		return "", ErrInvalid
	}
	return c.Folder, err
}
func zero(s string) string {
	if s == "" {
		return "0"
	}
	return s
}
