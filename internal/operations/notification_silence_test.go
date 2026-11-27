package operations

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestWebhookSilencePreservesQueueUntilReleased(t *testing.T) {
	for _, expire := range []bool{true, false} {
		name := "manual resume"
		if expire {
			name = "automatic expiry"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			s := newTestService(t)
			now := time.Now().UTC().Truncate(time.Second)
			s.now = func() time.Time { return now }
			channel, err := s.CreateWebhookChannel(ctx, "test", "https://example.test/hook", "")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.CreateRuleWithChannel(ctx, "rule", 9, "chat", 12, "test", channel.ID, nil); err != nil {
				t.Fatal(err)
			}
			state, err := s.SetNotificationSilence(ctx, 15, "operator")
			if err != nil || !state.Active || state.Until == nil || !state.Until.Equal(now.Add(15*time.Minute)) {
				t.Fatalf("start silence = %+v, %v", state, err)
			}
			if _, _, err := s.IngestMessages(ctx, []MessageRecord{{AccountID: 9, PeerType: "chat", PeerID: 12, MessageID: 1, Text: "test", SentAt: now}}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.SetNotificationSilence(ctx, -1, "operator"); !errors.Is(err, ErrInvalidNotificationSilence) {
				t.Fatalf("invalid minutes = %v", err)
			}
			now = now.Add(15*time.Minute - time.Second)
			if _, found, err := s.ClaimNotificationDelivery(ctx); found || err != nil {
				t.Fatalf("silenced claim = %t, %v", found, err)
			}
			center, err := s.NotificationCenter(ctx)
			if err != nil || !center.Silence.Active || center.Silence.Actor != "operator" || center.Summary.PendingAlerts != 1 || center.Summary.QueuedDeliveries != 1 || center.Items[0].AttemptCount != 0 {
				t.Fatalf("silenced center = %+v, %v", center, err)
			}
			if expire {
				now = now.Add(time.Second)
			} else if _, err := s.SetNotificationSilence(ctx, 0, "operator"); err != nil {
				t.Fatal(err)
			}
			delivery, found, err := s.ClaimNotificationDelivery(ctx)
			if err != nil || !found || delivery.ID != center.Items[0].ID || delivery.AttemptCount != 1 {
				t.Fatalf("resumed claim = %+v, %t, %v", delivery, found, err)
			}
		})
	}
}
