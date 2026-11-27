package operations

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	NotificationKindInApp   = "in_app"
	NotificationKindWebhook = "webhook"
	notificationMaxAttempts = 5
	notificationClaimLease  = 2 * time.Minute
)

var (
	ErrNotificationClaimLost            = errors.New("notification delivery claim was lost")
	ErrNotificationDeliveryNotRetryable = errors.New("notification delivery is not retryable")
)

type WebhookChannelConfig struct {
	URL    string `json:"url"`
	Secret string `json:"secret,omitempty"`
}

type NotificationDelivery struct {
	ID             int64
	AlertID        int64
	ChannelID      int64
	ChannelKind    string
	ChannelName    string
	ChannelConfig  string
	AttemptCount   int
	NextAttemptAt  *time.Time
	RuleID         int64
	RuleName       string
	AccountID      int64
	PeerType       string
	PeerID         int64
	PeerTitle      string
	MessageID      int
	MatchedKeyword string
	MessagePreview string
	Severity       string
	AlertCreatedAt time.Time
}

type NotificationCenterDelivery struct {
	ID             int64      `json:"id"`
	AlertID        int64      `json:"alert_id"`
	BatchID        string     `json:"batch_id,omitempty"`
	ChannelID      int64      `json:"channel_id"`
	ChannelName    string     `json:"channel_name"`
	ChannelKind    string     `json:"channel_kind"`
	State          string     `json:"state"`
	AttemptCount   int        `json:"attempt_count"`
	LastAttemptAt  *time.Time `json:"last_attempt_at,omitempty"`
	NextAttemptAt  *time.Time `json:"next_attempt_at,omitempty"`
	ErrorText      string     `json:"error_text,omitempty"`
	AlertState     string     `json:"alert_state"`
	Severity       string     `json:"severity"`
	RuleName       string     `json:"rule_name"`
	PeerTitle      string     `json:"peer_title,omitempty"`
	AlertCreatedAt time.Time  `json:"alert_created_at"`
	Retryable      bool       `json:"retryable"`
}

type NotificationCenterSummary struct {
	PendingAlerts      int        `json:"pending_alerts"`
	AcknowledgedAlerts int        `json:"acknowledged_alerts"`
	QueuedDeliveries   int        `json:"queued_deliveries"`
	FailedDeliveries   int        `json:"failed_deliveries"`
	OldestQueuedAt     *time.Time `json:"oldest_queued_at,omitempty"`
}

type NotificationCenter struct {
	GeneratedAt    time.Time                    `json:"generated_at"`
	Summary        NotificationCenterSummary    `json:"summary"`
	Items          []NotificationCenterDelivery `json:"items"`
	InAppAvailable bool                         `json:"in_app_available"`
	SilenceModeled bool                         `json:"silence_modeled"`
	Silence        NotificationSilence          `json:"silence"`
}

func (s *Service) NotificationCenter(ctx context.Context) (NotificationCenter, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return NotificationCenter{}, fmt.Errorf("begin notification center snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	result := NotificationCenter{
		GeneratedAt:    s.now().UTC(),
		Items:          make([]NotificationCenterDelivery, 0),
		InAppAvailable: true,
		SilenceModeled: true,
	}
	result.Silence, err = readNotificationSilence(ctx, tx, result.GeneratedAt)
	if err != nil {
		return NotificationCenter{}, err
	}
	if err := tx.QueryRowContext(ctx, `
SELECT
	COALESCE(SUM(CASE WHEN state = 'pending' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN state = 'acknowledged' THEN 1 ELSE 0 END), 0)
FROM monitor_alerts`,
	).Scan(&result.Summary.PendingAlerts, &result.Summary.AcknowledgedAlerts); err != nil {
		return NotificationCenter{}, fmt.Errorf("summarize monitor alert center: %w", err)
	}
	var oldestQueued string
	if err := tx.QueryRowContext(ctx, `
SELECT
	COALESCE(SUM(CASE WHEN state = 'queued' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN state = 'failed' THEN 1 ELSE 0 END), 0),
	COALESCE(MIN(CASE WHEN state = 'queued' THEN created_at END), '')
FROM notification_deliveries`,
	).Scan(
		&result.Summary.QueuedDeliveries,
		&result.Summary.FailedDeliveries,
		&oldestQueued,
	); err != nil {
		return NotificationCenter{}, fmt.Errorf("summarize notification delivery center: %w", err)
	}
	result.Summary.OldestQueuedAt, err = optionalRFC3339(oldestQueued)
	if err != nil {
		return NotificationCenter{}, fmt.Errorf("parse oldest queued notification: %w", err)
	}

	rows, err := tx.QueryContext(ctx, `
SELECT d.id, d.alert_id, d.batch_id, d.channel_id, nc.name, d.channel_kind,
	d.state, d.attempt_count, d.last_attempt_at, d.next_attempt_at, d.error_text,
	a.state, a.severity, a.created_at,
	COALESCE(
		(SELECT rv.name FROM monitor_rule_versions rv
		 WHERE rv.rule_id = a.rule_id AND rv.version = a.rule_version),
		COALESCE(r.name, '')
	),
	a.peer_title
FROM notification_deliveries d
JOIN notification_channels nc ON nc.id = d.channel_id
JOIN monitor_alerts a ON a.id = d.alert_id
LEFT JOIN monitor_rules r ON r.id = a.rule_id
WHERE a.state IN ('pending', 'acknowledged') OR d.state IN ('queued', 'failed')
ORDER BY
	CASE d.state WHEN 'failed' THEN 0 ELSE 1 END,
	CASE WHEN d.state = 'failed' THEN d.updated_at ELSE d.created_at END DESC,
	d.id DESC
LIMIT 50`)
	if err != nil {
		return NotificationCenter{}, fmt.Errorf("list notification center deliveries: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			item                         NotificationCenterDelivery
			lastAttemptAt, nextAttemptAt string
			alertCreatedAt               string
		)
		if err := rows.Scan(
			&item.ID,
			&item.AlertID,
			&item.BatchID,
			&item.ChannelID,
			&item.ChannelName,
			&item.ChannelKind,
			&item.State,
			&item.AttemptCount,
			&lastAttemptAt,
			&nextAttemptAt,
			&item.ErrorText,
			&item.AlertState,
			&item.Severity,
			&alertCreatedAt,
			&item.RuleName,
			&item.PeerTitle,
		); err != nil {
			return NotificationCenter{}, fmt.Errorf("scan notification center delivery: %w", err)
		}
		item.LastAttemptAt, err = optionalRFC3339(lastAttemptAt)
		if err != nil {
			return NotificationCenter{}, fmt.Errorf("parse notification center last attempt: %w", err)
		}
		item.NextAttemptAt, err = optionalRFC3339(nextAttemptAt)
		if err != nil {
			return NotificationCenter{}, fmt.Errorf("parse notification center next attempt: %w", err)
		}
		item.AlertCreatedAt, err = time.Parse(time.RFC3339Nano, alertCreatedAt)
		if err != nil {
			return NotificationCenter{}, fmt.Errorf("parse notification center alert time: %w", err)
		}
		item.Retryable = item.State == "failed"
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		return NotificationCenter{}, fmt.Errorf("iterate notification center deliveries: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return NotificationCenter{}, fmt.Errorf("commit notification center snapshot: %w", err)
	}
	return result, nil
}

func (s *Service) RetryFailedNotificationDelivery(
	ctx context.Context,
	id int64,
	actor string,
) (NotificationCenterDelivery, error) {
	if id <= 0 {
		return NotificationCenterDelivery{}, errors.New("notification delivery ID must be positive")
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return NotificationCenterDelivery{}, errors.New("notification retry actor is required")
	}
	actor = truncate(actor, 64)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return NotificationCenterDelivery{}, fmt.Errorf("begin manual notification retry: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	now := s.now().UTC().Format(time.RFC3339Nano)
	result, err := tx.ExecContext(ctx, `
UPDATE notification_deliveries
SET state = 'queued',
	next_attempt_at = '',
	error_text = '',
	updated_at = ?
WHERE id = ? AND state = 'failed'`,
		now,
		id,
	)
	if err != nil {
		return NotificationCenterDelivery{}, fmt.Errorf("release failed notification delivery: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return NotificationCenterDelivery{}, fmt.Errorf("check manual notification retry: %w", err)
	}
	if affected == 0 {
		var state string
		err := tx.QueryRowContext(ctx, `
SELECT state FROM notification_deliveries WHERE id = ?`, id).Scan(&state)
		if errors.Is(err, sql.ErrNoRows) {
			return NotificationCenterDelivery{}, ErrNotFound
		}
		if err != nil {
			return NotificationCenterDelivery{}, fmt.Errorf("read notification retry state: %w", err)
		}
		return NotificationCenterDelivery{}, fmt.Errorf(
			"%w: delivery state is %s",
			ErrNotificationDeliveryNotRetryable,
			state,
		)
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO monitor_alert_events (
	alert_id, action, actor, note, previous_state, next_state, created_at
)
SELECT d.alert_id, 'noted', ?, '通知投递已由操作员重新排队', monitor_alerts.state, monitor_alerts.state, ?
FROM monitor_alerts
JOIN notification_deliveries d ON d.alert_id = monitor_alerts.id
WHERE d.id = ?`,
		actor,
		now,
		id,
	); err != nil {
		return NotificationCenterDelivery{}, fmt.Errorf("record manual notification retry: %w", err)
	}
	var alertID int64
	if err := tx.QueryRowContext(ctx, `
SELECT alert_id FROM notification_deliveries WHERE id = ?`, id,
	).Scan(&alertID); err != nil {
		return NotificationCenterDelivery{}, fmt.Errorf("read notification retry alert: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return NotificationCenterDelivery{}, fmt.Errorf("commit manual notification retry: %w", err)
	}
	center, err := s.NotificationCenter(ctx)
	if err != nil {
		return NotificationCenterDelivery{}, err
	}
	for _, item := range center.Items {
		if item.ID == id {
			return item, nil
		}
	}
	return NotificationCenterDelivery{
		ID:        id,
		AlertID:   alertID,
		State:     "queued",
		Retryable: false,
	}, nil
}

func (s *Service) CreateWebhookChannel(
	ctx context.Context,
	name string,
	rawURL string,
	secret string,
) (NotificationChannel, error) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 60 {
		return NotificationChannel{}, errors.New("通知渠道名称需为 1 到 60 个字符")
	}
	rawURL = strings.TrimSpace(rawURL)
	if err := validateWebhookURLSyntax(rawURL); err != nil {
		return NotificationChannel{}, err
	}
	secret = strings.TrimSpace(secret)
	if secret != "" && (utf8.RuneCountInString(secret) < 16 ||
		utf8.RuneCountInString(secret) > 128) {
		return NotificationChannel{}, errors.New("Webhook 签名密钥需为 16 到 128 个字符")
	}
	config, err := json.Marshal(WebhookChannelConfig{URL: rawURL, Secret: secret})
	if err != nil {
		return NotificationChannel{}, fmt.Errorf("encode webhook configuration: %w", err)
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.ExecContext(ctx, `
INSERT INTO notification_channels (
	name, kind, enabled, config_json, created_at, updated_at
) VALUES (?, 'webhook', 1, ?, ?, ?)`,
		name,
		string(config),
		now,
		now,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return NotificationChannel{}, errors.New("通知渠道名称已存在")
		}
		return NotificationChannel{}, fmt.Errorf("create notification channel: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return NotificationChannel{}, fmt.Errorf("read notification channel ID: %w", err)
	}
	item := NotificationChannel{
		ID:         id,
		Name:       name,
		Kind:       NotificationKindWebhook,
		Enabled:    true,
		Configured: true,
	}
	item.CreatedAt, _ = time.Parse(time.RFC3339Nano, now)
	item.UpdatedAt = item.CreatedAt
	return item, nil
}

func (s *Service) DeleteNotificationChannel(ctx context.Context, id int64) error {
	if id <= 0 {
		return errors.New("notification channel ID must be positive")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin notification channel deletion: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var kind string
	err = tx.QueryRowContext(ctx, `
SELECT kind FROM notification_channels WHERE id = ?`, id,
	).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("read notification channel: %w", err)
	}
	if kind == NotificationKindInApp {
		return ErrProtectedChannel
	}
	var usageCount int
	if err := tx.QueryRowContext(ctx, `
SELECT COUNT(1) FROM monitor_rules WHERE notification_channel_id = ?`, id,
	).Scan(&usageCount); err != nil {
		return fmt.Errorf("count notification channel rules: %w", err)
	}
	if usageCount > 0 {
		return ErrNotificationChannelUse
	}
	if _, err := tx.ExecContext(ctx, `
DELETE FROM notification_channels WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete notification channel: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit notification channel deletion: %w", err)
	}
	return nil
}

func (s *Service) ClaimNotificationDelivery(
	ctx context.Context,
) (NotificationDelivery, bool, error) {
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return NotificationDelivery{}, false, fmt.Errorf("begin notification claim: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var (
		item                             NotificationDelivery
		nextAttemptAt, createdAt         string
		alertID                          int64
		channelID                        int64
		ruleID, accountID, peerID        int64
		messageID, attemptCount          int
		channelKind, channelName, config string
		ruleName, peerType, peerTitle    string
		matchedKeyword, messagePreview   string
		severity                         string
	)
	err = tx.QueryRowContext(ctx, `
SELECT d.id, d.alert_id, d.channel_id, d.channel_kind, nc.name, nc.config_json,
	d.attempt_count, d.next_attempt_at, a.rule_id,
	COALESCE(
		(SELECT rv.name FROM monitor_rule_versions rv
		 WHERE rv.rule_id = a.rule_id AND rv.version = a.rule_version),
		COALESCE(r.name, '')
	),
	a.account_id, a.peer_type, a.peer_id, a.peer_title, a.message_id,
	a.matched_keyword, a.message_preview, a.severity, a.created_at
FROM notification_deliveries d
JOIN notification_channels nc ON nc.id = d.channel_id AND nc.enabled = 1
JOIN monitor_alerts a ON a.id = d.alert_id
LEFT JOIN monitor_rules r ON r.id = a.rule_id
WHERE d.state = 'queued'
	AND (d.next_attempt_at = '' OR d.next_attempt_at <= ?)
	AND (d.channel_kind <> 'webhook' OR NOT EXISTS (
		SELECT 1 FROM notification_silence WHERE id = 1 AND until_unix > ?
	))
ORDER BY
	CASE WHEN d.next_attempt_at = '' THEN d.created_at ELSE d.next_attempt_at END,
	d.id
LIMIT 1`,
		now.Format(time.RFC3339Nano),
		now.Unix(),
	).Scan(
		&item.ID,
		&alertID,
		&channelID,
		&channelKind,
		&channelName,
		&config,
		&attemptCount,
		&nextAttemptAt,
		&ruleID,
		&ruleName,
		&accountID,
		&peerType,
		&peerID,
		&peerTitle,
		&messageID,
		&matchedKeyword,
		&messagePreview,
		&severity,
		&createdAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return NotificationDelivery{}, false, nil
	}
	if err != nil {
		return NotificationDelivery{}, false, fmt.Errorf("select notification delivery: %w", err)
	}
	leaseUntil := now.Add(notificationClaimLease)
	result, err := tx.ExecContext(ctx, `
UPDATE notification_deliveries
SET attempt_count = attempt_count + 1,
	last_attempt_at = ?,
	next_attempt_at = ?,
	updated_at = ?
WHERE id = ? AND state = 'queued' AND attempt_count = ?`,
		now.Format(time.RFC3339Nano),
		leaseUntil.Format(time.RFC3339Nano),
		now.Format(time.RFC3339Nano),
		item.ID,
		attemptCount,
	)
	if err != nil {
		return NotificationDelivery{}, false, fmt.Errorf("claim notification delivery: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return NotificationDelivery{}, false, fmt.Errorf("check notification claim: %w", err)
	}
	if affected == 0 {
		return NotificationDelivery{}, false, nil
	}
	if nextAttemptAt != "" {
		value, parseErr := time.Parse(time.RFC3339Nano, nextAttemptAt)
		if parseErr != nil {
			return NotificationDelivery{}, false,
				fmt.Errorf("parse notification retry time: %w", parseErr)
		}
		item.NextAttemptAt = &value
	}
	item.AlertID = alertID
	item.ChannelID = channelID
	item.ChannelKind = channelKind
	item.ChannelName = channelName
	item.ChannelConfig = config
	item.AttemptCount = attemptCount + 1
	item.RuleID = ruleID
	item.RuleName = ruleName
	item.AccountID = accountID
	item.PeerType = peerType
	item.PeerID = peerID
	item.PeerTitle = peerTitle
	item.MessageID = messageID
	item.MatchedKeyword = matchedKeyword
	item.MessagePreview = messagePreview
	item.Severity = severity
	item.AlertCreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return NotificationDelivery{}, false,
			fmt.Errorf("parse notification alert time: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return NotificationDelivery{}, false, fmt.Errorf("commit notification claim: %w", err)
	}
	return item, true, nil
}

func (s *Service) CompleteNotificationDelivery(
	ctx context.Context,
	id int64,
	attemptCount int,
) error {
	if id <= 0 || attemptCount <= 0 {
		return errors.New("notification delivery ID must be positive")
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.ExecContext(ctx, `
UPDATE notification_deliveries
SET state = 'delivered', delivered_at = ?, next_attempt_at = '',
	error_text = '', updated_at = ?
WHERE id = ? AND state = 'queued' AND attempt_count = ?`,
		now,
		now,
		id,
		attemptCount,
	)
	if err != nil {
		return fmt.Errorf("complete notification delivery: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check completed notification delivery: %w", err)
	}
	if affected == 0 {
		return s.notificationClaimLost(ctx, id)
	}
	return nil
}

func (s *Service) RetryNotificationDelivery(
	ctx context.Context,
	id int64,
	attemptCount int,
	errorText string,
) (string, *time.Time, error) {
	if id <= 0 || attemptCount <= 0 {
		return "", nil, errors.New("notification delivery ID must be positive")
	}
	var currentAttemptCount int
	var state string
	err := s.db.QueryRowContext(ctx, `
SELECT attempt_count, state FROM notification_deliveries WHERE id = ?`, id,
	).Scan(&currentAttemptCount, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	if err != nil {
		return "", nil, fmt.Errorf("read notification delivery retry state: %w", err)
	}
	if currentAttemptCount != attemptCount || state != "queued" {
		return "", nil, s.notificationClaimLost(ctx, id)
	}
	now := s.now().UTC()
	nextState := "queued"
	nextAttempt := now.Add(notificationRetryDelay(attemptCount))
	nextAttemptText := nextAttempt.Format(time.RFC3339Nano)
	finalFailure := attemptCount >= notificationMaxAttempts
	if finalFailure {
		nextState = "failed"
		nextAttempt = time.Time{}
		nextAttemptText = ""
	}
	errorText = truncate(strings.TrimSpace(errorText), 300)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", nil, fmt.Errorf("begin notification retry: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var alertID int64
	if err := tx.QueryRowContext(ctx, `
SELECT alert_id
FROM notification_deliveries
WHERE id = ? AND state = 'queued' AND attempt_count = ?`,
		id,
		attemptCount,
	).Scan(&alertID); errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotificationClaimLost
	} else if err != nil {
		return "", nil, fmt.Errorf("read notification retry claim: %w", err)
	}
	result, err := tx.ExecContext(ctx, `
UPDATE notification_deliveries
SET state = ?, next_attempt_at = ?, error_text = ?, updated_at = ?
WHERE id = ? AND state = 'queued' AND attempt_count = ?`,
		nextState,
		nextAttemptText,
		errorText,
		now.Format(time.RFC3339Nano),
		id,
		attemptCount,
	)
	if err != nil {
		return "", nil, fmt.Errorf("retry notification delivery: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return "", nil, fmt.Errorf("check notification retry: %w", err)
	}
	if affected == 0 {
		return "", nil, ErrNotificationClaimLost
	}
	if finalFailure {
		if err := escalateFailedDelivery(
			ctx,
			tx,
			alertID,
			id,
			errorText,
			now,
		); err != nil {
			return "", nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", nil, fmt.Errorf("commit notification retry: %w", err)
	}
	if nextState == "failed" {
		return nextState, nil, nil
	}
	return nextState, &nextAttempt, nil
}

func (s *Service) notificationClaimLost(
	ctx context.Context,
	id int64,
) error {
	var exists int
	err := s.db.QueryRowContext(ctx, `
SELECT 1 FROM notification_deliveries WHERE id = ?`, id).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("read notification delivery claim state: %w", err)
	}
	return ErrNotificationClaimLost
}

func escalateFailedDelivery(
	ctx context.Context,
	tx *sql.Tx,
	alertID int64,
	deliveryID int64,
	errorText string,
	now time.Time,
) error {
	timestamp := now.UTC().Format(time.RFC3339Nano)
	result, err := tx.ExecContext(ctx, `
UPDATE notification_deliveries
SET failure_alerted_at = ?
WHERE id = ? AND failure_alerted_at = ''`,
		timestamp,
		deliveryID,
	)
	if err != nil {
		return fmt.Errorf("record failed notification escalation: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check failed notification escalation: %w", err)
	}
	if affected == 0 {
		return nil
	}
	var alertState string
	if err := tx.QueryRowContext(ctx, `
SELECT state FROM monitor_alerts WHERE id = ?`, alertID,
	).Scan(&alertState); errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return fmt.Errorf("read failed notification alert state: %w", err)
	}
	if alertState != "pending" && alertState != "acknowledged" {
		return nil
	}
	result, err = tx.ExecContext(ctx, `
UPDATE monitor_alerts
SET severity = 'critical', updated_at = ?
WHERE id = ? AND state = ?`,
		timestamp,
		alertID,
		alertState,
	)
	if err != nil {
		return fmt.Errorf("escalate failed notification alert: %w", err)
	}
	affected, err = result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check escalated notification alert: %w", err)
	}
	if affected == 0 {
		return nil
	}
	note := truncate("通知投递连续失败，已升级为严重告警："+errorText, 500)
	if _, err := tx.ExecContext(ctx, `
INSERT INTO monitor_alert_events (
	alert_id, action, actor, note, previous_state, next_state, created_at
) VALUES (?, 'severity_changed', 'system', ?, ?, ?, ?)`,
		alertID,
		note,
		alertState,
		alertState,
		timestamp,
	); err != nil {
		return fmt.Errorf("record failed notification alert event: %w", err)
	}
	return nil
}

func notificationRetryDelay(attemptCount int) time.Duration {
	switch {
	case attemptCount <= 1:
		return 30 * time.Second
	case attemptCount == 2:
		return 2 * time.Minute
	case attemptCount == 3:
		return 8 * time.Minute
	default:
		return 30 * time.Minute
	}
}

func validateWebhookURLSyntax(rawURL string) error {
	if rawURL == "" || utf8.RuneCountInString(rawURL) > 2048 {
		return errors.New("Webhook 地址不能为空且不能超过 2048 个字符")
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" || parsed.Hostname() == "" {
		return errors.New("Webhook 地址格式无效")
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return errors.New("Webhook 地址必须使用 HTTP 或 HTTPS")
	}
	if parsed.User != nil || parsed.Fragment != "" {
		return errors.New("Webhook 地址不得包含用户信息或片段")
	}
	return nil
}

func notificationConfigConfigured(raw string) bool {
	var config WebhookChannelConfig
	return json.Unmarshal([]byte(raw), &config) == nil && config.URL != ""
}
