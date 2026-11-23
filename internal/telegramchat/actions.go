package telegramchat

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/downloader"
	"github.com/gotd/td/telegram/thumbnail"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

const (
	peerCacheTTL      = time.Hour
	avatarCacheTTL    = 15 * time.Minute
	maxAvatarBytes    = 5 << 20
	avatarThumbWidth  = 160
	mediaCacheTTL     = 15 * time.Minute
	mediaCacheEntries = 64
	mediaCacheBytes   = 128 << 20
	maxMediaBytes     = 5 << 20
	mediaPreviewWidth = 640
	maxMessageAction  = 100
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{5,32}$`)

var (
	ErrInvalidInput = errors.New("invalid Telegram chat input")
	ErrNoAvatar     = errors.New("Telegram peer has no avatar")
)

type Profile struct {
	ID          int64         `json:"id"`
	Type        string        `json:"type"`
	PhoneNumber string        `json:"phone_number,omitempty"`
	Username    string        `json:"username"`
	DisplayName string        `json:"display_name"`
	FirstName   string        `json:"first_name,omitempty"`
	LastName    string        `json:"last_name,omitempty"`
	Bio         string        `json:"bio"`
	CanEdit     bool          `json:"can_edit"`
	HasAvatar   bool          `json:"has_avatar"`
	IsSelf      bool          `json:"is_self,omitempty"`
	Presence    *UserPresence `json:"presence,omitempty"`
}

type UserPresence struct {
	State             string     `json:"state"`
	LastSeenAt        *time.Time `json:"last_seen_at,omitempty"`
	OnlineUntil       *time.Time `json:"online_until,omitempty"`
	PrivacyRestricted bool       `json:"privacy_restricted,omitempty"`
}

type UpdateProfileInput struct {
	FirstName   string  `json:"first_name"`
	LastName    string  `json:"last_name"`
	DisplayName string  `json:"display_name"`
	Username    *string `json:"username"`
	Bio         string  `json:"bio"`
}

type Avatar struct {
	Data        []byte
	ContentType string
}

type cachedPeer struct {
	peer      tg.InputPeerClass
	expiresAt time.Time
}

type cachedAvatar struct {
	avatar    Avatar
	expiresAt time.Time
}

type cachedMediaPreview struct {
	preview   MediaPreview
	expiresAt time.Time
}

func (s *Service) SearchChats(
	ctx context.Context,
	accountID int64,
	query string,
	limit int,
) (ChatPage, error) {
	if s == nil {
		return ChatPage{}, ErrNotConfigured
	}
	query = normalizeSearchQuery(query)
	if query == "" || utf8.RuneCountInString(query) > 64 {
		return ChatPage{}, fmt.Errorf("%w: search query must contain 1 to 64 characters", ErrInvalidInput)
	}
	limit = normalizeLimit(limit)
	if limit > 50 {
		limit = 50
	}

	var page ChatPage
	err := s.withClient(ctx, accountID, func(ctx context.Context, client *telegram.Client) error {
		localChats := make([]Chat, 0, limit)
		dialogs, dialogsErr := client.API().MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
			OffsetPeer: &tg.InputPeerEmpty{},
			Limit:      100,
		})
		if dialogsErr == nil {
			s.cacheDialogsResult(accountID, dialogs, time.Now())
			localPage, mapErr := mapDialogs(dialogs, 100)
			if mapErr == nil {
				localChats = filterSearchChats(localPage.Items, query, limit)
			}
		}

		result, err := client.API().ContactsSearch(ctx, &tg.ContactsSearchRequest{
			Q:     query,
			Limit: limit,
		})
		if err != nil {
			if len(localChats) > 0 {
				page = ChatPage{Items: localChats, Total: len(localChats), Limit: limit}
				return nil
			}
			if dialogsErr != nil {
				return dialogsErr
			}
			return err
		}
		now := time.Now()
		s.cachePeerLists(accountID, result.Users, result.Chats, now)
		users := make(map[int64]*tg.User, len(result.Users))
		for _, item := range result.Users {
			if user, ok := item.(*tg.User); ok {
				users[user.GetID()] = user
			}
		}
		chats := make(map[int64]tg.ChatClass, len(result.Chats))
		for _, item := range result.Chats {
			switch chat := item.(type) {
			case *tg.Chat:
				chats[chat.GetID()] = chat
			case *tg.Channel:
				chats[chat.GetID()] = chat
			}
		}

		items := append([]Chat(nil), localChats...)
		seen := make(map[string]struct{}, len(items)+len(result.Results))
		for _, item := range items {
			seen[item.ID] = struct{}{}
		}
		for _, rawPeer := range result.Results {
			identity, ok := identityFromPeer(rawPeer)
			if !ok {
				continue
			}
			key := fmt.Sprintf("%s:%d", identity.kind, identity.id)
			if _, exists := seen[key]; exists {
				continue
			}
			title, username := displayPeer(identity, users, chats)
			items = append(items, Chat{
				ID:        key,
				Type:      identity.kind,
				PeerID:    identity.id,
				Title:     title,
				Username:  username,
				Preview:   "用户名搜索结果",
				HasAvatar: peerHasAvatar(identity, users, chats),
			})
			seen[key] = struct{}{}
			if len(items) >= limit {
				break
			}
		}
		page = ChatPage{Items: items, Total: len(items), Limit: limit}
		return nil
	})
	return page, err
}

func normalizeSearchQuery(query string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(query), "@"))
}

func filterSearchChats(chats []Chat, query string, limit int) []Chat {
	query = strings.ToLower(normalizeSearchQuery(query))
	if query == "" {
		return nil
	}
	matches := make([]Chat, 0, min(limit, len(chats)))
	for _, chat := range chats {
		title := strings.ToLower(chat.Title)
		username := strings.ToLower(chat.Username)
		if !strings.Contains(title, query) && !strings.Contains(username, query) {
			continue
		}
		chat.Preview = "最近会话"
		matches = append(matches, chat)
		if len(matches) == limit {
			break
		}
	}
	return matches
}

func (s *Service) CurrentProfile(ctx context.Context, accountID int64) (Profile, error) {
	if s == nil {
		return Profile{}, ErrNotConfigured
	}
	var profile Profile
	err := s.withClient(ctx, accountID, func(ctx context.Context, client *telegram.Client) error {
		current, err := selfProfile(ctx, client, &tg.InputUserSelf{})
		if err != nil {
			return err
		}
		profile = current
		return nil
	})
	return profile, err
}

func (s *Service) UpdateCurrentProfile(
	ctx context.Context,
	accountID int64,
	input UpdateProfileInput,
) (Profile, error) {
	if s == nil {
		return Profile{}, ErrNotConfigured
	}
	firstName, lastName, username, about, err := normalizeProfileInput(input)
	if err != nil {
		return Profile{}, err
	}

	var profile Profile
	err = s.withClient(ctx, accountID, func(ctx context.Context, client *telegram.Client) error {
		update := &tg.AccountUpdateProfileRequest{}
		update.SetFirstName(firstName)
		update.SetLastName(lastName)
		update.SetAbout(about)
		if _, err := client.API().AccountUpdateProfile(ctx, update); err != nil {
			return fmt.Errorf("update Telegram profile: %w", err)
		}
		if username != nil {
			if _, err := client.API().AccountUpdateUsername(ctx, *username); err != nil {
				return fmt.Errorf("update Telegram username: %w", err)
			}
		}
		current, err := selfProfile(ctx, client, &tg.InputUserSelf{})
		if err != nil {
			return err
		}
		profile = current
		return nil
	})
	return profile, err
}

func (s *Service) ChatProfile(
	ctx context.Context,
	accountID int64,
	peerType string,
	peerID int64,
) (Profile, error) {
	if s == nil {
		return Profile{}, ErrNotConfigured
	}
	if peerID <= 0 {
		return Profile{}, fmt.Errorf("%w: peer ID must be positive", ErrInvalidInput)
	}
	var profile Profile
	err := s.withClient(ctx, accountID, func(ctx context.Context, client *telegram.Client) error {
		peer, err := s.resolveInputPeer(ctx, client.API(), accountID, peerType, peerID)
		if err != nil {
			return err
		}
		switch value := peer.(type) {
		case *tg.InputPeerSelf:
			current, err := selfProfile(ctx, client, &tg.InputUserSelf{})
			if err != nil {
				return err
			}
			profile = current
		case *tg.InputPeerUser:
			if peerID == accountID {
				return ErrPeerNotFound
			}
			current, err := userProfile(ctx, client.API(), userInputPeer(value))
			if err != nil {
				return err
			}
			profile = current
		case *tg.InputPeerChat, *tg.InputPeerChannel:
			full, err := fullPeer(ctx, client.API(), peer)
			if err != nil {
				return err
			}
			profile = full.profile
			profile.ID = peerID
			profile.Type = peerType
		default:
			return ErrPeerNotFound
		}
		return nil
	})
	return profile, err
}

func (s *Service) Avatar(
	ctx context.Context,
	accountID int64,
	peerType string,
	peerID int64,
) (Avatar, error) {
	if s == nil {
		return Avatar{}, ErrNotConfigured
	}
	if peerID <= 0 {
		return Avatar{}, fmt.Errorf("%w: peer ID must be positive", ErrInvalidInput)
	}
	cacheKey := fmt.Sprintf("%d:%s:%d", accountID, peerType, peerID)
	if cached, ok := s.readAvatar(cacheKey, time.Now()); ok {
		return cached, nil
	}

	var avatar Avatar
	err := s.withClient(ctx, accountID, func(ctx context.Context, client *telegram.Client) error {
		var photo *tg.Photo
		if peerType == "user" && peerID == accountID {
			full, err := client.API().UsersGetFullUser(ctx, &tg.InputUserSelf{})
			if err != nil {
				return err
			}
			photo = bestPhoto(full.FullUser.ProfilePhoto, full.FullUser.FallbackPhoto)
		} else {
			peer, err := s.resolveInputPeer(ctx, client.API(), accountID, peerType, peerID)
			if err != nil {
				return err
			}
			switch value := peer.(type) {
			case *tg.InputPeerUser:
				full, err := client.API().UsersGetFullUser(ctx, userInputPeer(value))
				if err != nil {
					return err
				}
				photo = bestPhoto(full.FullUser.ProfilePhoto, full.FullUser.FallbackPhoto)
			default:
				full, err := fullPeer(ctx, client.API(), peer)
				if err != nil {
					return err
				}
				photo = full.photo
			}
		}
		if photo == nil {
			return ErrNoAvatar
		}
		location, err := avatarLocation(photo)
		if err != nil {
			return err
		}
		var output limitedBuffer
		output.limit = maxAvatarBytes
		if _, err := downloader.NewDownloader().Download(client.API(), location).Stream(ctx, &output); err != nil {
			return fmt.Errorf("download Telegram avatar: %w", err)
		}
		parsedAvatar, parseErr := newAvatar(output.Bytes())
		if parseErr != nil {
			return parseErr
		}
		avatar = parsedAvatar
		return nil
	})
	if err != nil {
		return Avatar{}, err
	}
	s.writeAvatar(cacheKey, avatar, time.Now())
	return avatar, nil
}

func (s *Service) MediaPreview(
	ctx context.Context,
	accountID int64,
	peerType string,
	peerID int64,
	messageID int,
) (MediaPreview, error) {
	if s == nil {
		return MediaPreview{}, ErrNotConfigured
	}
	if peerID <= 0 || messageID <= 0 {
		return MediaPreview{}, ErrNoMediaPreview
	}
	cacheKey := fmt.Sprintf("%d:%s:%d:%d", accountID, peerType, peerID, messageID)
	var preview MediaPreview
	err := s.withClient(ctx, accountID, func(ctx context.Context, client *telegram.Client) error {
		peer, err := s.resolveInputPeer(ctx, client.API(), accountID, peerType, peerID)
		if err != nil {
			return err
		}
		message, err := loadMessage(ctx, client.API(), peer, accountID, messageID)
		if err != nil {
			return err
		}
		media, ok := message.GetMedia()
		if !ok {
			return ErrNoMediaPreview
		}
		if mediaSpoiler(media) {
			s.deleteMediaPreview(cacheKey)
			return ErrNoMediaPreview
		}
		if cached, ok := s.readMediaPreview(cacheKey, time.Now()); ok {
			preview = cached
			return nil
		}
		location, err := mediaThumbnailLocation(media)
		if err != nil {
			return err
		}
		if data, ok, inlineErr := inlineThumbnail(media, location); inlineErr != nil {
			return inlineErr
		} else if ok {
			preview, err = newMediaPreview(data)
			return err
		}
		var output limitedBuffer
		output.limit = maxMediaBytes
		if _, err := downloader.NewDownloader().Download(client.API(), location).Stream(ctx, &output); err != nil {
			return fmt.Errorf("download Telegram media preview: %w", err)
		}
		parsed, err := newMediaPreview(output.Bytes())
		if err != nil {
			return err
		}
		preview = parsed
		return nil
	})
	if err != nil {
		return MediaPreview{}, err
	}
	s.writeMediaPreview(cacheKey, preview, time.Now())
	return preview, nil
}

func mediaSpoiler(media tg.MessageMediaClass) bool {
	switch value := media.(type) {
	case *tg.MessageMediaPhoto:
		return value.GetSpoiler()
	case *tg.MessageMediaDocument:
		return value.GetSpoiler()
	default:
		return false
	}
}

func (s *Service) DeleteMessages(
	ctx context.Context,
	accountID int64,
	peerType string,
	peerID int64,
	messageIDs []int,
	revoke bool,
) error {
	ids, err := normalizeMessageIDs(messageIDs)
	if err != nil {
		return err
	}
	if s == nil {
		return ErrNotConfigured
	}
	err = s.withClient(ctx, accountID, func(ctx context.Context, client *telegram.Client) error {
		peer, err := s.resolveInputPeer(ctx, client.API(), accountID, peerType, peerID)
		if err != nil {
			return classifyDeleteError(err)
		}
		if _, isChannel := peer.(*tg.InputPeerChannel); isChannel && !revoke {
			return fmt.Errorf(
				"%w: Telegram channels do not support deleting only the current account's copy",
				ErrInvalidInput,
			)
		}
		if err := deleteMessagesByID(ctx, client.API(), peer, ids, revoke); err != nil {
			return classifyDeleteError(err)
		}
		s.RemoveCachedMessages(accountID, peerType, peerID, ids)
		// Telegram decides whether the selected messages may be deleted. A
		// preliminary read can reject protected service messages and prevents
		// the actual deletion request from ever reaching the server.
		return nil
	})
	return err
}

func deleteMessagesByID(
	ctx context.Context,
	api *tg.Client,
	peer tg.InputPeerClass,
	ids []int,
	revoke bool,
) error {
	if channel, isChannel := peer.(*tg.InputPeerChannel); isChannel {
		result, err := api.ChannelsDeleteMessages(ctx, &tg.ChannelsDeleteMessagesRequest{
			Channel: &tg.InputChannel{
				ChannelID:  channel.ChannelID,
				AccessHash: channel.AccessHash,
			},
			ID: ids,
		})
		return classifyDeleteResult(err, result)
	}
	request := &tg.MessagesDeleteMessagesRequest{ID: ids}
	request.SetRevoke(revoke)
	result, err := api.MessagesDeleteMessages(ctx, request)
	return classifyDeleteResult(err, result)
}

func (s *Service) ForwardMessages(
	ctx context.Context,
	accountID int64,
	fromType string,
	fromID int64,
	toType string,
	toID int64,
	messageIDs []int,
) error {
	ids, err := normalizeMessageIDs(messageIDs)
	if err != nil {
		return err
	}
	if fromID <= 0 || toID <= 0 {
		return fmt.Errorf("%w: peer IDs must be positive", ErrInvalidInput)
	}
	if s == nil {
		return ErrNotConfigured
	}
	return s.withClient(ctx, accountID, func(ctx context.Context, client *telegram.Client) error {
		fromPeer, err := s.resolveInputPeer(ctx, client.API(), accountID, fromType, fromID)
		if err != nil {
			return err
		}
		toPeer, err := s.resolveInputPeer(ctx, client.API(), accountID, toType, toID)
		if err != nil {
			return err
		}
		randomIDs := make([]int64, len(ids))
		for i := range randomIDs {
			if err := binary.Read(rand.Reader, binary.LittleEndian, &randomIDs[i]); err != nil {
				return fmt.Errorf("generate Telegram forward ID: %w", err)
			}
		}
		_, err = client.API().MessagesForwardMessages(ctx, &tg.MessagesForwardMessagesRequest{
			FromPeer: fromPeer,
			ToPeer:   toPeer,
			ID:       ids,
			RandomID: randomIDs,
		})
		return err
	})
}

func (s *Service) resolveInputPeer(
	ctx context.Context,
	api *tg.Client,
	accountID int64,
	peerType string,
	peerID int64,
) (tg.InputPeerClass, error) {
	if peerID <= 0 {
		return nil, ErrPeerNotFound
	}
	if cached, ok := s.readPeer(accountID, peerType, peerID, time.Now()); ok {
		return cached, nil
	}
	if peerType == "user" && peerID == accountID {
		peer := &tg.InputPeerSelf{}
		s.cachePeer(accountID, peerType, peerID, peer, time.Now())
		return peer, nil
	}
	result, err := api.MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
		OffsetPeer: &tg.InputPeerEmpty{},
		Limit:      100,
	})
	if err != nil {
		return nil, err
	}
	now := time.Now()
	s.cacheDialogsResult(accountID, result, now)
	if peer, ok := s.readPeer(accountID, peerType, peerID, now); ok {
		return peer, nil
	}
	return nil, ErrPeerNotFound
}

func (s *Service) cacheDialogsResult(accountID int64, result tg.MessagesDialogsClass, now time.Time) {
	switch value := result.(type) {
	case *tg.MessagesDialogs:
		s.cachePeerLists(accountID, value.Users, value.Chats, now)
	case *tg.MessagesDialogsSlice:
		s.cachePeerLists(accountID, value.Users, value.Chats, now)
	}
}

func (s *Service) cacheMessagesResult(accountID int64, result tg.MessagesMessagesClass, now time.Time) {
	switch value := result.(type) {
	case *tg.MessagesMessages:
		s.cachePeerLists(accountID, value.Users, value.Chats, now)
	case *tg.MessagesMessagesSlice:
		s.cachePeerLists(accountID, value.Users, value.Chats, now)
	case *tg.MessagesChannelMessages:
		s.cachePeerLists(accountID, value.Users, value.Chats, now)
	}
}

func (s *Service) cachePeerLists(
	accountID int64,
	users []tg.UserClass,
	chats []tg.ChatClass,
	now time.Time,
) {
	for _, item := range users {
		if user, ok := item.(*tg.User); ok {
			var peer tg.InputPeerClass = user.AsInputPeer()
			if user.GetSelf() && user.GetID() == accountID {
				peer = &tg.InputPeerSelf{}
			}
			s.cachePeer(accountID, "user", user.GetID(), peer, now)
		}
	}
	for _, item := range chats {
		switch chat := item.(type) {
		case *tg.Chat:
			s.cachePeer(accountID, "chat", chat.GetID(), chat.AsInputPeer(), now)
		case *tg.Channel:
			s.cachePeer(accountID, "channel", chat.GetID(), channelInputPeer(chat), now)
		}
	}
}

func (s *Service) cachePeer(
	accountID int64,
	peerType string,
	peerID int64,
	peer tg.InputPeerClass,
	now time.Time,
) {
	if peer == nil || peerID <= 0 {
		return
	}
	s.peerMu.Lock()
	defer s.peerMu.Unlock()
	s.peers[peerCacheKey(accountID, peerType, peerID)] = cachedPeer{
		peer:      peer,
		expiresAt: now.Add(peerCacheTTL),
	}
}

func (s *Service) readPeer(
	accountID int64,
	peerType string,
	peerID int64,
	now time.Time,
) (tg.InputPeerClass, bool) {
	s.peerMu.RLock()
	cached, ok := s.peers[peerCacheKey(accountID, peerType, peerID)]
	s.peerMu.RUnlock()
	return cached.peer, ok && now.Before(cached.expiresAt)
}

func (s *Service) writeAvatar(key string, avatar Avatar, now time.Time) {
	s.avatarMu.Lock()
	defer s.avatarMu.Unlock()
	s.avatars[key] = cachedAvatar{avatar: avatar, expiresAt: now.Add(avatarCacheTTL)}
}

func (s *Service) readAvatar(key string, now time.Time) (Avatar, bool) {
	s.avatarMu.RLock()
	cached, ok := s.avatars[key]
	s.avatarMu.RUnlock()
	if !ok || !now.Before(cached.expiresAt) {
		return Avatar{}, false
	}
	cached.avatar.Data = append([]byte(nil), cached.avatar.Data...)
	return cached.avatar, true
}

func (s *Service) writeMediaPreview(key string, preview MediaPreview, now time.Time) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	s.evictExpiredMediaPreviews(now)
	preview.Data = append([]byte(nil), preview.Data...)
	for len(s.media) >= mediaCacheEntries || s.mediaPreviewBytes()+len(preview.Data) > mediaCacheBytes {
		if !evictOldestMediaPreview(s.media) {
			break
		}
	}
	s.media[key] = cachedMediaPreview{
		preview:   preview,
		expiresAt: now.Add(mediaCacheTTL),
	}
}

func (s *Service) readMediaPreview(key string, now time.Time) (MediaPreview, bool) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	cached, ok := s.media[key]
	if !ok || !now.Before(cached.expiresAt) {
		if ok {
			delete(s.media, key)
		}
		return MediaPreview{}, false
	}
	cached.preview.Data = append([]byte(nil), cached.preview.Data...)
	return cached.preview, true
}

func (s *Service) deleteMediaPreview(key string) {
	s.mediaMu.Lock()
	delete(s.media, key)
	s.mediaMu.Unlock()
}

func (s *Service) evictExpiredMediaPreviews(now time.Time) {
	for key, cached := range s.media {
		if !now.Before(cached.expiresAt) {
			delete(s.media, key)
		}
	}
}

func (s *Service) mediaPreviewBytes() int {
	total := 0
	for _, cached := range s.media {
		total += len(cached.preview.Data)
	}
	return total
}

func evictOldestMediaPreview(cache map[string]cachedMediaPreview) bool {
	var (
		oldestKey   string
		oldestEntry cachedMediaPreview
	)
	for key, cached := range cache {
		if oldestKey == "" || cached.expiresAt.Before(oldestEntry.expiresAt) {
			oldestKey = key
			oldestEntry = cached
		}
	}
	if oldestKey == "" {
		return false
	}
	delete(cache, oldestKey)
	return true
}

func peerCacheKey(accountID int64, peerType string, peerID int64) string {
	return fmt.Sprintf("%d:%s:%d", accountID, peerType, peerID)
}

func channelInputPeer(channel *tg.Channel) *tg.InputPeerChannel {
	accessHash, _ := channel.GetAccessHash()
	return &tg.InputPeerChannel{
		ChannelID:  channel.GetID(),
		AccessHash: accessHash,
	}
}

func loadMessage(
	ctx context.Context,
	api *tg.Client,
	peer tg.InputPeerClass,
	accountID int64,
	messageID int,
) (*tg.Message, error) {
	messages, err := loadMessagesByID(ctx, api, peer, []int{messageID})
	if err != nil {
		return nil, err
	}
	for _, item := range messages {
		switch message := item.(type) {
		case *tg.Message:
			if message.GetID() != messageID {
				continue
			}
			if !messageMatchesPeer(message, peer, accountID) {
				return nil, ErrPeerNotFound
			}
			return message, nil
		case *tg.MessageEmpty:
			if message.GetID() == messageID {
				return nil, ErrPeerNotFound
			}
		}
	}
	return nil, ErrPeerNotFound
}

func loadMessagesByID(
	ctx context.Context,
	api *tg.Client,
	peer tg.InputPeerClass,
	ids []int,
) ([]tg.MessageClass, error) {
	input := make([]tg.InputMessageClass, 0, len(ids))
	for _, id := range ids {
		input = append(input, &tg.InputMessageID{ID: id})
	}
	var result tg.MessagesMessagesClass
	var err error
	if channel, ok := peer.(*tg.InputPeerChannel); ok {
		result, err = api.ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{
			Channel: &tg.InputChannel{
				ChannelID:  channel.ChannelID,
				AccessHash: channel.AccessHash,
			},
			ID: input,
		})
	} else {
		result, err = api.MessagesGetMessages(ctx, input)
	}
	if err != nil {
		return nil, fmt.Errorf("load Telegram message: %w", err)
	}
	switch value := result.(type) {
	case *tg.MessagesMessages:
		return value.Messages, nil
	case *tg.MessagesMessagesSlice:
		return value.Messages, nil
	case *tg.MessagesChannelMessages:
		return value.Messages, nil
	default:
		return nil, fmt.Errorf("%w: unsupported message response %T", ErrTelegram, result)
	}
}

func peerMatches(actual tg.PeerClass, expected tg.InputPeerClass, selfID int64) bool {
	identity, ok := identityFromPeer(actual)
	if !ok {
		return false
	}
	switch value := expected.(type) {
	case *tg.InputPeerSelf:
		return selfID > 0 && identity.kind == "user" && identity.id == selfID
	case *tg.InputPeerUser:
		return identity.kind == "user" && identity.id == value.UserID
	case *tg.InputPeerChat:
		return identity.kind == "chat" && identity.id == value.ChatID
	case *tg.InputPeerChannel:
		return identity.kind == "channel" && identity.id == value.ChannelID
	default:
		return false
	}
}

func messageMatchesPeer(message tg.MessageClass, peer tg.InputPeerClass, selfID int64) bool {
	return peerMatches(messagePeer(message), peer, selfID)
}

func classifyDeleteError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrDeleteForbidden) ||
		errors.Is(err, ErrDeleteRejected) ||
		errors.Is(err, ErrDeleteFailed) ||
		errors.Is(err, ErrFloodWait) ||
		errors.Is(err, ErrTimeout) ||
		errors.Is(err, ErrNotConfigured) ||
		errors.Is(err, ErrSessionMissing) ||
		errors.Is(err, ErrSessionInvalid) ||
		errors.Is(err, ErrPeerNotFound) ||
		errors.Is(err, ErrInvalidInput) {
		return err
	}
	if tgerr.Is(err, tg.ErrMessageDeleteForbidden) ||
		tgerr.Is(err, "SELF_DELETE_RESTRICTED") {
		return fmt.Errorf("%w: %v", ErrDeleteForbidden, err)
	}
	if tgerr.Is(err, "CHANNEL_INVALID") ||
		tgerr.Is(err, "CHANNEL_PRIVATE") ||
		tgerr.Is(err, "USER_BANNED_IN_CHANNEL") {
		return fmt.Errorf("%w: %v", ErrPeerNotFound, err)
	}
	if tgerr.Is(err, tg.ErrMessageIDInvalid) ||
		tgerr.Is(err, "MSG_ID_INVALID") ||
		tgerr.Is(err, tg.ErrChatAdminRequired) {
		return fmt.Errorf("%w: %v", ErrDeleteRejected, err)
	}
	if _, ok := tgerr.AsFloodWait(err); ok {
		return err
	}
	if errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded) ||
		tgerr.Is(err, tg.ErrTimeout) ||
		isInvalidSessionError(err) {
		return err
	}
	return fmt.Errorf("%w: %v", ErrDeleteFailed, err)
}

func classifyDeleteResult(err error, result *tg.MessagesAffectedMessages) error {
	if err != nil {
		return classifyDeleteError(err)
	}
	// Telegram can legitimately return an empty affected-messages result when the
	// requested messages were already removed. Treat a successful RPC as
	// idempotent success and do not require a positive Pts count.
	return nil
}

func userInputPeer(user *tg.InputPeerUser) *tg.InputUser {
	return &tg.InputUser{
		UserID:     user.UserID,
		AccessHash: user.AccessHash,
	}
}

func selfProfile(
	ctx context.Context,
	client *telegram.Client,
	input tg.InputUserClass,
) (Profile, error) {
	self, err := client.Self(ctx)
	if err != nil {
		return Profile{}, err
	}
	full, err := client.API().UsersGetFullUser(ctx, input)
	if err != nil {
		return Profile{}, err
	}
	firstName, _ := self.GetFirstName()
	lastName, _ := self.GetLastName()
	username, _ := self.GetUsername()
	phone, _ := self.GetPhone()
	about, _ := full.FullUser.GetAbout()
	photo := bestPhoto(full.FullUser.ProfilePhoto, full.FullUser.FallbackPhoto)
	return Profile{
		ID:          self.GetID(),
		Type:        "user",
		PhoneNumber: phone,
		Username:    username,
		DisplayName: profileDisplayName(firstName, lastName, username, self.GetID()),
		FirstName:   firstName,
		LastName:    lastName,
		Bio:         about,
		CanEdit:     true,
		HasAvatar:   photo != nil,
		IsSelf:      true,
	}, nil
}

func userProfile(
	ctx context.Context,
	api *tg.Client,
	input *tg.InputUser,
) (Profile, error) {
	result, err := api.UsersGetFullUser(ctx, input)
	if err != nil {
		return Profile{}, err
	}
	var user *tg.User
	for _, item := range result.Users {
		candidate, ok := item.(*tg.User)
		if ok && candidate.GetID() == input.UserID {
			user = candidate
			break
		}
	}
	if user == nil {
		return Profile{}, ErrPeerNotFound
	}
	firstName, _ := user.GetFirstName()
	lastName, _ := user.GetLastName()
	username, _ := user.GetUsername()
	phone, _ := user.GetPhone()
	about, _ := result.FullUser.GetAbout()
	photo := bestPhoto(result.FullUser.ProfilePhoto, result.FullUser.FallbackPhoto)
	status, _ := user.GetStatus()
	return Profile{
		ID:          user.GetID(),
		Type:        "user",
		PhoneNumber: phone,
		Username:    username,
		DisplayName: profileDisplayName(firstName, lastName, username, user.GetID()),
		FirstName:   firstName,
		LastName:    lastName,
		Bio:         about,
		HasAvatar:   photo != nil,
		Presence:    userPresence(status),
	}, nil
}

func userPresence(status tg.UserStatusClass) *UserPresence {
	switch value := status.(type) {
	case *tg.UserStatusOnline:
		presence := &UserPresence{State: "online"}
		if value.GetExpires() > 0 {
			until := unixTime(value.GetExpires())
			presence.OnlineUntil = &until
		}
		return presence
	case *tg.UserStatusOffline:
		presence := &UserPresence{State: "offline"}
		if value.GetWasOnline() > 0 {
			lastSeen := unixTime(value.GetWasOnline())
			presence.LastSeenAt = &lastSeen
		}
		return presence
	case *tg.UserStatusRecently:
		return &UserPresence{
			State:             "recently",
			PrivacyRestricted: value.GetByMe(),
		}
	case *tg.UserStatusLastWeek:
		return &UserPresence{
			State:             "last_week",
			PrivacyRestricted: value.GetByMe(),
		}
	case *tg.UserStatusLastMonth:
		return &UserPresence{
			State:             "last_month",
			PrivacyRestricted: value.GetByMe(),
		}
	case *tg.UserStatusEmpty:
		return &UserPresence{State: "hidden"}
	default:
		return nil
	}
}

type fullPeerDetails struct {
	profile Profile
	photo   *tg.Photo
}

func fullPeer(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) (fullPeerDetails, error) {
	switch value := peer.(type) {
	case *tg.InputPeerChat:
		result, err := api.MessagesGetFullChat(ctx, value.ChatID)
		if err != nil {
			return fullPeerDetails{}, err
		}
		full, ok := result.FullChat.(*tg.ChatFull)
		if !ok {
			return fullPeerDetails{}, ErrPeerNotFound
		}
		about := full.GetAbout()
		photo := bestPhoto(full.ChatPhoto)
		title := ""
		for _, item := range result.Chats {
			if chat, ok := item.(*tg.Chat); ok && chat.GetID() == value.ChatID {
				title = chat.GetTitle()
				break
			}
		}
		return fullPeerDetails{
			profile: Profile{
				ID:          value.ChatID,
				Type:        "chat",
				DisplayName: title,
				Bio:         about,
				HasAvatar:   photo != nil,
			},
			photo: photo,
		}, nil
	case *tg.InputPeerChannel:
		result, err := api.ChannelsGetFullChannel(ctx, &tg.InputChannel{
			ChannelID:  value.ChannelID,
			AccessHash: value.AccessHash,
		})
		if err != nil {
			return fullPeerDetails{}, err
		}
		full, ok := result.FullChat.(*tg.ChannelFull)
		if !ok {
			return fullPeerDetails{}, ErrPeerNotFound
		}
		about := full.GetAbout()
		photo := bestPhoto(full.ChatPhoto)
		title := ""
		username := ""
		for _, item := range result.Chats {
			if channel, ok := item.(*tg.Channel); ok && channel.GetID() == value.ChannelID {
				title = channel.GetTitle()
				username, _ = channel.GetUsername()
				break
			}
		}
		return fullPeerDetails{
			profile: Profile{
				ID:          value.ChannelID,
				Type:        "channel",
				Username:    username,
				DisplayName: title,
				Bio:         about,
				HasAvatar:   photo != nil,
			},
			photo: photo,
		}, nil
	default:
		return fullPeerDetails{}, ErrPeerNotFound
	}
}

func bestPhoto(photos ...tg.PhotoClass) *tg.Photo {
	for _, raw := range photos {
		if photo, ok := raw.(*tg.Photo); ok {
			return photo
		}
	}
	return nil
}

func avatarLocation(photo *tg.Photo) (*tg.InputPhotoFileLocation, error) {
	type candidate struct {
		thumbType string
		width     int
		size      int
	}
	candidates := make([]candidate, 0, len(photo.GetSizes()))
	for _, raw := range photo.GetSizes() {
		switch size := raw.(type) {
		case *tg.PhotoSize:
			if size.GetType() != "" && size.GetW() > 0 {
				candidates = append(candidates, candidate{
					thumbType: size.GetType(),
					width:     size.GetW(),
					size:      size.GetSize(),
				})
			}
		case *tg.PhotoSizeProgressive:
			if size.GetType() != "" && size.GetW() > 0 {
				fileSize := 0
				if sizes := size.GetSizes(); len(sizes) > 0 {
					fileSize = sizes[len(sizes)-1]
				}
				candidates = append(candidates, candidate{
					thumbType: size.GetType(),
					width:     size.GetW(),
					size:      fileSize,
				})
			}
		}
	}
	if len(candidates) == 0 {
		return nil, ErrNoAvatar
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].width == candidates[j].width {
			return candidates[i].size < candidates[j].size
		}
		return candidates[i].width < candidates[j].width
	})
	selected := candidates[len(candidates)-1]
	for _, size := range candidates {
		if size.width >= avatarThumbWidth {
			selected = size
			break
		}
	}
	return &tg.InputPhotoFileLocation{
		ID:            photo.GetID(),
		AccessHash:    photo.GetAccessHash(),
		FileReference: photo.GetFileReference(),
		ThumbSize:     selected.thumbType,
	}, nil
}

func mediaThumbnailLocation(media tg.MessageMediaClass) (tg.InputFileLocationClass, error) {
	switch value := media.(type) {
	case *tg.MessageMediaPhoto:
		raw, ok := value.GetPhoto()
		if !ok {
			return nil, ErrNoMediaPreview
		}
		photo, ok := raw.(*tg.Photo)
		if !ok {
			return nil, ErrNoMediaPreview
		}
		location, err := photoThumbnailLocation(photo)
		if err != nil {
			return nil, err
		}
		return location, nil
	case *tg.MessageMediaDocument:
		raw, ok := value.GetDocument()
		if !ok {
			return nil, ErrNoMediaPreview
		}
		document, ok := raw.(*tg.Document)
		if !ok {
			return nil, ErrNoMediaPreview
		}
		location, err := documentPreviewLocation(document)
		if err != nil {
			return nil, err
		}
		return location, nil
	}
	return nil, ErrNoMediaPreview
}

func documentPreviewLocation(document *tg.Document) (tg.InputFileLocationClass, error) {
	kind := documentMediaKind(document)
	if thumbs, hasThumbs := document.GetThumbs(); hasThumbs {
		if thumb := documentPreviewSize(thumbs, mediaPreviewWidth); thumb != "" {
			return &tg.InputDocumentFileLocation{
				ID:            document.GetID(),
				AccessHash:    document.GetAccessHash(),
				FileReference: document.GetFileReference(),
				ThumbSize:     thumb,
			}, nil
		}
	}
	if kind.Kind == "image" &&
		safePreviewMIME(document.GetMimeType()) &&
		document.GetSize() > 0 &&
		document.GetSize() <= maxMediaBytes {
		return document.AsInputDocumentFileLocation(), nil
	}
	return nil, ErrNoMediaPreview
}

func inlineThumbnail(
	media tg.MessageMediaClass,
	location tg.InputFileLocationClass,
) ([]byte, bool, error) {
	var (
		thumbSize string
		sizes     []tg.PhotoSizeClass
	)
	switch expected := location.(type) {
	case *tg.InputPhotoFileLocation:
		thumbSize = expected.GetThumbSize()
		photoMedia, ok := media.(*tg.MessageMediaPhoto)
		if !ok {
			return nil, false, nil
		}
		rawPhoto, ok := photoMedia.GetPhoto()
		if !ok {
			return nil, false, nil
		}
		photo, ok := rawPhoto.(*tg.Photo)
		if !ok {
			return nil, false, nil
		}
		sizes = photo.GetSizes()
	case *tg.InputDocumentFileLocation:
		thumbSize = expected.GetThumbSize()
		documentMedia, ok := media.(*tg.MessageMediaDocument)
		if !ok {
			return nil, false, nil
		}
		rawDocument, ok := documentMedia.GetDocument()
		if !ok {
			return nil, false, nil
		}
		document, ok := rawDocument.(*tg.Document)
		if !ok {
			return nil, false, nil
		}
		sizes, _ = document.GetThumbs()
	default:
		return nil, false, nil
	}
	for _, raw := range sizes {
		switch size := raw.(type) {
		case *tg.PhotoCachedSize:
			if size.GetType() != thumbSize || len(size.GetBytes()) == 0 {
				continue
			}
			return append([]byte(nil), size.GetBytes()...), true, nil
		case *tg.PhotoStrippedSize:
			if size.GetType() != thumbSize || len(size.GetBytes()) == 0 {
				continue
			}
			data, err := thumbnail.Expand(size.GetBytes())
			if err != nil {
				return nil, false, fmt.Errorf("expand Telegram stripped thumbnail: %w", err)
			}
			return data, true, nil
		}
	}
	return nil, false, nil
}

func photoThumbnailLocation(photo *tg.Photo) (*tg.InputPhotoFileLocation, error) {
	thumbSize := photoPreviewSize(photo.GetSizes(), mediaPreviewWidth)
	if thumbSize == "" {
		return nil, ErrNoMediaPreview
	}
	return &tg.InputPhotoFileLocation{
		ID:            photo.GetID(),
		AccessHash:    photo.GetAccessHash(),
		FileReference: photo.GetFileReference(),
		ThumbSize:     thumbSize,
	}, nil
}

func safePreviewDocument(document *tg.Document) bool {
	return safePreviewMIME(document.GetMimeType())
}

func safePreviewMIME(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return true
	default:
		return false
	}
}

func newMediaPreview(data []byte) (MediaPreview, error) {
	if len(data) == 0 {
		return MediaPreview{}, ErrNoMediaPreview
	}
	if len(data) > maxMediaBytes {
		return MediaPreview{}, fmt.Errorf("%w: preview exceeds size limit", ErrNoMediaPreview)
	}
	if !completeRasterImage(data) {
		return MediaPreview{}, fmt.Errorf("%w: Telegram returned an incomplete image", ErrNoMediaPreview)
	}
	contentType, ok := safePreviewContentType(data)
	if !ok {
		return MediaPreview{}, fmt.Errorf("%w: Telegram returned an unsupported preview type", ErrNoMediaPreview)
	}
	return MediaPreview{
		Data:        append([]byte(nil), data...),
		ContentType: contentType,
	}, nil
}

func safePreviewContentType(data []byte) (string, bool) {
	contentType := http.DetectContentType(data)
	switch contentType {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return contentType, true
	default:
		return "", false
	}
}

func completeRasterImage(data []byte) bool {
	if len(data) < 16 {
		return false
	}
	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return bytes.HasSuffix(data, []byte("IEND\xaeB`\x82"))
	}
	if bytes.HasPrefix(data, []byte("\xff\xd8\xff")) {
		return bytes.HasSuffix(data, []byte("\xff\xd9"))
	}
	if bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")) {
		return bytes.HasSuffix(data, []byte{0x3b})
	}
	return bytes.HasPrefix(data, []byte("RIFF")) &&
		string(data[8:12]) == "WEBP" &&
		int64(binary.LittleEndian.Uint32(data[4:8]))+8 == int64(len(data))
}

func newAvatar(data []byte) (Avatar, error) {
	if len(data) == 0 {
		return Avatar{}, ErrNoAvatar
	}
	if !completeRasterImage(data) {
		return Avatar{}, fmt.Errorf("%w: Telegram returned an incomplete image", ErrNoAvatar)
	}
	contentType := http.DetectContentType(data)
	switch contentType {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
	default:
		return Avatar{}, fmt.Errorf("%w: Telegram returned a non-image payload", ErrTelegram)
	}
	return Avatar{
		Data:        append([]byte(nil), data...),
		ContentType: contentType,
	}, nil
}

func normalizeMessageIDs(values []int) ([]int, error) {
	if len(values) == 0 || len(values) > maxMessageAction {
		return nil, fmt.Errorf("%w: select between 1 and %d messages", ErrInvalidInput, maxMessageAction)
	}
	seen := make(map[int]struct{}, len(values))
	ids := make([]int, 0, len(values))
	for _, id := range values {
		if id <= 0 {
			return nil, fmt.Errorf("%w: message IDs must be positive", ErrInvalidInput)
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids, nil
}

func profileDisplayName(firstName, lastName, username string, userID int64) string {
	name := strings.TrimSpace(strings.Join([]string{firstName, lastName}, " "))
	if name != "" {
		return name
	}
	if username != "" {
		return "@" + username
	}
	return fmt.Sprintf("用户 %d", userID)
}

func normalizeProfileInput(input UpdateProfileInput) (string, string, *string, string, error) {
	firstName := strings.Join(strings.Fields(input.FirstName), " ")
	lastName := strings.Join(strings.Fields(input.LastName), " ")
	if firstName == "" && lastName == "" {
		displayName := strings.Join(strings.Fields(input.DisplayName), " ")
		parts := strings.SplitN(displayName, " ", 2)
		firstName = parts[0]
		if len(parts) == 2 {
			lastName = parts[1]
		}
	}
	if firstName == "" && lastName == "" {
		return "", "", nil, "", fmt.Errorf("%w: name must contain 1 to 64 characters", ErrInvalidInput)
	}
	if utf8.RuneCountInString(firstName) > 64 || utf8.RuneCountInString(lastName) > 64 {
		return "", "", nil, "", fmt.Errorf("%w: first and last name must contain at most 64 characters", ErrInvalidInput)
	}

	var username *string
	if input.Username != nil {
		normalized := strings.TrimPrefix(strings.TrimSpace(*input.Username), "@")
		if normalized != "" && !usernamePattern.MatchString(normalized) {
			return "", "", nil, "", fmt.Errorf("%w: username must contain 5 to 32 letters, digits, or underscores", ErrInvalidInput)
		}
		username = &normalized
	}
	bio := strings.TrimSpace(input.Bio)
	if utf8.RuneCountInString(bio) > 70 {
		return "", "", nil, "", fmt.Errorf("%w: bio must contain at most 70 characters", ErrInvalidInput)
	}
	return firstName, lastName, username, bio, nil
}

type limitedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(data []byte) (int, error) {
	if b.Buffer.Len()+len(data) > b.limit {
		return 0, errors.New("Telegram media exceeds size limit")
	}
	return b.Buffer.Write(data)
}
