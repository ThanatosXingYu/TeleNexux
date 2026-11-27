package operations

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// CaseSnapshotInput names a source. All recorded results come from the server.
type CaseSnapshotInput struct {
	Kind            string `json:"kind"`
	Days            int    `json:"days"`
	GroupID         string `json:"group_id"`
	GroupType       string `json:"group_type"`
	MatcherVersion  int    `json:"matcher_version"`
	ExpectedVersion int    `json:"expected_version"`
}

type CaseAnalysisSnapshot struct {
	Kind        string              `json:"kind"`
	Since       time.Time           `json:"since"`
	Until       time.Time           `json:"until"`
	GeneratedAt time.Time           `json:"generated_at"`
	Report      *CaseReportSnapshot `json:"report,omitempty"`
	Clue        *CaseClueSnapshot   `json:"clue,omitempty"`
}

type CaseReportSnapshot struct {
	Total         int              `json:"total"`
	PreviousTotal int              `json:"previous_total"`
	Collection    ReportCollection `json:"collection"`
}

type CaseClueSnapshot struct {
	GroupID        string               `json:"group_id"`
	Type           string               `json:"type"`
	MatcherVersion int                  `json:"matcher_version"`
	Confidence     float64              `json:"confidence"`
	Reason         string               `json:"reason"`
	AccountCount   int                  `json:"account_count"`
	SourceCount    int                  `json:"source_count"`
	Truncated      bool                 `json:"truncated"`
	Sources        []CaseSnapshotSource `json:"sources"`
}

type CaseSnapshotSource struct {
	AccountID int64  `json:"account_id"`
	PeerType  string `json:"peer_type"`
	PeerID    int64  `json:"peer_id"`
	MessageID int    `json:"message_id"`
	EventID   string `json:"evidence_event_id"`
	Hash      string `json:"content_sha256"`
}

func (s *Service) InspectCaseSource(ctx context.Context, input CaseReferenceInput) (CaseSourceChain, error) {
	input, err := normalizeCaseReferenceInput(input)
	if err != nil {
		return CaseSourceChain{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return CaseSourceChain{}, fmt.Errorf("begin source lookup: %w", err)
	}
	reference, err := resolveCaseReference(ctx, tx, input)
	if err != nil {
		_ = tx.Rollback()
		return CaseSourceChain{}, err
	}
	if err := tx.Commit(); err != nil {
		return CaseSourceChain{}, fmt.Errorf("finish source lookup: %w", err)
	}
	chains, err := s.listCaseSourceChains(ctx, []CaseReference{reference})
	if err != nil {
		return CaseSourceChain{}, err
	}
	return chains[0], nil
}

func (s *Service) captureCaseAnalysis(ctx context.Context, input CaseSnapshotInput) (CaseAnalysisSnapshot, error) {
	if input.Days < 1 || input.Days > 90 || input.ExpectedVersion < 1 {
		return CaseAnalysisSnapshot{}, errCaseReferenceInput
	}
	switch input.Kind {
	case "report":
		if input.GroupID != "" || input.GroupType != "" || input.MatcherVersion != 0 {
			return CaseAnalysisSnapshot{}, errCaseReferenceInput
		}
		report, err := s.BuildReport(ctx, input.Days)
		if err != nil {
			return CaseAnalysisSnapshot{}, err
		}
		return CaseAnalysisSnapshot{
			Kind: input.Kind, Since: report.Collection.CurrentPeriodStart, Until: report.Collection.CurrentPeriodEnd,
			GeneratedAt: report.GeneratedAt, Report: &CaseReportSnapshot{
				Total: report.Total, PreviousTotal: report.PreviousTotal, Collection: report.Collection,
			},
		}, nil
	case "correlation":
		if len(input.GroupID) != 24 || input.MatcherVersion != CorrelationMatcherVersion {
			return CaseAnalysisSnapshot{}, errCaseReferenceInput
		}
		if _, err := hex.DecodeString(input.GroupID); err != nil {
			return CaseAnalysisSnapshot{}, errCaseReferenceInput
		}
		switch input.GroupType {
		case CorrelationContent, CorrelationLink, CorrelationDomain, CorrelationSender, CorrelationCrypto:
		default:
			return CaseAnalysisSnapshot{}, errCaseReferenceInput
		}
		analysis, err := s.analyzeCorrelations(ctx, CorrelationQuery{Days: input.Days, Types: []string{input.GroupType}, Limit: 100}, false)
		if err != nil {
			return CaseAnalysisSnapshot{}, err
		}
		for _, group := range analysis.Groups {
			if group.ID != input.GroupID {
				continue
			}
			clue := &CaseClueSnapshot{
				GroupID: group.ID, Type: group.Type, MatcherVersion: group.MatcherVersion, Confidence: group.Confidence,
				Reason: group.ConfidenceReason, AccountCount: group.AccountCount, SourceCount: group.SourceCount,
				Truncated: analysis.Truncated || group.SourcesTruncated,
			}
			for _, source := range group.Sources {
				clue.Sources = append(clue.Sources, CaseSnapshotSource{
					AccountID: source.AccountID, PeerType: source.PeerType, PeerID: source.PeerID,
					MessageID: source.MessageID, EventID: source.EvidenceID, Hash: source.ContentSHA256,
				})
			}
			return CaseAnalysisSnapshot{Kind: input.Kind, Since: analysis.Since, Until: analysis.AnalyzedAt, GeneratedAt: analysis.AnalyzedAt, Clue: clue}, nil
		}
		return CaseAnalysisSnapshot{}, ErrCaseReferenceNotFound
	default:
		return CaseAnalysisSnapshot{}, errCaseReferenceInput
	}
}

func (s *Service) AddCaseSnapshot(ctx context.Context, id int64, input CaseSnapshotInput, actor string) (int64, error) {
	actor = normalizeActor(actor)
	if actor == "" || id <= 0 {
		return 0, errCaseReferenceInput
	}
	snapshot, err := s.captureCaseAnalysis(ctx, input)
	if err != nil {
		return 0, err
	}
	payload, err := json.Marshal(struct {
		Snapshot CaseAnalysisSnapshot `json:"snapshot"`
	}{snapshot})
	if err != nil {
		return 0, fmt.Errorf("encode case snapshot: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin case snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	now := s.now().UTC().Format(time.RFC3339Nano)
	var version int
	var status string
	err = tx.QueryRowContext(ctx, "SELECT version, status FROM cases WHERE id = ?", id).Scan(&version, &status)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 0, ErrNotFound
	case err != nil:
		return 0, fmt.Errorf("read case for snapshot: %w", err)
	case status == CaseStatusArchived:
		return 0, fmt.Errorf("%w: 已归档案件不能追加快照", ErrCaseInvalid)
	case version != input.ExpectedVersion:
		return 0, ErrCaseConflict
	}
	if _, err := tx.ExecContext(ctx, "UPDATE cases SET version = version + 1, updated_at = ? WHERE id = ?", now, id); err != nil {
		return 0, fmt.Errorf("touch case for snapshot: %w", err)
	}
	result, err := tx.ExecContext(ctx, `
INSERT INTO case_events(case_id, action, actor, next_state, created_at)
VALUES (?, 'reference_added', ?, ?, ?)`, id, actor, string(payload), now)
	if err != nil {
		return 0, fmt.Errorf("append case snapshot: %w", err)
	}
	sequence, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("read case snapshot sequence: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit case snapshot: %w", err)
	}
	return sequence, nil
}
