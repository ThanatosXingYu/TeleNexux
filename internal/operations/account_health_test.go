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
	if healthy.Capabilities.Collection.Reason != "1 / 2 个采集目标连续失败" ||
		healthy.Capabilities.Collection.CheckedAt != nil {
		t.Fatalf("account 7 collection explanation = %+v", healthy.Capabilities.Collection)
	}
	if healthy.Capabilities.LastSuccess.Status != AccountCapabilityHealthy ||
		healthy.Capabilities.LastSuccess.CheckedAt == nil ||
		!healthy.Capabilities.LastSuccess.CheckedAt.Equal(now.Add(-time.Minute)) {
		t.Fatalf("account 7 last collection success = %+v", healthy.Capabilities.LastSuccess)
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
		Realtime:      AccountCapability{Status: AccountCapabilityHealthy},
		Collection:    AccountCapability{Status: AccountCapabilityDegraded, Reason: "积压"},
		Indexing:      AccountCapability{Status: AccountCapabilityHealthy},
		Proxy:         AccountCapability{Status: AccountCapabilityHealthy},
		Notifications: AccountCapability{Status: AccountCapabilityHealthy},
		SearchIndex:   AccountCapability{Status: AccountCapabilityNotApplicable},
	})
	if conclusion != AccountHealthDegraded || reason != "积压" {
		t.Fatalf("accountHealthConclusion() = %q, %q", conclusion, reason)
	}
}

func TestAccountHealthConclusionKeepsPollingCollectionWhenOnlyListenerDegrades(t *testing.T) {
	conclusion, reason := accountHealthConclusion(AccountCapabilities{
		Connectivity:  AccountCapability{Status: AccountCapabilityHealthy},
		Authorization: AccountCapability{Status: AccountCapabilityHealthy},
		Verification:  AccountCapability{Status: AccountCapabilityHealthy},
		Realtime: AccountCapability{
			Status: AccountCapabilityDegraded,
			Reason: "实时监听已断开；周期轮询与补漏仍可用",
		},
		Collection:  AccountCapability{Status: AccountCapabilityHealthy, Reason: "1 个采集目标可推进 checkpoint"},
		Indexing:    AccountCapability{Status: AccountCapabilityHealthy},
		Proxy:       AccountCapability{Status: AccountCapabilityNotApplicable},
		SearchIndex: AccountCapability{Status: AccountCapabilityHealthy},
	})
	if conclusion != AccountHealthCollectable || reason != "授权、采集、通知和索引均已就绪" {
		t.Fatalf("listener-only degradation conclusion = %q, %q", conclusion, reason)
	}
}

func TestAccountHealthConclusionTreatsProxyFailureAsInvestigationDegradation(t *testing.T) {
	conclusion, reason := accountHealthConclusion(AccountCapabilities{
		Authorization: AccountCapability{Status: AccountCapabilityHealthy},
		Collection:    AccountCapability{Status: AccountCapabilityHealthy},
		Indexing:      AccountCapability{Status: AccountCapabilityHealthy},
		Proxy:         AccountCapability{Status: AccountCapabilityUnavailable, Reason: "代理不可达"},
		Notifications: AccountCapability{Status: AccountCapabilityHealthy},
		SearchIndex:   AccountCapability{Status: AccountCapabilityNotApplicable},
	})
	if conclusion != AccountHealthDegraded || reason != "代理不可达" {
		t.Fatalf("proxy failure conclusion = %q, %q", conclusion, reason)
	}
}

func TestAccountHealthConclusionKeepsDeliveryFailureFromBlockingCollection(t *testing.T) {
	conclusion, reason := accountHealthConclusion(AccountCapabilities{
		Authorization: AccountCapability{Status: AccountCapabilityHealthy},
		Collection:    AccountCapability{Status: AccountCapabilityHealthy, Reason: "2 个采集目标均可推进 checkpoint"},
		Indexing:      AccountCapability{Status: AccountCapabilityHealthy},
		Proxy:         AccountCapability{Status: AccountCapabilityNotApplicable},
		Notifications: AccountCapability{
			Status: AccountCapabilityUnavailable,
			Reason: "1 条通知投递最终失败",
		},
		SearchIndex: AccountCapability{Status: AccountCapabilityHealthy},
	})
	if conclusion != AccountHealthDegraded || reason != "1 条通知投递最终失败" {
		t.Fatalf("delivery failure conclusion = %q, %q", conclusion, reason)
	}
}

func TestAccountHealthConclusionExplainsMissingCollectionTargets(t *testing.T) {
	capabilities := AccountCapabilities{
		Connectivity:  AccountCapability{Status: AccountCapabilityHealthy},
		Authorization: AccountCapability{Status: AccountCapabilityHealthy},
		Verification:  AccountCapability{Status: AccountCapabilityHealthy},
		Realtime:      AccountCapability{Status: AccountCapabilityHealthy},
		Collection: AccountCapability{
			Status: AccountCapabilityNotApplicable,
			Reason: "没有启用的采集目标",
		},
		Indexing:      AccountCapability{Status: AccountCapabilityHealthy},
		Proxy:         AccountCapability{Status: AccountCapabilityNotApplicable},
		Notifications: AccountCapability{Status: AccountCapabilityHealthy},
		SearchIndex:   AccountCapability{Status: AccountCapabilityHealthy},
	}

	conclusion, reason := accountHealthConclusion(capabilities)
	if conclusion != AccountHealthCollectable ||
		reason != "账号授权与实时监听可用；尚未配置启用的采集目标" {
		t.Fatalf("missing collection target conclusion = %q, %q", conclusion, reason)
	}
}

func TestAccountHealthConclusionExplainsEmptySearchIndex(t *testing.T) {
	conclusion, reason := accountHealthConclusion(AccountCapabilities{
		Connectivity:  AccountCapability{Status: AccountCapabilityHealthy},
		Authorization: AccountCapability{Status: AccountCapabilityHealthy},
		Verification:  AccountCapability{Status: AccountCapabilityHealthy},
		Realtime:      AccountCapability{Status: AccountCapabilityHealthy},
		Collection:    AccountCapability{Status: AccountCapabilityHealthy},
		Indexing:      AccountCapability{Status: AccountCapabilityHealthy},
		Proxy:         AccountCapability{Status: AccountCapabilityNotApplicable},
		Notifications: AccountCapability{Status: AccountCapabilityHealthy},
		SearchIndex:   AccountCapability{Status: AccountCapabilityNotApplicable},
	})
	if conclusion != AccountHealthCollectable ||
		reason != "账号授权与连接可用；尚无已索引消息" {
		t.Fatalf("empty search index conclusion = %q, %q", conclusion, reason)
	}
}

func TestAccountCollectionCapabilityReportsTargetCounts(t *testing.T) {
	now := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	lastSuccess := now.Add(-time.Minute).Format(time.RFC3339Nano)
	tests := []struct {
		name       string
		collection accountCollectionHealth
		wantStatus string
		wantReason string
	}{
		{
			name: "flood wait",
			collection: accountCollectionHealth{
				hasTarget: true, targetCount: 3, floodWaitTargets: 1, lastSuccess: lastSuccess,
			},
			wantStatus: AccountCapabilityDegraded,
			wantReason: "1 / 3 个采集目标遇到 Telegram FloodWait",
		},
		{
			name: "never succeeded",
			collection: accountCollectionHealth{
				hasTarget: true, targetCount: 2, neverSucceeded: 1, lastSuccess: lastSuccess,
			},
			wantStatus: AccountCapabilityDegraded,
			wantReason: "1 / 2 个采集目标尚未成功完成一次采集",
		},
		{
			name: "backlog",
			collection: accountCollectionHealth{
				hasTarget: true, targetCount: 2, backlogTargets: 1, lastSuccess: lastSuccess,
			},
			wantStatus: AccountCapabilityDegraded,
			wantReason: "1 / 2 个采集目标检测到历史消息积压",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			capability := accountCollectionCapability(test.collection)
			if capability.Status != test.wantStatus || capability.Reason != test.wantReason {
				t.Fatalf("accountCollectionCapability() = %+v", capability)
			}
		})
	}
}

func TestAccountCollectionSuccessDoesNotHideNeverSuccessfulTargets(t *testing.T) {
	now := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	capability := accountCollectionSuccessCapability(accountCollectionHealth{
		hasTarget:      true,
		targetCount:    2,
		neverSucceeded: 1,
		lastSuccess:    now.Format(time.RFC3339Nano),
	})
	if capability.Status != AccountCapabilityDegraded ||
		capability.Reason != "1 / 2 个采集目标尚无成功记录；该时间仅来自已有成功的目标" ||
		capability.CheckedAt == nil ||
		!capability.CheckedAt.Equal(now) {
		t.Fatalf("accountCollectionSuccessCapability() = %+v", capability)
	}

	health := AccountHealth{
		AccountID: 7,
		Capabilities: AccountCapabilities{
			LastSuccess: capability,
		},
	}
	if health.Capabilities.LastSuccess.Status != AccountCapabilityDegraded {
		t.Fatalf("health hid incomplete collection success = %+v", health)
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
