package operations

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	CorrelationLink    = "link"
	CorrelationDomain  = "domain"
	CorrelationSender  = "sender"
	CorrelationContent = "content"
	CorrelationCrypto  = "crypto_address"

	correlationMessageLimit = 5000
	correlationSourceLimit  = 20
	correlationCaveat       = "关联结果仅用于发现线索，不代表账号属于同一自然人或组织；链接、域名、发送者显示名、相同文本及链上地址均可能存在误报。链上地址仅代表格式和重复出现，不推断归属、资金关系或风险等级。"
)

var correlationURLPattern = regexp.MustCompile("(?i)https?://[^\\s<>\"'`]+")

var (
	ErrInvalidCorrelationQuery       = errors.New("invalid correlation query")
	ErrInvalidCorrelationDisposition = errors.New("invalid correlation disposition")
	ErrCorrelationGroupNotFound      = errors.New("correlation group not found")
	ErrCorrelationVersionConflict    = errors.New("correlation disposition version conflict")
)

const (
	CorrelationMatcherVersion = 1

	CorrelationPending  = "pending"
	CorrelationReviewed = "reviewed"
	CorrelationIgnored  = "ignored"
	CorrelationRecheck  = "recheck"
)

type CorrelationQuery struct {
	Days  int
	Types []string
	Limit int
}

type CorrelationSource struct {
	BatchID       string    `json:"batch_id,omitempty"`
	AccountID     int64     `json:"account_id"`
	PeerType      string    `json:"peer_type"`
	PeerID        int64     `json:"peer_id"`
	PeerTitle     string    `json:"peer_title"`
	MessageID     int       `json:"message_id"`
	Sender        string    `json:"sender"`
	TextPreview   string    `json:"text_preview"`
	SentAt        time.Time `json:"sent_at"`
	EvidenceID    string    `json:"evidence_event_id"`
	ContentSHA256 string    `json:"content_sha256"`
}

type CorrelationGroup struct {
	ID               string                  `json:"id"`
	Type             string                  `json:"type"`
	MatcherVersion   int                     `json:"matcher_version"`
	Match            string                  `json:"match"`
	Confidence       float64                 `json:"confidence"`
	ConfidenceLabel  string                  `json:"confidence_label"`
	ConfidenceReason string                  `json:"confidence_reason"`
	Network          string                  `json:"network,omitempty"`
	NetworkLabel     string                  `json:"network_label,omitempty"`
	ExplorerURL      string                  `json:"explorer_url,omitempty"`
	AccountCount     int                     `json:"account_count"`
	SourceCount      int                     `json:"source_count"`
	Sources          []CorrelationSource     `json:"sources"`
	SourcesTruncated bool                    `json:"sources_truncated"`
	Disposition      *CorrelationDisposition `json:"disposition,omitempty"`
}

type CorrelationDisposition struct {
	Version        int       `json:"version"`
	MatcherVersion int       `json:"matcher_version"`
	Status         string    `json:"status"`
	Note           string    `json:"note"`
	DisposedBy     string    `json:"disposed_by"`
	DisposedAt     time.Time `json:"disposed_at"`
}

type CorrelationDispositionInput struct {
	GroupID         string
	Type            string
	Days            int
	ExpectedVersion int
	MatcherVersion  int
	Status          string
	Note            string
}

type CorrelationAnalysis struct {
	WindowDays    int                `json:"window_days"`
	Since         time.Time          `json:"since"`
	AnalyzedAt    time.Time          `json:"analyzed_at"`
	MessageCount  int                `json:"message_count"`
	MessageLimit  int                `json:"message_limit"`
	Truncated     bool               `json:"truncated"`
	Types         []string           `json:"types"`
	TotalGroups   int                `json:"total_groups"`
	Groups        []CorrelationGroup `json:"groups"`
	GoverningNote string             `json:"governing_note"`
}

type correlationMessage struct {
	CorrelationSource
	Text string
}

type correlationAccumulator struct {
	group    CorrelationGroup
	accounts map[int64]struct{}
}

type correlationMatch struct {
	kind         string
	key          string
	display      string
	confidence   float64
	label        string
	reason       string
	network      string
	networkLabel string
	explorerURL  string
}

func (s *Service) AnalyzeCorrelations(
	ctx context.Context,
	input CorrelationQuery,
) (CorrelationAnalysis, error) {
	return s.analyzeCorrelations(ctx, input, true)
}

func (s *Service) analyzeCorrelations(
	ctx context.Context,
	input CorrelationQuery,
	includeDispositions bool,
) (CorrelationAnalysis, error) {
	windowDays, types, limit, err := normalizeCorrelationQuery(input)
	if err != nil {
		return CorrelationAnalysis{}, err
	}
	now := s.now().UTC()
	since := now.AddDate(0, 0, -windowDays)
	rows, err := s.db.QueryContext(ctx, `
SELECT account_id, peer_type, peer_id, peer_title, message_id, sender, text,
	sent_at, latest_event_id, content_hash,
	COALESCE((SELECT batch_id FROM evidence_events WHERE event_id = latest_event_id), '')
FROM indexed_messages
WHERE deleted_at = '' AND sent_at >= ?
ORDER BY sent_at DESC, account_id, peer_id, message_id
LIMIT ?`,
		since.Format(time.RFC3339Nano),
		correlationMessageLimit+1,
	)
	if err != nil {
		return CorrelationAnalysis{}, fmt.Errorf("load correlation messages: %w", err)
	}
	defer func() { _ = rows.Close() }()
	messages := make([]correlationMessage, 0, correlationMessageLimit)
	truncated := false
	for rows.Next() {
		message, err := scanCorrelationMessage(rows)
		if err != nil {
			return CorrelationAnalysis{}, err
		}
		if len(messages) == correlationMessageLimit {
			truncated = true
			break
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return CorrelationAnalysis{}, fmt.Errorf("iterate correlation messages: %w", err)
	}

	accumulators := accumulateCorrelations(messages, types)
	groups := finalizeCorrelationGroups(accumulators)
	totalGroups := len(groups)
	if len(groups) > limit {
		groups = groups[:limit]
	}
	if includeDispositions {
		if err := s.attachCorrelationDispositions(ctx, groups); err != nil {
			return CorrelationAnalysis{}, err
		}
	}
	return CorrelationAnalysis{
		WindowDays:    windowDays,
		Since:         since,
		AnalyzedAt:    now,
		MessageCount:  len(messages),
		MessageLimit:  correlationMessageLimit,
		Truncated:     truncated,
		Types:         types,
		TotalGroups:   totalGroups,
		Groups:        groups,
		GoverningNote: correlationCaveat,
	}, nil
}

func (s *Service) RecordCorrelationDisposition(
	ctx context.Context,
	input CorrelationDispositionInput,
	actor string,
) (CorrelationDisposition, error) {
	input.GroupID = strings.TrimSpace(input.GroupID)
	if input.GroupID == "" || len(input.GroupID) > 80 {
		return CorrelationDisposition{}, fmt.Errorf(
			"%w: invalid group id",
			ErrInvalidCorrelationDisposition,
		)
	}
	input.Type = strings.ToLower(strings.TrimSpace(input.Type))
	switch input.Type {
	case CorrelationLink, CorrelationDomain, CorrelationSender, CorrelationContent, CorrelationCrypto:
	default:
		return CorrelationDisposition{}, fmt.Errorf(
			"%w: unsupported group type",
			ErrInvalidCorrelationDisposition,
		)
	}
	if input.MatcherVersion != CorrelationMatcherVersion {
		return CorrelationDisposition{}, fmt.Errorf(
			"%w: matcher version is stale",
			ErrInvalidCorrelationDisposition,
		)
	}
	input.Status = strings.ToLower(strings.TrimSpace(input.Status))
	switch input.Status {
	case CorrelationPending, CorrelationReviewed, CorrelationIgnored, CorrelationRecheck:
	default:
		return CorrelationDisposition{}, fmt.Errorf(
			"%w: unsupported status",
			ErrInvalidCorrelationDisposition,
		)
	}
	input.Note = strings.Join(strings.Fields(input.Note), " ")
	if utf8.RuneCountInString(input.Note) > 4000 {
		return CorrelationDisposition{}, fmt.Errorf(
			"%w: note is too long",
			ErrInvalidCorrelationDisposition,
		)
	}
	actor = strings.TrimSpace(actor)
	if actor == "" || utf8.RuneCountInString(actor) > 64 {
		return CorrelationDisposition{}, fmt.Errorf(
			"%w: actor is invalid",
			ErrInvalidCorrelationDisposition,
		)
	}
	if input.Days < 1 || input.Days > 90 {
		return CorrelationDisposition{}, fmt.Errorf(
			"%w: days must be between 1 and 90",
			ErrInvalidCorrelationDisposition,
		)
	}
	analysis, err := s.analyzeCorrelations(ctx, CorrelationQuery{
		Days:  input.Days,
		Types: []string{input.Type},
		Limit: 100,
	}, false)
	if err != nil {
		return CorrelationDisposition{}, err
	}
	validGroup := false
	for _, group := range analysis.Groups {
		if group.ID == input.GroupID && group.Type == input.Type {
			validGroup = true
			break
		}
	}
	if !validGroup {
		return CorrelationDisposition{}, ErrCorrelationGroupNotFound
	}
	if input.ExpectedVersion < 0 {
		return CorrelationDisposition{}, fmt.Errorf(
			"%w: expected version must not be negative",
			ErrInvalidCorrelationDisposition,
		)
	}
	disposedAt := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CorrelationDisposition{}, fmt.Errorf("begin correlation disposition: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var currentVersion int
	if err := tx.QueryRowContext(ctx, `
SELECT COALESCE(MAX(version), 0)
FROM correlation_dispositions
WHERE group_id = ? AND matcher_version = ?`,
		input.GroupID,
		input.MatcherVersion,
	).Scan(&currentVersion); err != nil {
		return CorrelationDisposition{}, fmt.Errorf("read correlation disposition version: %w", err)
	}
	if currentVersion != input.ExpectedVersion {
		return CorrelationDisposition{}, ErrCorrelationVersionConflict
	}
	nextVersion := currentVersion + 1
	if _, err := tx.ExecContext(ctx, `
INSERT INTO correlation_dispositions (
	group_id, group_type, matcher_version, version, status, note, disposed_by, disposed_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		input.GroupID,
		input.Type,
		input.MatcherVersion,
		nextVersion,
		input.Status,
		input.Note,
		actor,
		disposedAt.Format(time.RFC3339Nano),
	); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return CorrelationDisposition{}, ErrCorrelationVersionConflict
		}
		return CorrelationDisposition{}, fmt.Errorf("record correlation disposition: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return CorrelationDisposition{}, fmt.Errorf("commit correlation disposition: %w", err)
	}
	return CorrelationDisposition{
		Version:        nextVersion,
		MatcherVersion: input.MatcherVersion,
		Status:         input.Status,
		Note:           input.Note,
		DisposedBy:     actor,
		DisposedAt:     disposedAt,
	}, nil
}

func (s *Service) attachCorrelationDispositions(
	ctx context.Context,
	groups []CorrelationGroup,
) error {
	if len(groups) == 0 {
		return nil
	}
	ids := make([]any, 0, len(groups))
	placeholders := make([]string, 0, len(groups))
	for _, group := range groups {
		ids = append(ids, group.ID)
		placeholders = append(placeholders, "?")
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT d.group_id, d.matcher_version, d.version, d.status, d.note, d.disposed_by, d.disposed_at
FROM correlation_dispositions d
JOIN (
	SELECT group_id, matcher_version, MAX(version) AS latest_version
	FROM correlation_dispositions
	WHERE group_id IN (`+strings.Join(placeholders, ",")+`)
		AND matcher_version = ?
	GROUP BY group_id, matcher_version
) latest ON latest.group_id = d.group_id
	AND latest.matcher_version = d.matcher_version
	AND latest.latest_version = d.version`,
		append(ids, CorrelationMatcherVersion)...,
	)
	if err != nil {
		return fmt.Errorf("load correlation dispositions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	latest := make(map[string]CorrelationDisposition, len(groups))
	for rows.Next() {
		var (
			groupID     string
			disposition CorrelationDisposition
			disposedAt  string
		)
		if err := rows.Scan(
			&groupID,
			&disposition.MatcherVersion,
			&disposition.Version,
			&disposition.Status,
			&disposition.Note,
			&disposition.DisposedBy,
			&disposedAt,
		); err != nil {
			return fmt.Errorf("scan correlation disposition: %w", err)
		}
		parsed, err := time.Parse(time.RFC3339Nano, disposedAt)
		if err != nil {
			return fmt.Errorf("parse correlation disposition time: %w", err)
		}
		disposition.DisposedAt = parsed
		latest[groupID] = disposition
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate correlation dispositions: %w", err)
	}
	for index := range groups {
		if disposition, ok := latest[groups[index].ID]; ok {
			copy := disposition
			groups[index].Disposition = &copy
		}
	}
	return nil
}

func normalizeCorrelationQuery(
	input CorrelationQuery,
) (int, []string, int, error) {
	if input.Days < 1 {
		input.Days = 30
	}
	if input.Days > 90 {
		input.Days = 90
	}
	input.Limit = normalizeLimit(input.Limit, 50, 100)
	requested := make(map[string]struct{}, len(input.Types))
	for _, value := range input.Types {
		for _, item := range strings.Split(value, ",") {
			item = strings.ToLower(strings.TrimSpace(item))
			if item == "" {
				continue
			}
			switch item {
			case CorrelationLink, CorrelationDomain, CorrelationSender, CorrelationContent, CorrelationCrypto:
				requested[item] = struct{}{}
			default:
				return 0, nil, 0, fmt.Errorf(
					"%w: unsupported correlation type %q",
					ErrInvalidCorrelationQuery,
					item,
				)
			}
		}
	}
	types := make([]string, 0, 5)
	for _, item := range []string{
		CorrelationCrypto,
		CorrelationLink,
		CorrelationContent,
		CorrelationDomain,
		CorrelationSender,
	} {
		if len(requested) == 0 {
			types = append(types, item)
			continue
		}
		if _, ok := requested[item]; ok {
			types = append(types, item)
		}
	}
	return input.Days, types, input.Limit, nil
}

func scanCorrelationMessage(row scanner) (correlationMessage, error) {
	var (
		message correlationMessage
		sentAt  string
	)
	if err := row.Scan(
		&message.AccountID,
		&message.PeerType,
		&message.PeerID,
		&message.PeerTitle,
		&message.MessageID,
		&message.Sender,
		&message.Text,
		&sentAt,
		&message.EvidenceID,
		&message.ContentSHA256,
		&message.BatchID,
	); err != nil {
		return correlationMessage{}, fmt.Errorf("scan correlation message: %w", err)
	}
	message.TextPreview = truncate(strings.Join(strings.Fields(message.Text), " "), 180)
	value, err := time.Parse(time.RFC3339Nano, sentAt)
	if err != nil {
		return correlationMessage{}, fmt.Errorf("parse correlation message time: %w", err)
	}
	message.SentAt = value
	return message, nil
}

func accumulateCorrelations(
	messages []correlationMessage,
	types []string,
) map[string]*correlationAccumulator {
	enabled := make(map[string]struct{}, len(types))
	for _, item := range types {
		enabled[item] = struct{}{}
	}
	accumulators := make(map[string]*correlationAccumulator)
	for _, message := range messages {
		seen := make(map[string]struct{})
		for _, match := range messageCorrelationMatches(message, enabled) {
			groupKey := match.kind + "\x00" + match.key
			if _, exists := seen[groupKey]; exists {
				continue
			}
			seen[groupKey] = struct{}{}
			accumulator := accumulators[groupKey]
			if accumulator == nil {
				accumulator = &correlationAccumulator{
					group: CorrelationGroup{
						ID:               correlationGroupID(groupKey),
						Type:             match.kind,
						MatcherVersion:   CorrelationMatcherVersion,
						Match:            truncate(match.display, 240),
						Confidence:       match.confidence,
						ConfidenceLabel:  match.label,
						ConfidenceReason: match.reason,
						Network:          match.network,
						NetworkLabel:     match.networkLabel,
						ExplorerURL:      match.explorerURL,
					},
					accounts: make(map[int64]struct{}),
				}
				accumulators[groupKey] = accumulator
			}
			accumulator.addSource(message.CorrelationSource)
		}
	}
	return accumulators
}

func (a *correlationAccumulator) addSource(source CorrelationSource) {
	_, alreadySeen := a.accounts[source.AccountID]
	a.accounts[source.AccountID] = struct{}{}
	a.group.SourceCount++
	sources := a.group.Sources
	if len(sources) < correlationSourceLimit {
		a.group.Sources = append(sources, source)
		return
	}
	a.group.SourcesTruncated = true
	if alreadySeen || len(a.accounts) > correlationSourceLimit {
		return
	}
	// Preserve recency within the sample, but leave evidence from each account.
	counts := make(map[int64]int, len(sources))
	for _, item := range sources {
		counts[item.AccountID]++
	}
	for index := len(sources) - 1; index >= 0; index-- {
		if counts[sources[index].AccountID] > 1 {
			copy(sources[index:], sources[index+1:])
			sources[len(sources)-1] = source
			return
		}
	}
}

func messageCorrelationMatches(
	message correlationMessage,
	enabled map[string]struct{},
) []correlationMatch {
	matches := make([]correlationMatch, 0, 5)
	if _, ok := enabled[CorrelationCrypto]; ok {
		for _, address := range extractCryptoAddresses(message.Text) {
			matches = append(matches, correlationMatch{
				kind: CorrelationCrypto, key: cryptoAddressKey(address.Network, address.Address),
				display: address.Address, confidence: 0.85, label: "中高",
				reason:  "不同账号出现同一链上地址；仅说明格式有效且重复出现，不代表地址归属或资金关系。",
				network: address.Network, networkLabel: address.NetworkLabel,
				explorerURL: address.ExplorerURL,
			})
		}
	}
	links, domains := correlationLinks(message.Text)
	if _, ok := enabled[CorrelationLink]; ok {
		for _, link := range links {
			matches = append(matches, correlationMatch{
				kind: CorrelationLink, key: link, display: link,
				confidence: 0.9, label: "高", reason: "不同账号出现同一规范化链接。",
			})
		}
	}
	if _, ok := enabled[CorrelationDomain]; ok {
		for _, domain := range domains {
			matches = append(matches, correlationMatch{
				kind: CorrelationDomain, key: domain, display: domain,
				confidence: 0.55, label: "中", reason: "不同账号出现同一域名，可能只是常用平台。",
			})
		}
	}
	if sender := normalizeCorrelationText(message.Sender); validCorrelationSender(sender) {
		if _, ok := enabled[CorrelationSender]; ok {
			matches = append(matches, correlationMatch{
				kind: CorrelationSender, key: sender, display: strings.TrimSpace(message.Sender),
				confidence: 0.35, label: "低", reason: "仅发送者显示名相同，不能认定为同一用户。",
			})
		}
	}
	if content := normalizeCorrelationText(message.Text); utf8.RuneCountInString(content) >= 20 {
		if _, ok := enabled[CorrelationContent]; ok {
			matches = append(matches, correlationMatch{
				kind: CorrelationContent, key: truncate(content, 4000), display: truncate(content, 160),
				confidence: 0.75, label: "中高", reason: "不同账号出现相同文本，可能是转发或重复内容。",
			})
		}
	}
	return matches
}

func correlationLinks(text string) ([]string, []string) {
	links := make([]string, 0, 2)
	domains := make([]string, 0, 2)
	seenLinks := make(map[string]struct{})
	seenDomains := make(map[string]struct{})
	for _, raw := range correlationURLPattern.FindAllString(text, -1) {
		normalized, domain := normalizeCorrelationURL(raw)
		if normalized == "" || domain == "" {
			continue
		}
		if _, exists := seenLinks[normalized]; !exists {
			seenLinks[normalized] = struct{}{}
			links = append(links, normalized)
		}
		if _, exists := seenDomains[domain]; !exists {
			seenDomains[domain] = struct{}{}
			domains = append(domains, domain)
		}
	}
	return links, domains
}

func normalizeCorrelationURL(raw string) (string, string) {
	raw = strings.TrimRight(strings.TrimSpace(raw), ".,;:!?)]}，。；：！？、")
	if raw == "" || len(raw) > 2048 {
		return "", ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", ""
	}
	host := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
	if host == "" {
		return "", ""
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = host
	parsed.Fragment = ""
	query := parsed.Query()
	for key := range query {
		lower := strings.ToLower(key)
		if strings.HasPrefix(lower, "utm_") ||
			lower == "fbclid" || lower == "gclid" ||
			lower == "yclid" || lower == "mc_cid" || lower == "mc_eid" {
			query.Del(key)
		}
	}
	parsed.RawQuery = query.Encode()
	return parsed.String(), host
}

func normalizeCorrelationText(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
}

func validCorrelationSender(value string) bool {
	if utf8.RuneCountInString(value) < 4 {
		return false
	}
	switch strings.ToLower(value) {
	case "未知用户", "系统", "unknown", "system":
		return false
	}
	return true
}

func finalizeCorrelationGroups(
	accumulators map[string]*correlationAccumulator,
) []CorrelationGroup {
	groups := make([]CorrelationGroup, 0, len(accumulators))
	for _, accumulator := range accumulators {
		if len(accumulator.accounts) < 2 {
			continue
		}
		group := accumulator.group
		group.AccountCount = len(accumulator.accounts)
		groups = append(groups, group)
	}
	sort.Slice(groups, func(left, right int) bool {
		if groups[left].Confidence != groups[right].Confidence {
			return groups[left].Confidence > groups[right].Confidence
		}
		if groups[left].AccountCount != groups[right].AccountCount {
			return groups[left].AccountCount > groups[right].AccountCount
		}
		if groups[left].SourceCount != groups[right].SourceCount {
			return groups[left].SourceCount > groups[right].SourceCount
		}
		if groups[left].Type != groups[right].Type {
			return groups[left].Type < groups[right].Type
		}
		return groups[left].Match < groups[right].Match
	})
	return groups
}

func correlationGroupID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:12])
}
