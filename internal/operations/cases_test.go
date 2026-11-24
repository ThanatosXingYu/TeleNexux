package operations

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCaseLifecyclePreservesAppendOnlyHistory(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }

	created, err := service.CreateCase(ctx, CaseCreateInput{
		Title:   "  Payment cluster  ",
		Owner:   "analyst",
		Summary: "Initial lead set",
		Actor:   "operator",
	})
	if err != nil {
		t.Fatalf("CreateCase() error = %v", err)
	}
	if created.Title != "Payment cluster" || created.Status != CaseStatusOpen ||
		created.Version != 1 || created.CreatedBy != "operator" ||
		created.EventCount != 1 || created.ReferenceCount != 0 {
		t.Fatalf("CreateCase() = %+v", created)
	}

	title := "Payment cluster review"
	summary := "Two accounts need review"
	updated, err := service.UpdateCase(ctx, created.ID, CaseUpdateInput{
		ExpectedVersion: created.Version,
		Title:           &title,
		Summary:         &summary,
		Note:            "expanded title",
		Actor:           "operator",
	})
	if err != nil {
		t.Fatalf("UpdateCase() error = %v", err)
	}
	if updated.Title != title || updated.Summary != summary ||
		updated.Version != 2 || updated.EventCount != 2 {
		t.Fatalf("UpdateCase() = %+v", updated)
	}

	closed := CaseStatusClosed
	now = now.Add(time.Minute)
	updated, err = service.UpdateCase(ctx, created.ID, CaseUpdateInput{
		ExpectedVersion: updated.Version,
		Status:          &closed,
		Note:            "conclusion complete",
		Actor:           "operator",
	})
	if err != nil {
		t.Fatalf("UpdateCase(close) error = %v", err)
	}
	if updated.Status != CaseStatusClosed || updated.ClosedAt == nil ||
		updated.Version != 3 {
		t.Fatalf("closed case = %+v", updated)
	}

	concluded, err := service.AddCaseEvent(ctx, created.ID, CaseEventInput{
		Action: "conclusion",
		Note:   "Manual review found shared link only",
		Actor:  "analyst",
	})
	if err != nil {
		t.Fatalf("AddCaseEvent() error = %v", err)
	}
	if concluded.Version != 4 || concluded.EventCount != 4 {
		t.Fatalf("AddCaseEvent() case = %+v", concluded)
	}
	detail, err := service.GetCase(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetCase() error = %v", err)
	}
	if len(detail.Events) != 4 ||
		detail.Events[0].Action != "created" ||
		detail.Events[1].Action != "updated" ||
		detail.Events[2].Action != "status_changed" ||
		detail.Events[3].Action != "conclusion" ||
		detail.Events[3].Actor != "analyst" ||
		detail.Events[3].Note != "Manual review found shared link only" {
		t.Fatalf("case events = %+v", detail.Events)
	}
	for _, event := range detail.Events {
		if len(event.PreviousState) == 0 || len(event.NextState) == 0 {
			t.Fatalf("case event state snapshot is empty: %+v", event)
		}
	}
}

func TestCaseUpdateRejectsStaleVersionAndArchivedMutation(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	created, err := service.CreateCase(ctx, CaseCreateInput{
		Title: "Version test",
		Actor: "operator",
	})
	if err != nil {
		t.Fatalf("CreateCase() error = %v", err)
	}
	owner := "reviewer"
	first, err := service.UpdateCase(ctx, created.ID, CaseUpdateInput{
		ExpectedVersion: created.Version,
		Owner:           &owner,
		Actor:           "operator",
	})
	if err != nil {
		t.Fatalf("UpdateCase() error = %v", err)
	}
	if _, err := service.UpdateCase(ctx, created.ID, CaseUpdateInput{
		ExpectedVersion: created.Version,
		Owner:           &owner,
		Actor:           "operator",
	}); !errors.Is(err, ErrCaseConflict) {
		t.Fatalf("stale UpdateCase() error = %v, want ErrCaseConflict", err)
	}
	archived := CaseStatusArchived
	current, err := service.UpdateCase(ctx, created.ID, CaseUpdateInput{
		ExpectedVersion: first.Version,
		Status:          &archived,
		Actor:           "operator",
	})
	if err != nil {
		t.Fatalf("UpdateCase(archive) error = %v", err)
	}
	if current.ClosedAt == nil || current.Status != CaseStatusArchived {
		t.Fatalf("archived case = %+v", current)
	}
	if _, err := service.AddCaseEvent(ctx, created.ID, CaseEventInput{
		Action: "noted",
		Note:   "should fail",
		Actor:  "operator",
	}); err == nil {
		t.Fatal("AddCaseEvent() on archived case succeeded, want error")
	}
	if _, err := service.UpdateCase(ctx, created.ID, CaseUpdateInput{
		ExpectedVersion: current.Version,
		Status:          ptrString(CaseStatusOpen),
		Actor:           "operator",
	}); !errors.Is(err, ErrCaseInvalid) {
		t.Fatalf("reopen archived case error = %v, want ErrCaseInvalid", err)
	}
}

func TestCaseReferencesUseImmutableSourceAndSoftRemoval(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 24, 11, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	rule, err := service.CreateRule(
		ctx,
		"Case evidence",
		7,
		"chat",
		42,
		"Operations",
		[]string{"urgent"},
	)
	if err != nil {
		t.Fatalf("CreateRule() error = %v", err)
	}
	batch, err := service.IngestBatch(ctx, IngestBatchInput{
		BatchID:         "case-batch",
		Source:          "test",
		AccountID:       7,
		PeerType:        "chat",
		PeerID:          42,
		PeerTitle:       "Operations",
		CheckpointAfter: 101,
		Complete:        true,
		Messages: []MessageRecord{{
			AccountID: 7,
			PeerType:  "chat",
			PeerID:    42,
			PeerTitle: "Operations",
			MessageID: 101,
			Sender:    "Alice",
			Text:      "urgent login code",
			SentAt:    now,
		}},
	})
	if err != nil || len(batch.Alerts) != 1 || batch.Alerts[0].RuleID != rule.ID {
		t.Fatalf("IngestBatch() = %+v, %v", batch, err)
	}
	events, err := service.ListEvidenceEvents(ctx, 7, "chat", 42, 101, 10)
	if err != nil || len(events) != 1 {
		t.Fatalf("ListEvidenceEvents() = %+v, %v", events, err)
	}
	created, err := service.CreateCase(ctx, CaseCreateInput{
		Title: "Evidence references",
		Actor: "operator",
	})
	if err != nil {
		t.Fatalf("CreateCase() error = %v", err)
	}
	referenceResult, err := service.AddCaseReference(ctx, created.ID, CaseReferenceInput{
		Kind:            CaseReferenceEvidence,
		EvidenceEventID: events[0].EventID,
		Label:           "Login code",
		Actor:           "operator",
	})
	if err != nil {
		t.Fatalf("AddCaseReference(evidence) error = %v", err)
	}
	reference := referenceResult.Reference
	if reference == nil ||
		reference.Kind != CaseReferenceEvidence ||
		reference.EvidenceEventID != events[0].EventID ||
		reference.BatchID != "case-batch" ||
		reference.AccountID != 7 ||
		reference.PeerType != "chat" ||
		reference.PeerID != 42 ||
		reference.MessageID != 101 ||
		!reference.Available ||
		reference.DataState != "available" {
		t.Fatalf("evidence reference = %+v", reference)
	}
	detail, err := service.GetCase(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetCase() error = %v", err)
	}
	if len(detail.References) != 1 ||
		detail.References[0].EvidenceEventID != events[0].EventID {
		t.Fatalf("case references = %+v", detail.References)
	}
	if len(detail.SourceChains) != 1 {
		t.Fatalf("case source chains = %+v", detail.SourceChains)
	}
	chain := detail.SourceChains[0]
	if chain.Kind != CaseReferenceEvidence ||
		chain.DataState != "available" ||
		chain.Evidence.EventID != events[0].EventID ||
		chain.Evidence.EventType != "message" ||
		chain.Evidence.Version != 1 ||
		chain.Evidence.BatchID != "case-batch" ||
		chain.Evidence.ContentSHA256 != events[0].ContentSHA256 ||
		chain.Evidence.SchemaVersion != events[0].SchemaVersion ||
		!chain.Batch.Available ||
		chain.Batch.ID != "case-batch" ||
		chain.Batch.Status != "completed" ||
		chain.Batch.PayloadSHA256 == "" ||
		chain.Account.ID != 7 ||
		chain.Account.DataState != "unknown" ||
		!chain.Conversation.Available ||
		!chain.Message.Available ||
		chain.Rule.Version != rule.Version ||
		chain.Rule.Name != rule.Name ||
		chain.Delivery.State != "delivered" ||
		chain.Delivery.Attempts != 1 {
		t.Fatalf("complete source chain = %+v", chain)
	}
	if _, err := service.IngestBatch(ctx, IngestBatchInput{
		BatchID:   "case-batch-edit",
		Source:    "test",
		AccountID: 7,
		PeerType:  "chat",
		PeerID:    42,
		PeerTitle: "Operations",
		Complete:  true,
		Messages: []MessageRecord{{
			AccountID: 7,
			PeerType:  "chat",
			PeerID:    42,
			PeerTitle: "Operations",
			MessageID: 101,
			Sender:    "Alice",
			Text:      "urgent login code updated",
			SentAt:    now.Add(time.Minute),
		}},
	}); err != nil {
		t.Fatalf("IngestBatch(edit) error = %v", err)
	}
	detail, err = service.GetCase(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetCase(after edit) error = %v", err)
	}
	chain = detail.SourceChains[0]
	if chain.Evidence.EventID != events[0].EventID ||
		chain.Evidence.ContentSHA256 != events[0].ContentSHA256 ||
		chain.Evidence.LaterEventID == "" ||
		chain.Evidence.LaterVersion != 2 {
		t.Fatalf("historical evidence anchor = %+v", chain.Evidence)
	}
	removed, err := service.RemoveCaseReference(
		ctx,
		created.ID,
		referenceResult.Reference.ID,
		"operator",
	)
	if err != nil {
		t.Fatalf("RemoveCaseReference() error = %v", err)
	}
	if removed.Reference == nil || removed.Reference.RemovedAt == nil ||
		removed.Reference.Available || removed.Reference.DataState != "missing" {
		t.Fatalf("removed reference = %+v", removed.Reference)
	}
	detail, err = service.GetCase(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetCase(after removal) error = %v", err)
	}
	if len(detail.References) != 0 || detail.Case.ReferenceCount != 0 {
		t.Fatalf("case after removal = %+v", detail)
	}
	var eventCount int
	if err := service.db.QueryRowContext(ctx, `
SELECT COUNT(1) FROM case_events
WHERE case_id = ? AND action IN ('reference_added', 'reference_removed')`,
		created.ID,
	).Scan(&eventCount); err != nil {
		t.Fatalf("count reference events: %v", err)
	}
	if eventCount != 2 {
		t.Fatalf("reference event count = %d, want 2", eventCount)
	}
}

func TestCaseReferencesTrackDestroyedEvidenceAsStale(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	batch, err := service.IngestBatch(ctx, IngestBatchInput{
		BatchID:         "stale-batch",
		Source:          "test",
		AccountID:       8,
		PeerType:        "user",
		PeerID:          91,
		PeerTitle:       "Contact",
		CheckpointAfter: 5,
		Complete:        true,
		Messages: []MessageRecord{{
			AccountID: 8,
			PeerType:  "user",
			PeerID:    91,
			PeerTitle: "Contact",
			MessageID: 5,
			Sender:    "Self",
			Text:      "evidence",
			SentAt:    now,
		}},
	})
	if err != nil {
		t.Fatalf("IngestBatch() error = %v", err)
	}
	if batch.Events != 1 {
		t.Fatalf("IngestBatch() events = %d", batch.Events)
	}
	events, err := service.ListEvidenceEvents(ctx, 8, "user", 91, 5, 10)
	if err != nil || len(events) != 1 {
		t.Fatalf("ListEvidenceEvents() = %+v, %v", events, err)
	}
	created, err := service.CreateCase(ctx, CaseCreateInput{
		Title: "Stale evidence",
		Actor: "operator",
	})
	if err != nil {
		t.Fatalf("CreateCase() error = %v", err)
	}
	added, err := service.AddCaseReference(ctx, created.ID, CaseReferenceInput{
		Kind:            CaseReferenceEvidence,
		EvidenceEventID: events[0].EventID,
		Actor:           "operator",
	})
	if err != nil {
		t.Fatalf("AddCaseReference() error = %v", err)
	}
	if _, err := service.db.ExecContext(ctx, `
INSERT INTO retention_destructions (
	account_id, peer_type, peer_id, message_id, content_hash,
	evidence_event_count, retention_days, destroyed_by, reason, destroyed_at
) VALUES (8, 'user', 91, 5, ?, 1, 30, 'operator', 'test', ?)`,
		events[0].ContentSHA256,
		now.Format(time.RFC3339Nano),
	); err != nil {
		t.Fatalf("record evidence destruction: %v", err)
	}
	if _, err := service.db.ExecContext(ctx, `
DELETE FROM evidence_events WHERE event_id = ?`, events[0].EventID,
	); err != nil {
		t.Fatalf("delete retained evidence: %v", err)
	}
	detail, err := service.GetCase(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetCase() error = %v", err)
	}
	if len(detail.References) != 1 ||
		detail.References[0].ID != added.Reference.ID ||
		detail.References[0].Available ||
		detail.References[0].DataState != "stale" {
		t.Fatalf("stale reference = %+v", detail.References)
	}
	if len(detail.SourceChains) != 1 ||
		detail.SourceChains[0].DataState != "stale" ||
		detail.SourceChains[0].Evidence.Available ||
		detail.SourceChains[0].Evidence.ContentSHA256 != "" ||
		detail.SourceChains[0].Evidence.EventID != events[0].EventID ||
		detail.SourceChains[0].Evidence.BatchID != "stale-batch" ||
		!detail.SourceChains[0].Batch.Available ||
		!strings.Contains(detail.SourceChains[0].Reason, "留存清理") {
		t.Fatalf("stale source chain = %+v", detail.SourceChains)
	}
}

func TestCaseSourceOptionsLimitSafeMetadataAndWindow(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 24, 15, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	if _, err := service.CreateRule(
		ctx,
		"Source options",
		11,
		"user",
		99,
		"Contact",
		[]string{"login"},
	); err != nil {
		t.Fatalf("CreateRule() error = %v", err)
	}
	batch, err := service.IngestBatch(ctx, IngestBatchInput{
		BatchID:         "source-options-batch",
		Source:          "test",
		AccountID:       11,
		PeerType:        "user",
		PeerID:          99,
		PeerTitle:       "Contact",
		CheckpointAfter: 33,
		Complete:        true,
		Messages: []MessageRecord{{
			AccountID: 11,
			PeerType:  "user",
			PeerID:    99,
			PeerTitle: "Contact",
			MessageID: 33,
			Sender:    "Contact",
			Text:      "private login code",
			Media: MediaRecord{
				Type:          "document",
				FileReference: "secret-file-reference",
				AccessHash:    123456,
			},
			SentAt: now,
		}},
	})
	if err != nil || len(batch.Alerts) != 1 {
		t.Fatalf("IngestBatch() = %+v, %v", batch, err)
	}
	events, err := service.ListEvidenceEvents(ctx, 11, "user", 99, 33, 10)
	if err != nil || len(events) != 1 {
		t.Fatalf("ListEvidenceEvents() = %+v, %v", events, err)
	}

	for _, test := range []struct {
		kind      string
		id        string
		messageID int
	}{
		{CaseReferenceEvidence, events[0].EventID, 33},
		{CaseReferenceBatch, "source-options-batch", 0},
		{CaseReferenceAlert, "1", 33},
	} {
		t.Run(test.kind, func(t *testing.T) {
			items, err := service.ListCaseSourceOptions(ctx, CaseSourceOptionQuery{
				Kind:  test.kind,
				Query: test.id,
				Limit: 1000,
			})
			if err != nil {
				t.Fatalf("ListCaseSourceOptions() error = %v", err)
			}
			if len(items) != 1 || items[0].ID != test.id ||
				items[0].Kind != test.kind ||
				items[0].AccountID != 11 ||
				items[0].PeerType != "user" ||
				items[0].PeerID != 99 ||
				items[0].MessageID != test.messageID {
				t.Fatalf("source options = %+v", items)
			}
		})
	}

	titleItems, err := service.ListCaseSourceOptions(ctx, CaseSourceOptionQuery{
		Kind:  CaseReferenceEvidence,
		Query: "Contact",
	})
	if err != nil || len(titleItems) != 1 || titleItems[0].PeerTitle != "Contact" {
		t.Fatalf("title source options = %+v, %v", titleItems, err)
	}

	encoded, err := json.Marshal(titleItems)
	if err != nil {
		t.Fatalf("marshal source options: %v", err)
	}
	for _, sensitive := range []string{
		"private login code",
		"secret-file-reference",
		"access_hash",
		"file_reference",
		"raw_json",
		"media_json",
	} {
		if strings.Contains(string(encoded), sensitive) {
			t.Fatalf("source options leaked %q: %s", sensitive, encoded)
		}
	}

	for _, invalid := range []CaseSourceOptionQuery{
		{Kind: "message"},
		{Kind: CaseReferenceEvidence, Query: strings.Repeat("a", 121)},
		{
			Kind: CaseReferenceEvidence,
			From: now.Add(-91 * 24 * time.Hour),
			To:   now,
		},
		{
			Kind: CaseReferenceEvidence,
			From: now,
			To:   now.Add(-time.Hour),
		},
	} {
		if _, err := service.ListCaseSourceOptions(ctx, invalid); !errors.Is(err, ErrCaseInvalid) {
			t.Errorf("ListCaseSourceOptions(%+v) error = %v, want ErrCaseInvalid", invalid, err)
		}
	}
}

func TestCaseSourceChainsAggregateAlertWithoutDelivery(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 24, 13, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	rule, err := service.CreateRule(ctx, "Alert chain", 9, "user", 77, "Contact", []string{"login"})
	if err != nil {
		t.Fatalf("CreateRule() error = %v", err)
	}
	batch, err := service.IngestBatch(ctx, IngestBatchInput{
		BatchID:   "alert-chain-batch",
		Source:    "test",
		AccountID: 9,
		PeerType:  "user",
		PeerID:    77,
		PeerTitle: "Contact",
		Complete:  true,
		Messages: []MessageRecord{{
			AccountID: 9,
			PeerType:  "user",
			PeerID:    77,
			PeerTitle: "Contact",
			MessageID: 12,
			Sender:    "Contact",
			Text:      "login code",
			SentAt:    now,
		}},
	})
	if err != nil || len(batch.Alerts) != 1 {
		t.Fatalf("IngestBatch() = %+v, %v", batch, err)
	}
	if _, err := service.db.ExecContext(ctx, `
DELETE FROM notification_deliveries WHERE alert_id = ?`, batch.Alerts[0].ID); err != nil {
		t.Fatalf("remove delivery: %v", err)
	}
	created, err := service.CreateCase(ctx, CaseCreateInput{Title: "Alert chain", Actor: "operator"})
	if err != nil {
		t.Fatalf("CreateCase() error = %v", err)
	}
	if _, err := service.AddCaseReference(ctx, created.ID, CaseReferenceInput{
		Kind:    CaseReferenceAlert,
		AlertID: batch.Alerts[0].ID,
		Actor:   "operator",
	}); err != nil {
		t.Fatalf("AddCaseReference(alert) error = %v", err)
	}
	detail, err := service.GetCase(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetCase() error = %v", err)
	}
	if len(detail.SourceChains) != 1 {
		t.Fatalf("source chains = %+v", detail.SourceChains)
	}
	chain := detail.SourceChains[0]
	if chain.Kind != CaseReferenceAlert ||
		chain.AlertID != batch.Alerts[0].ID ||
		chain.Rule.ID != rule.ID ||
		chain.Rule.Version != batch.Alerts[0].RuleVersion ||
		chain.Rule.Name != rule.Name ||
		chain.Delivery.Available ||
		chain.Delivery.DataState != "missing" ||
		chain.Delivery.State != "" ||
		chain.Batch.ID != "alert-chain-batch" ||
		!chain.Batch.Available {
		t.Fatalf("alert source chain = %+v", chain)
	}
}

func TestCaseSourceChainsResolveMixedExistingReferences(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 24, 14, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	if _, err := service.CreateRule(ctx, "Mixed chain", 10, "user", 88, "Contact", []string{"login"}); err != nil {
		t.Fatalf("CreateRule() error = %v", err)
	}
	batch, err := service.IngestBatch(ctx, IngestBatchInput{
		BatchID:   "mixed-source-batch",
		Source:    "test",
		AccountID: 10,
		PeerType:  "user",
		PeerID:    88,
		PeerTitle: "Contact",
		Complete:  true,
		Messages: []MessageRecord{{
			AccountID: 10,
			PeerType:  "user",
			PeerID:    88,
			PeerTitle: "Contact",
			MessageID: 21,
			Sender:    "Contact",
			Text:      "login code 654321",
			SentAt:    now,
		}},
	})
	if err != nil || len(batch.Alerts) != 1 {
		t.Fatalf("IngestBatch() = %+v, %v", batch, err)
	}
	events, err := service.ListEvidenceEvents(ctx, 10, "user", 88, 21, 10)
	if err != nil || len(events) != 1 {
		t.Fatalf("ListEvidenceEvents() = %+v, %v", events, err)
	}
	created, err := service.CreateCase(ctx, CaseCreateInput{Title: "Mixed chain", Actor: "operator"})
	if err != nil {
		t.Fatalf("CreateCase() error = %v", err)
	}
	for _, input := range []CaseReferenceInput{
		{
			Kind:            CaseReferenceEvidence,
			EvidenceEventID: events[0].EventID,
			Label:           "Evidence",
			Actor:           "operator",
		},
		{
			Kind:    CaseReferenceBatch,
			BatchID: "mixed-source-batch",
			Label:   "Batch",
			Actor:   "operator",
		},
		{
			Kind:    CaseReferenceAlert,
			AlertID: batch.Alerts[0].ID,
			Label:   "Alert",
			Actor:   "operator",
		},
	} {
		if _, err := service.AddCaseReference(ctx, created.ID, input); err != nil {
			t.Fatalf("AddCaseReference(%s) error = %v", input.Kind, err)
		}
	}
	detail, err := service.GetCase(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetCase() error = %v", err)
	}
	if len(detail.SourceChains) != 3 {
		t.Fatalf("source chains = %+v", detail.SourceChains)
	}
	chains := make(map[string]CaseSourceChain, len(detail.SourceChains))
	for _, chain := range detail.SourceChains {
		if chain.DataState != "available" {
			t.Fatalf("source chain %s state = %+v", chain.Kind, chain)
		}
		chains[chain.Kind] = chain
	}
	if chain := chains[CaseReferenceEvidence]; chain.Evidence.EventID != events[0].EventID ||
		chain.Batch.ID != "mixed-source-batch" ||
		chain.Rule.ID == 0 ||
		chain.Delivery.State != "delivered" {
		t.Fatalf("evidence chain = %+v", chain)
	}
	if chain := chains[CaseReferenceBatch]; chain.Batch.ID != "mixed-source-batch" ||
		!chain.Batch.Available {
		t.Fatalf("batch chain = %+v", chain)
	}
	if chain := chains[CaseReferenceAlert]; chain.Rule.ID == 0 ||
		chain.Delivery.State != "delivered" ||
		chain.Batch.ID != "mixed-source-batch" {
		t.Fatalf("alert chain = %+v", chain)
	}
}

func TestCaseRejectsInvalidAndDuplicateReferences(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	created, err := service.CreateCase(ctx, CaseCreateInput{
		Title: "Validation",
		Actor: "operator",
	})
	if err != nil {
		t.Fatalf("CreateCase() error = %v", err)
	}
	for _, input := range []CaseReferenceInput{
		{Kind: "message", Actor: "operator"},
		{Kind: CaseReferenceEvidence, Actor: "operator"},
		{Kind: CaseReferenceBatch, Actor: "operator"},
		{Kind: CaseReferenceAlert, Actor: "operator"},
	} {
		if _, err := service.AddCaseReference(ctx, created.ID, input); !errors.Is(err, ErrCaseInvalid) {
			t.Errorf("AddCaseReference(%+v) error = %v, want ErrCaseInvalid", input, err)
		}
	}
	if _, err := service.AddCaseReference(ctx, created.ID, CaseReferenceInput{
		Kind:    CaseReferenceBatch,
		BatchID: "missing-batch",
		Actor:   "operator",
	}); !errors.Is(err, ErrCaseInvalid) ||
		!strings.Contains(err.Error(), "collection batch does not exist") {
		t.Fatalf("missing batch error = %v", err)
	}
}

func TestCaseEventsRemainAppendOnly(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	created, err := service.CreateCase(ctx, CaseCreateInput{
		Title: "Append-only",
		Actor: "operator",
	})
	if err != nil {
		t.Fatalf("CreateCase() error = %v", err)
	}
	for _, query := range []string{
		`UPDATE case_events SET note = 'rewritten' WHERE case_id = ?`,
		`DELETE FROM case_events WHERE case_id = ?`,
	} {
		if _, err := service.db.ExecContext(ctx, query, created.ID); err == nil ||
			!strings.Contains(strings.ToLower(err.Error()), "append-only") {
			t.Errorf("mutation %q error = %v, want append-only rejection", query, err)
		}
	}
}

func TestCaseQueriesReturnNotFoundForMissingRecords(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	if _, err := service.GetCase(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetCase(missing) error = %v", err)
	}
	if _, err := service.RemoveCaseReference(
		ctx,
		999,
		1,
		"operator",
	); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RemoveCaseReference(missing case) error = %v", err)
	}
	if _, err := service.GetCase(ctx, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetCase(zero) error = %v", err)
	}
}

func ptrString(value string) *string {
	return &value
}
