package connect

import (
	"database/sql"
	"errors"
)

// Unlike the public event list, filter registrations before pagination and
// never load the full event or its roster. Cancelling an event does not remove
// the registration; withdrawing from it does. Unknown event states are private.
const eventsSQL = `SELECT e.title,e.starts_at,e.ends_at,e.status
    FROM metar_event_member m JOIN metar_event e ON e.id=m.event_id
    WHERE m.user_id=? AND m.joined=1 AND CAST(e.status AS BINARY) IN ('published','cancelled')
    ORDER BY e.starts_at DESC,e.id DESC`

type event struct {
	Title    string `json:"title"`
	StartsAt int64  `json:"starts_at"`
	EndsAt   int64  `json:"ends_at"`
	Status   string `json:"status"`
}

// Match the member page's cancellation precedence and half-open time window.
// Capture one instant for the entire page, including events with tied times.
func scanEvent(now int64) func(*sql.Rows, *event) error {
	return func(r *sql.Rows, e *event) error {
		var state string
		if err := r.Scan(&e.Title, &e.StartsAt, &e.EndsAt, &state); err != nil {
			return err
		}
		switch {
		case state == "cancelled":
			e.Status = "cancelled"
		case state != "published":
			return errors.New("unexpected event status")
		case now >= e.EndsAt:
			e.Status = "ended"
		case now >= e.StartsAt:
			e.Status = "ongoing"
		default:
			e.Status = "upcoming"
		}
		return nil
	}
}
