package operations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

type CollectionTimelineEvent struct {
	Code     string     `json:"code"`
	Label    string     `json:"label"`
	State    string     `json:"state"`
	At       *time.Time `json:"at,omitempty"`
	Detail   string     `json:"detail"`
	Recorded bool       `json:"recorded"`
}

type CollectionBatchAlert struct {
	ID               int64      `json:"id"`
	RuleID           int64      `json:"rule_id"`
	RuleName         string     `json:"rule_name"`
	RuleVersion      int        `json:"rule_version"`
	MessageID        int        `json:"message_id"`
	Severity         string     `json:"severity"`
	State            string     `json:"state"`
	DeliveryState    string     `json:"delivery_state,omitempty"`
	DeliveryAttempts int        `json:"delivery_attempts"`
	DeliveryLastAt   *time.Time `json:"delivery_last_attempt_at,omitempty"`
	DeliveredAt      *time.Time `json:"delivered_at,omitempty"`
	NextDeliveryAt   *time.Time `json:"next_delivery_attempt_at,omitempty"`
	DeliveryError    string     `json:"delivery_error,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

type CollectionBatchEdge struct {
	ListenerConnected       bool       `json:"listener_connected"`
	ListenerLastConnectedAt *time.Time `json:"listener_last_connected_at,omitempty"`
	ListenerError           string     `json:"listener_error,omitempty"`
}

type CollectionBatchDetail struct {
	BatchID                 string                    `json:"batch_id"`
	Source                  string                    `json:"source"`
	AccountID               int64                     `json:"account_id"`
	PeerType                string                    `json:"peer_type"`
	PeerID                  int64                     `json:"peer_id"`
	PeerTitle               string                    `json:"peer_title"`
	Status                  string                    `json:"status"`
	StartedAt               time.Time                 `json:"started_at"`
	FinishedAt              time.Time                 `json:"finished_at"`
	FetchedCount            int                       `json:"fetched_count"`
	AttemptCount            int                       `json:"attempt_count"`
	EventCount              int                       `json:"event_count"`
	InsertedCount           int                       `json:"inserted_count"`
	CheckpointBefore        int                       `json:"checkpoint_before"`
	CheckpointAfter         int                       `json:"checkpoint_after"`
	BacklogDetected         bool                      `json:"backlog_detected"`
	PayloadSHA256           string                    `json:"payload_sha256"`
	Error                   string                    `json:"error,omitempty"`
	EvidenceFirstSequence   int64                     `json:"evidence_first_sequence"`
	EvidenceLastSequence    int64                     `json:"evidence_last_sequence"`
	EvidenceFirstObservedAt *time.Time                `json:"evidence_first_observed_at,omitempty"`
	EvidenceLastObservedAt  *time.Time                `json:"evidence_last_observed_at,omitempty"`
	IndexState              string                    `json:"index_state"`
	IndexedMessages         int                       `json:"indexed_messages"`
	ExpectedMessages        int                       `json:"expected_messages"`
	IndexDetail             string                    `json:"index_detail"`
	CheckpointCurrent       *int                      `json:"checkpoint_current,omitempty"`
	CheckpointLastSuccessAt *time.Time                `json:"checkpoint_last_success_at,omitempty"`
	CheckpointFailures      int                       `json:"checkpoint_consecutive_failures"`
	CheckpointError         string                    `json:"checkpoint_error,omitempty"`
	CheckpointBacklog       bool                      `json:"checkpoint_backlog_detected"`
	Alerts                  []CollectionBatchAlert    `json:"alerts"`
	Timeline                []CollectionTimelineEvent `json:"timeline"`
}

type CollectionBatchScope struct {
	Batch CollectionBatchDetail `json:"batch"`
	Edge  CollectionBatchEdge   `json:"edge"`
}

func (s *Service) GetCollectionBatch(
	ctx context.Context,
	batchID string,
	listeners []AccountListenerHealth,
) (CollectionBatchDetail, error) {
	batchID = strings.TrimSpace(batchID)
	if batchID == "" || len(batchID) > 128 {
		return CollectionBatchDetail{}, ErrNotFound
	}
	var (
		detail                               CollectionBatchDetail
		startedAt, finishedAt                string
		backlog                              int
		firstObserved, lastObserved          string
		lastSuccess, checkpointError         string
		checkpointCurrent, checkpointBacklog int
	)
	err := s.db.QueryRowContext(ctx, `
SELECT b.batch_id, b.source, b.account_id, b.peer_type, b.peer_id,
	COALESCE(
		(SELECT e.peer_title FROM evidence_events e
		 WHERE e.batch_id = b.batch_id AND e.peer_title <> ''
		 ORDER BY e.sequence LIMIT 1),
		(SELECT r.peer_title FROM monitor_rules r
		 WHERE r.account_id = b.account_id
			AND r.peer_type = b.peer_type AND r.peer_id = b.peer_id
		 ORDER BY r.id DESC LIMIT 1),
		''
	),
	b.status, b.started_at, b.finished_at, b.fetched_count, b.attempt_count,
	b.event_count, b.inserted_count, b.checkpoint_before, b.checkpoint_after,
	b.backlog_detected, b.payload_sha256, b.error_text
FROM ingestion_batches b
WHERE b.batch_id = ?`, batchID).Scan(
		&detail.BatchID,
		&detail.Source,
		&detail.AccountID,
		&detail.PeerType,
		&detail.PeerID,
		&detail.PeerTitle,
		&detail.Status,
		&startedAt,
		&finishedAt,
		&detail.FetchedCount,
		&detail.AttemptCount,
		&detail.EventCount,
		&detail.InsertedCount,
		&detail.CheckpointBefore,
		&detail.CheckpointAfter,
		&backlog,
		&detail.PayloadSHA256,
		&detail.Error,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return CollectionBatchDetail{}, ErrNotFound
	}
	if err != nil {
		return CollectionBatchDetail{}, fmt.Errorf("read collection batch: %w", err)
	}
	detail.BacklogDetected = backlog != 0
	detail.StartedAt, err = time.Parse(time.RFC3339Nano, startedAt)
	if err != nil {
		return CollectionBatchDetail{}, fmt.Errorf("parse collection batch start: %w", err)
	}
	detail.FinishedAt, err = time.Parse(time.RFC3339Nano, finishedAt)
	if err != nil {
		return CollectionBatchDetail{}, fmt.Errorf("parse collection batch finish: %w", err)
	}

	if err := s.db.QueryRowContext(ctx, `
SELECT COUNT(1), COALESCE(MIN(sequence), 0), COALESCE(MAX(sequence), 0),
	COALESCE(MIN(observed_at), ''), COALESCE(MAX(observed_at), '')
FROM evidence_events
WHERE batch_id = ?`, batchID).Scan(
		&detail.EventCount,
		&detail.EvidenceFirstSequence,
		&detail.EvidenceLastSequence,
		&firstObserved,
		&lastObserved,
	); err != nil {
		return CollectionBatchDetail{}, fmt.Errorf("summarize collection batch evidence: %w", err)
	}
	detail.EvidenceFirstObservedAt, err = optionalRFC3339(firstObserved)
	if err != nil {
		return CollectionBatchDetail{}, fmt.Errorf("parse first evidence time: %w", err)
	}
	detail.EvidenceLastObservedAt, err = optionalRFC3339(lastObserved)
	if err != nil {
		return CollectionBatchDetail{}, fmt.Errorf("parse last evidence time: %w", err)
	}
	if err := s.db.QueryRowContext(ctx, `
WITH batch_messages AS (
	SELECT DISTINCT account_id, peer_type, peer_id, message_id
	FROM evidence_events
	WHERE batch_id = ?
)
SELECT COUNT(1),
	COALESCE(SUM(CASE WHEN indexed_messages.message_id IS NOT NULL THEN 1 ELSE 0 END), 0)
FROM batch_messages
LEFT JOIN indexed_messages
	ON indexed_messages.account_id = batch_messages.account_id
	AND indexed_messages.peer_type = batch_messages.peer_type
	AND indexed_messages.peer_id = batch_messages.peer_id
	AND indexed_messages.message_id = batch_messages.message_id`, batchID,
	).Scan(&detail.ExpectedMessages, &detail.IndexedMessages); err != nil {
		return CollectionBatchDetail{}, fmt.Errorf("summarize collection batch index: %w", err)
	}
	detail.IndexState, detail.IndexDetail = collectionIndexStatus(
		detail.ExpectedMessages,
		detail.IndexedMessages,
	)

	err = s.db.QueryRowContext(ctx, `
SELECT last_message_id, COALESCE(last_success_at, ''), consecutive_failures,
	COALESCE(last_error, ''), backlog_detected
FROM monitor_checkpoints
WHERE account_id = ? AND peer_type = ? AND peer_id = ?`,
		detail.AccountID,
		detail.PeerType,
		detail.PeerID,
	).Scan(
		&checkpointCurrent,
		&lastSuccess,
		&detail.CheckpointFailures,
		&checkpointError,
		&checkpointBacklog,
	)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		// A target may have been removed after the batch completed. The batch
		// remains valid historical evidence, but no current checkpoint exists.
	case err != nil:
		return CollectionBatchDetail{}, fmt.Errorf("read collection checkpoint: %w", err)
	default:
		detail.CheckpointCurrent = &checkpointCurrent
		detail.CheckpointError = checkpointError
		detail.CheckpointBacklog = checkpointBacklog != 0
		detail.CheckpointLastSuccessAt, err = optionalRFC3339(lastSuccess)
		if err != nil {
			return CollectionBatchDetail{}, fmt.Errorf("parse checkpoint success time: %w", err)
		}
	}

	detail.Alerts, err = s.listCollectionBatchAlerts(ctx, batchID)
	if err != nil {
		return CollectionBatchDetail{}, err
	}
	listener := AccountListenerHealth{}
	for _, item := range listeners {
		if item.AccountID == detail.AccountID {
			listener = item
			break
		}
	}
	detail.Timeline = buildCollectionTimeline(detail, listener)
	return detail, nil
}

func (s *Service) listCollectionBatchAlerts(
	ctx context.Context,
	batchID string,
) ([]CollectionBatchAlert, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT a.id, a.rule_id,
	COALESCE(
		(SELECT rv.name FROM monitor_rule_versions rv
		 WHERE rv.rule_id = a.rule_id AND rv.version = a.rule_version),
		COALESCE(r.name, '')
	),
	a.rule_version, a.message_id, a.severity, a.state, a.created_at,
	COALESCE(d.state, ''), COALESCE(d.attempt_count, 0),
	COALESCE(d.last_attempt_at, ''), COALESCE(d.delivered_at, ''),
	COALESCE(d.next_attempt_at, ''), COALESCE(d.error_text, '')
FROM monitor_alerts a
LEFT JOIN monitor_rules r ON r.id = a.rule_id
LEFT JOIN notification_deliveries d ON d.alert_id = a.id
WHERE a.batch_id = ?
ORDER BY a.created_at, a.id`, batchID)
	if err != nil {
		return nil, fmt.Errorf("list collection batch alerts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make([]CollectionBatchAlert, 0)
	for rows.Next() {
		var (
			item                              CollectionBatchAlert
			createdAt, lastAttempt, delivered string
			nextAttempt                       string
		)
		if err := rows.Scan(
			&item.ID,
			&item.RuleID,
			&item.RuleName,
			&item.RuleVersion,
			&item.MessageID,
			&item.Severity,
			&item.State,
			&createdAt,
			&item.DeliveryState,
			&item.DeliveryAttempts,
			&lastAttempt,
			&delivered,
			&nextAttempt,
			&item.DeliveryError,
		); err != nil {
			return nil, fmt.Errorf("scan collection batch alert: %w", err)
		}
		item.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
		if err != nil {
			return nil, fmt.Errorf("parse collection batch alert time: %w", err)
		}
		item.DeliveryLastAt, err = optionalRFC3339(lastAttempt)
		if err != nil {
			return nil, fmt.Errorf("parse collection batch delivery attempt: %w", err)
		}
		item.DeliveredAt, err = optionalRFC3339(delivered)
		if err != nil {
			return nil, fmt.Errorf("parse collection batch delivery time: %w", err)
		}
		item.NextDeliveryAt, err = optionalRFC3339(nextAttempt)
		if err != nil {
			return nil, fmt.Errorf("parse collection batch next delivery: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate collection batch alerts: %w", err)
	}
	return items, nil
}

func buildCollectionTimeline(
	detail CollectionBatchDetail,
	listener AccountListenerHealth,
) []CollectionTimelineEvent {
	items := make([]CollectionTimelineEvent, 0, 10+len(detail.Alerts))
	connectionState := AccountCapabilityNotApplicable
	connectionDetail := "未建立实时监听；周期轮询仍负责补漏"
	if listener.Connected {
		connectionState = AccountCapabilityHealthy
		connectionDetail = "当前账号的实时监听已连接；该状态不代表批次执行时点"
	} else if listener.LastError != "" {
		connectionState = AccountCapabilityDegraded
		connectionDetail = "当前实时监听不可用：" + listener.LastError +
			"；周期轮询仍负责补漏"
	}
	items = append(items, CollectionTimelineEvent{
		Code: "listener", Label: "实时连接（当前）", State: connectionState,
		At: listener.LastConnectedAt, Detail: connectionDetail, Recorded: true,
	})
	readState := AccountCapabilityHealthy
	readDetail := fmt.Sprintf("读取 %d 条；checkpoint %d → %d",
		detail.FetchedCount, detail.CheckpointBefore, detail.CheckpointAfter)
	if detail.Status == "failed" || detail.Status == "failure_window" || detail.Error != "" {
		readState = AccountCapabilityUnavailable
		readDetail = fmt.Sprintf("读取未完成；checkpoint 保持 %d，未前移",
			detail.CheckpointBefore)
	}
	items = append(items,
		CollectionTimelineEvent{
			Code: "batch_started", Label: "批次开始", State: AccountCapabilityHealthy,
			At: &detail.StartedAt, Detail: fmt.Sprintf("来源 %s，批次 %s", detail.Source, detail.BatchID),
			Recorded: true,
		},
		CollectionTimelineEvent{
			Code: "read_range", Label: "读取范围", State: readState,
			At: &detail.FinishedAt, Detail: readDetail, Recorded: true,
		},
	)
	if detail.AttemptCount > 1 || detail.Error != "" {
		state := AccountCapabilityUnavailable
		detailText := fmt.Sprintf("累计尝试 %d 次", detail.AttemptCount)
		if detail.Error != "" {
			detailText += "；" + detail.Error
		}
		items = append(items, CollectionTimelineEvent{
			Code: "failure_retry", Label: "失败与重试", State: state,
			At: &detail.FinishedAt, Detail: detailText, Recorded: true,
		})
	}
	checkpointState := AccountCapabilityHealthy
	checkpointDetail := fmt.Sprintf("checkpoint 从 %d 前移到 %d",
		detail.CheckpointBefore, detail.CheckpointAfter)
	switch {
	case detail.Status == "failed" || detail.Status == "failure_window":
		checkpointState = AccountCapabilityUnavailable
		checkpointDetail = fmt.Sprintf("采集失败，checkpoint 保持 %d，未推进", detail.CheckpointBefore)
	case detail.CheckpointAfter <= detail.CheckpointBefore:
		checkpointState = AccountCapabilityNotApplicable
		checkpointDetail = "本批次没有新的 checkpoint 前移"
	}
	items = append(items, CollectionTimelineEvent{
		Code: "checkpoint", Label: "Checkpoint 前移", State: checkpointState,
		At: &detail.FinishedAt, Detail: checkpointDetail, Recorded: true,
	})
	evidenceState := AccountCapabilityHealthy
	evidenceDetail := fmt.Sprintf("%d 个证据事件（序列 %d — %d）",
		detail.EventCount, detail.EvidenceFirstSequence, detail.EvidenceLastSequence)
	if detail.EventCount == 0 {
		evidenceState = AccountCapabilityNotApplicable
		evidenceDetail = "本批次没有新增或变更证据事件"
	}
	evidenceAt := detail.EvidenceLastObservedAt
	if evidenceAt == nil {
		evidenceAt = &detail.FinishedAt
	}
	items = append(items, CollectionTimelineEvent{
		Code: "evidence", Label: "证据写入", State: evidenceState, At: evidenceAt,
		Detail: evidenceDetail, Recorded: true,
	})
	items = append(items, CollectionTimelineEvent{
		Code: "current_checkpoint", Label: "当前 Checkpoint", State: currentCheckpointState(detail),
		Detail: currentCheckpointDetail(detail), Recorded: true,
	})
	items = append(items, CollectionTimelineEvent{
		Code: "index", Label: "全文索引", State: detail.IndexState,
		Detail: detail.IndexDetail, Recorded: true,
	})
	if len(detail.Alerts) == 0 {
		items = append(items, CollectionTimelineEvent{
			Code: "notification", Label: "通知投递", State: AccountCapabilityNotApplicable,
			Detail: "本批次没有关联告警；历史批次可能缺少精确批次关联", Recorded: true,
		})
	} else {
		for _, alert := range detail.Alerts {
			state := AccountCapabilityHealthy
			detailText := fmt.Sprintf("规则 %s v%d；告警 #%d %s",
				alert.RuleName, alert.RuleVersion, alert.ID, alert.State)
			notificationAt := &alert.CreatedAt
			if alert.DeliveryState == "failed" {
				state = AccountCapabilityUnavailable
				detailText += "；通知投递最终失败，告警仍可在站内查看"
				if alert.DeliveryLastAt != nil {
					notificationAt = alert.DeliveryLastAt
				}
				if alert.DeliveryError != "" {
					detailText += "：" + alert.DeliveryError
				}
			} else if alert.DeliveryState == "queued" {
				state = AccountCapabilityDegraded
				detailText += fmt.Sprintf("；通知等待投递（已尝试 %d 次）", alert.DeliveryAttempts)
				if alert.DeliveryLastAt != nil {
					notificationAt = alert.DeliveryLastAt
				}
			} else if alert.DeliveryState == "delivered" {
				detailText += "；通知已投递"
				if alert.DeliveredAt != nil {
					notificationAt = alert.DeliveredAt
				}
			} else {
				state = AccountCapabilityNotApplicable
				detailText += "；没有通知投递记录；时间点为告警创建时间"
			}
			if alert.NextDeliveryAt != nil {
				detailText += "；下次尝试 " + alert.NextDeliveryAt.Format(time.RFC3339)
			}
			items = append(items, CollectionTimelineEvent{
				Code: "notification", Label: "通知投递", State: state,
				At: notificationAt, Detail: detailText, Recorded: true,
			})
		}
	}
	completionState, completionDetail := batchCompletionSummary(detail)
	items = append(items, CollectionTimelineEvent{
		Code: "batch_finished", Label: "批次完成", State: completionState,
		At: &detail.FinishedAt, Detail: completionDetail, Recorded: true,
	})
	return items
}

func currentCheckpointState(detail CollectionBatchDetail) string {
	switch {
	case detail.CheckpointCurrent == nil:
		return AccountCapabilityNotApplicable
	case *detail.CheckpointCurrent < detail.CheckpointAfter:
		return AccountCapabilityDegraded
	case detail.CheckpointFailures > 0 || detail.CheckpointBacklog || detail.CheckpointError != "":
		return AccountCapabilityDegraded
	default:
		return AccountCapabilityHealthy
	}
}

func currentCheckpointDetail(detail CollectionBatchDetail) string {
	if detail.CheckpointCurrent == nil {
		return "当前没有该会话的 checkpoint；目标可能已移除，历史批次仍保留"
	}
	text := fmt.Sprintf("当前账本位于 %d，该批次结束于 %d", *detail.CheckpointCurrent, detail.CheckpointAfter)
	if *detail.CheckpointCurrent > detail.CheckpointAfter {
		text += "；之后已有新批次推进"
	} else if *detail.CheckpointCurrent < detail.CheckpointAfter {
		text += "；当前账本落后于该批次，需检查重放或修复状态"
	} else {
		text += "；与该批次结束位置一致"
	}
	if detail.CheckpointFailures > 0 {
		text += fmt.Sprintf("；连续失败 %d 次", detail.CheckpointFailures)
	}
	if detail.CheckpointBacklog {
		text += "；仍检测到历史积压"
	}
	if detail.CheckpointError != "" {
		text += "；最近错误：" + detail.CheckpointError
	}
	return text
}

func batchCompletionSummary(detail CollectionBatchDetail) (string, string) {
	duration := detail.FinishedAt.Sub(detail.StartedAt)
	if duration < 0 {
		duration = 0
	}
	base := fmt.Sprintf("批次状态结束；读取 %d 条，写入 %d 个证据事件，耗时 %s",
		detail.FetchedCount, detail.EventCount, duration.Round(time.Millisecond))
	switch detail.Status {
	case "completed":
		return AccountCapabilityHealthy, base
	case "partial":
		return AccountCapabilityDegraded, base + "；采集范围未完整结束"
	case "failed", "failure_window":
		reason := detail.Error
		if reason == "" {
			reason = "采集失败"
		}
		return AccountCapabilityUnavailable, base + "；" + reason
	default:
		return AccountCapabilityDegraded, base + "；批次状态未知"
	}
}

func collectionIndexStatus(expected, indexed int) (string, string) {
	if expected == 0 {
		return AccountCapabilityNotApplicable, "本批次没有需要建立搜索投影的消息"
	}
	if indexed < expected {
		return AccountCapabilityDegraded, fmt.Sprintf(
			"%d / %d 条消息已有搜索投影；当前快照，未记录精确索引完成时间",
			indexed,
			expected,
		)
	}
	return AccountCapabilityHealthy, fmt.Sprintf(
		"%d / %d 条消息已有搜索投影；当前快照，未记录精确索引完成时间",
		indexed,
		expected,
	)
}

func optionalRFC3339(value string) (*time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}
