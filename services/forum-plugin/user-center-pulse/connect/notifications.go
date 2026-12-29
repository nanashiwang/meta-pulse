package connect

type notification struct {
	post
	Kind   string `json:"kind"`
	Unread bool   `json:"unread"`
}

// Native inbox JSON includes historical user/profile and content snapshots.
// Only use binary-exact allowlisted actions and target types. Resolve the
// notification's object_id through the live content chain BEFORE paginating.
// No native inbox handler is invoked (no red-dot or read-state changes).
const notificationsSQL = `WITH inbox AS (
    SELECT n.id,n.object_id,n.created_at,n.is_read,
        CAST(JSON_UNQUOTE(JSON_EXTRACT(IF(JSON_VALID(n.content),n.content,'{}'),'$.notification_action')) AS BINARY) AS event_key,
        CAST(JSON_UNQUOTE(JSON_EXTRACT(IF(JSON_VALID(n.content),n.content,'{}'),'$.object_info.object_type')) AS BINARY) AS target_type
    FROM notification n
    WHERE n.user_id=? AND n.type=1 AND n.status=1 AND n.is_read IN (1,2)
), related AS (
    SELECT i.id,i.object_id AS question_id FROM inbox i
    WHERE i.target_type='question' AND i.event_key IN (
        'notification.action.up_voted_question','notification.action.update_question','notification.action.invited_you_to_answer')
    UNION ALL
    SELECT i.id,a.question_id FROM inbox i JOIN answer a ON a.id=i.object_id AND a.status=1
    JOIN ` + "`user`" + ` au ON au.id=a.user_id AND au.status=1 AND au.mail_status=1
    WHERE i.target_type='answer' AND i.event_key IN (
        'notification.action.answer_the_question','notification.action.accept_answer',
        'notification.action.up_voted_answer','notification.action.update_answer')
    UNION ALL
    SELECT i.id,c.question_id FROM inbox i JOIN comment c ON c.id=i.object_id AND c.status=1
    JOIN ` + "`user`" + ` cu ON cu.id=c.user_id AND cu.status=1 AND cu.mail_status=1
    WHERE i.target_type='comment' AND i.event_key IN (
        'notification.action.comment_question','notification.action.comment_answer','notification.action.reply_to_you',
        'notification.action.mention_you','notification.action.up_voted_comment')
    AND (c.object_id=c.question_id OR EXISTS (
        SELECT 1 FROM answer parent JOIN ` + "`user`" + ` pu ON pu.id=parent.user_id AND pu.status=1 AND pu.mail_status=1
        WHERE parent.id=c.object_id AND parent.question_id=c.question_id AND parent.status=1
    ))
)
SELECT q.id,q.title,UNIX_TIMESTAMP(i.created_at),SUBSTRING_INDEX(i.event_key,'.',-1),i.is_read=1
FROM related rel JOIN inbox i ON i.id=rel.id JOIN question q ON q.id=rel.question_id` + author +
	`WHERE ` + visible + ` ORDER BY i.created_at DESC,i.id DESC`
