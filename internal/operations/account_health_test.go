package operations

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ThanatosXingYu/TeleNexux/internal/account"
)

func TestListAccountHealthCombinesAuthorizationCollectionAndIndexState(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }

	if err := createHealthTestAccounts(ctx, service, now); err != nil {
		t.Fatalf("create health accounts: %v", err)
	}
	if _, err := service.db.ExecContext(ctx, `
INSERT INTO monitor_rules (
	id, name, account_id, peer_type, peer_id, peer_title,
	keywords_json, exclude_keywords_json, cooldown_seconds,
	notification_channel_id, owner, enabled, last_message_id,
	created_at, updated_at
) VALUES (1, 'Health', 7, 'chat', 42, 'Operations', '[]', '[]', 0, 1,
	'tester', 1, 101, ?, ?)`,
		now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano),
	); err != nil {
		t.Fatalf("seed health rule: %v", err)
	}
	if _, err := service.db.ExecContext(ctx, `
INSERT INTO monitor_rules (
	id, name, account_id, peer_type, peer_id, peer_title,
	keywords_json, exclude_keywords_json, cooldown_seconds,
	notification_channel_id, owner, enabled, last_message_id,
	created_at, updated_at
) VALUES (2, 'Healthy target', 7, 'chat', 43, 'Healthy', '[]', '[]', 0, 1,
	'tester', 1, 0, ?, ?)`,
		now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano),
	); err != nil {
		t.Fatalf("seed second health rule: %v", err)
	}
	if _, err := service.db.ExecContext(ctx, `
INSERT INTO monitor_checkpoints (
	account_id, peer_type, peer_id, last_message_id, last_success_at,
	consecutive_failures, last_error, backlog_detected, updated_at
) VALUES (7, 'chat', 43, 0, ?, 0, '', 0, ?)`,
		now.Add(-2*time.Minute).Format(time.RFC3339Nano),
		now.Add(-2*time.Minute).Format(time.RFC3339Nano),
	); err != nil {
		t.Fatalf("seed healthy collection target: %v", err)
	}
	if _, err := service.db.ExecContext(ctx, `
INSERT INTO monitor_checkpoints (
	account_id, peer_type, peer_id, last_message_id, last_success_at,
	consecutive_failures, last_error, backlog_detected, updated_at
) VALUES (7, 'chat', 42, 101, ?, 1, 'context deadline exceeded', 1, ?)`,
		now.Add(-time.Minute).Format(time.RFC3339Nano),
		now.Format(time.RFC3339Nano),
	); err != nil {
		t.Fatalf("seed collection health: %v", err)
	}
	if _, _, err := service.IngestMessages(ctx, []MessageRecord{{
		AccountID: 7,
		PeerType:  "chat",
		PeerID:    42,
		PeerTitle: "Operations",
		MessageID: 101,
		Sender:    "Alice",
		Text:      "indexed message",
		SentAt:    now,
	}}); err != nil {
		t.Fatalf("seed indexed message: %v", err)
	}

	items, err := service.ListAccountHealth(ctx, []AccountListenerHealth{{
		AccountID:       7,
		Connected:       true,
		LastConnectedAt: &now,
	}})
	if err != nil {
		t.Fatalf("ListAccountHealth() error = %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("ListAccountHealth() = %+v", items)
	}
	byID := make(map[int64]AccountHealth, len(items))
	for _, item := range items {
		byID[item.AccountID] = item
	}
	healthy := byID[7]
	if healthy.Conclusion != AccountHealthDegraded ||
		healthy.Capabilities.Authorization.Status != AccountCapabilityHealthy ||
		healthy.Capabilities.Realtime.Status != AccountCapabilityHealthy ||
		healthy.Capabilities.Indexing.Status != AccountCapabilityHealthy ||
		healthy.Capabilities.Collection.Status != AccountCapabilityDegraded ||
		healthy.Capabilities.SearchIndex.Status != AccountCapabilityHealthy {
		t.Fatalf("account 7 health = %+v", healthy)
	}
	if healthy.Capabilities.Collection.Reason == "" {
		t.Fatal("degraded collection should explain its cause")
	}
	offline := byID[8]
	if offline.Conclusion != AccountHealthUncollectable ||
		offline.Capabilities.Authorization.Status != AccountCapabilityUnavailable ||
		offline.Capabilities.Realtime.Status != AccountCapabilityNotApplicable {
		t.Fatalf("account 8 health = %+v", offline)
	}
}

func TestAccountRealtimeHealthDistinguishesPollingFallback(t *testing.T) {
	now := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	item := account.Account{Status: account.StatusOnline}

	connected := accountRealtimeHealth(item, AccountListenerHealth{
		Connected:       true,
		LastConnectedAt: &now,
	})
	if connected.Status != AccountCapabilityHealthy || connected.Reason != "实时监听已连接" {
		t.Fatalf("connected realtime health = %+v", connected)
	}

	disconnected := accountRealtimeHealth(item, AccountListenerHealth{
		Connected: false,
		LastError: "network unavailable",
	})
	if disconnected.Status != AccountCapabilityDegraded ||
		!strings.Contains(disconnected.Reason, "轮询补漏") {
		t.Fatalf("disconnected realtime health = %+v", disconnected)
	}
}

func TestAccountHealthConclusionPrioritizesUnavailableCapabilities(t *testing.T) {
	conclusion, reason := accountHealthConclusion(AccountCapabilities{
		Authorization: AccountCapability{Status: AccountCapabilityHealthy},
		Collection:    AccountCapability{Status: AccountCapabilityDegraded, Reason: "积压"},
		Indexing:      AccountCapability{Status: AccountCapabilityHealthy},
		Proxy:         AccountCapability{Status: AccountCapabilityUnavailable, Reason: "代理不可达"},
		Notifications: AccountCapability{Status: AccountCapabilityHealthy},
		SearchIndex:   AccountCapability{Status: AccountCapabilityNotApplicable},
	})
	if conclusion != AccountHealthUncollectable || reason != "代理不可达" {
		t.Fatalf("accountHealthConclusion() = %q, %q", conclusion, reason)
	}
}

func createHealthTestAccounts(
	ctx context.Context,
	service *Service,
	now time.Time,
) error {
	_, err := service.db.ExecContext(ctx, `
CREATE TABLE accounts (
	id INTEGER PRIMARY KEY,
	phone_number TEXT NOT NULL,
	username TEXT NOT NULL DEFAULT '',
	display_name TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL,
	status_reason TEXT NOT NULL DEFAULT '',
	last_verified_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	purge_state TEXT NOT NULL DEFAULT 'active',
	purge_error TEXT NOT NULL DEFAULT '',
	deletion_requested_at TEXT NOT NULL DEFAULT '',
	deletion_effective_at TEXT NOT NULL DEFAULT '',
	proxy_enabled INTEGER NOT NULL DEFAULT 0,
	proxy_host TEXT NOT NULL DEFAULT '',
	proxy_port INTEGER NOT NULL DEFAULT 0,
	proxy_username TEXT NOT NULL DEFAULT '',
	proxy_last_checked_at TEXT NOT NULL DEFAULT '',
	proxy_last_error TEXT NOT NULL DEFAULT ''
)`)
	if err != nil {
		return err
	}
	timestamp := now.Format(time.RFC3339Nano)
	_, err = service.db.ExecContext(ctx, `
INSERT INTO accounts (
	id, phone_number, status, last_verified_at, created_at, updated_at
) VALUES
	(7, '+15550001007', 'online', ?, ?, ?),
	(8, '+15550001008', 'error', ?, ?, ?)`,
		timestamp, timestamp, timestamp,
		timestamp, timestamp, timestamp,
	)
	return err
}
