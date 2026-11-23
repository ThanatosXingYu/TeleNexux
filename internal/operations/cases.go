package operations

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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
	Case       Case            `json:"case"`
	Events     []CaseEvent     `json:"events"`
	References []CaseReference `json:"references"`
}

type CaseMutation struct {
	Case      Case           `json:"case"`
	Reference *CaseReference `json:"reference,omitempty"`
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
	return CaseDetail{Case: item, Events: events, References: references}, nil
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
SELECT r.id, r.case_id, r.kind, r.evidence_event_id, r.batch_id,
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
SELECT id, batch_id, account_id, peer_type, peer_id, message_id
FROM monitor_alerts WHERE id = ?`, input.AlertID,
		).Scan(
			&item.AlertID,
			&item.BatchID,
			&item.AccountID,
			&item.PeerType,
			&item.PeerID,
			&item.MessageID,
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
