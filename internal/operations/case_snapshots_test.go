package operations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestCaseSnapshotsPreserveReportAndClueAtCapture(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	secretText := "synthetic unrelated content at https://example.org/sample"
	for i := 1; i <= correlationSourceLimit+1; i++ {
		accountID := int64(1)
		if i == correlationSourceLimit+1 {
			accountID = 2
		}
		_, err := s.IngestBatch(ctx, IngestBatchInput{
			BatchID: fmt.Sprintf("capture-%d", i), Source: "test", Complete: true,
			AccountID: accountID, PeerType: "chat", PeerID: 9,
			Messages: []MessageRecord{{AccountID: accountID, PeerID: 9, PeerType: "chat",
				MessageID: i, Text: secretText, Sender: "synthetic sender", SentAt: now}},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	c, err := s.CreateCase(ctx, CaseCreateInput{Title: "Snapshot test", Actor: "test"})
	if err != nil {
		t.Fatal(err)
	}
	report := CaseSnapshotInput{Kind: "report", Days: 7, ExpectedVersion: c.Version}
	if _, err := s.AddCaseSnapshot(ctx, c.ID, report, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddCaseSnapshot(ctx, c.ID, report, "test"); !errors.Is(err, ErrCaseConflict) {
		t.Fatalf("replayed save: %v", err)
	}
	query := CorrelationQuery{Days: 7, Types: []string{CorrelationLink}}
	analysis, err := s.AnalyzeCorrelations(ctx, query)
	if err != nil || len(analysis.Groups) != 1 {
		t.Fatalf("group count %d, error %v", len(analysis.Groups), err)
	}
	group := analysis.Groups[0]
	clue := CaseSnapshotInput{Kind: "correlation", Days: 7, ExpectedVersion: c.Version + 1, GroupID: group.ID, GroupType: group.Type, MatcherVersion: group.MatcherVersion}
	if _, err := s.AddCaseSnapshot(ctx, c.ID, clue, "investigator"); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(0, 0, 31)
	clue.ExpectedVersion++
	if _, err := s.AddCaseSnapshot(ctx, c.ID, clue, "test"); !errors.Is(err, ErrCaseReferenceNotFound) {
		t.Fatalf("expired group: %v", err)
	}
	detail, err := s.GetCase(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Events) != 3 || detail.Case.Version != clue.ExpectedVersion {
		t.Fatalf("unexpected version or event count")
	}
	for i, event := range detail.Events[1:] {
		if strings.Contains(string(event.NextState), secretText) || strings.Contains(string(event.NextState), "synthetic sender") {
			t.Fatal("copied sensitive source data into case snapshot")
		}
		var payload struct {
			Snapshot CaseAnalysisSnapshot `json:"snapshot"`
		}
		if err := json.Unmarshal(event.NextState, &payload); err != nil {
			t.Fatal(err)
		}
		p := payload.Snapshot
		if !p.Since.Before(p.Until) || p.GeneratedAt.After(now.AddDate(0, 0, -30)) {
			t.Fatal("lost capture time range")
		}
		switch i {
		case 0:
			if p.Report == nil || p.Report.Total != correlationSourceLimit+1 || p.Report.Collection.State != "normal" || p.Report.Collection.BatchCount != correlationSourceLimit+1 {
				t.Fatalf("invalid saved report: %+v", p.Report)
			}
		case 1:
			if p.Clue == nil || p.Clue.GroupID != group.ID || p.Clue.Confidence <= 0 || p.Clue.Reason == "" || !p.Clue.Truncated || len(p.Clue.Sources) != correlationSourceLimit || event.Actor != "investigator" {
				t.Fatal("invalid or incomplete clue snapshot")
			}
			accounts := make(map[int64]bool)
			for _, source := range p.Clue.Sources {
				accounts[source.AccountID] = true
				chain, err := s.InspectCaseSource(ctx, CaseReferenceInput{Kind: CaseReferenceEvidence, EvidenceEventID: source.EventID, Actor: "viewer"})
				if err != nil || chain.Evidence.ContentSHA256 != source.Hash || chain.Message.ID != source.MessageID || chain.Batch.ID == "" {
					t.Fatalf("source identity mismatch: %v", err)
				}
			}
			if len(accounts) != p.Clue.AccountCount {
				t.Fatal("sampling hid the second account supporting the clue")
			}
		}
	}
	status := CaseStatusArchived
	if _, err := s.UpdateCase(ctx, c.ID, CaseUpdateInput{ExpectedVersion: detail.Case.Version, Status: &status, Actor: "test"}); err != nil {
		t.Fatal(err)
	}
	report.ExpectedVersion = detail.Case.Version + 1
	if _, err := s.AddCaseSnapshot(ctx, c.ID, report, "test"); !errors.Is(err, ErrCaseInvalid) {
		t.Fatalf("archived case snapshot: %v", err)
	}
}

func TestCaseSnapshotFailureRollsBackCaseVersion(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	c, err := s.CreateCase(ctx, CaseCreateInput{Title: "Rollback test", Actor: "tester"})
	if err != nil {
		t.Fatal(err)
	}
	in := CaseSnapshotInput{Kind: "report", Days: 7, ExpectedVersion: c.Version}
	if _, err := s.db.ExecContext(ctx, `CREATE TRIGGER reject_snapshot BEFORE INSERT ON case_events BEGIN SELECT RAISE(ABORT, 'test storage failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddCaseSnapshot(ctx, c.ID, in, "tester"); err == nil {
		t.Fatal("accepted failed event insert")
	}
	detail, err := s.GetCase(ctx, c.ID)
	if err != nil || detail.Case.Version != c.Version || len(detail.Events) != 1 {
		t.Fatalf("partial write: %v", err)
	}
}

func TestSourceChainUsesAlertFromReferencedBatch(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	rule, err := service.CreateRule(ctx, "Synthetic rule", 1, "chat", 9, "Fixture", []string{"flag"})
	if err != nil {
		t.Fatal(err)
	}
	for i, body := range []string{"initial entry", "new edit with flag"} {
		_, err = service.IngestBatch(ctx, IngestBatchInput{
			BatchID: fmt.Sprintf("revision-%d", i), Source: "test", AccountID: 1, PeerType: "chat", PeerID: 9, Complete: true,
			Messages: []MessageRecord{{AccountID: 1, PeerType: "chat", PeerID: 9, MessageID: 10, Text: body, SentAt: time.Now().UTC()}},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	events, err := service.ListEvidenceEvents(ctx, 1, "chat", 9, 10, 5)
	if err != nil || len(events) != 2 {
		t.Fatalf("expected two revisions: %v", err)
	}
	for _, event := range events {
		chain, err := service.InspectCaseSource(ctx, CaseReferenceInput{Kind: CaseReferenceEvidence, EvidenceEventID: event.EventID, Actor: "reviewer"})
		if err != nil || chain.Batch.ID != event.BatchID || chain.Evidence.EventID != event.EventID {
			t.Fatalf("incorrect revision chain: %v", err)
		}
		if event.BatchID == "revision-0" && chain.Rule.ID != 0 {
			t.Fatal("attached an edit alert to the original evidence")
		}
		if event.BatchID == "revision-1" && chain.AlertID > 0 && chain.Rule.ID != rule.ID {
			t.Fatal("attached unrelated rule to edit")
		}
	}
}
