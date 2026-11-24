package operations

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ThanatosXingYu/TeleNexux/internal/account"
)

const (
	AccountHealthCollectable       = "collectable"
	AccountHealthDegraded          = "degraded"
	AccountHealthUncollectable     = "uncollectable"
	AccountCapabilityHealthy       = "healthy"
	AccountCapabilityDegraded      = "degraded"
	AccountCapabilityUnavailable   = "unavailable"
	AccountCapabilityNotApplicable = "not_applicable"
)

type AccountCapability struct {
	Status    string     `json:"status"`
	Reason    string     `json:"reason,omitempty"`
	CheckedAt *time.Time `json:"checked_at,omitempty"`
}

type AccountCapabilities struct {
	Connectivity  AccountCapability `json:"connectivity"`
	Authorization AccountCapability `json:"authorization"`
	Verification  AccountCapability `json:"verification"`
	Realtime      AccountCapability `json:"realtime"`
	Proxy         AccountCapability `json:"proxy"`
	Collection    AccountCapability `json:"collection"`
	LastSuccess   AccountCapability `json:"last_collection_success"`
	Indexing      AccountCapability `json:"indexing"`
	Notifications AccountCapability `json:"notifications"`
	SearchIndex   AccountCapability `json:"search_index"`
}

type AccountHealth struct {
	AccountID    int64               `json:"account_id"`
	Conclusion   string              `json:"conclusion"`
	Reason       string              `json:"reason,omitempty"`
	CollectedAt  time.Time           `json:"collected_at"`
	Capabilities AccountCapabilities `json:"capabilities"`
}

// AccountListenerHealth is a transport-neutral snapshot of one account's
// long-lived Telegram listener. The operations store never opens a connection
// itself; callers provide the state owned by the chat worker.
type AccountListenerHealth struct {
	AccountID       int64      `json:"account_id"`
	Connected       bool       `json:"connected"`
	LastConnectedAt *time.Time `json:"last_connected_at,omitempty"`
	LastError       string     `json:"last_error,omitempty"`
}

type accountCollectionHealth struct {
	lastError        string
	lastSuccess      string
	targetCount      int
	failedTargets    int
	neverSucceeded   int
	backlogTargets   int
	floodWaitTargets int
	hasTarget        bool
}

func (s *Service) ListAccountHealth(
	ctx context.Context,
	listeners []AccountListenerHealth,
) ([]AccountHealth, error) {
	accounts, err := s.listHealthAccounts(ctx)
	if err != nil {
		return nil, err
	}
	accountIDs := make([]int64, 0, len(accounts))
	for _, item := range accounts {
		accountIDs = append(accountIDs, item.ID)
	}
	collection, err := s.listAccountCollectionHealth(ctx)
	if err != nil {
		return nil, err
	}
	notifications, err := s.listAccountNotificationHealth(ctx)
	if err != nil {
		return nil, err
	}
	searchHealth, err := s.searchIndexHealthForAccounts(ctx, accountIDs)
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	listenerByAccount := make(map[int64]AccountListenerHealth, len(listeners))
	for _, listener := range listeners {
		listenerByAccount[listener.AccountID] = listener
	}
	result := make([]AccountHealth, 0, len(accounts))
	for _, item := range accounts {
		result = append(result, buildAccountHealth(
			item,
			listenerByAccount[item.ID],
			collection[item.ID],
			notifications[item.ID],
			searchHealth[item.ID],
			now,
		))
	}
	return result, nil
}

func (s *Service) listHealthAccounts(ctx context.Context) ([]account.Account, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, phone_number, username, display_name, status, status_reason,
	last_verified_at, created_at, updated_at, purge_state, purge_error,
	deletion_requested_at, deletion_effective_at, proxy_enabled, proxy_host,
	proxy_port, proxy_username, proxy_last_checked_at, proxy_last_error
FROM accounts
WHERE purge_state = 'active'
ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list account health accounts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make([]account.Account, 0)
	for rows.Next() {
		item, err := scanHealthAccount(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate account health accounts: %w", err)
	}
	return items, nil
}

type healthScanner interface {
	Scan(dest ...any) error
}

func scanHealthAccount(scanner healthScanner) (account.Account, error) {
	var (
		item                                               account.Account
		createdAt, updatedAt                               string
		lastVerified, deletionRequested, deletionEffective string
		proxyLastChecked                                   string
		proxyEnabled                                       int
	)
	if err := scanner.Scan(
		&item.ID,
		&item.PhoneNumber,
		&item.Username,
		&item.DisplayName,
		&item.Status,
		&item.StatusReason,
		&lastVerified,
		&createdAt,
		&updatedAt,
		&item.PurgeState,
		&item.PurgeError,
		&deletionRequested,
		&deletionEffective,
		&proxyEnabled,
		&item.Proxy.Host,
		&item.Proxy.Port,
		&item.Proxy.Username,
		&proxyLastChecked,
		&item.Proxy.LastError,
	); err != nil {
		return account.Account{}, fmt.Errorf("scan account health account: %w", err)
	}
	item.Proxy.Enabled = proxyEnabled != 0
	item.Proxy.Configured = item.Proxy.Host != ""
	var err error
	item.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return account.Account{}, fmt.Errorf("parse account health creation time: %w", err)
	}
	item.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		return account.Account{}, fmt.Errorf("parse account health update time: %w", err)
	}
	if lastVerified != "" {
		value, err := time.Parse(time.RFC3339Nano, lastVerified)
		if err != nil {
			return account.Account{}, fmt.Errorf("parse account health verification time: %w", err)
		}
		item.LastVerifiedAt = &value
	}
	if deletionRequested != "" {
		value, err := time.Parse(time.RFC3339Nano, deletionRequested)
		if err != nil {
			return account.Account{}, fmt.Errorf("parse account health deletion request time: %w", err)
		}
		item.DeletionRequestedAt = &value
	}
	if deletionEffective != "" {
		value, err := time.Parse(time.RFC3339Nano, deletionEffective)
		if err != nil {
			return account.Account{}, fmt.Errorf("parse account health deletion effective time: %w", err)
		}
		item.DeletionEffectiveAt = &value
	}
	if proxyLastChecked != "" {
		value, err := time.Parse(time.RFC3339Nano, proxyLastChecked)
		if err != nil {
			return account.Account{}, fmt.Errorf("parse account health proxy time: %w", err)
		}
		item.Proxy.LastChecked = &value
	}
	return item, nil
}

func (s *Service) listAccountCollectionHealth(
	ctx context.Context,
) (map[int64]accountCollectionHealth, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT target.account_id,
	COUNT(1),
	COALESCE(SUM(CASE WHEN COALESCE(checkpoint.consecutive_failures, 0) > 0 THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN COALESCE(checkpoint.last_success_at, '') = '' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN COALESCE(checkpoint.backlog_detected, 0) <> 0 THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN LOWER(COALESCE(checkpoint.last_error, '')) LIKE '%rate limited%'
		OR LOWER(COALESCE(checkpoint.last_error, '')) LIKE '%flood%' THEN 1 ELSE 0 END), 0),
	COALESCE(MAX(NULLIF(checkpoint.last_error, '')), ''),
	COALESCE(MAX(NULLIF(checkpoint.last_success_at, '')), '')
FROM (
	SELECT DISTINCT account_id, peer_type, peer_id
	FROM monitor_rules
	WHERE enabled = 1
) AS target
LEFT JOIN monitor_checkpoints AS checkpoint
	ON checkpoint.account_id = target.account_id
	AND checkpoint.peer_type = target.peer_type
	AND checkpoint.peer_id = target.peer_id
GROUP BY target.account_id`)
	if err != nil {
		return nil, fmt.Errorf("list account collection health: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make(map[int64]accountCollectionHealth)
	for rows.Next() {
		var (
			accountID int64
			item      accountCollectionHealth
		)
		if err := rows.Scan(
			&accountID,
			&item.targetCount,
			&item.failedTargets,
			&item.neverSucceeded,
			&item.backlogTargets,
			&item.floodWaitTargets,
			&item.lastError,
			&item.lastSuccess,
		); err != nil {
			return nil, fmt.Errorf("scan account collection health: %w", err)
		}
		item.hasTarget = true
		items[accountID] = item
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate account collection health: %w", err)
	}
	return items, nil
}

type accountNotificationHealth struct {
	lastError string
	queued    int
	failed    int
}

func (s *Service) listAccountNotificationHealth(
	ctx context.Context,
) (map[int64]accountNotificationHealth, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT alert.account_id,
	COALESCE(SUM(CASE WHEN delivery.state = 'queued' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN delivery.state = 'failed' THEN 1 ELSE 0 END), 0),
	COALESCE(MAX(CASE WHEN delivery.state = 'failed'
		THEN delivery.error_text ELSE '' END), '')
FROM monitor_alerts AS alert
JOIN notification_deliveries AS delivery ON delivery.alert_id = alert.id
GROUP BY alert.account_id`)
	if err != nil {
		return nil, fmt.Errorf("list account notification health: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make(map[int64]accountNotificationHealth)
	for rows.Next() {
		var (
			accountID int64
			item      accountNotificationHealth
		)
		if err := rows.Scan(
			&accountID,
			&item.queued,
			&item.failed,
			&item.lastError,
		); err != nil {
			return nil, fmt.Errorf("scan account notification health: %w", err)
		}
		items[accountID] = item
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate account notification health: %w", err)
	}
	return items, nil
}

func (s *Service) searchIndexHealthForAccounts(
	ctx context.Context,
	accountIDs []int64,
) (map[int64]AccountCapability, error) {
	items := make(map[int64]AccountCapability)
	if len(accountIDs) == 0 {
		return items, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(accountIDs)), ",")
	args := make([]any, 0, len(accountIDs))
	for _, accountID := range accountIDs {
		args = append(args, accountID)
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT projection.account_id,
	COUNT(1),
	COALESCE(SUM(CASE WHEN document.id IS NULL THEN 1 ELSE 0 END), 0)
FROM indexed_messages AS projection
LEFT JOIN indexed_messages_fts_docsize AS document ON document.id = projection.rowid
WHERE projection.deleted_at = ''
	AND projection.account_id IN (`+placeholders+`)
GROUP BY projection.account_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list account search index health: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			accountID int64
			total     int
			missing   int
		)
		if err := rows.Scan(&accountID, &total, &missing); err != nil {
			return nil, fmt.Errorf("scan account search index health: %w", err)
		}
		if missing > 0 {
			items[accountID] = AccountCapability{
				Status: AccountCapabilityDegraded,
				Reason: fmt.Sprintf("%d 条消息未进入全文索引", missing),
			}
			continue
		}
		items[accountID] = AccountCapability{
			Status: AccountCapabilityHealthy,
			Reason: fmt.Sprintf("%d 条消息可搜索", total),
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate account search index health: %w", err)
	}
	return items, nil
}

func buildAccountHealth(
	item account.Account,
	listener AccountListenerHealth,
	collection accountCollectionHealth,
	notifications accountNotificationHealth,
	search AccountCapability,
	now time.Time,
) AccountHealth {
	result := AccountHealth{
		AccountID:   item.ID,
		CollectedAt: now,
		Capabilities: AccountCapabilities{
			Connectivity:  accountConnectivityHealth(item),
			Authorization: accountAuthorizationHealth(item, now),
			Verification:  accountVerificationHealth(item, now),
			Realtime:      accountRealtimeHealth(item, listener),
			Proxy:         accountProxyHealth(item),
			Collection:    accountCollectionCapability(collection),
			LastSuccess:   accountCollectionSuccessCapability(collection),
			Indexing:      accountSearchIndexCapability(search),
			Notifications: accountNotificationCapability(notifications),
			SearchIndex:   search,
		},
	}
	if result.Capabilities.SearchIndex.Status == "" {
		result.Capabilities.SearchIndex = AccountCapability{
			Status: AccountCapabilityNotApplicable,
			Reason: "该账号还没有已索引消息",
		}
		result.Capabilities.Indexing = AccountCapability{
			Status: AccountCapabilityNotApplicable,
			Reason: "该账号还没有已索引消息",
		}
	}
	result.Conclusion, result.Reason = accountHealthConclusion(result.Capabilities)
	return result
}

func accountConnectivityHealth(item account.Account) AccountCapability {
	switch item.Status {
	case account.StatusOnline:
		return AccountCapability{Status: AccountCapabilityHealthy, Reason: "最近授权与连接可用"}
	case account.StatusPaused:
		return AccountCapability{Status: AccountCapabilityNotApplicable, Reason: "账号已暂停"}
	default:
		return AccountCapability{Status: AccountCapabilityUnavailable, Reason: "账号当前不能连接 Telegram"}
	}
}

func accountVerificationHealth(item account.Account, now time.Time) AccountCapability {
	checked := item.LastVerifiedAt
	if checked == nil {
		return AccountCapability{Status: AccountCapabilityDegraded, Reason: "尚无真实校验时间"}
	}
	if now.Sub(*checked) > 10*time.Minute {
		return AccountCapability{
			Status:    AccountCapabilityDegraded,
			Reason:    "超过 10 分钟未完成真实校验",
			CheckedAt: checked,
		}
	}
	return AccountCapability{Status: AccountCapabilityHealthy, CheckedAt: checked}
}

func accountAuthorizationHealth(item account.Account, now time.Time) AccountCapability {
	checked := item.LastVerifiedAt
	switch item.Status {
	case account.StatusOnline:
		if checked == nil || now.Sub(*checked) > 10*time.Minute {
			return AccountCapability{
				Status:    AccountCapabilityDegraded,
				Reason:    "授权状态需要重新校验",
				CheckedAt: checked,
			}
		}
		return AccountCapability{Status: AccountCapabilityHealthy, CheckedAt: checked}
	case account.StatusError:
		return AccountCapability{
			Status:    AccountCapabilityUnavailable,
			Reason:    fallbackReason(item.StatusReason, "授权已失效，请重新登录"),
			CheckedAt: checked,
		}
	default:
		return AccountCapability{
			Status:    AccountCapabilityUnavailable,
			Reason:    fallbackReason(item.StatusReason, "账号尚未完成授权校验"),
			CheckedAt: checked,
		}
	}
}

func accountRealtimeHealth(
	item account.Account,
	listener AccountListenerHealth,
) AccountCapability {
	if item.Status != account.StatusOnline {
		return AccountCapability{
			Status: AccountCapabilityNotApplicable,
			Reason: "授权不可用时不会建立实时连接",
		}
	}
	if listener.Connected {
		return AccountCapability{
			Status:    AccountCapabilityHealthy,
			Reason:    "实时监听已连接",
			CheckedAt: listener.LastConnectedAt,
		}
	}
	reason := strings.TrimSpace(listener.LastError)
	if reason == "" {
		reason = "实时监听尚未建立；轮询补漏仍会继续"
	} else {
		reason = reason + "；轮询补漏仍会继续"
	}
	return AccountCapability{
		Status:    AccountCapabilityDegraded,
		Reason:    reason,
		CheckedAt: listener.LastConnectedAt,
	}
}

func accountProxyHealth(item account.Account) AccountCapability {
	proxy := item.Proxy
	checked := proxy.LastChecked
	switch {
	case !proxy.Enabled:
		return AccountCapability{Status: AccountCapabilityNotApplicable, Reason: "未启用代理"}
	case !proxy.Configured:
		return AccountCapability{
			Status:    AccountCapabilityUnavailable,
			Reason:    "代理已启用但凭据未配置",
			CheckedAt: checked,
		}
	case proxy.LastError != "":
		return AccountCapability{
			Status:    AccountCapabilityUnavailable,
			Reason:    proxy.LastError,
			CheckedAt: checked,
		}
	case checked == nil:
		return AccountCapability{
			Status: AccountCapabilityDegraded,
			Reason: "代理尚未完成连通性检查",
		}
	default:
		return AccountCapability{Status: AccountCapabilityHealthy, CheckedAt: checked}
	}
}

func accountCollectionCapability(collection accountCollectionHealth) AccountCapability {
	if !collection.hasTarget {
		return AccountCapability{
			Status: AccountCapabilityNotApplicable,
			Reason: "没有启用的采集目标",
		}
	}
	reason := fmt.Sprintf("%d 个采集目标均可推进 checkpoint", collection.targetCount)
	status := AccountCapabilityHealthy
	if collection.failedTargets > 0 {
		status = AccountCapabilityDegraded
		reason = fmt.Sprintf(
			"%d / %d 个采集目标连续失败",
			collection.failedTargets,
			collection.targetCount,
		)
	} else if collection.floodWaitTargets > 0 {
		status = AccountCapabilityDegraded
		reason = fmt.Sprintf(
			"%d / %d 个采集目标遇到 Telegram FloodWait",
			collection.floodWaitTargets,
			collection.targetCount,
		)
	} else if collection.neverSucceeded > 0 {
		status = AccountCapabilityDegraded
		reason = fmt.Sprintf(
			"%d / %d 个采集目标尚未成功完成一次采集",
			collection.neverSucceeded,
			collection.targetCount,
		)
	} else if collection.backlogTargets > 0 {
		status = AccountCapabilityDegraded
		reason = fmt.Sprintf(
			"%d / %d 个采集目标检测到历史消息积压",
			collection.backlogTargets,
			collection.targetCount,
		)
	}
	return AccountCapability{Status: status, Reason: reason}
}

func accountCollectionSuccessCapability(collection accountCollectionHealth) AccountCapability {
	if !collection.hasTarget {
		return AccountCapability{
			Status: AccountCapabilityNotApplicable,
			Reason: "没有启用的采集目标",
		}
	}
	checkedAt := parseCapabilityTime(collection.lastSuccess)
	switch {
	case checkedAt == nil:
		return AccountCapability{
			Status: AccountCapabilityDegraded,
			Reason: "所有采集目标尚无成功记录",
		}
	case collection.neverSucceeded > 0:
		return AccountCapability{
			Status: AccountCapabilityDegraded,
			Reason: fmt.Sprintf(
				"%d / %d 个采集目标尚无成功记录；该时间仅来自已有成功的目标",
				collection.neverSucceeded,
				collection.targetCount,
			),
			CheckedAt: checkedAt,
		}
	default:
		return AccountCapability{
			Status:    AccountCapabilityHealthy,
			Reason:    "所有采集目标均有成功记录",
			CheckedAt: checkedAt,
		}
	}
}

func accountNotificationCapability(notification accountNotificationHealth) AccountCapability {
	switch {
	case notification.failed > 0:
		return AccountCapability{
			Status: AccountCapabilityUnavailable,
			Reason: fmt.Sprintf("%d 条通知投递最终失败；告警仍可在站内查看", notification.failed),
		}
	case notification.queued > 0:
		return AccountCapability{
			Status: AccountCapabilityDegraded,
			Reason: fmt.Sprintf("%d 条通知等待投递", notification.queued),
		}
	default:
		return AccountCapability{Status: AccountCapabilityHealthy}
	}
}

func accountSearchIndexCapability(current AccountCapability) AccountCapability {
	if current.Status != AccountCapabilityHealthy {
		return current
	}
	return AccountCapability{
		Status: AccountCapabilityHealthy,
		Reason: "全文索引可用于搜索",
	}
}

func accountHealthConclusion(capabilities AccountCapabilities) (string, string) {
	collectionChecks := []AccountCapability{
		capabilities.Connectivity,
		capabilities.Authorization,
		capabilities.Verification,
		capabilities.Collection,
	}
	investigationChecks := []AccountCapability{
		capabilities.Proxy,
		capabilities.Indexing,
		capabilities.Notifications,
		capabilities.SearchIndex,
	}
	for _, capability := range collectionChecks {
		if capability.Status == AccountCapabilityUnavailable {
			if capability.Reason != "" {
				return AccountHealthUncollectable, capability.Reason
			}
			return AccountHealthUncollectable, "存在不可用的必要能力"
		}
	}
	for _, capability := range collectionChecks {
		if capability.Status == AccountCapabilityDegraded {
			if capability.Reason != "" {
				return AccountHealthDegraded, capability.Reason
			}
			return AccountHealthDegraded, "存在降级能力"
		}
	}
	for _, capability := range investigationChecks {
		if capability.Status == AccountCapabilityUnavailable || capability.Status == AccountCapabilityDegraded {
			if capability.Reason != "" {
				return AccountHealthDegraded, capability.Reason
			}
			return AccountHealthDegraded, "采集仍可用，但调查辅助能力尚未就绪"
		}
	}
	if capabilities.Collection.Status == AccountCapabilityNotApplicable {
		if capabilities.Realtime.Status == AccountCapabilityHealthy {
			return AccountHealthCollectable, "账号授权与实时监听可用；尚未配置启用的采集目标"
		}
		return AccountHealthCollectable, "账号授权与连接可用；尚未配置启用的采集目标"
	}
	if capabilities.SearchIndex.Status == AccountCapabilityNotApplicable {
		return AccountHealthCollectable, "账号授权与连接可用；尚无已索引消息"
	}
	return AccountHealthCollectable, "授权、采集、通知和索引均已就绪"
}

func fallbackReason(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

func parseCapabilityTime(value string) *time.Time {
	if value == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil
	}
	return &parsed
}
