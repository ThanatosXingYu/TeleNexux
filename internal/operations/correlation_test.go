package operations

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestAnalyzeCorrelationsRequiresMultipleAccountsAndExcludesDeletedMessages(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	ingestCorrelationMessage := func(
		accountID int64,
		messageID int,
		text string,
	) {
		t.Helper()
		if _, err := service.IngestBatch(ctx, IngestBatchInput{
			BatchID:   fmt.Sprintf("correlation-%d-%d", accountID, messageID),
			Source:    "test",
			AccountID: accountID,
			PeerType:  "chat",
			PeerID:    int64(100 + accountID),
			PeerTitle: "Operations",
			Messages: []MessageRecord{{
				AccountID: accountID,
				PeerType:  "chat",
				PeerID:    int64(100 + accountID),
				PeerTitle: "Operations",
				MessageID: messageID,
				Sender:    " Alice Smith ",
				Text:      text,
				SentAt:    now.Add(-time.Duration(messageID) * time.Minute),
			}},
		}); err != nil {
			t.Fatalf("IngestBatch(account %d) error = %v", accountID, err)
		}
	}
	sharedText := "跨账号重复的项目更新 https://Example.com/report?utm_source=test&id=7"
	ingestCorrelationMessage(1, 101, sharedText)
	ingestCorrelationMessage(2, 201, sharedText)
	ingestCorrelationMessage(3, 301, sharedText)
	ingestCorrelationMessage(1, 102, sharedText)

	analysis, err := service.AnalyzeCorrelations(ctx, CorrelationQuery{Days: 30, Limit: 20})
	if err != nil {
		t.Fatalf("AnalyzeCorrelations() error = %v", err)
	}
	if analysis.MessageCount != 4 || analysis.TotalGroups != 4 ||
		analysis.GoverningNote == "" || analysis.Truncated {
		t.Fatalf("correlation analysis = %+v", analysis)
	}
	accountCounts := make(map[string]int)
	for _, group := range analysis.Groups {
		accountCounts[group.Type] = group.AccountCount
		if len(group.Sources) == 0 || group.Sources[0].EvidenceID == "" ||
			group.Sources[0].ContentSHA256 == "" {
			t.Fatalf("correlation group lacks evidence source: %+v", group)
		}
		if group.Type == CorrelationLink &&
			!strings.Contains(group.Match, "id=7") ||
			group.Type == CorrelationLink && strings.Contains(group.Match, "utm_") {
			t.Fatalf("normalized link = %q", group.Match)
		}
	}
	for _, kind := range []string{CorrelationLink, CorrelationDomain, CorrelationSender, CorrelationContent} {
		if accountCounts[kind] != 3 {
			t.Fatalf("correlation %s account count = %d, groups = %+v",
				kind, accountCounts[kind], analysis.Groups)
		}
	}

	if _, err := service.RecordDeletion(ctx, 3, "chat", 103, []int{301}, "tester"); err != nil {
		t.Fatalf("RecordDeletion() error = %v", err)
	}
	filtered, err := service.AnalyzeCorrelations(ctx, CorrelationQuery{
		Days:  30,
		Types: []string{CorrelationLink},
		Limit: 20,
	})
	if err != nil {
		t.Fatalf("AnalyzeCorrelations(link) error = %v", err)
	}
	if len(filtered.Groups) != 1 ||
		filtered.Groups[0].Type != CorrelationLink ||
		filtered.Groups[0].AccountCount != 2 ||
		filtered.Groups[0].SourceCount != 3 {
		t.Fatalf("filtered correlation analysis = %+v", filtered)
	}
}

func TestAnalyzeCorrelationsRejectsUnknownType(t *testing.T) {
	service := newTestService(t)
	if _, err := service.AnalyzeCorrelations(context.Background(), CorrelationQuery{
		Types: []string{"identity"},
	}); err == nil {
		t.Fatal("AnalyzeCorrelations() accepted unknown type")
	}
}

func TestAnalyzeCorrelationsIdentifiesSharedCryptoAddresses(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	const address = "0x52908400098527886E0F7030069857D2E4169EE7"
	for _, accountID := range []int64{1, 2} {
		if _, err := service.IngestBatch(ctx, IngestBatchInput{
			BatchID:   fmt.Sprintf("crypto-%d", accountID),
			Source:    "test",
			AccountID: accountID,
			PeerType:  "chat",
			PeerID:    200 + accountID,
			PeerTitle: "Settlement",
			Messages: []MessageRecord{{
				AccountID: accountID,
				PeerType:  "chat",
				PeerID:    200 + accountID,
				PeerTitle: "Settlement",
				MessageID: 501,
				Sender:    "Bob",
				Text:      "please verify " + strings.ToLower(address),
				SentAt:    now.Add(-time.Minute),
			}},
		}); err != nil {
			t.Fatalf("IngestBatch(account %d) error = %v", accountID, err)
		}
	}
	analysis, err := service.AnalyzeCorrelations(ctx, CorrelationQuery{
		Days:  30,
		Types: []string{CorrelationCrypto},
		Limit: 20,
	})
	if err != nil {
		t.Fatalf("AnalyzeCorrelations() error = %v", err)
	}
	if len(analysis.Groups) != 1 {
		t.Fatalf("crypto groups = %+v", analysis.Groups)
	}
	group := analysis.Groups[0]
	if group.Type != CorrelationCrypto || group.AccountCount != 2 ||
		group.Network != CryptoNetworkEthereum || group.NetworkLabel == "" ||
		!strings.HasPrefix(group.ExplorerURL, "https://etherscan.io/address/0x") ||
		!strings.HasSuffix(group.ExplorerURL, strings.ToLower(address[2:])) ||
		!strings.Contains(group.ConfidenceReason, "不代表地址归属") {
		t.Fatalf("crypto group = %+v", group)
	}
}

func TestRecordCorrelationDispositionKeepsVersionedHistory(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	const link = "https://example.com/case?id=42"
	for _, accountID := range []int64{1, 2} {
		if _, err := service.IngestBatch(ctx, IngestBatchInput{
			BatchID:   fmt.Sprintf("disposition-%d", accountID),
			Source:    "test",
			AccountID: accountID,
			PeerType:  "chat",
			PeerID:    300 + accountID,
			PeerTitle: "Operations",
			Messages: []MessageRecord{{
				AccountID: accountID,
				PeerType:  "chat",
				PeerID:    300 + accountID,
				PeerTitle: "Operations",
				MessageID: 601,
				Sender:    "Alice",
				Text:      link,
				SentAt:    now.Add(-time.Minute),
			}},
		}); err != nil {
			t.Fatalf("IngestBatch(account %d) error = %v", accountID, err)
		}
	}
	analysis, err := service.AnalyzeCorrelations(ctx, CorrelationQuery{
		Days:  30,
		Types: []string{CorrelationLink},
		Limit: 10,
	})
	if err != nil || len(analysis.Groups) != 1 {
		t.Fatalf("AnalyzeCorrelations() = %+v, error = %v", analysis, err)
	}
	group := analysis.Groups[0]
	input := CorrelationDispositionInput{
		GroupID:         group.ID,
		Type:            group.Type,
		Days:            30,
		ExpectedVersion: 0,
		MatcherVersion:  CorrelationMatcherVersion,
		Status:          CorrelationReviewed,
		Note:            "  核查原始消息  ",
	}
	first, err := service.RecordCorrelationDisposition(ctx, input, "analyst")
	if err != nil {
		t.Fatalf("RecordCorrelationDisposition(first) error = %v", err)
	}
	if first.Version != 1 || first.Status != CorrelationReviewed ||
		first.Note != "核查原始消息" || first.MatcherVersion != CorrelationMatcherVersion {
		t.Fatalf("first disposition = %+v", first)
	}
	input.ExpectedVersion = 1
	input.Status = CorrelationRecheck
	second, err := service.RecordCorrelationDisposition(ctx, input, "analyst")
	if err != nil {
		t.Fatalf("RecordCorrelationDisposition(second) error = %v", err)
	}
	if second.Version != 2 || second.Status != CorrelationRecheck {
		t.Fatalf("second disposition = %+v", second)
	}
	if _, err := service.RecordCorrelationDisposition(ctx, input, "analyst"); !errors.Is(
		err,
		ErrCorrelationVersionConflict,
	) {
		t.Fatalf("stale RecordCorrelationDisposition() error = %v", err)
	}
	refreshed, err := service.AnalyzeCorrelations(ctx, CorrelationQuery{
		Days:  30,
		Types: []string{CorrelationLink},
		Limit: 10,
	})
	if err != nil || len(refreshed.Groups) != 1 || refreshed.Groups[0].Disposition == nil ||
		refreshed.Groups[0].Disposition.Version != 2 {
		t.Fatalf("refreshed analysis = %+v, error = %v", refreshed, err)
	}
	if _, err := service.db.ExecContext(ctx, `
UPDATE correlation_dispositions SET note = 'rewritten' WHERE group_id = ?`,
		group.ID,
	); err == nil {
		t.Fatal("correlation disposition update succeeded")
	}
	if _, err := service.db.ExecContext(ctx, `
DELETE FROM correlation_dispositions WHERE group_id = ?`,
		group.ID,
	); err == nil {
		t.Fatal("correlation disposition delete succeeded")
	}
}

func TestRecordCorrelationDispositionRejectsInvalidInput(t *testing.T) {
	service := newTestService(t)
	base := CorrelationDispositionInput{
		GroupID:        "missing",
		Type:           CorrelationLink,
		Days:           30,
		MatcherVersion: CorrelationMatcherVersion,
		Status:         CorrelationReviewed,
	}
	tests := []struct {
		name  string
		input CorrelationDispositionInput
	}{
		{name: "missing type", input: CorrelationDispositionInput{
			GroupID: base.GroupID, Days: base.Days,
			MatcherVersion: base.MatcherVersion, Status: base.Status,
		}},
		{name: "stale matcher", input: CorrelationDispositionInput{
			GroupID: base.GroupID, Type: base.Type, Days: base.Days,
			MatcherVersion: 0, Status: base.Status,
		}},
		{name: "unknown status", input: CorrelationDispositionInput{
			GroupID: base.GroupID, Type: base.Type, Days: base.Days,
			MatcherVersion: base.MatcherVersion, Status: "closed",
		}},
		{name: "invalid days", input: CorrelationDispositionInput{
			GroupID: base.GroupID, Type: base.Type, Days: 91,
			MatcherVersion: base.MatcherVersion, Status: base.Status,
		}},
		{name: "blank group", input: CorrelationDispositionInput{
			GroupID: "   ", Type: base.Type, Days: base.Days,
			MatcherVersion: base.MatcherVersion, Status: base.Status,
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := service.RecordCorrelationDisposition(
				context.Background(),
				test.input,
				"analyst",
			); !errors.Is(err, ErrInvalidCorrelationDisposition) {
				t.Fatalf("RecordCorrelationDisposition() error = %v", err)
			}
		})
	}
}

func TestRecordCorrelationDispositionReturnsNotFoundForStaleGroup(t *testing.T) {
	service := newTestService(t)
	_, err := service.RecordCorrelationDisposition(context.Background(),
		CorrelationDispositionInput{
			GroupID:        strings.Repeat("a", 24),
			Type:           CorrelationLink,
			Days:           30,
			MatcherVersion: CorrelationMatcherVersion,
			Status:         CorrelationReviewed,
		},
		"analyst",
	)
	if !errors.Is(err, ErrCorrelationGroupNotFound) {
		t.Fatalf("RecordCorrelationDisposition() error = %v", err)
	}
}
