// Package telegramchat reads chats and messages from authorized Telegram sessions.
package telegramchat

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ThanatosXingYu/TeleNexux/internal/accountproxy"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

var (
	ErrNotConfigured   = errors.New("Telegram chat service is not configured")
	ErrSessionMissing  = errors.New("Telegram account session is missing")
	ErrSessionInvalid  = errors.New("Telegram account session is invalid")
	ErrPeerNotFound    = errors.New("Telegram chat was not found")
	ErrFloodWait       = errors.New("Telegram request is rate limited")
	ErrTimeout         = errors.New("Telegram request timed out")
	ErrTelegram        = errors.New("Telegram request failed")
	ErrDeleteRejected  = errors.New("Telegram rejected the message deletion")
	ErrDeleteForbidden = errors.New("Telegram forbids the message deletion")
	ErrDeleteFailed    = errors.New("Telegram message deletion failed")
	ErrNoMediaPreview  = errors.New("Telegram media has no safe preview")
)

type FloodWaitError struct {
	Wait time.Duration
}

func (e *FloodWaitError) Error() string {
	return fmt.Sprintf("%s: retry after %s", ErrFloodWait, e.Wait)
}

func (e *FloodWaitError) Unwrap() error {
	return ErrFloodWait
}

type Chat struct {
	ID          string     `json:"id"`
	Type        string     `json:"type"`
	PeerID      int64      `json:"peer_id"`
	Title       string     `json:"title"`
	Username    string     `json:"username,omitempty"`
	Preview     string     `json:"preview"`
	LastMessage *time.Time `json:"last_message_at,omitempty"`
	UnreadCount int        `json:"unread_count"`
	Pinned      bool       `json:"pinned"`
	HasAvatar   bool       `json:"has_avatar"`
}

type ChatPage struct {
	Items []Chat `json:"items"`
	Total int    `json:"total"`
	Limit int    `json:"limit"`
}

type Message struct {
	ID        int             `json:"id"`
	Sender    string          `json:"sender"`
	SenderID  int64           `json:"sender_id,omitempty"`
	Text      string          `json:"text"`
	MediaType string          `json:"media_type,omitempty"`
	Media     *MediaReference `json:"media,omitempty"`
	SentAt    time.Time       `json:"sent_at"`
	Outgoing  bool            `json:"outgoing"`
	Direction string          `json:"direction,omitempty"`
	Service   bool            `json:"service,omitempty"`
}

type MediaReference struct {
	Type     string `json:"type,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Visual   bool   `json:"visual,omitempty"`
	Preview  bool   `json:"preview,omitempty"`
	Playable bool   `json:"playable,omitempty"`
	MimeType string `json:"mime_type,omitempty"`
	FileName string `json:"file_name,omitempty"`
	Duration int    `json:"duration,omitempty"`
	Size     int64  `json:"size,omitempty"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	Spoiler  bool   `json:"spoiler,omitempty"`
	Video    bool   `json:"video,omitempty"`
	Voice    bool   `json:"voice,omitempty"`
	Round    bool   `json:"round,omitempty"`

	// Metadata needed only for local evidence indexing. These fields are never
	// serialized to the browser and do not contain reusable Telegram locators.
	ID            int64  `json:"-"`
	DCID          int    `json:"-"`
	AccessHash    int64  `json:"-"`
	FileReference []byte `json:"-"`
	ThumbSize     string `json:"-"`
}

type MediaPreview struct {
	Data        []byte
	ContentType string
}

type MessagePage struct {
	Items        []Message `json:"items"`
	Total        int       `json:"total"`
	Limit        int       `json:"limit"`
	NextBeforeID int       `json:"next_before_id,omitempty"`
	NextSinceID  int       `json:"next_since_id,omitempty"`
	HasMore      bool      `json:"has_more,omitempty"`
	LatestItems  []Message `json:"latest_items,omitempty"`
}

type CachedConversation struct {
	Items        []Message `json:"items"`
	NextBeforeID int       `json:"next_before_id,omitempty"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type cachedConversation struct {
	page      MessagePage
	updatedAt time.Time
}

const (
	conversationCacheTTL   = 30 * time.Minute
	conversationCacheLimit = 64
	conversationCacheItems = 300
	maxIncrementalPages    = 20
)

type MessageQuery struct {
	BeforeID int
	SinceID  int
	Limit    int
}

// DeletionNotice carries the minimum stable fields from a Telegram deletion
// update. An unknown peer type means the update did not identify a chat.
type DeletionNotice struct {
	AccountID  int64  `json:"account_id"`
	PeerType   string `json:"peer_type"`
	PeerID     int64  `json:"peer_id"`
	MessageIDs []int  `json:"message_ids"`
}

type Service struct {
	appID            int
	appHash          string
	sessionDirectory string
	operationTimeout time.Duration

	ctx    context.Context
	cancel context.CancelFunc

	workersMu sync.Mutex
	workers   map[int64]*accountWorker
	workersWG sync.WaitGroup
	closing   bool
	closeOnce sync.Once

	listenerMu sync.RWMutex
	listeners  map[int64]ListenerStatus
	updates    chan int64
	deletions  chan DeletionNotice

	deletionsMu     sync.Mutex
	deletionsClosed bool
	deletionWake    chan struct{}
	deletionPending []DeletionNotice
	deletionDone    chan struct{}

	peerMu    sync.RWMutex
	peers     map[string]cachedPeer
	avatarMu  sync.RWMutex
	avatars   map[string]cachedAvatar
	mediaMu   sync.RWMutex
	media     map[string]cachedMediaPreview
	historyMu sync.RWMutex
	history   map[string]cachedConversation

	proxyProvider accountproxy.DialProvider
}

func (s *Service) ValidateSession(ctx context.Context, accountID int64) error {
	if s == nil {
		return ErrNotConfigured
	}
	return s.withClient(ctx, accountID, func(ctx context.Context, client *telegram.Client) error {
		_, err := client.Self(ctx)
		return err
	})
}

// InspectSession verifies the Telegram authorization and returns fresh profile
// metadata so account refreshes can update the local projection atomically.
func (s *Service) InspectSession(ctx context.Context, accountID int64) (Profile, error) {
	return s.CurrentProfile(ctx, accountID)
}

// DeleteSession removes the local authorization files for an account without
// changing the Telegram account itself.
func (s *Service) DeleteSession(accountID int64) error {
	if s == nil {
		return ErrNotConfigured
	}
	if accountID <= 0 {
		return ErrSessionMissing
	}
	s.ResetAccount(accountID)
	path := filepath.Join(s.sessionDirectory, "accounts", fmt.Sprintf("%d.session", accountID))
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect Telegram account session: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refuse to delete unsafe Telegram session path")
	}
	for _, candidate := range []string{path + ".device", path} {
		if err := os.Remove(candidate); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("delete Telegram session file: %w", err)
		}
	}
	return nil
}

func NewService(appID int, appHash, sessionDirectory string) (*Service, error) {
	return NewServiceWithProxy(appID, appHash, sessionDirectory, nil)
}

func NewServiceWithProxy(
	appID int,
	appHash string,
	sessionDirectory string,
	proxyProvider accountproxy.DialProvider,
) (*Service, error) {
	if appID <= 0 || strings.TrimSpace(appHash) == "" {
		return nil, ErrNotConfigured
	}
	sessionDirectory = strings.TrimSpace(sessionDirectory)
	if sessionDirectory == "" {
		return nil, errors.New("Telegram session directory must not be empty")
	}
	ctx, cancel := context.WithCancel(context.Background())
	service := &Service{
		appID:            appID,
		appHash:          strings.TrimSpace(appHash),
		sessionDirectory: sessionDirectory,
		operationTimeout: 30 * time.Second,
		ctx:              ctx,
		cancel:           cancel,
		workers:          make(map[int64]*accountWorker),
		listeners:        make(map[int64]ListenerStatus),
		updates:          make(chan int64, 64),
		deletions:        make(chan DeletionNotice, 64),
		peers:            make(map[string]cachedPeer),
		avatars:          make(map[string]cachedAvatar),
		media:            make(map[string]cachedMediaPreview),
		history:          make(map[string]cachedConversation),
		proxyProvider:    proxyProvider,
		deletionWake:     make(chan struct{}, 1),
		deletionDone:     make(chan struct{}),
	}
	go service.deliverDeletionNotices()
	return service, nil
}

func (s *Service) Chats(ctx context.Context, accountID int64, limit int) (ChatPage, error) {
	if s == nil {
		return ChatPage{}, ErrNotConfigured
	}
	limit = normalizeLimit(limit)
	var page ChatPage
	err := s.withClient(ctx, accountID, func(ctx context.Context, client *telegram.Client) error {
		result, err := client.API().MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
			OffsetPeer: &tg.InputPeerEmpty{},
			Limit:      limit,
		})
		if err != nil {
			return err
		}
		s.cacheDialogsResult(accountID, result, time.Now())
		page, err = mapDialogs(result, limit)
		return err
	})
	if err != nil {
		return ChatPage{}, err
	}
	return page, nil
}

func (s *Service) Messages(
	ctx context.Context,
	accountID int64,
	peerType string,
	peerID int64,
	query MessageQuery,
) (MessagePage, error) {
	if s == nil {
		return MessagePage{}, ErrNotConfigured
	}
	if peerID <= 0 || query.BeforeID < 0 || query.SinceID < 0 ||
		(query.BeforeID > 0 && query.SinceID > 0) {
		return MessagePage{}, ErrPeerNotFound
	}
	query.Limit = normalizeLimit(query.Limit)
	var page MessagePage
	err := s.withClient(ctx, accountID, func(ctx context.Context, client *telegram.Client) error {
		inputPeer, err := s.resolveInputPeer(ctx, client.API(), accountID, peerType, peerID)
		if err != nil {
			return err
		}
		selfID, selfName, err := selfIdentity(ctx, client)
		if err != nil {
			return err
		}
		fetch := func(beforeID, limit int) (MessagePage, error) {
			result, err := client.API().MessagesGetHistory(
				ctx,
				messageHistoryRequest(inputPeer, beforeID, limit),
			)
			if err != nil {
				return MessagePage{}, err
			}
			s.cacheMessagesResult(accountID, result, time.Now())
			return mapMessages(result, limit, selfID, selfName)
		}
		if query.SinceID == 0 {
			page, err = fetch(query.BeforeID, query.Limit)
			return err
		}
		page, err = readIncrementalMessages(ctx, query, fetch)
		return err
	})
	if err != nil {
		return MessagePage{}, err
	}
	if query.BeforeID == 0 {
		if query.SinceID > 0 {
			s.mergeConversationCache(accountID, peerType, peerID, page, time.Now())
		} else {
			s.writeConversationCache(accountID, peerType, peerID, page, time.Now())
		}
	}
	return page, nil
}

func readIncrementalMessages(
	ctx context.Context,
	query MessageQuery,
	fetch func(beforeID, limit int) (MessagePage, error),
) (MessagePage, error) {
	var (
		items      []Message
		latest     MessagePage
		oldestID   int
		cursor     = query.SinceID
		hasMore    bool
		pagesRead  int
		latestRead bool
	)
	for pagesRead < maxIncrementalPages {
		if err := ctx.Err(); err != nil {
			return MessagePage{}, err
		}
		beforeID := 0
		if latestRead {
			if oldestID == 0 {
				break
			}
			beforeID = oldestID
		}
		batch, err := fetch(beforeID, query.Limit)
		if err != nil {
			return MessagePage{}, err
		}
		pagesRead++
		if !latestRead {
			latest = batch
			latestRead = true
		}
		if len(batch.Items) == 0 {
			break
		}
		newer := make([]Message, 0, len(batch.Items))
		oldestID = 0
		for _, message := range batch.Items {
			if oldestID == 0 || message.ID < oldestID {
				oldestID = message.ID
			}
			if message.ID <= query.SinceID {
				continue
			}
			if message.ID > cursor {
				cursor = message.ID
			}
			newer = append(newer, message)
		}
		items = append(items, newer...)
		// A short page is not proof that every incremental gap is filled:
		// the authoritative latest window can be shorter than the request
		// while messages older than since_id still exist.
		if oldestID <= query.SinceID {
			break
		}
		if pagesRead >= maxIncrementalPages && oldestID > query.SinceID {
			hasMore = true
			break
		}
	}
	items = mergeMessageItems(items)
	latestWindow := mergeMessageItems(latest.Items)
	latest.Items = items
	latest.LatestItems = latestWindow
	latest.Total = len(items)
	latest.Limit = query.Limit
	latest.NextBeforeID = 0
	if hasMore {
		latest.NextBeforeID = oldestID
	}
	latest.NextSinceID = cursor
	latest.HasMore = hasMore
	if len(items) == 0 {
		latest.NextSinceID = query.SinceID
	}
	return latest, nil
}

func mergeMessageItems(groups ...[]Message) []Message {
	byID := make(map[int]Message)
	for _, items := range groups {
		for _, item := range items {
			if item.ID > 0 {
				byID[item.ID] = item
			}
		}
	}
	merged := make([]Message, 0, len(byID))
	for _, item := range byID {
		merged = append(merged, item)
	}
	sort.Slice(merged, func(i, j int) bool {
		return merged[i].ID > merged[j].ID
	})
	return merged
}

func (s *Service) mergeConversationCache(
	accountID int64,
	peerType string,
	peerID int64,
	page MessagePage,
	at time.Time,
) {
	key := conversationCacheKey(accountID, peerType, peerID)
	s.historyMu.Lock()
	cached, ok := s.history[key]
	if !ok {
		s.historyMu.Unlock()
		s.writeConversationCache(accountID, peerType, peerID, page, at)
		return
	}
	merged := mergeMessageItems(cached.page.Items, page.Items, page.LatestItems)
	if len(merged) > conversationCacheItems {
		merged = merged[:conversationCacheItems]
	}
	nextBefore := cached.page.NextBeforeID
	if len(page.Items) > 0 && page.NextBeforeID > 0 {
		nextBefore = page.NextBeforeID
	}
	cached.page = MessagePage{
		Items:        merged,
		Total:        len(merged),
		Limit:        page.Limit,
		NextBeforeID: nextBefore,
	}
	cached.updatedAt = at.UTC()
	s.history[key] = cached
	s.historyMu.Unlock()
}

func selfIdentity(ctx context.Context, client *telegram.Client) (int64, string, error) {
	if self, err := client.Self(ctx); err == nil && self.GetID() > 0 {
		return self.GetID(), userDisplayName(self), nil
	}
	all, err := client.API().UsersGetUsers(ctx, []tg.InputUserClass{&tg.InputUserSelf{}})
	if err != nil {
		return 0, "", err
	}
	for _, item := range all {
		if self, ok := item.(*tg.User); ok && self.GetID() > 0 {
			return self.GetID(), userDisplayName(self), nil
		}
	}
	return 0, "", ErrTelegram
}

func messageHistoryRequest(
	peer tg.InputPeerClass,
	beforeID int,
	limit int,
) *tg.MessagesGetHistoryRequest {
	addOffset := 0
	if beforeID > 0 {
		addOffset = -1
	}
	return &tg.MessagesGetHistoryRequest{
		Peer:      peer,
		OffsetID:  beforeID,
		AddOffset: addOffset,
		Limit:     limit,
	}
}

func (s *Service) CachedConversation(
	accountID int64,
	peerType string,
	peerID int64,
) (CachedConversation, bool) {
	if s == nil || accountID <= 0 || peerID <= 0 {
		return CachedConversation{}, false
	}
	s.historyMu.RLock()
	cached, ok := s.history[conversationCacheKey(accountID, peerType, peerID)]
	s.historyMu.RUnlock()
	if !ok {
		return CachedConversation{}, false
	}
	if !cached.updatedAt.IsZero() && time.Since(cached.updatedAt) > conversationCacheTTL {
		s.historyMu.Lock()
		key := conversationCacheKey(accountID, peerType, peerID)
		if current, exists := s.history[key]; exists && current.updatedAt.Equal(cached.updatedAt) {
			delete(s.history, key)
		}
		s.historyMu.Unlock()
		return CachedConversation{}, false
	}
	items := append([]Message(nil), cached.page.Items...)
	return CachedConversation{
		Items:        items,
		NextBeforeID: cached.page.NextBeforeID,
		UpdatedAt:    cached.updatedAt,
	}, true
}

func (s *Service) RemoveCachedMessages(
	accountID int64,
	peerType string,
	peerID int64,
	messageIDs []int,
) {
	if s == nil || accountID <= 0 || peerID <= 0 {
		return
	}
	removed := make(map[int]struct{}, len(messageIDs))
	for _, id := range messageIDs {
		if id > 0 {
			removed[id] = struct{}{}
		}
	}
	s.historyMu.Lock()
	defer s.historyMu.Unlock()
	key := conversationCacheKey(accountID, peerType, peerID)
	cached, ok := s.history[key]
	if !ok {
		return
	}
	items := make([]Message, 0, len(cached.page.Items))
	for _, message := range cached.page.Items {
		if _, deleted := removed[message.ID]; !deleted {
			items = append(items, message)
		}
	}
	cached.page.Items = items
	cached.updatedAt = time.Now()
	s.history[key] = cached
}

func (s *Service) writeConversationCache(
	accountID int64,
	peerType string,
	peerID int64,
	page MessagePage,
	at time.Time,
) {
	items := make([]Message, len(page.Items))
	copy(items, page.Items)
	page.Items = items
	s.historyMu.Lock()
	now := at.UTC()
	for key, cached := range s.history {
		if !cached.updatedAt.IsZero() && now.Sub(cached.updatedAt) > conversationCacheTTL {
			delete(s.history, key)
		}
	}
	if len(page.Items) > conversationCacheItems {
		page.Items = append([]Message(nil), page.Items[len(page.Items)-conversationCacheItems:]...)
	}
	if _, exists := s.history[conversationCacheKey(accountID, peerType, peerID)]; !exists &&
		len(s.history) >= conversationCacheLimit {
		var oldestKey string
		var oldestAt time.Time
		for key, cached := range s.history {
			if oldestKey == "" || cached.updatedAt.Before(oldestAt) {
				oldestKey = key
				oldestAt = cached.updatedAt
			}
		}
		delete(s.history, oldestKey)
	}
	s.history[conversationCacheKey(accountID, peerType, peerID)] = cachedConversation{
		page:      page,
		updatedAt: now,
	}
	s.historyMu.Unlock()
}

func conversationCacheKey(accountID int64, peerType string, peerID int64) string {
	return fmt.Sprintf("%d:%s:%d", accountID, strings.TrimSpace(peerType), peerID)
}

func (s *Service) withClient(
	ctx context.Context,
	accountID int64,
	run func(context.Context, *telegram.Client) error,
) error {
	if s == nil {
		return ErrNotConfigured
	}
	if _, err := s.sessionPath(accountID); err != nil {
		return err
	}
	worker, err := s.accountWorker(accountID)
	if err != nil {
		return err
	}
	operationCtx, cancel := context.WithTimeout(ctx, s.operationTimeout)
	defer cancel()
	return worker.submit(operationCtx, run)
}

func isInvalidSessionError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToUpper(err.Error())
	for _, marker := range []string{
		"AUTH_KEY_UNREGISTERED",
		"AUTH_KEY_INVALID",
		"AUTH_KEY_NOT_FOUND",
		"AUTH_KEY_DUPLICATED",
		"AUTH_BYTES_INVALID",
		"SESSION_REVOKED",
		"SESSION_EXPIRED",
		"SESSION_PASSWORD_NEEDED",
		"USER_DEACTIVATED",
	} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

func (s *Service) sessionPath(accountID int64) (string, error) {
	if accountID <= 0 {
		return "", ErrSessionMissing
	}
	path := filepath.Join(s.sessionDirectory, "accounts", fmt.Sprintf("%d.session", accountID))
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrSessionMissing
	}
	if err != nil {
		return "", fmt.Errorf("inspect Telegram account session: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", ErrSessionMissing
	}
	return path, nil
}

func normalizeLimit(limit int) int {
	if limit <= 0 {
		return 50
	}
	if limit > 100 {
		return 100
	}
	return limit
}

// ResetAccount closes the account's active Telegram connection so a newly
// authorized session can be opened safely by the next request.
func (s *Service) ResetAccount(accountID int64) {
	if s == nil || accountID <= 0 {
		return
	}
	s.workersMu.Lock()
	worker := s.workers[accountID]
	delete(s.workers, accountID)
	s.workersMu.Unlock()
	if worker == nil {
		return
	}
	worker.cancel()
	<-worker.exited
}

// Close stops all account workers and waits for their connections to exit.
func (s *Service) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		s.workersMu.Lock()
		s.closing = true
		s.cancel()
		s.workersMu.Unlock()
		s.workersWG.Wait()
		s.deletionsMu.Lock()
		s.deletionsClosed = true
		s.deletionsMu.Unlock()
		<-s.deletionDone
	})
}

// Updates emits an account ID when a message-related Telegram update is
// observed. Events are coalesced by consumers and never contain message data.
func (s *Service) Updates() <-chan int64 {
	if s == nil {
		return nil
	}
	return s.updates
}

// Deletions emits a deletion notice without message content or reusable
// Telegram file locators. Consumers persist notices before resolving them.
func (s *Service) Deletions() <-chan DeletionNotice {
	if s == nil {
		return nil
	}
	return s.deletions
}

// ListenerStatuses returns connection and real-time update health by account.
func (s *Service) ListenerStatuses() []ListenerStatus {
	if s == nil {
		return nil
	}
	s.listenerMu.RLock()
	items := make([]ListenerStatus, 0, len(s.listeners))
	queuedDeletions := len(s.deletions)
	s.deletionsMu.Lock()
	queuedDeletions += len(s.deletionPending)
	s.deletionsMu.Unlock()
	for _, item := range s.listeners {
		item.QueuedEvents = len(s.updates)
		item.QueuedDeletionEvents = queuedDeletions
		items = append(items, item)
	}
	s.listenerMu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		return items[i].AccountID < items[j].AccountID
	})
	return items
}
