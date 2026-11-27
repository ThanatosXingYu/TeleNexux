package operations

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	CaseStatusOpen     = "open"
	CaseStatusClosed   = "closed"
	CaseStatusArchived = "archived"

	CaseReferenceEvidence = "evidence"
	CaseReferenceAlert    = "alert"
	CaseReferenceBatch    = "batch"

	caseSourceDefaultWindow = 7 * 24 * time.Hour
	caseSourceMaximumWindow = 90 * 24 * time.Hour
	caseSourceDefaultLimit  = 20
	caseSourceMaximumLimit  = 50
)

var (
	errCaseCreateInput    = fmt.Errorf("%w: title is required and fields must be within limits", ErrCaseInvalid)
	errCaseUpdateInput    = fmt.Errorf("%w: update fields are invalid", ErrCaseInvalid)
	errCaseEventInput     = fmt.Errorf("%w: event action or note is invalid", ErrCaseInvalid)
	errCaseReferenceInput = fmt.Errorf("%w: reference fields are invalid", ErrCaseInvalid)
)

type Case struct {
	ID             int64      `json:"id"`
	Title          string     `json:"title"`
	Status         string     `json:"status"`
	Owner          string     `json:"owner"`
	Summary        string     `json:"summary"`
	Version        int        `json:"version"`
	CreatedBy      string     `json:"created_by"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	ClosedAt       *time.Time `json:"closed_at,omitempty"`
	ReferenceCount int        `json:"reference_count"`
	EventCount     int        `json:"event_count"`
	LastEventAt    *time.Time `json:"last_event_at,omitempty"`
}

type CaseCreateInput struct {
	Title   string
	Owner   string
	Summary string
	Actor   string
}

type CaseUpdateInput struct {
	ExpectedVersion int
	Title           *string
	Status          *string
	Owner           *string
	Summary         *string
	Note            string
	Actor           string
}

type CaseEventInput struct {
	Action string
	Note   string
	Actor  string
}

type CaseReferenceInput struct {
	Kind            string
	EvidenceEventID string
	BatchID         string
	AlertID         int64
	Label           string
	Actor           string
}

type CaseEvent struct {
	Sequence      int64           `json:"sequence"`
	CaseID        int64           `json:"case_id"`
	Action        string          `json:"action"`
	Actor         string          `json:"actor"`
	Note          string          `json:"note,omitempty"`
	PreviousState json.RawMessage `json:"previous_state"`
	NextState     json.RawMessage `json:"next_state"`
	CreatedAt     time.Time       `json:"created_at"`
}

type CaseReference struct {
	ID              int64      `json:"id"`
	CaseID          int64      `json:"case_id"`
	Kind            string     `json:"kind"`
	EvidenceEventID string     `json:"evidence_event_id,omitempty"`
	BatchID         string     `json:"batch_id,omitempty"`
	AlertID         int64      `json:"alert_id,omitempty"`
	AccountID       int64      `json:"account_id,omitempty"`
	PeerType        string     `json:"peer_type,omitempty"`
	PeerID          int64      `json:"peer_id,omitempty"`
	MessageID       int        `json:"message_id,omitempty"`
	Label           string     `json:"label"`
	Available       bool       `json:"available"`
	DataState       string     `json:"data_state"`
	AddedBy         string     `json:"added_by"`
	AddedAt         time.Time  `json:"added_at"`
	RemovedBy       string     `json:"removed_by,omitempty"`
	RemovedAt       *time.Time `json:"removed_at,omitempty"`
}

type CaseDetail struct {
	Case         Case              `json:"case"`
	Events       []CaseEvent       `json:"events"`
	References   []CaseReference   `json:"references"`
	SourceChains []CaseSourceChain `json:"source_chains"`
}

type CaseSourceChain struct {
	ReferenceID  int64              `json:"reference_id"`
	AlertID      int64              `json:"alert_id,omitempty"`
	Kind         string             `json:"kind"`
	Label        string             `json:"label"`
	DataState    string             `json:"data_state"`
	Account      CaseSourceAccount  `json:"account"`
	Conversation CaseSourcePeer     `json:"conversation"`
	Message      CaseSourceMessage  `json:"message"`
	Evidence     CaseSourceEvidence `json:"evidence"`
	Batch        CaseSourceBatch    `json:"batch"`
	Rule         CaseSourceRule     `json:"rule"`
	Delivery     CaseSourceDelivery `json:"delivery"`
	Reason       string             `json:"reason,omitempty"`
}

type CaseSourceAccount struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"display_name"`
	Username    string `json:"username"`
	PhoneNumber string `json:"phone_number"`
	Available   bool   `json:"available"`
	DataState   string `json:"data_state"`
}

type CaseSourcePeer struct {
	Type      string `json:"type"`
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Available bool   `json:"available"`
	DataState string `json:"data_state"`
}

type CaseSourceMessage struct {
	ID        int    `json:"id"`
	Available bool   `json:"available"`
	DataState string `json:"data_state"`
}

type CaseSourceEvidence struct {
	EventID       string     `json:"event_id"`
	EventType     string     `json:"event_type"`
	Version       int        `json:"version"`
	BatchID       string     `json:"batch_id"`
	ObservedAt    *time.Time `json:"observed_at,omitempty"`
	ContentSHA256 string     `json:"content_sha256"`
	SchemaVersion int        `json:"schema_version"`
	LaterEventID  string     `json:"later_event_id,omitempty"`
	LaterVersion  int        `json:"later_version,omitempty"`
	Available     bool       `json:"available"`
	DataState     string     `json:"data_state"`
}

type CaseSourceBatch struct {
	ID            string     `json:"id"`
	Source        string     `json:"source"`
	Status        string     `json:"status"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	FinishedAt    *time.Time `json:"finished_at,omitempty"`
	PayloadSHA256 string     `json:"payload_sha256"`
	Available     bool       `json:"available"`
	DataState     string     `json:"data_state"`
}

type CaseSourceRule struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Version   int    `json:"version"`
	Available bool   `json:"available"`
	DataState string `json:"data_state"`
}

type CaseSourceDelivery struct {
	ID            int64      `json:"id"`
	State         string     `json:"state"`
	Attempts      int        `json:"attempts"`
	LastAttemptAt *time.Time `json:"last_attempt_at,omitempty"`
	DeliveredAt   *time.Time `json:"delivered_at,omitempty"`
	NextAttemptAt *time.Time `json:"next_attempt_at,omitempty"`
	Error         string     `json:"error,omitempty"`
	Available     bool       `json:"available"`
	DataState     string     `json:"data_state"`
}

type CaseSourceOptionQuery struct {
	Kind  string
	Query string
	From  time.Time
	To    time.Time
	Limit int
}

type CaseSourceOption struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	AccountID  int64      `json:"account_id"`
	PeerType   string     `json:"peer_type"`
	PeerID     int64      `json:"peer_id"`
	PeerTitle  string     `json:"peer_title"`
	MessageID  int        `json:"message_id,omitempty"`
	BatchID    string     `json:"batch_id,omitempty"`
	Source     string     `json:"source,omitempty"`
	Status     string     `json:"status,omitempty"`
	EventType  string     `json:"event_type,omitempty"`
	Version    int        `json:"version,omitempty"`
	RuleName   string     `json:"rule_name,omitempty"`
	Severity   string     `json:"severity,omitempty"`
	Fetched    int        `json:"fetched_count,omitempty"`
	Events     int        `json:"event_count,omitempty"`
	ObservedAt *time.Time `json:"observed_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	CreatedAt  *time.Time `json:"created_at,omitempty"`
}

type CaseMutation struct {
	Case      Case           `json:"case"`
	Reference *CaseReference `json:"reference,omitempty"`
}

func (s *Service) ListCaseSourceOptions(
	ctx context.Context,
	query CaseSourceOptionQuery,
) ([]CaseSourceOption, error) {
	query.Kind = strings.TrimSpace(query.Kind)
	query.Query = strings.TrimSpace(query.Query)
	if query.Kind != CaseReferenceEvidence &&
		query.Kind != CaseReferenceBatch &&
		query.Kind != CaseReferenceAlert {
		return nil, fmt.Errorf("%w: source kind must be evidence, batch, or alert", ErrCaseInvalid)
	}
	if utf8.RuneCountInString(query.Query) > 120 {
		return nil, fmt.Errorf("%w: source search is too long", ErrCaseInvalid)
	}
	from, to, err := normalizeCaseSourceWindow(query.From, query.To, s.now().UTC())
	if err != nil {
		return nil, err
	}
	limit := normalizeLimit(query.Limit, caseSourceDefaultLimit, caseSourceMaximumLimit)
	pattern := escapeLike(query.Query) + "%"
	titlePattern := "%" + escapeLike(query.Query) + "%"
	switch query.Kind {
	case CaseReferenceEvidence:
		return s.listCaseEvidenceSourceOptions(
			ctx,
			pattern,
			titlePattern,
			from,
			to,
			limit,
		)
	case CaseReferenceBatch:
		return s.listCaseBatchSourceOptions(
			ctx,
			pattern,
			titlePattern,
			from,
			to,
			limit,
		)
	default:
		return s.listCaseAlertSourceOptions(
			ctx,
			pattern,
			titlePattern,
			from,
			to,
			limit,
		)
	}
}

func (s *Service) listCaseEvidenceSourceOptions(
	ctx context.Context,
	pattern string,
	titlePattern string,
	from time.Time,
	to time.Time,
	limit int,
) ([]CaseSourceOption, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT event_id, batch_id, account_id, peer_type, peer_id, peer_title,
	message_id, event_type, version, observed_at
FROM evidence_events
WHERE observed_at >= ? AND observed_at <= ?
	AND (event_id LIKE ? ESCAPE '!' OR peer_title LIKE ? ESCAPE '!')
ORDER BY observed_at DESC, sequence DESC
LIMIT ?`,
		from.Format(time.RFC3339Nano),
		to.Format(time.RFC3339Nano),
		pattern,
		titlePattern,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list case evidence source options: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make([]CaseSourceOption, 0, limit)
	for rows.Next() {
		var (
			item       CaseSourceOption
			observedAt string
		)
		if err := rows.Scan(
			&item.ID,
			&item.BatchID,
			&item.AccountID,
			&item.PeerType,
			&item.PeerID,
			&item.PeerTitle,
			&item.MessageID,
			&item.EventType,
			&item.Version,
			&observedAt,
		); err != nil {
			return nil, fmt.Errorf("scan case evidence source option: %w", err)
		}
		item.Kind = CaseReferenceEvidence
		item.ObservedAt, err = optionalRFC3339(observedAt)
		if err != nil {
			return nil, fmt.Errorf("parse case evidence source time: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate case evidence source options: %w", err)
	}
	return items, nil
}

func (s *Service) listCaseBatchSourceOptions(
	ctx context.Context,
	pattern string,
	titlePattern string,
	from time.Time,
	to time.Time,
	limit int,
) ([]CaseSourceOption, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT b.batch_id, b.source, b.account_id, b.peer_type, b.peer_id,
	COALESCE((
		SELECT MAX(e.peer_title)
		FROM evidence_events e
		WHERE e.batch_id = b.batch_id
	), ''),
	b.status, b.fetched_count, b.event_count, b.finished_at
FROM ingestion_batches b
WHERE b.finished_at >= ? AND b.finished_at <= ?
	AND (
		b.batch_id LIKE ? ESCAPE '!'
		OR EXISTS (
			SELECT 1
			FROM evidence_events e
			WHERE e.batch_id = b.batch_id AND e.peer_title LIKE ? ESCAPE '!'
		)
	)
ORDER BY b.finished_at DESC, b.batch_id DESC
LIMIT ?`,
		from.Format(time.RFC3339Nano),
		to.Format(time.RFC3339Nano),
		pattern,
		titlePattern,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list case batch source options: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make([]CaseSourceOption, 0, limit)
	for rows.Next() {
		var (
			item       CaseSourceOption
			finishedAt string
		)
		if err := rows.Scan(
			&item.ID,
			&item.Source,
			&item.AccountID,
			&item.PeerType,
			&item.PeerID,
			&item.PeerTitle,
			&item.Status,
			&item.Fetched,
			&item.Events,
			&finishedAt,
		); err != nil {
			return nil, fmt.Errorf("scan case batch source option: %w", err)
		}
		item.Kind = CaseReferenceBatch
		item.BatchID = item.ID
		item.FinishedAt, err = optionalRFC3339(finishedAt)
		if err != nil {
			return nil, fmt.Errorf("parse case batch source time: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate case batch source options: %w", err)
	}
	return items, nil
}

func (s *Service) listCaseAlertSourceOptions(
	ctx context.Context,
	pattern string,
	titlePattern string,
	from time.Time,
	to time.Time,
	limit int,
) ([]CaseSourceOption, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT a.id, a.rule_version, COALESCE(r.name, ''), a.severity, a.state,
	a.account_id, a.peer_type, a.peer_id, a.peer_title, a.message_id, a.created_at
FROM monitor_alerts a
LEFT JOIN monitor_rules r ON r.id = a.rule_id
WHERE a.created_at >= ? AND a.created_at <= ?
	AND (
		CAST(a.id AS TEXT) LIKE ? ESCAPE '!'
		OR a.peer_title LIKE ? ESCAPE '!'
	)
ORDER BY a.created_at DESC, a.id DESC
LIMIT ?`,
		from.Format(time.RFC3339Nano),
		to.Format(time.RFC3339Nano),
		pattern,
		titlePattern,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list case alert source options: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make([]CaseSourceOption, 0, limit)
	for rows.Next() {
		var (
			item      CaseSourceOption
			alertID   int64
			createdAt string
		)
		if err := rows.Scan(
			&alertID,
			&item.Version,
			&item.RuleName,
			&item.Severity,
			&item.Status,
			&item.AccountID,
			&item.PeerType,
			&item.PeerID,
			&item.PeerTitle,
			&item.MessageID,
			&createdAt,
		); err != nil {
			return nil, fmt.Errorf("scan case alert source option: %w", err)
		}
		item.ID = strconv.FormatInt(alertID, 10)
		item.Kind = CaseReferenceAlert
		item.CreatedAt, err = optionalRFC3339(createdAt)
		if err != nil {
			return nil, fmt.Errorf("parse case alert source time: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate case alert source options: %w", err)
	}
	return items, nil
}

func normalizeCaseSourceWindow(
	from time.Time,
	to time.Time,
	now time.Time,
) (time.Time, time.Time, error) {
	now = now.UTC()
	if to.IsZero() {
		to = now
	} else {
		to = to.UTC()
	}
	if from.IsZero() {
		from = to.Add(-caseSourceDefaultWindow)
	} else {
		from = from.UTC()
	}
	if from.After(to) {
		return time.Time{}, time.Time{}, fmt.Errorf(
			"%w: source time window must begin before it ends",
			ErrCaseInvalid,
		)
	}
	if to.Sub(from) > caseSourceMaximumWindow {
		return time.Time{}, time.Time{}, fmt.Errorf(
			"%w: source time window cannot exceed 90 days",
			ErrCaseInvalid,
		)
	}
	return from, to, nil
}

func (s *Service) CreateCase(ctx context.Context, input CaseCreateInput) (Case, error) {
	normalized, err := normalizeCaseCreateInput(input)
	if err != nil {
		return Case{}, err
	}
	now := s.now().UTC()
	timestamp := now.Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Case{}, fmt.Errorf("begin case creation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `
INSERT INTO cases (
	title, status, owner, summary, version, created_by, created_at, updated_at, closed_at
) VALUES (?, ?, ?, ?, 1, ?, ?, ?, '')`,
		normalized.Title,
		CaseStatusOpen,
		normalized.Owner,
		normalized.Summary,
		normalized.Actor,
		timestamp,
		timestamp,
	)
	if err != nil {
		return Case{}, fmt.Errorf("create investigation case: %w", err)
	}
	caseID, err := result.LastInsertId()
	if err != nil {
		return Case{}, fmt.Errorf("read investigation case ID: %w", err)
	}
	initial := caseSnapshot{
		Title:   normalized.Title,
		Status:  CaseStatusOpen,
		Owner:   normalized.Owner,
		Summary: normalized.Summary,
		Version: 1,
	}
	if err := insertCaseEvent(ctx, tx, caseID, "created", normalized.Actor, "", caseSnapshot{}, initial, timestamp); err != nil {
		return Case{}, err
	}
	if err := tx.Commit(); err != nil {
		return Case{}, fmt.Errorf("commit case creation: %w", err)
	}
	detail, err := s.GetCase(ctx, caseID)
	if err != nil {
		return Case{}, err
	}
	return detail.Case, nil
}

func (s *Service) ListCases(ctx context.Context, limit int) ([]Case, error) {
	limit = normalizeLimit(limit, 50, 200)
	rows, err := s.db.QueryContext(ctx, caseSelectQuery+`
ORDER BY c.updated_at DESC, c.id DESC
LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list investigation cases: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make([]Case, 0)
	for rows.Next() {
		item, err := scanCase(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate investigation cases: %w", err)
	}
	return items, nil
}

func (s *Service) GetCase(ctx context.Context, id int64) (CaseDetail, error) {
	if id <= 0 {
		return CaseDetail{}, ErrNotFound
	}
	item, err := scanCase(s.db.QueryRowContext(ctx, caseSelectQuery+" WHERE c.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return CaseDetail{}, ErrNotFound
	}
	if err != nil {
		return CaseDetail{}, err
	}
	events, err := s.listCaseEvents(ctx, id)
	if err != nil {
		return CaseDetail{}, err
	}
	references, err := s.listCaseReferences(ctx, id)
	if err != nil {
		return CaseDetail{}, err
	}
	sourceChains, err := s.listCaseSourceChains(ctx, references)
	if err != nil {
		return CaseDetail{}, err
	}
	return CaseDetail{
		Case:         item,
		Events:       events,
		References:   references,
		SourceChains: sourceChains,
	}, nil
}

func (s *Service) UpdateCase(ctx context.Context, id int64, input CaseUpdateInput) (Case, error) {
	if id <= 0 {
		return Case{}, ErrNotFound
	}
	normalized, err := normalizeCaseUpdateInput(input)
	if err != nil {
		return Case{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Case{}, fmt.Errorf("begin case update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	current, err := caseSnapshotFromRow(tx.QueryRowContext(ctx, `
SELECT title, status, owner, summary, version, closed_at
FROM cases WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Case{}, ErrNotFound
	}
	if err != nil {
		return Case{}, err
	}
	if current.Version != normalized.ExpectedVersion {
		return Case{}, ErrCaseConflict
	}
	next := current
	changed := false
	action := "updated"
	if current.Status == CaseStatusArchived {
		return Case{}, fmt.Errorf("%w: archived cases cannot be changed", ErrCaseInvalid)
	}
	if normalized.Title != nil && *normalized.Title != current.Title {
		next.Title = *normalized.Title
		changed = true
	}
	if normalized.Owner != nil && *normalized.Owner != current.Owner {
		next.Owner = *normalized.Owner
		changed = true
	}
	if normalized.Summary != nil && *normalized.Summary != current.Summary {
		next.Summary = *normalized.Summary
		changed = true
	}
	if normalized.Status != nil && *normalized.Status != current.Status {
		next.Status = *normalized.Status
		action = "status_changed"
		changed = true
	}
	if !changed {
		return Case{}, fmt.Errorf("%w: no effective changes", ErrCaseInvalid)
	}
	now := s.now().UTC()
	timestamp := now.Format(time.RFC3339Nano)
	closedAt := current.ClosedAt
	if next.Status == CaseStatusClosed && closedAt == "" {
		closedAt = timestamp
	}
	if next.Status != CaseStatusClosed {
		closedAt = ""
	}
	if next.Status == CaseStatusArchived && current.Status != CaseStatusArchived {
		closedAt = timestamp
	}
	result, err := tx.ExecContext(ctx, `
UPDATE cases
SET title = ?, status = ?, owner = ?, summary = ?, version = version + 1,
	updated_at = ?, closed_at = ?
WHERE id = ? AND version = ?`,
		next.Title,
		next.Status,
		next.Owner,
		next.Summary,
		timestamp,
		closedAt,
		id,
		normalized.ExpectedVersion,
	)
	if err != nil {
		return Case{}, fmt.Errorf("update investigation case: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Case{}, fmt.Errorf("check investigation case update: %w", err)
	}
	if affected != 1 {
		return Case{}, ErrCaseConflict
	}
	next.Version = current.Version + 1
	if err := insertCaseEvent(ctx, tx, id, action, normalized.Actor, normalized.Note, current, next, timestamp); err != nil {
		return Case{}, err
	}
	if err := tx.Commit(); err != nil {
		return Case{}, fmt.Errorf("commit case update: %w", err)
	}
	detail, err := s.GetCase(ctx, id)
	if err != nil {
		return Case{}, err
	}
	return detail.Case, nil
}

func (s *Service) AddCaseEvent(ctx context.Context, id int64, input CaseEventInput) (Case, error) {
	if id <= 0 {
		return Case{}, ErrNotFound
	}
	normalized, err := normalizeCaseEventInput(input)
	if err != nil {
		return Case{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Case{}, fmt.Errorf("begin case event: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	current, err := caseSnapshotFromRow(tx.QueryRowContext(ctx, `
SELECT title, status, owner, summary, version, closed_at
FROM cases WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Case{}, ErrNotFound
	}
	if err != nil {
		return Case{}, err
	}
	if current.Status == CaseStatusArchived {
		return Case{}, fmt.Errorf("%w: archived cases cannot be changed", ErrCaseInvalid)
	}
	now := s.now().UTC()
	timestamp := now.Format(time.RFC3339Nano)
	if err := insertCaseEvent(ctx, tx, id, normalized.Action, normalized.Actor, normalized.Note, current, current, timestamp); err != nil {
		return Case{}, err
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE cases SET version = version + 1, updated_at = ? WHERE id = ?`,
		timestamp, id,
	); err != nil {
		return Case{}, fmt.Errorf("touch investigation case: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Case{}, fmt.Errorf("commit case event: %w", err)
	}
	detail, err := s.GetCase(ctx, id)
	if err != nil {
		return Case{}, err
	}
	return detail.Case, nil
}

func (s *Service) AddCaseReference(ctx context.Context, id int64, input CaseReferenceInput) (CaseMutation, error) {
	if id <= 0 {
		return CaseMutation{}, ErrNotFound
	}
	normalized, err := normalizeCaseReferenceInput(input)
	if err != nil {
		return CaseMutation{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CaseMutation{}, fmt.Errorf("begin case reference add: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	current, err := caseSnapshotFromRow(tx.QueryRowContext(ctx, `
SELECT title, status, owner, summary, version, closed_at
FROM cases WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return CaseMutation{}, ErrNotFound
	}
	if err != nil {
		return CaseMutation{}, err
	}
	if current.Status == CaseStatusArchived {
		return CaseMutation{}, fmt.Errorf("%w: archived cases cannot be changed", ErrCaseInvalid)
	}
	reference, err := resolveCaseReference(ctx, tx, normalized)
	if err != nil {
		return CaseMutation{}, err
	}
	now := s.now().UTC()
	timestamp := now.Format(time.RFC3339Nano)
	result, err := tx.ExecContext(ctx, `
INSERT INTO case_references (
	case_id, kind, evidence_event_id, batch_id, alert_id, account_id,
	peer_type, peer_id, message_id, label, added_by, added_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id,
		reference.Kind,
		reference.EvidenceEventID,
		reference.BatchID,
		reference.AlertID,
		reference.AccountID,
		reference.PeerType,
		reference.PeerID,
		reference.MessageID,
		reference.Label,
		normalized.Actor,
		timestamp,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return CaseMutation{}, fmt.Errorf("%w: reference already exists", ErrCaseInvalid)
		}
		return CaseMutation{}, fmt.Errorf("add investigation case reference: %w", err)
	}
	referenceID, err := result.LastInsertId()
	if err != nil {
		return CaseMutation{}, fmt.Errorf("read case reference ID: %w", err)
	}
	reference.ID = referenceID
	reference.CaseID = id
	reference.AddedBy = normalized.Actor
	reference.AddedAt = now
	if err := insertCaseEvent(ctx, tx, id, "reference_added", normalized.Actor, reference.Label, current, current, timestamp); err != nil {
		return CaseMutation{}, err
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE cases SET version = version + 1, updated_at = ? WHERE id = ?`,
		timestamp, id,
	); err != nil {
		return CaseMutation{}, fmt.Errorf("touch investigation case: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return CaseMutation{}, fmt.Errorf("commit case reference: %w", err)
	}
	detail, err := s.GetCase(ctx, id)
	if err != nil {
		return CaseMutation{}, err
	}
	reference.Available, reference.DataState = caseReferenceState(reference.RemovedAt, true)
	return CaseMutation{Case: detail.Case, Reference: &reference}, nil
}

func (s *Service) RemoveCaseReference(ctx context.Context, caseID, referenceID int64, actor string) (CaseMutation, error) {
	if caseID <= 0 || referenceID <= 0 {
		return CaseMutation{}, ErrCaseReferenceNotFound
	}
	actor = normalizeActor(actor)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CaseMutation{}, fmt.Errorf("begin case reference removal: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	current, err := caseSnapshotFromRow(tx.QueryRowContext(ctx, `
SELECT title, status, owner, summary, version, closed_at
FROM cases WHERE id = ?`, caseID))
	if errors.Is(err, sql.ErrNoRows) {
		return CaseMutation{}, ErrNotFound
	}
	if err != nil {
		return CaseMutation{}, err
	}
	if current.Status == CaseStatusArchived {
		return CaseMutation{}, fmt.Errorf("%w: archived cases cannot be changed", ErrCaseInvalid)
	}
	reference, err := scanCaseReference(tx.QueryRowContext(ctx, caseReferenceSelectQuery+`
WHERE r.case_id = ? AND r.id = ?`, caseID, referenceID))
	if errors.Is(err, sql.ErrNoRows) {
		return CaseMutation{}, ErrCaseReferenceNotFound
	}
	if err != nil {
		return CaseMutation{}, err
	}
	if reference.RemovedAt != nil {
		return CaseMutation{}, ErrCaseReferenceNotFound
	}
	now := s.now().UTC()
	timestamp := now.Format(time.RFC3339Nano)
	result, err := tx.ExecContext(ctx, `
UPDATE case_references SET removed_by = ?, removed_at = ?
WHERE case_id = ? AND id = ? AND removed_at = ''`,
		actor, timestamp, caseID, referenceID,
	)
	if err != nil {
		return CaseMutation{}, fmt.Errorf("remove case reference: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return CaseMutation{}, fmt.Errorf("check case reference removal: %w", err)
	}
	if affected != 1 {
		return CaseMutation{}, ErrCaseReferenceNotFound
	}
	if err := insertCaseEvent(ctx, tx, caseID, "reference_removed", actor, reference.Label, current, current, timestamp); err != nil {
		return CaseMutation{}, err
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE cases SET version = version + 1, updated_at = ? WHERE id = ?`,
		timestamp, caseID,
	); err != nil {
		return CaseMutation{}, fmt.Errorf("touch investigation case: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return CaseMutation{}, fmt.Errorf("commit case reference removal: %w", err)
	}
	detail, err := s.GetCase(ctx, caseID)
	if err != nil {
		return CaseMutation{}, err
	}
	reference.RemovedBy = actor
	reference.RemovedAt = &now
	reference.Available = false
	reference.DataState = "missing"
	return CaseMutation{Case: detail.Case, Reference: &reference}, nil
}

const caseSelectQuery = `
SELECT c.id, c.title, c.status, c.owner, c.summary, c.version,
	c.created_by, c.created_at, c.updated_at, c.closed_at,
	(SELECT COUNT(1) FROM case_references r
	 WHERE r.case_id = c.id AND r.removed_at = ''),
	(SELECT COUNT(1) FROM case_events e WHERE e.case_id = c.id),
	COALESCE((SELECT MAX(e.created_at) FROM case_events e
	 WHERE e.case_id = c.id), '')
FROM cases c`

const caseReferenceSelectQuery = `
SELECT r.id, r.case_id, r.kind,
	CASE WHEN r.kind = 'alert' AND r.evidence_event_id = '' THEN COALESCE((
		SELECT e.event_id FROM evidence_events e WHERE e.batch_id = r.batch_id
			AND e.account_id = r.account_id AND e.peer_type = r.peer_type
			AND e.peer_id = r.peer_id AND e.message_id = r.message_id ORDER BY e.sequence DESC LIMIT 1
	), '') ELSE r.evidence_event_id END, r.batch_id,
	r.alert_id, r.account_id, r.peer_type, r.peer_id, r.message_id,
	r.label, r.added_by, r.added_at, r.removed_by, r.removed_at,
	CASE r.kind
		WHEN 'evidence' THEN EXISTS(
			SELECT 1 FROM evidence_events e WHERE e.event_id = r.evidence_event_id
		)
		WHEN 'batch' THEN EXISTS(
			SELECT 1 FROM ingestion_batches b WHERE b.batch_id = r.batch_id
		)
		WHEN 'alert' THEN EXISTS(
			SELECT 1 FROM monitor_alerts a WHERE a.id = r.alert_id
		)
		ELSE 0
	END
FROM case_references r`

type caseSnapshot struct {
	Title    string `json:"title"`
	Status   string `json:"status"`
	Owner    string `json:"owner"`
	Summary  string `json:"summary"`
	Version  int    `json:"version"`
	ClosedAt string `json:"closed_at,omitempty"`
}

func scanCase(row scanner) (Case, error) {
	var (
		item                           Case
		createdAt, updatedAt, closedAt string
		lastEventAt                    string
	)
	if err := row.Scan(
		&item.ID,
		&item.Title,
		&item.Status,
		&item.Owner,
		&item.Summary,
		&item.Version,
		&item.CreatedBy,
		&createdAt,
		&updatedAt,
		&closedAt,
		&item.ReferenceCount,
		&item.EventCount,
		&lastEventAt,
	); err != nil {
		return Case{}, err
	}
	var err error
	item.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return Case{}, fmt.Errorf("parse case created_at: %w", err)
	}
	item.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		return Case{}, fmt.Errorf("parse case updated_at: %w", err)
	}
	item.ClosedAt, err = optionalRFC3339(closedAt)
	if err != nil {
		return Case{}, fmt.Errorf("parse case closed_at: %w", err)
	}
	item.LastEventAt, err = optionalRFC3339(lastEventAt)
	if err != nil {
		return Case{}, fmt.Errorf("parse case last event: %w", err)
	}
	return item, nil
}

func caseSnapshotFromRow(row scanner) (caseSnapshot, error) {
	var item caseSnapshot
	if err := row.Scan(
		&item.Title,
		&item.Status,
		&item.Owner,
		&item.Summary,
		&item.Version,
		&item.ClosedAt,
	); err != nil {
		return caseSnapshot{}, err
	}
	return item, nil
}

func insertCaseEvent(
	ctx context.Context,
	tx *sql.Tx,
	caseID int64,
	action, actor, note string,
	previous, next caseSnapshot,
	createdAt string,
) error {
	previousJSON, err := json.Marshal(previous)
	if err != nil {
		return fmt.Errorf("encode case previous state: %w", err)
	}
	nextJSON, err := json.Marshal(next)
	if err != nil {
		return fmt.Errorf("encode case next state: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO case_events (
	case_id, action, actor, note, previous_state, next_state, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		caseID, action, actor, note, string(previousJSON), string(nextJSON), createdAt,
	); err != nil {
		return fmt.Errorf("append investigation case event: %w", err)
	}
	return nil
}

func (s *Service) listCaseEvents(ctx context.Context, caseID int64) ([]CaseEvent, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT sequence, case_id, action, actor, note, previous_state, next_state, created_at
FROM case_events WHERE case_id = ? ORDER BY sequence`, caseID)
	if err != nil {
		return nil, fmt.Errorf("list investigation case events: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make([]CaseEvent, 0)
	for rows.Next() {
		var (
			item                       CaseEvent
			previousJSON, nextJSON, at string
		)
		if err := rows.Scan(
			&item.Sequence,
			&item.CaseID,
			&item.Action,
			&item.Actor,
			&item.Note,
			&previousJSON,
			&nextJSON,
			&at,
		); err != nil {
			return nil, fmt.Errorf("scan investigation case event: %w", err)
		}
		item.PreviousState = json.RawMessage(previousJSON)
		item.NextState = json.RawMessage(nextJSON)
		item.CreatedAt, err = time.Parse(time.RFC3339Nano, at)
		if err != nil {
			return nil, fmt.Errorf("parse investigation case event time: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate investigation case events: %w", err)
	}
	return items, nil
}

func (s *Service) listCaseReferences(ctx context.Context, caseID int64) ([]CaseReference, error) {
	rows, err := s.db.QueryContext(ctx, caseReferenceSelectQuery+`
WHERE r.case_id = ? AND r.removed_at = ''
ORDER BY r.id DESC`, caseID)
	if err != nil {
		return nil, fmt.Errorf("list investigation case references: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make([]CaseReference, 0)
	for rows.Next() {
		item, err := scanCaseReference(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate investigation case references: %w", err)
	}
	return items, nil
}

func scanCaseReference(row scanner) (CaseReference, error) {
	var (
		item               CaseReference
		addedAt, removedAt string
		sourceExists       int
	)
	if err := row.Scan(
		&item.ID,
		&item.CaseID,
		&item.Kind,
		&item.EvidenceEventID,
		&item.BatchID,
		&item.AlertID,
		&item.AccountID,
		&item.PeerType,
		&item.PeerID,
		&item.MessageID,
		&item.Label,
		&item.AddedBy,
		&addedAt,
		&item.RemovedBy,
		&removedAt,
		&sourceExists,
	); err != nil {
		return CaseReference{}, fmt.Errorf("scan investigation case reference: %w", err)
	}
	var err error
	item.AddedAt, err = time.Parse(time.RFC3339Nano, addedAt)
	if err != nil {
		return CaseReference{}, fmt.Errorf("parse case reference added_at: %w", err)
	}
	item.RemovedAt, err = optionalRFC3339(removedAt)
	if err != nil {
		return CaseReference{}, fmt.Errorf("parse case reference removed_at: %w", err)
	}
	item.Available, item.DataState = caseReferenceState(item.RemovedAt, sourceExists == 1)
	return item, nil
}

func (s *Service) listCaseSourceChains(
	ctx context.Context,
	references []CaseReference,
) ([]CaseSourceChain, error) {
	if len(references) == 0 {
		return []CaseSourceChain{}, nil
	}
	accountIDs := make([]any, 0, len(references))
	accountSeen := make(map[int64]struct{}, len(references))
	batches := make(map[string]struct{}, len(references))
	evidenceIDs := make([]any, 0, len(references))
	evidenceSeen := make(map[string]struct{}, len(references))
	alertIDs := make([]any, 0, len(references))
	alertSeen := make(map[int64]struct{}, len(references))
	messageKeys := make([]caseSourceMessageKey, 0, len(references))
	messageSeen := make(map[string]struct{}, len(references))
	for _, reference := range references {
		if reference.AccountID > 0 {
			if _, exists := accountSeen[reference.AccountID]; !exists {
				accountSeen[reference.AccountID] = struct{}{}
				accountIDs = append(accountIDs, reference.AccountID)
			}
		}
		if reference.BatchID != "" {
			batches[reference.BatchID] = struct{}{}
		}
		if reference.EvidenceEventID != "" {
			if _, exists := evidenceSeen[reference.EvidenceEventID]; !exists {
				evidenceSeen[reference.EvidenceEventID] = struct{}{}
				evidenceIDs = append(evidenceIDs, reference.EvidenceEventID)
			}
		}
		if reference.AlertID > 0 {
			if _, exists := alertSeen[reference.AlertID]; !exists {
				alertSeen[reference.AlertID] = struct{}{}
				alertIDs = append(alertIDs, reference.AlertID)
			}
		}
		key, ok := newCaseSourceMessageKey(
			reference.AccountID,
			reference.PeerType,
			reference.PeerID,
			reference.MessageID,
			reference.BatchID,
		)
		if ok {
			encoded := key.encode()
			if _, exists := messageSeen[encoded]; !exists {
				messageSeen[encoded] = struct{}{}
				messageKeys = append(messageKeys, key)
			}
		}
	}

	accounts, err := s.loadCaseSourceAccounts(ctx, accountIDs)
	if err != nil {
		return nil, err
	}
	evidenceItems, err := s.loadCaseSourceEvidence(ctx, evidenceIDs)
	if err != nil {
		return nil, err
	}
	batchItems, err := s.loadCaseSourceBatches(ctx, setKeys(batches))
	if err != nil {
		return nil, err
	}
	alerts, err := s.loadCaseSourceAlerts(ctx, alertIDs)
	if err != nil {
		return nil, err
	}
	messageAlerts, err := s.loadCaseSourceMessageAlerts(ctx, messageKeys)
	if err != nil {
		return nil, err
	}
	sourcePresence, err := s.loadCaseSourcePresence(
		ctx,
		evidenceIDs,
		setKeys(batches),
		alertIDs,
	)
	if err != nil {
		return nil, err
	}

	chains := make([]CaseSourceChain, 0, len(references))
	for _, reference := range references {
		state := sourcePresence.state(reference)
		if reference.DataState == "missing" {
			state = "missing"
		}
		chain := CaseSourceChain{
			ReferenceID: reference.ID,
			Kind:        reference.Kind,
			Label:       reference.Label,
			DataState:   state,
			Reason:      caseSourceReason(reference.Kind, state),
		}
		account, accountFound := accounts[reference.AccountID]
		chain.Account = account
		if !accountFound {
			chain.Account = CaseSourceAccount{ID: reference.AccountID}
			switch {
			case reference.AccountID <= 0:
				chain.Account.DataState = "missing"
			default:
				chain.Account.DataState = "unknown"
			}
		}
		conversationAvailable := reference.PeerType != "" && reference.PeerID > 0
		chain.Conversation = CaseSourcePeer{
			Type:      reference.PeerType,
			ID:        reference.PeerID,
			Available: conversationAvailable,
			DataState: stateForPresence(conversationAvailable),
		}
		chain.Message = CaseSourceMessage{
			ID:        reference.MessageID,
			Available: reference.MessageID > 0,
			DataState: stateForPresence(reference.MessageID > 0),
		}
		switch reference.Kind {
		case CaseReferenceEvidence:
			chain.Evidence = evidenceItems[reference.EvidenceEventID]
			if chain.Evidence.EventID == "" {
				chain.Evidence = CaseSourceEvidence{
					EventID:   reference.EvidenceEventID,
					BatchID:   reference.BatchID,
					DataState: "stale",
				}
			}
			chain.Batch = batchItems[reference.BatchID]
			key, keyOK := newCaseSourceMessageKey(
				reference.AccountID,
				reference.PeerType,
				reference.PeerID,
				reference.MessageID,
				reference.BatchID,
			)
			if keyOK {
				if alert := messageAlerts[key.encode()]; alert.ID > 0 {
					chain.AlertID = alert.ID
					chain.Rule = alert.Rule
					chain.Delivery = alert.Delivery
				}
			}
		case CaseReferenceBatch:
			chain.Batch = batchItems[reference.BatchID]
		case CaseReferenceAlert:
			chain.Evidence = evidenceItems[reference.EvidenceEventID]
			chain.Batch = batchItems[reference.BatchID]
			if alert := alerts[reference.AlertID]; alert.ID > 0 {
				chain.AlertID = alert.ID
				chain.Rule = alert.Rule
				chain.Delivery = alert.Delivery
			}
		}
		if chain.Batch.ID == "" && reference.BatchID != "" {
			chain.Batch = CaseSourceBatch{
				ID:        reference.BatchID,
				Available: false,
				DataState: state,
			}
		}
		if chain.Rule.ID == 0 && reference.AlertID > 0 {
			chain.Rule = CaseSourceRule{
				Available: false,
				DataState: "missing",
			}
			chain.Delivery = CaseSourceDelivery{
				Available: false,
				DataState: "missing",
			}
		}
		if chain.Batch.ID == "" && chain.Batch.DataState == "" {
			chain.Batch.Available = false
			chain.Batch.DataState = "unknown"
		}
		if chain.Rule.ID == 0 && chain.Rule.DataState == "" {
			chain.Rule.Available = false
			chain.Rule.DataState = "unknown"
		}
		if chain.Delivery.ID == 0 && chain.Delivery.DataState == "" {
			chain.Delivery.Available = false
			chain.Delivery.DataState = "unknown"
		}
		chains = append(chains, chain)
	}
	return chains, nil
}

func stateForPresence(present bool) string {
	if present {
		return "available"
	}
	return "missing"
}

func caseSourceReason(kind, state string) string {
	switch state {
	case "missing":
		return "案件引用已被移除。"
	case "stale":
		if kind == CaseReferenceEvidence {
			return "引用的证据事件已不存在，可能已被留存清理；当前消息投影不能替代历史证据。"
		}
		return "引用的来源已不存在，可能已被清理。"
	case "available":
		return ""
	default:
		return "来源状态无法确认。"
	}
}

func (s *Service) loadCaseSourcePresence(
	ctx context.Context,
	evidenceIDs []any,
	batchIDs []any,
	alertIDs []any,
) (caseSourcePresence, error) {
	presence := caseSourcePresence{
		Evidence: make(map[string]struct{}, len(evidenceIDs)),
		Batches:  make(map[string]struct{}, len(batchIDs)),
		Alerts:   make(map[int64]struct{}, len(alertIDs)),
	}
	queries := make([]string, 0, 3)
	args := make([]any, 0, len(evidenceIDs)+len(batchIDs)+len(alertIDs))
	if len(evidenceIDs) > 0 {
		queries = append(queries, `
SELECT 'evidence', event_id FROM evidence_events
WHERE event_id IN (`+placeholders(len(evidenceIDs))+`)`)
		args = append(args, evidenceIDs...)
	}
	if len(batchIDs) > 0 {
		queries = append(queries, `
SELECT 'batch', batch_id FROM ingestion_batches
WHERE batch_id IN (`+placeholders(len(batchIDs))+`)`)
		args = append(args, batchIDs...)
	}
	if len(alertIDs) > 0 {
		queries = append(queries, `
SELECT 'alert', CAST(id AS TEXT) FROM monitor_alerts
WHERE id IN (`+placeholders(len(alertIDs))+`)`)
		args = append(args, alertIDs...)
	}
	if len(queries) == 0 {
		return presence, nil
	}
	rows, err := s.db.QueryContext(ctx, strings.Join(queries, " UNION ALL "), args...)
	if err != nil {
		return caseSourcePresence{}, fmt.Errorf("check case source presence: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var kind, key string
		if err := rows.Scan(&kind, &key); err != nil {
			return caseSourcePresence{}, fmt.Errorf("scan case source presence: %w", err)
		}
		switch kind {
		case CaseReferenceEvidence:
			presence.Evidence[key] = struct{}{}
		case CaseReferenceBatch:
			presence.Batches[key] = struct{}{}
		case CaseReferenceAlert:
			id, err := strconv.ParseInt(key, 10, 64)
			if err != nil {
				return caseSourcePresence{}, fmt.Errorf("parse case source alert ID: %w", err)
			}
			presence.Alerts[id] = struct{}{}
		}
	}
	if err := rows.Err(); err != nil {
		return caseSourcePresence{}, fmt.Errorf("iterate case source presence: %w", err)
	}
	return presence, nil
}

type caseSourcePresence struct {
	Evidence map[string]struct{}
	Batches  map[string]struct{}
	Alerts   map[int64]struct{}
}

func (presence caseSourcePresence) state(reference CaseReference) string {
	switch reference.Kind {
	case CaseReferenceEvidence:
		if _, ok := presence.Evidence[reference.EvidenceEventID]; ok {
			return "available"
		}
		return "stale"
	case CaseReferenceBatch:
		if _, ok := presence.Batches[reference.BatchID]; ok {
			return "available"
		}
		return "stale"
	case CaseReferenceAlert:
		if _, ok := presence.Alerts[reference.AlertID]; ok {
			return "available"
		}
		return "stale"
	default:
		return "missing"
	}
}

func setKeys(items map[string]struct{}) []any {
	keys := make([]any, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	return keys
}

type caseSourceAlert struct {
	ID       int64
	Rule     CaseSourceRule
	Delivery CaseSourceDelivery
}

func (s *Service) loadCaseSourceAccounts(
	ctx context.Context,
	ids []any,
) (map[int64]CaseSourceAccount, error) {
	items := make(map[int64]CaseSourceAccount, len(ids))
	if len(ids) == 0 {
		return items, nil
	}
	query := `
SELECT id, display_name, username, phone_number
FROM accounts WHERE id IN (` + placeholders(len(ids)) + `)`
	rows, err := s.db.QueryContext(ctx, query, ids...)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such table") {
			return items, nil
		}
		return nil, fmt.Errorf("load case source accounts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item CaseSourceAccount
		if err := rows.Scan(&item.ID, &item.DisplayName, &item.Username, &item.PhoneNumber); err != nil {
			return nil, fmt.Errorf("scan case source account: %w", err)
		}
		item.Available = true
		item.DataState = "available"
		items[item.ID] = item
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate case source accounts: %w", err)
	}
	return items, nil
}

func (s *Service) loadCaseSourceEvidence(
	ctx context.Context,
	ids []any,
) (map[string]CaseSourceEvidence, error) {
	items := make(map[string]CaseSourceEvidence, len(ids))
	if len(ids) == 0 {
		return items, nil
	}
	query := `
SELECT e.event_id, e.event_type, e.version, e.batch_id, e.observed_at, e.content_sha256, e.schema_version,
	COALESCE(later.event_id, ''), COALESCE(later.version, 0)
FROM evidence_events e
LEFT JOIN evidence_events later
	ON later.sequence = (
		SELECT MAX(latest.sequence)
		FROM evidence_events latest
		WHERE latest.account_id = e.account_id
			AND latest.peer_type = e.peer_type
			AND latest.peer_id = e.peer_id
			AND latest.message_id = e.message_id
			AND latest.sequence > e.sequence
	)
WHERE e.event_id IN (` + placeholders(len(ids)) + `)`
	rows, err := s.db.QueryContext(ctx, query, ids...)
	if err != nil {
		return nil, fmt.Errorf("load case source evidence: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			item       CaseSourceEvidence
			observedAt string
		)
		if err := rows.Scan(
			&item.EventID,
			&item.EventType,
			&item.Version,
			&item.BatchID,
			&observedAt,
			&item.ContentSHA256,
			&item.SchemaVersion,
			&item.LaterEventID,
			&item.LaterVersion,
		); err != nil {
			return nil, fmt.Errorf("scan case source evidence: %w", err)
		}
		item.ObservedAt, err = optionalRFC3339(observedAt)
		if err != nil {
			return nil, fmt.Errorf("parse case source evidence time: %w", err)
		}
		item.Available = true
		item.DataState = "available"
		items[item.EventID] = item
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate case source evidence: %w", err)
	}
	return items, nil
}

func (s *Service) loadCaseSourceBatches(
	ctx context.Context,
	ids []any,
) (map[string]CaseSourceBatch, error) {
	items := make(map[string]CaseSourceBatch, len(ids))
	if len(ids) == 0 {
		return items, nil
	}
	query := `
SELECT batch_id, source, status, started_at, finished_at, payload_sha256
FROM ingestion_batches WHERE batch_id IN (` + placeholders(len(ids)) + `)`
	rows, err := s.db.QueryContext(ctx, query, ids...)
	if err != nil {
		return nil, fmt.Errorf("load case source batches: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			item                  CaseSourceBatch
			startedAt, finishedAt string
		)
		if err := rows.Scan(
			&item.ID,
			&item.Source,
			&item.Status,
			&startedAt,
			&finishedAt,
			&item.PayloadSHA256,
		); err != nil {
			return nil, fmt.Errorf("scan case source batch: %w", err)
		}
		item.StartedAt, err = optionalRFC3339(startedAt)
		if err != nil {
			return nil, fmt.Errorf("parse case source batch start: %w", err)
		}
		item.FinishedAt, err = optionalRFC3339(finishedAt)
		if err != nil {
			return nil, fmt.Errorf("parse case source batch finish: %w", err)
		}
		item.Available = true
		item.DataState = "available"
		items[item.ID] = item
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate case source batches: %w", err)
	}
	return items, nil
}

func (s *Service) loadCaseSourceAlerts(
	ctx context.Context,
	ids []any,
) (map[int64]caseSourceAlert, error) {
	items := make(map[int64]caseSourceAlert, len(ids))
	if len(ids) == 0 {
		return items, nil
	}
	query := `
SELECT a.id, a.rule_id, COALESCE(rv.name, COALESCE(r.name, '')), a.rule_version,
	COALESCE(d.id, 0), COALESCE(d.state, ''), COALESCE(d.attempt_count, 0),
	COALESCE(d.last_attempt_at, ''), COALESCE(d.delivered_at, ''),
	COALESCE(d.next_attempt_at, ''), COALESCE(d.error_text, '')
FROM monitor_alerts a
LEFT JOIN monitor_rules r ON r.id = a.rule_id
LEFT JOIN monitor_rule_versions rv
	ON rv.rule_id = a.rule_id AND rv.version = a.rule_version
LEFT JOIN notification_deliveries d ON d.alert_id = a.id
WHERE a.id IN (` + placeholders(len(ids)) + `)`
	rows, err := s.db.QueryContext(ctx, query, ids...)
	if err != nil {
		return nil, fmt.Errorf("load case source alerts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			item                                caseSourceAlert
			lastAttempt, delivered, nextAttempt string
		)
		if err := rows.Scan(
			&item.ID,
			&item.Rule.ID,
			&item.Rule.Name,
			&item.Rule.Version,
			&item.Delivery.ID,
			&item.Delivery.State,
			&item.Delivery.Attempts,
			&lastAttempt,
			&delivered,
			&nextAttempt,
			&item.Delivery.Error,
		); err != nil {
			return nil, fmt.Errorf("scan case source alert: %w", err)
		}
		item.Rule.Available = true
		item.Rule.DataState = "available"
		if item.Delivery.ID > 0 {
			item.Delivery.Available = true
			item.Delivery.DataState = "available"
		} else {
			item.Delivery.DataState = "missing"
		}
		item.Delivery.LastAttemptAt, err = optionalRFC3339(lastAttempt)
		if err != nil {
			return nil, fmt.Errorf("parse case source delivery attempt: %w", err)
		}
		item.Delivery.DeliveredAt, err = optionalRFC3339(delivered)
		if err != nil {
			return nil, fmt.Errorf("parse case source delivery time: %w", err)
		}
		item.Delivery.NextAttemptAt, err = optionalRFC3339(nextAttempt)
		if err != nil {
			return nil, fmt.Errorf("parse case source next delivery: %w", err)
		}
		items[item.ID] = item
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate case source alerts: %w", err)
	}
	return items, nil
}

type caseSourceMessageKey struct {
	AccountID int64
	PeerType  string
	PeerID    int64
	MessageID int
	BatchID   string
}

func newCaseSourceMessageKey(
	accountID int64,
	peerType string,
	peerID int64,
	messageID int,
	batchID string,
) (caseSourceMessageKey, bool) {
	if accountID <= 0 || strings.TrimSpace(peerType) == "" || peerID <= 0 || messageID <= 0 || batchID == "" {
		return caseSourceMessageKey{}, false
	}
	return caseSourceMessageKey{
		AccountID: accountID,
		PeerType:  peerType,
		PeerID:    peerID,
		MessageID: messageID,
		BatchID:   batchID,
	}, true
}

func (key caseSourceMessageKey) encode() string {
	return fmt.Sprintf("%d\x00%s\x00%d\x00%d\x00%s", key.AccountID, key.PeerType, key.PeerID, key.MessageID, key.BatchID)
}

func (s *Service) loadCaseSourceMessageAlerts(
	ctx context.Context,
	keys []caseSourceMessageKey,
) (map[string]caseSourceAlert, error) {
	items := make(map[string]caseSourceAlert, len(keys))
	if len(keys) == 0 {
		return items, nil
	}
	conditions := make([]string, 0, len(keys))
	args := make([]any, 0, len(keys)*5)
	for _, key := range keys {
		conditions = append(conditions, "(a.account_id = ? AND a.peer_type = ? AND a.peer_id = ? AND a.message_id = ? AND a.batch_id = ?)")
		args = append(args, key.AccountID, key.PeerType, key.PeerID, key.MessageID, key.BatchID)
	}
	query := `
SELECT a.id, a.rule_id, COALESCE(rv.name, COALESCE(r.name, '')), a.rule_version,
	COALESCE(d.id, 0), COALESCE(d.state, ''), COALESCE(d.attempt_count, 0),
	COALESCE(d.last_attempt_at, ''), COALESCE(d.delivered_at, ''),
	COALESCE(d.next_attempt_at, ''), COALESCE(d.error_text, ''),
	a.account_id, a.peer_type, a.peer_id, a.message_id, a.batch_id
FROM monitor_alerts a
LEFT JOIN monitor_rules r ON r.id = a.rule_id
LEFT JOIN monitor_rule_versions rv
	ON rv.rule_id = a.rule_id AND rv.version = a.rule_version
LEFT JOIN notification_deliveries d ON d.alert_id = a.id
WHERE ` + strings.Join(conditions, " OR ") + `
ORDER BY a.created_at ASC, a.id ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("load evidence source alerts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			alert                               caseSourceAlert
			lastAttempt, delivered, nextAttempt string
			accountID, peerID                   int64
			peerType, batchID                   string
			messageID                           int
		)
		if err := rows.Scan(
			&alert.ID,
			&alert.Rule.ID,
			&alert.Rule.Name,
			&alert.Rule.Version,
			&alert.Delivery.ID,
			&alert.Delivery.State,
			&alert.Delivery.Attempts,
			&lastAttempt,
			&delivered,
			&nextAttempt,
			&alert.Delivery.Error,
			&accountID,
			&peerType,
			&peerID,
			&messageID,
			&batchID,
		); err != nil {
			return nil, fmt.Errorf("scan evidence source alert: %w", err)
		}
		alert.Rule.Available = true
		alert.Rule.DataState = "available"
		if alert.Delivery.ID == 0 {
			alert.Delivery.DataState = "missing"
		} else {
			alert.Delivery.Available = true
			alert.Delivery.DataState = "available"
			alert.Delivery.LastAttemptAt, err = optionalRFC3339(lastAttempt)
			if err != nil {
				return nil, fmt.Errorf("parse evidence source delivery attempt: %w", err)
			}
			alert.Delivery.DeliveredAt, err = optionalRFC3339(delivered)
			if err != nil {
				return nil, fmt.Errorf("parse evidence source delivery time: %w", err)
			}
			alert.Delivery.NextAttemptAt, err = optionalRFC3339(nextAttempt)
			if err != nil {
				return nil, fmt.Errorf("parse evidence source next delivery: %w", err)
			}
		}
		key, ok := newCaseSourceMessageKey(accountID, peerType, peerID, messageID, batchID)
		if ok {
			items[key.encode()] = alert
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate evidence source alerts: %w", err)
	}
	return items, nil
}

func placeholders(count int) string {
	if count <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?, ", count), ", ")
}

func resolveCaseReference(ctx context.Context, tx *sql.Tx, input CaseReferenceInput) (CaseReference, error) {
	item := CaseReference{Kind: input.Kind, Label: input.Label}
	switch input.Kind {
	case CaseReferenceEvidence:
		err := tx.QueryRowContext(ctx, `
SELECT event_id, batch_id, account_id, peer_type, peer_id, message_id
FROM evidence_events WHERE event_id = ?`, input.EvidenceEventID,
		).Scan(
			&item.EvidenceEventID,
			&item.BatchID,
			&item.AccountID,
			&item.PeerType,
			&item.PeerID,
			&item.MessageID,
		)
		if errors.Is(err, sql.ErrNoRows) {
			return CaseReference{}, fmt.Errorf("%w: evidence event does not exist", ErrCaseInvalid)
		}
		if err != nil {
			return CaseReference{}, fmt.Errorf("resolve case evidence reference: %w", err)
		}
		if item.BatchID != "" {
			var exists int
			if err := tx.QueryRowContext(ctx, `
SELECT 1 FROM ingestion_batches WHERE batch_id = ?`, item.BatchID,
			).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
				return CaseReference{}, fmt.Errorf(
					"%w: evidence collection batch is unavailable",
					ErrCaseInvalid,
				)
			} else if err != nil {
				return CaseReference{}, fmt.Errorf(
					"resolve case evidence batch: %w",
					err,
				)
			}
		}
	case CaseReferenceBatch:
		err := tx.QueryRowContext(ctx, `
SELECT batch_id, account_id, peer_type, peer_id
FROM ingestion_batches WHERE batch_id = ?`, input.BatchID,
		).Scan(
			&item.BatchID,
			&item.AccountID,
			&item.PeerType,
			&item.PeerID,
		)
		if errors.Is(err, sql.ErrNoRows) {
			return CaseReference{}, fmt.Errorf("%w: collection batch does not exist", ErrCaseInvalid)
		}
		if err != nil {
			return CaseReference{}, fmt.Errorf("resolve case batch reference: %w", err)
		}
	case CaseReferenceAlert:
		err := tx.QueryRowContext(ctx, `
SELECT a.id, a.batch_id, a.account_id, a.peer_type, a.peer_id, a.message_id, COALESCE((
	SELECT e.event_id FROM evidence_events e WHERE e.batch_id = a.batch_id
		AND e.account_id = a.account_id AND e.peer_type = a.peer_type
		AND e.peer_id = a.peer_id AND e.message_id = a.message_id ORDER BY e.sequence DESC LIMIT 1
), '')
FROM monitor_alerts a WHERE a.id = ?`, input.AlertID,
		).Scan(
			&item.AlertID,
			&item.BatchID,
			&item.AccountID,
			&item.PeerType,
			&item.PeerID,
			&item.MessageID,
			&item.EvidenceEventID,
		)
		if errors.Is(err, sql.ErrNoRows) {
			return CaseReference{}, fmt.Errorf("%w: monitor alert does not exist", ErrCaseInvalid)
		}
		if err != nil {
			return CaseReference{}, fmt.Errorf("resolve case alert reference: %w", err)
		}
		if item.BatchID != "" {
			var exists int
			if err := tx.QueryRowContext(ctx, `
SELECT 1 FROM ingestion_batches WHERE batch_id = ?`, item.BatchID,
			).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
				return CaseReference{}, fmt.Errorf(
					"%w: alert collection batch is unavailable",
					ErrCaseInvalid,
				)
			} else if err != nil {
				return CaseReference{}, fmt.Errorf(
					"resolve case alert batch: %w",
					err,
				)
			}
		}
	default:
		return CaseReference{}, errCaseReferenceInput
	}
	return item, nil
}

func caseReferenceState(removedAt *time.Time, sourceExists bool) (bool, string) {
	if removedAt != nil {
		return false, "missing"
	}
	if !sourceExists {
		return false, "stale"
	}
	return true, "available"
}

func normalizeCaseCreateInput(input CaseCreateInput) (CaseCreateInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Owner = strings.TrimSpace(input.Owner)
	input.Summary = strings.TrimSpace(input.Summary)
	input.Actor = normalizeActor(input.Actor)
	if input.Title == "" || utf8.RuneCountInString(input.Title) > 160 ||
		utf8.RuneCountInString(input.Owner) > 120 ||
		utf8.RuneCountInString(input.Summary) > 4000 ||
		input.Actor == "" {
		return CaseCreateInput{}, errCaseCreateInput
	}
	return input, nil
}

func normalizeCaseUpdateInput(input CaseUpdateInput) (CaseUpdateInput, error) {
	if input.ExpectedVersion <= 0 {
		return CaseUpdateInput{}, fmt.Errorf("%w: expected_version is required", ErrCaseInvalid)
	}
	input.Note = strings.TrimSpace(input.Note)
	input.Actor = normalizeActor(input.Actor)
	if utf8.RuneCountInString(input.Note) > 1000 || input.Actor == "" {
		return CaseUpdateInput{}, errCaseUpdateInput
	}
	if input.Title != nil {
		value := strings.TrimSpace(*input.Title)
		input.Title = &value
		if value == "" || utf8.RuneCountInString(value) > 160 {
			return CaseUpdateInput{}, errCaseUpdateInput
		}
	}
	if input.Owner != nil {
		value := strings.TrimSpace(*input.Owner)
		input.Owner = &value
		if utf8.RuneCountInString(value) > 120 {
			return CaseUpdateInput{}, errCaseUpdateInput
		}
	}
	if input.Summary != nil {
		value := strings.TrimSpace(*input.Summary)
		input.Summary = &value
		if utf8.RuneCountInString(value) > 4000 {
			return CaseUpdateInput{}, errCaseUpdateInput
		}
	}
	if input.Status != nil {
		value := strings.TrimSpace(*input.Status)
		input.Status = &value
		if value != CaseStatusOpen && value != CaseStatusClosed && value != CaseStatusArchived {
			return CaseUpdateInput{}, errCaseUpdateInput
		}
	}
	return input, nil
}

func normalizeCaseEventInput(input CaseEventInput) (CaseEventInput, error) {
	input.Action = strings.TrimSpace(input.Action)
	input.Note = strings.TrimSpace(input.Note)
	input.Actor = normalizeActor(input.Actor)
	if (input.Action != "noted" && input.Action != "conclusion") ||
		input.Note == "" || utf8.RuneCountInString(input.Note) > 4000 ||
		input.Actor == "" {
		return CaseEventInput{}, errCaseEventInput
	}
	return input, nil
}

func normalizeCaseReferenceInput(input CaseReferenceInput) (CaseReferenceInput, error) {
	input.Kind = strings.TrimSpace(input.Kind)
	input.EvidenceEventID = strings.TrimSpace(input.EvidenceEventID)
	input.BatchID = strings.TrimSpace(input.BatchID)
	input.Label = strings.TrimSpace(input.Label)
	input.Actor = normalizeActor(input.Actor)
	if input.Actor == "" || utf8.RuneCountInString(input.Label) > 200 {
		return CaseReferenceInput{}, errCaseReferenceInput
	}
	switch input.Kind {
	case CaseReferenceEvidence:
		if input.EvidenceEventID == "" || len(input.EvidenceEventID) > 128 ||
			input.BatchID != "" || input.AlertID != 0 {
			return CaseReferenceInput{}, errCaseReferenceInput
		}
	case CaseReferenceBatch:
		if input.BatchID == "" || len(input.BatchID) > 128 ||
			input.EvidenceEventID != "" || input.AlertID != 0 {
			return CaseReferenceInput{}, errCaseReferenceInput
		}
	case CaseReferenceAlert:
		if input.AlertID <= 0 || input.EvidenceEventID != "" || input.BatchID != "" {
			return CaseReferenceInput{}, errCaseReferenceInput
		}
	default:
		return CaseReferenceInput{}, errCaseReferenceInput
	}
	return input, nil
}

func normalizeActor(actor string) string {
	return truncate(strings.TrimSpace(actor), 64)
}
