package operations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestIngestBatchTracksMessageVersionsAndDeletion(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }

	rule, err := service.CreateRule(
		ctx,
		"Evidence alerts",
		7,
		"chat",
		42,
		"Operations",
		[]string{"urgent"},
	)
	if err != nil {
		t.Fatalf("CreateRule() error = %v", err)
	}
	message := MessageRecord{
		AccountID: 7,
		PeerType:  "chat",
		PeerID:    42,
		PeerTitle: "Operations",
		MessageID: 101,
		Sender:    "Alice",
		Text:      "urgent deploy",
		MediaType: "document",
		Media: MediaRecord{
			Type:          "文件",
			Kind:          "document",
			ID:            7001,
			DCID:          2,
			MimeType:      "application/pdf",
			FileName:      "report.pdf",
			Size:          2048,
			AccessHash:    8002,
			FileReference: "private-reference",
		},
		SentAt: now,
	}
	result, err := service.IngestBatch(ctx, IngestBatchInput{
		BatchID:         "batch-initial",
		Source:          "test",
		AccountID:       7,
		PeerType:        "chat",
		PeerID:          42,
		PeerTitle:       "Operations",
		CheckpointAfter: 101,
		Complete:        true,
		Messages:        []MessageRecord{message},
	})
	if err != nil {
		t.Fatalf("IngestBatch() error = %v", err)
	}
	if result.Inserted != 1 || result.Events != 1 ||
		len(result.Alerts) != 1 || result.Alerts[0].RuleID != rule.ID {
		t.Fatalf("IngestBatch() = %+v", result)
	}

	targets, err := service.ListCollectionTargets(ctx)
	if err != nil {
		t.Fatalf("ListCollectionTargets() error = %v", err)
	}
	if len(targets) != 1 || targets[0].LastMessageID != 101 ||
		targets[0].LastSuccessfulAt == nil ||
		targets[0].CheckpointDelaySeconds != 0 ||
		targets[0].LastBatchFetched != 1 ||
		targets[0].LastBatchAt == nil {
		t.Fatalf("ListCollectionTargets() = %+v", targets)
	}

	message.Text = "urgent deploy updated"
	message.MediaType = "photo"
	message.Media = MediaRecord{
		Type:   "图片",
		Kind:   "photo",
		ID:     7100,
		Width:  1080,
		Height: 720,
	}
	result, err = service.IngestBatch(ctx, IngestBatchInput{
		BatchID:          "batch-edit",
		Source:           "test",
		AccountID:        7,
		PeerType:         "chat",
		PeerID:           42,
		PeerTitle:        "Operations",
		CheckpointBefore: 101,
		CheckpointAfter:  101,
		Complete:         true,
		Messages:         []MessageRecord{message},
	})
	if err != nil {
		t.Fatalf("IngestBatch() edit error = %v", err)
	}
	if result.Inserted != 0 || result.Events != 1 || len(result.Alerts) != 0 {
		t.Fatalf("IngestBatch() edit = %+v", result)
	}

	events, err := service.ListEvidenceEvents(ctx, 7, "chat", 42, 101, 10)
	if err != nil {
		t.Fatalf("ListEvidenceEvents() error = %v", err)
	}
	if len(events) != 2 ||
		events[0].EventType != "edit" || events[0].Version != 2 ||
		events[1].EventType != "message" || events[1].Version != 1 {
		t.Fatalf("ListEvidenceEvents() = %+v", events)
	}
	var media map[string]any
	if err := json.Unmarshal(events[1].Media, &media); err != nil {
		t.Fatalf("decode evidence media: %v", err)
	}
	referenceHash, _ := media["reference_sha256"].(string)
	metadataHash, _ := media["metadata_sha256"].(string)
	if media["kind"] != "document" ||
		media["file_name"] != "report.pdf" ||
		media["id"] != float64(7001) ||
		media["storage_state"] != "reference_only" ||
		referenceHash == "" ||
		metadataHash == "" {
		t.Fatalf("evidence media = %+v", media)
	}
	for _, field := range []string{"access_hash", "file_reference"} {
		if _, exists := media[field]; exists {
			t.Fatalf("evidence media retained ephemeral field %q: %+v", field, media)
		}
	}
	if strings.Contains(string(events[1].Raw), "private-reference") ||
		strings.Contains(string(events[1].Raw), "access_hash") {
		t.Fatalf("raw evidence retained media locator: %s", events[1].Raw)
	}
	var raw map[string]any
	if err := json.Unmarshal(events[1].Raw, &raw); err != nil {
		t.Fatalf("decode raw evidence: %v", err)
	}
	if raw["direction"] != "unknown" {
		t.Fatalf("raw evidence direction = %#v, want unknown", raw["direction"])
	}
	if events[1].SchemaVersion != EvidenceSchemaVersion {
		t.Fatalf(
			"evidence schema version = %d, want %d",
			events[1].SchemaVersion,
			EvidenceSchemaVersion,
		)
	}

	if _, err := service.RecordDeletion(ctx, 7, "chat", 42, []int{101}, "test"); err != nil {
		t.Fatalf("RecordDeletion() error = %v", err)
	}
	events, err = service.ListEvidenceEvents(ctx, 7, "chat", 42, 101, 10)
	if err != nil {
		t.Fatalf("ListEvidenceEvents() after delete error = %v", err)
	}
	if len(events) != 3 || events[0].EventType != "delete" || events[0].Version != 3 {
		t.Fatalf("deletion events = %+v", events)
	}
	var deletedAt string
	if err := service.db.QueryRowContext(ctx, `
SELECT deleted_at
FROM indexed_messages
WHERE account_id = 7 AND peer_type = 'chat' AND peer_id = 42 AND message_id = 101`,
	).Scan(&deletedAt); err != nil {
		t.Fatalf("read message tombstone: %v", err)
	}
	if deletedAt == "" {
		t.Fatal("message projection was not tombstoned")
	}
	if _, _, err := service.IngestMessages(ctx, []MessageRecord{{
		AccountID: 7,
		PeerType:  "chat",
		PeerID:    42,
		PeerTitle: "Operations",
		MessageID: 101,
		Sender:    "Alice",
		Text:      "re-observed message",
		SentAt:    now,
	}}); err != nil {
		t.Fatalf("re-ingest tombstoned message: %v", err)
	}
	if err := service.db.QueryRowContext(ctx, `
SELECT deleted_at
FROM indexed_messages
WHERE account_id = 7 AND peer_type = 'chat' AND peer_id = 42 AND message_id = 101`,
	).Scan(&deletedAt); err != nil {
		t.Fatalf("read message tombstone after re-ingest: %v", err)
	}
	if deletedAt == "" {
		t.Fatal("re-observing a message resurrected its tombstone")
	}
	deleted, err := service.DeletedMessageIDs(
		ctx, 7, "chat", 42, []int{100, 101, 101, 0},
	)
	if err != nil {
		t.Fatalf("DeletedMessageIDs() error = %v", err)
	}
	if _, ok := deleted[101]; !ok || len(deleted) != 1 {
		t.Fatalf("locally deleted message IDs = %v, want only 101", deleted)
	}
	otherPeer, err := service.DeletedMessageIDs(
		ctx, 7, "user", 42, []int{101},
	)
	if err != nil {
		t.Fatalf("DeletedMessageIDs() for other peer error = %v", err)
	}
	if len(otherPeer) != 0 {
		t.Fatalf("deleted IDs leaked across peer scope: %v", otherPeer)
	}
}

func TestRecordDeletionPersistsTombstoneWithoutExistingProjection(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }

	if _, err := service.RecordDeletion(
		ctx, 7, "user", 42, []int{391, 392, 392, 0}, "test",
	); err != nil {
		t.Fatalf("RecordDeletion() error = %v", err)
	}

	deleted, err := service.DeletedMessageIDs(
		ctx, 7, "user", 42, []int{391, 392, 393, 392},
	)
	if err != nil {
		t.Fatalf("DeletedMessageIDs() error = %v", err)
	}
	if len(deleted) != 2 {
		t.Fatalf("deleted message IDs = %v, want 391 and 392", deleted)
	}
	for _, messageID := range []int{391, 392} {
		if _, ok := deleted[messageID]; !ok {
			t.Fatalf("deleted message %d was not persisted", messageID)
		}
	}

	otherPeer, err := service.DeletedMessageIDs(
		ctx, 7, "user", 43, []int{391, 392},
	)
	if err != nil {
		t.Fatalf("DeletedMessageIDs() for other peer error = %v", err)
	}
	if len(otherPeer) != 0 {
		t.Fatalf("deleted IDs leaked across peer scope: %v", otherPeer)
	}

	otherAccount, err := service.DeletedMessageIDs(
		ctx, 8, "user", 42, []int{391, 392},
	)
	if err != nil {
		t.Fatalf("DeletedMessageIDs() for other account error = %v", err)
	}
	if len(otherAccount) != 0 {
		t.Fatalf("deleted IDs leaked across account scope: %v", otherAccount)
	}

	for _, messageID := range []int{391, 392} {
		events, err := service.ListEvidenceEvents(
			ctx, 7, "user", 42, messageID, 10,
		)
		if err != nil {
			t.Fatalf("ListEvidenceEvents(%d) error = %v", messageID, err)
		}
		if len(events) != 1 ||
			events[0].EventType != "delete" ||
			events[0].SchemaVersion != EvidenceSchemaVersion {
			t.Fatalf("deletion evidence for %d = %+v", messageID, events)
		}
	}
}

func TestDeletedMessageExcludedFromSearchAndStatistics(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	if _, err := service.db.ExecContext(ctx, `
CREATE TABLE accounts (
	id INTEGER PRIMARY KEY,
	status TEXT NOT NULL,
	last_verified_at TEXT NOT NULL,
	purge_state TEXT NOT NULL DEFAULT 'active'
)`); err != nil {
		t.Fatalf("create accounts table: %v", err)
	}
	if _, err := service.db.ExecContext(ctx, `
INSERT INTO accounts (id, status, last_verified_at, purge_state)
VALUES (7, 'offline', ?, 'active')`, now.Format(time.RFC3339Nano)); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	message := MessageRecord{
		AccountID: 7,
		PeerType:  "chat",
		PeerID:    42,
		PeerTitle: "Operations",
		MessageID: 101,
		Sender:    "Alice",
		Text:      "deleted search term",
		SentAt:    now,
	}
	if _, _, err := service.IngestMessages(ctx, []MessageRecord{message}); err != nil {
		t.Fatalf("IngestMessages() error = %v", err)
	}
	if _, err := service.RecordDeletion(ctx, 7, "chat", 42, []int{101}, "tester"); err != nil {
		t.Fatalf("RecordDeletion() error = %v", err)
	}

	for _, query := range []string{"", "deleted search term"} {
		page, err := service.SearchMessages(ctx, MessageQuery{Query: query, Limit: 20})
		if err != nil {
			t.Fatalf("SearchMessages(%q) error = %v", query, err)
		}
		if page.Total != 0 || len(page.Items) != 0 {
			t.Fatalf("SearchMessages(%q) returned deleted message: %+v", query, page)
		}
	}
	report, err := service.BuildReport(ctx, 7)
	if err != nil {
		t.Fatalf("BuildReport() error = %v", err)
	}
	if report.Total != 0 || len(report.ByDay) != 0 || len(report.ByAccount) != 0 {
		t.Fatalf("BuildReport() counted deleted message: %+v", report)
	}
	dashboard, err := service.Dashboard(ctx, true)
	if err != nil {
		t.Fatalf("Dashboard() error = %v", err)
	}
	if dashboard.TodayMessages != 0 {
		t.Fatalf("Dashboard() counted deleted message: %+v", dashboard)
	}
}

func TestEvidenceMediaReferenceRefreshDoesNotCreateFalseEdit(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 20, 12, 30, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	message := MessageRecord{
		AccountID: 7,
		PeerType:  "chat",
		PeerID:    42,
		PeerTitle: "Ops",
		MessageID: 150,
		Sender:    "Alice",
		Text:      "photo",
		MediaType: "图片",
		Media: MediaRecord{
			Type:          "图片",
			Kind:          "photo",
			ID:            9001,
			AccessHash:    100,
			FileReference: "first-reference",
		},
		SentAt: now,
	}
	ingest := func(batchID string, item MessageRecord) IngestBatchResult {
		t.Helper()
		result, err := service.IngestBatch(ctx, IngestBatchInput{
			BatchID:         batchID,
			Source:          "test",
			AccountID:       7,
			PeerType:        "chat",
			PeerID:          42,
			PeerTitle:       "Ops",
			Messages:        []MessageRecord{item},
			Complete:        true,
			CheckpointAfter: 150,
		})
		if err != nil {
			t.Fatalf("IngestBatch(%q) error = %v", batchID, err)
		}
		return result
	}
	first := ingest("batch-first-reference", message)
	if first.Events != 1 || first.Inserted != 1 {
		t.Fatalf("first ingest = %+v", first)
	}
	message.Media.AccessHash = 200
	message.Media.FileReference = "refreshed-reference"
	second := ingest("batch-refreshed-reference", message)
	if second.Events != 0 || second.Inserted != 0 {
		t.Fatalf("reference refresh created an edit: %+v", second)
	}
	events, err := service.ListEvidenceEvents(ctx, 7, "chat", 42, 150, 10)
	if err != nil || len(events) != 1 {
		t.Fatalf("ListEvidenceEvents() = %+v, %v", events, err)
	}
}

func TestRecordBatchFailureUpdatesCollectionHealth(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 20, 13, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }

	if _, err := service.CreateRule(
		ctx,
		"Failure health",
		8,
		"channel",
		99,
		"Alerts",
		nil,
	); err != nil {
		t.Fatalf("CreateRule() error = %v", err)
	}
	input := IngestBatchInput{
		BatchID:          "batch-failed",
		Source:           "test",
		AccountID:        8,
		PeerType:         "channel",
		PeerID:           99,
		PeerTitle:        "Alerts",
		CheckpointBefore: 50,
	}
	if err := service.RecordBatchFailure(ctx, input, errors.New("Telegram unavailable")); err != nil {
		t.Fatalf("RecordBatchFailure() error = %v", err)
	}

	targets, err := service.ListCollectionTargets(ctx)
	if err != nil {
		t.Fatalf("ListCollectionTargets() error = %v", err)
	}
	if len(targets) != 1 || targets[0].ConsecutiveFailures != 1 ||
		targets[0].LastError != "Telegram unavailable" ||
		targets[0].LastMessageID != 50 {
		t.Fatalf("ListCollectionTargets() = %+v", targets)
	}
	summary, err := service.MonitorSummary(ctx)
	if err != nil {
		t.Fatalf("MonitorSummary() error = %v", err)
	}
	if summary.TargetCount != 1 || summary.ConsecutiveFailures != 1 ||
		summary.NeverSuccessfulTargets != 1 {
		t.Fatalf("MonitorSummary() = %+v", summary)
	}
}

func TestCollectionBatchDetailExplainsRecordedStages(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 24, 9, 30, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	if _, err := service.CreateRule(
		ctx,
		"Batch evidence",
		7,
		"chat",
		42,
		"Ops",
		[]string{"sensitive"},
	); err != nil {
		t.Fatalf("CreateRule() error = %v", err)
	}
	const sensitiveBody = "sensitive body must not appear in batch status"
	result, err := service.IngestBatch(ctx, IngestBatchInput{
		BatchID:         "batch-detail",
		Source:          "scheduler",
		AccountID:       7,
		PeerType:        "chat",
		PeerID:          42,
		PeerTitle:       "Ops",
		CheckpointAfter: 101,
		Complete:        true,
		Messages: []MessageRecord{{
			AccountID: 7,
			PeerType:  "chat",
			PeerID:    42,
			PeerTitle: "Ops",
			MessageID: 101,
			Sender:    "Alice",
			Text:      sensitiveBody,
			SentAt:    now,
		}},
	})
	if err != nil {
		t.Fatalf("IngestBatch() error = %v", err)
	}
	if len(result.Alerts) != 1 || result.Alerts[0].BatchID != "batch-detail" {
		t.Fatalf("IngestBatch() alerts = %+v", result.Alerts)
	}
	deliveredAt := now.Add(30 * time.Second)
	if _, err := service.db.ExecContext(ctx, `
UPDATE notification_deliveries
SET delivered_at = ?, last_attempt_at = ?
WHERE alert_id = ?`,
		deliveredAt.Format(time.RFC3339Nano),
		deliveredAt.Format(time.RFC3339Nano),
		result.Alerts[0].ID,
	); err != nil {
		t.Fatalf("set notification delivery time: %v", err)
	}
	detail, err := service.GetCollectionBatch(ctx, "batch-detail", []AccountListenerHealth{{
		AccountID:       7,
		Connected:       true,
		LastConnectedAt: &now,
	}})
	if err != nil {
		t.Fatalf("GetCollectionBatch() error = %v", err)
	}
	if detail.EventCount != 1 || detail.EvidenceFirstSequence <= 0 ||
		detail.EvidenceLastSequence != detail.EvidenceFirstSequence ||
		detail.IndexState != AccountCapabilityHealthy ||
		len(detail.Alerts) != 1 ||
		detail.Alerts[0].DeliveryState != "delivered" {
		t.Fatalf("batch detail = %+v", detail)
	}
	codes := make([]string, 0, len(detail.Timeline))
	for _, event := range detail.Timeline {
		codes = append(codes, event.Code)
		if strings.Contains(event.Detail, "sensitive body") {
			t.Fatalf("timeline leaked message body: %+v", event)
		}
	}
	for _, code := range []string{
		"listener", "batch_started", "read_range", "checkpoint",
		"current_checkpoint", "evidence", "index", "notification",
		"batch_finished",
	} {
		if !slices.Contains(codes, code) {
			t.Errorf("timeline missing stage %q: %v", code, codes)
		}
	}
	var notificationAt *time.Time
	for _, event := range detail.Timeline {
		if event.Code == "notification" {
			notificationAt = event.At
		}
		if event.Code == "checkpoint" &&
			(!strings.Contains(event.Detail, "101") || event.State != AccountCapabilityHealthy) {
			t.Fatalf("completed batch checkpoint stage = %+v", event)
		}
		if event.Code == "current_checkpoint" && !strings.Contains(event.Detail, "一致") {
			t.Fatalf("current checkpoint stage = %+v", event)
		}
		if event.Code == "batch_finished" &&
			(event.State != AccountCapabilityHealthy || event.At == nil) {
			t.Fatalf("completed batch finish stage = %+v", event)
		}
	}
	if notificationAt == nil || detail.Alerts[0].DeliveredAt == nil ||
		!notificationAt.Equal(*detail.Alerts[0].DeliveredAt) ||
		!notificationAt.Equal(deliveredAt) ||
		notificationAt.Equal(detail.Alerts[0].CreatedAt) {
		t.Fatalf("notification timeline must use delivery time, event = %+v, alert = %+v",
			notificationAt, detail.Alerts[0])
	}

	failedAt := now.Add(time.Hour)
	service.now = func() time.Time { return failedAt }
	if _, err := service.RecordCollectionFailure(ctx, IngestBatchInput{
		BatchID:          "batch-failed-detail",
		Source:           "scheduler",
		AccountID:        7,
		PeerType:         "chat",
		PeerID:           42,
		PeerTitle:        "Ops",
		CheckpointBefore: 101,
	}, errors.New("Telegram unavailable")); err != nil {
		t.Fatalf("RecordCollectionFailure() error = %v", err)
	}
	failed, err := service.GetCollectionBatch(ctx, "batch-failed-detail", nil)
	if err != nil {
		t.Fatalf("GetCollectionBatch(failed) error = %v", err)
	}
	if failed.CheckpointAfter != failed.CheckpointBefore || failed.Error == "" {
		t.Fatalf("failed batch checkpoint/error = %+v", failed)
	}
	foundFailure := false
	foundReadFailure := false
	foundCompletionFailure := false
	for _, event := range failed.Timeline {
		if event.Code == "checkpoint" && event.State == AccountCapabilityUnavailable {
			foundFailure = true
		}
		if event.Code == "read_range" &&
			event.State == AccountCapabilityUnavailable &&
			strings.Contains(event.Detail, "读取未完成") {
			foundReadFailure = true
		}
		if event.Code == "batch_finished" &&
			event.State == AccountCapabilityUnavailable &&
			strings.Contains(event.Detail, "Telegram unavailable") {
			foundCompletionFailure = true
		}
	}
	if !foundFailure {
		t.Fatalf("failed batch timeline did not block checkpoint: %+v", failed.Timeline)
	}
	if !foundReadFailure {
		t.Fatalf("failed batch timeline marked the read stage as complete: %+v", failed.Timeline)
	}
	if !foundCompletionFailure {
		t.Fatalf("failed batch timeline did not explain the failure at completion: %+v", failed.Timeline)
	}
}

func TestCollectionBatchTimelineDistinguishesHistoricalAndCurrentCheckpoint(t *testing.T) {
	now := time.Date(2026, 11, 24, 9, 30, 0, 0, time.UTC)
	finishedAt := now.Add(2 * time.Second)
	lagging := 99
	detail := CollectionBatchDetail{
		BatchID:           "historical-batch",
		Source:            "scheduler",
		Status:            "completed",
		StartedAt:         now,
		FinishedAt:        finishedAt,
		FetchedCount:      2,
		EventCount:        2,
		CheckpointBefore:  98,
		CheckpointAfter:   101,
		CheckpointCurrent: &lagging,
		IndexState:        AccountCapabilityHealthy,
		IndexDetail:       "2 / 2 条消息已有搜索投影",
	}
	timeline := buildCollectionTimeline(detail, AccountListenerHealth{})
	var current CollectionTimelineEvent
	for _, event := range timeline {
		if event.Code == "current_checkpoint" {
			current = event
		}
	}
	if current.State != AccountCapabilityDegraded ||
		!strings.Contains(current.Detail, "当前账本位于 99") ||
		!strings.Contains(current.Detail, "落后于该批次") {
		t.Fatalf("lagging current checkpoint = %+v", current)
	}

	detail.CheckpointCurrent = nil
	timeline = buildCollectionTimeline(detail, AccountListenerHealth{})
	for _, event := range timeline {
		if event.Code == "current_checkpoint" {
			current = event
		}
	}
	if current.State != AccountCapabilityNotApplicable ||
		!strings.Contains(current.Detail, "没有该会话的 checkpoint") {
		t.Fatalf("missing current checkpoint = %+v", current)
	}
}

func TestRecordCollectionFailureCoalescesAttemptsAndSuccessClosesWindow(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	firstFailureAt := time.Date(2026, 11, 20, 13, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return firstFailureAt }
	if _, err := service.CreateRule(
		ctx,
		"Failure window",
		8,
		"channel",
		99,
		"Alerts",
		nil,
	); err != nil {
		t.Fatalf("CreateRule() error = %v", err)
	}
	input := IngestBatchInput{
		BatchID:          "first-failure",
		Source:           "test",
		AccountID:        8,
		PeerType:         "channel",
		PeerID:           99,
		PeerTitle:        "Alerts",
		CheckpointBefore: 50,
	}
	first, err := service.RecordCollectionFailure(ctx, input, errors.New("first failure"))
	if err != nil {
		t.Fatalf("first RecordCollectionFailure() error = %v", err)
	}
	if first.Attempts != 1 || first.BatchID != input.BatchID ||
		!first.FirstStartedAt.Equal(firstFailureAt) {
		t.Fatalf("first failure result = %+v", first)
	}

	secondFailureAt := firstFailureAt.Add(5 * time.Minute)
	service.now = func() time.Time { return secondFailureAt }
	input.BatchID = "second-failure"
	second, err := service.RecordCollectionFailure(ctx, input, errors.New("second failure"))
	if err != nil {
		t.Fatalf("second RecordCollectionFailure() error = %v", err)
	}
	if second.BatchID != first.BatchID || second.Attempts != 2 ||
		!second.FirstStartedAt.Equal(firstFailureAt) ||
		!second.LastStartedAt.Equal(secondFailureAt) {
		t.Fatalf("second failure result = %+v", second)
	}
	var batchCount, attempts, fetchedCount int
	if err := service.db.QueryRowContext(ctx, `
SELECT COUNT(1), MAX(attempt_count), MAX(fetched_count)
FROM ingestion_batches
WHERE account_id = 8 AND peer_type = 'channel' AND peer_id = 99`,
	).Scan(&batchCount, &attempts, &fetchedCount); err != nil {
		t.Fatalf("read failure window: %v", err)
	}
	if batchCount != 1 || attempts != 2 || fetchedCount != 0 {
		t.Fatalf(
			"failure window batch/attempts/fetched = %d/%d/%d",
			batchCount,
			attempts,
			fetchedCount,
		)
	}

	targets, err := service.ListCollectionTargets(ctx)
	if err != nil {
		t.Fatalf("ListCollectionTargets() error = %v", err)
	}
	if len(targets) != 1 ||
		targets[0].LastBatchStatus != "failure_window" ||
		targets[0].LastBatchAttempts != 2 ||
		targets[0].LastBatchFetched != 0 {
		t.Fatalf("failure window target = %+v", targets)
	}

	successAt := secondFailureAt.Add(5 * time.Minute)
	service.now = func() time.Time { return successAt }
	if _, err := service.IngestBatch(ctx, IngestBatchInput{
		BatchID:         "success-after-failures",
		Source:          "test",
		AccountID:       8,
		PeerType:        "channel",
		PeerID:          99,
		PeerTitle:       "Alerts",
		CheckpointAfter: 51,
		Complete:        true,
	}); err != nil {
		t.Fatalf("successful IngestBatch() error = %v", err)
	}
	var closedStatus string
	if err := service.db.QueryRowContext(ctx, `
SELECT status FROM ingestion_batches WHERE batch_id = ?`,
		first.BatchID,
	).Scan(&closedStatus); err != nil {
		t.Fatalf("read closed failure window: %v", err)
	}
	if closedStatus != "failed" {
		t.Fatalf("closed failure window status = %q, want failed", closedStatus)
	}

	thirdFailureAt := successAt.Add(5 * time.Minute)
	service.now = func() time.Time { return thirdFailureAt }
	input.BatchID = "third-failure"
	third, err := service.RecordCollectionFailure(ctx, input, errors.New("third failure"))
	if err != nil {
		t.Fatalf("third RecordCollectionFailure() error = %v", err)
	}
	if third.BatchID == first.BatchID || third.Attempts != 1 ||
		!third.FirstStartedAt.Equal(thirdFailureAt) {
		t.Fatalf("third failure result = %+v, first = %+v", third, first)
	}
	if err := service.db.QueryRowContext(ctx, `
SELECT COUNT(1)
FROM ingestion_batches
WHERE account_id = 8 AND peer_type = 'channel' AND peer_id = 99`,
	).Scan(&batchCount); err != nil {
		t.Fatalf("count failure windows: %v", err)
	}
	if batchCount != 3 {
		t.Fatalf("failure batch count = %d, want 3", batchCount)
	}
}

func TestMonitorSummaryReportsWorstCheckpointDelayAndFloodWait(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 20, 14, 0, 0, 0, time.UTC)

	for _, rule := range []struct {
		name      string
		accountID int64
		peerType  string
		peerID    int64
	}{
		{name: "Oldest", accountID: 7, peerType: "chat", peerID: 42},
		{name: "Newest", accountID: 8, peerType: "channel", peerID: 99},
		{name: "Rate limited", accountID: 9, peerType: "user", peerID: 100},
	} {
		if _, err := service.CreateRule(
			ctx,
			rule.name,
			rule.accountID,
			rule.peerType,
			rule.peerID,
			rule.name,
			nil,
		); err != nil {
			t.Fatalf("CreateRule(%q) error = %v", rule.name, err)
		}
	}

	recordSuccess := func(accountID int64, peerType string, peerID int64, messageID int, at time.Time) {
		t.Helper()
		service.now = func() time.Time { return at }
		if _, err := service.IngestBatch(ctx, IngestBatchInput{
			BatchID:         "batch-" + ruleName(accountID),
			Source:          "test",
			AccountID:       accountID,
			PeerType:        peerType,
			PeerID:          peerID,
			CheckpointAfter: messageID,
			Complete:        true,
		}); err != nil {
			t.Fatalf("IngestBatch(%d) error = %v", accountID, err)
		}
	}
	recordSuccess(7, "chat", 42, 10, now.Add(-30*time.Minute))
	recordSuccess(8, "channel", 99, 20, now.Add(-10*time.Minute))

	service.now = func() time.Time { return now }
	if err := service.RecordBatchFailure(ctx, IngestBatchInput{
		Source:           "test",
		AccountID:        9,
		PeerType:         "user",
		PeerID:           100,
		CheckpointBefore: 30,
	}, errors.New("Telegram request is rate limited: retry after 30s")); err != nil {
		t.Fatalf("RecordBatchFailure() error = %v", err)
	}

	summary, err := service.MonitorSummary(ctx)
	if err != nil {
		t.Fatalf("MonitorSummary() error = %v", err)
	}
	if summary.TargetCount != 3 ||
		summary.BacklogTargetCount != 0 ||
		summary.FloodWaitTargetCount != 1 ||
		summary.ConsecutiveFailures != 1 ||
		summary.NeverSuccessfulTargets != 1 ||
		summary.MaxCheckpointDelay != int64((30*time.Minute).Seconds()) {
		t.Fatalf("MonitorSummary() = %+v", summary)
	}
	if summary.LastSuccessfulAt == nil ||
		!summary.LastSuccessfulAt.Equal(now.Add(-10*time.Minute)) {
		t.Fatalf("LastSuccessfulAt = %v", summary.LastSuccessfulAt)
	}
}

func ruleName(accountID int64) string {
	return fmt.Sprintf("%d", accountID)
}

func TestIngestBatchRejectsInvalidScope(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	if _, err := service.IngestBatch(ctx, IngestBatchInput{
		Source:    "test",
		AccountID: 7,
		PeerType:  "unsupported",
		PeerID:    42,
	}); err == nil {
		t.Fatal("IngestBatch() accepted an unsupported peer type")
	}
}

func TestEvidenceAndIngestionBatchesAreAppendOnly(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	service.now = func() time.Time {
		return time.Date(2026, 11, 20, 14, 30, 0, 0, time.UTC)
	}
	result, err := service.IngestBatch(ctx, IngestBatchInput{
		BatchID:         "append-only-batch",
		Source:          "test",
		AccountID:       7,
		PeerType:        "chat",
		PeerID:          42,
		CheckpointAfter: 1,
		Complete:        true,
		Messages: []MessageRecord{{
			AccountID: 7,
			PeerType:  "chat",
			PeerID:    42,
			MessageID: 1,
			Sender:    "Alice",
			Text:      "original",
			SentAt:    service.now(),
		}},
	})
	if err != nil || result.Events != 1 {
		t.Fatalf("IngestBatch() = %+v, %v", result, err)
	}
	if _, err := service.db.ExecContext(ctx, `
UPDATE evidence_events SET text = 'tampered'
WHERE batch_id = 'append-only-batch'`); err == nil {
		t.Fatal("evidence event update unexpectedly succeeded")
	}
	if _, err := service.db.ExecContext(ctx, `
DELETE FROM evidence_events WHERE batch_id = 'append-only-batch'`); err == nil {
		t.Fatal("evidence event deletion unexpectedly succeeded")
	}
	if _, err := service.db.ExecContext(ctx, `
UPDATE ingestion_batches SET status = 'failed'
WHERE batch_id = 'append-only-batch'`); err == nil {
		t.Fatal("ingestion batch update unexpectedly succeeded")
	}
	var text string
	if err := service.db.QueryRowContext(ctx, `
SELECT text FROM evidence_events WHERE batch_id = 'append-only-batch'`).Scan(&text); err != nil {
		t.Fatalf("read evidence text: %v", err)
	}
	if text != "original" {
		t.Fatalf("evidence text = %q, want original", text)
	}
}

func TestIngestBatchRetryIsIdempotentAndRejectsConflictingContent(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	service.now = func() time.Time {
		return time.Date(2026, 11, 20, 14, 0, 0, 0, time.UTC)
	}
	if _, err := service.CreateRule(
		ctx,
		"Retry alerts",
		7,
		"chat",
		42,
		"Operations",
		[]string{"urgent"},
	); err != nil {
		t.Fatalf("CreateRule() error = %v", err)
	}
	input := IngestBatchInput{
		BatchID:          "batch-retry",
		Source:           "test",
		AccountID:        7,
		PeerType:         "chat",
		PeerID:           42,
		PeerTitle:        "Operations",
		CheckpointBefore: 100,
		CheckpointAfter:  101,
		Complete:         true,
		Messages: []MessageRecord{{
			AccountID: 7,
			PeerType:  "chat",
			PeerID:    42,
			PeerTitle: "Operations",
			MessageID: 101,
			Sender:    "Alice",
			Text:      "urgent deploy",
			SentAt:    service.now(),
		}},
	}
	first, err := service.IngestBatch(ctx, input)
	if err != nil {
		t.Fatalf("first IngestBatch() error = %v", err)
	}
	second, err := service.IngestBatch(ctx, input)
	if err != nil {
		t.Fatalf("retry IngestBatch() error = %v", err)
	}
	if second.BatchID != first.BatchID ||
		second.Inserted != first.Inserted ||
		second.Events != first.Events ||
		len(second.Alerts) != 0 {
		t.Fatalf("retry result = %+v, first = %+v", second, first)
	}
	var batchCount, evidenceCount int
	if err := service.db.QueryRowContext(ctx, `
SELECT COUNT(1) FROM ingestion_batches WHERE batch_id = 'batch-retry'`).Scan(
		&batchCount,
	); err != nil {
		t.Fatalf("count ingestion batches: %v", err)
	}
	if err := service.db.QueryRowContext(ctx, `
SELECT COUNT(1) FROM evidence_events WHERE batch_id = 'batch-retry'`).Scan(
		&evidenceCount,
	); err != nil {
		t.Fatalf("count evidence events: %v", err)
	}
	if batchCount != 1 || evidenceCount != 1 {
		t.Fatalf("batch/evidence counts = %d/%d, want 1/1", batchCount, evidenceCount)
	}

	input.Messages[0].Text = "different content"
	if _, err := service.IngestBatch(ctx, input); !errors.Is(err, ErrBatchConflict) {
		t.Fatalf("conflicting IngestBatch() error = %v, want ErrBatchConflict", err)
	}
}

func TestIngestBatchAcceptsSchemaThreeReplayWithoutDirectionAsEdit(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 20, 14, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	message := MessageRecord{
		AccountID: 7,
		PeerType:  "chat",
		PeerID:    42,
		PeerTitle: "Operations",
		MessageID: 101,
		Sender:    "Alice",
		Text:      "deploy status",
		SentAt:    now,
	}
	legacyHash := messageContentHash(message, 3)
	if _, err := service.db.ExecContext(ctx, `
INSERT INTO ingestion_batches (
	batch_id, source, account_id, peer_type, peer_id, status, started_at,
	finished_at, event_count, inserted_count, payload_sha256
) VALUES (?, ?, ?, ?, ?, 'completed', ?, ?, 1, 1, ?)`,
		"legacy-schema-batch",
		"scheduler",
		message.AccountID,
		message.PeerType,
		message.PeerID,
		now.Format(time.RFC3339Nano),
		now.Format(time.RFC3339Nano),
		batchPayloadHash(IngestBatchInput{
			BatchID:   "legacy-schema-batch",
			Source:    "scheduler",
			AccountID: message.AccountID,
			PeerType:  message.PeerType,
			PeerID:    message.PeerID,
			PeerTitle: message.PeerTitle,
			Messages:  []MessageRecord{message},
		}),
	); err != nil {
		t.Fatalf("seed legacy batch: %v", err)
	}
	if _, err := service.db.ExecContext(ctx, `
INSERT INTO evidence_events (
	event_id, batch_id, account_id, peer_type, peer_id, peer_title, message_id,
	event_type, version, sender, text, sent_at, observed_at, content_sha256,
	schema_version
) VALUES (?, ?, ?, ?, ?, ?, ?, 'message', 1, ?, ?, ?, ?, ?, 3)`,
		"legacy-schema-event",
		"legacy-schema-batch",
		message.AccountID,
		message.PeerType,
		message.PeerID,
		message.PeerTitle,
		message.MessageID,
		message.Sender,
		message.Text,
		now.Format(time.RFC3339Nano),
		now.Format(time.RFC3339Nano),
		legacyHash,
	); err != nil {
		t.Fatalf("seed legacy event: %v", err)
	}

	result, err := service.IngestBatch(ctx, IngestBatchInput{
		Source:    "scheduler",
		AccountID: message.AccountID,
		PeerType:  message.PeerType,
		PeerID:    message.PeerID,
		PeerTitle: message.PeerTitle,
		Messages:  []MessageRecord{message},
	})
	if err != nil {
		t.Fatalf("schema replay IngestBatch() error = %v", err)
	}
	if result.Events != 0 {
		t.Fatalf("schema replay produced %d duplicate events, want 0", result.Events)
	}
}

func TestIdempotentBatchIDIsStableAcrossEquivalentSchedulerAttempts(t *testing.T) {
	now := time.Date(2026, 11, 20, 14, 0, 0, 0, time.UTC)
	first := IngestBatchInput{
		Source:           "scheduler",
		AccountID:        7,
		PeerType:         "chat",
		PeerID:           42,
		PeerTitle:        "Operations",
		CheckpointBefore: 100,
		CheckpointAfter:  102,
		Complete:         true,
		Messages: []MessageRecord{
			{
				AccountID: 7,
				PeerType:  "chat",
				PeerID:    42,
				PeerTitle: "Operations",
				MessageID: 101,
				Text:      "first",
				SentAt:    now,
			},
			{
				AccountID: 7,
				PeerType:  "chat",
				PeerID:    42,
				PeerTitle: "Operations",
				MessageID: 102,
				Text:      "second",
				SentAt:    now.Add(time.Second),
			},
		},
	}
	first.BatchID, _ = IdempotentBatchID(first)
	second := first
	second.BatchID = ""
	second.BatchID, _ = IdempotentBatchID(second)
	if first.BatchID == "" || first.BatchID != second.BatchID {
		t.Fatalf("batch IDs = %q/%q, want stable non-empty IDs", first.BatchID, second.BatchID)
	}
	second.Messages[1].Text = "changed"
	changedID, _ := IdempotentBatchID(second)
	if changedID == first.BatchID {
		t.Fatal("IdempotentBatchID() ignored materially changed message content")
	}
}

func TestDeleteRulePreservesAlertHistory(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	rule, err := service.CreateRule(
		ctx,
		"Evidence alerts",
		7,
		"chat",
		42,
		"Operations",
		[]string{"urgent"},
	)
	if err != nil {
		t.Fatalf("CreateRule() error = %v", err)
	}
	if _, _, err := service.IngestMessages(ctx, []MessageRecord{{
		AccountID: 7,
		PeerType:  "chat",
		PeerID:    42,
		PeerTitle: "Operations",
		MessageID: 300,
		Text:      "urgent deploy",
		SentAt:    time.Now(),
	}}); err != nil {
		t.Fatalf("IngestMessages() error = %v", err)
	}
	if err := service.DeleteRule(ctx, rule.ID); err != nil {
		t.Fatalf("DeleteRule() error = %v", err)
	}
	alerts, err := service.ListAlerts(ctx, "pending", "", 20)
	if err != nil || len(alerts) != 1 || alerts[0].RuleName != rule.Name {
		t.Fatalf("alerts after rule deletion = %+v, %v", alerts, err)
	}
	versions, err := service.ListRuleVersions(ctx, rule.ID)
	if err != nil || len(versions) != 1 {
		t.Fatalf("rule versions after rejected deletion = %+v, %v", versions, err)
	}
}
