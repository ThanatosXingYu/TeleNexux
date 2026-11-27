package operations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalidNotificationSilence = errors.New("invalid notification silence")

type NotificationSilence struct {
	Active bool       `json:"active"`
	Until  *time.Time `json:"until,omitempty"`
	Actor  string     `json:"actor,omitempty"`
}

func readNotificationSilence(ctx context.Context, tx *sql.Tx, now time.Time) (NotificationSilence, error) {
	var until int64
	var actor string
	err := tx.QueryRowContext(ctx, `
SELECT until_unix, actor FROM notification_silence WHERE id = 1 AND until_unix > ?`, now.Unix()).Scan(&until, &actor)
	if errors.Is(err, sql.ErrNoRows) {
		return NotificationSilence{}, nil
	}
	if err != nil {
		return NotificationSilence{}, fmt.Errorf("read webhook silence: %w", err)
	}
	expiry := time.Unix(until, 0).UTC()
	return NotificationSilence{Active: true, Until: &expiry, Actor: actor}, nil
}

// SetNotificationSilence defers new webhook claims. Zero minutes resumes delivery.
func (s *Service) SetNotificationSilence(ctx context.Context, minutes int, actor string) (NotificationSilence, error) {
	if minutes < 0 || minutes > 24*60 || strings.TrimSpace(actor) == "" {
		return NotificationSilence{}, ErrInvalidNotificationSilence
	}
	if minutes == 0 {
		if _, err := s.db.ExecContext(ctx, "DELETE FROM notification_silence WHERE id = 1"); err != nil {
			return NotificationSilence{}, fmt.Errorf("clear webhook silence: %w", err)
		}
		return NotificationSilence{}, nil
	}
	until := s.now().UTC().Add(time.Duration(minutes) * time.Minute).Truncate(time.Second)
	if _, err := s.db.ExecContext(ctx, `
INSERT INTO notification_silence(id, until_unix, actor) VALUES (1, ?, ?)
ON CONFLICT(id) DO UPDATE SET until_unix = excluded.until_unix, actor = excluded.actor`, until.Unix(), actor); err != nil {
		return NotificationSilence{}, fmt.Errorf("set webhook silence: %w", err)
	}
	return NotificationSilence{Active: true, Until: &until, Actor: actor}, nil
}
