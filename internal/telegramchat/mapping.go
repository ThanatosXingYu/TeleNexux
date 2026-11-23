package telegramchat

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gotd/td/tg"
)

type peerIdentity struct {
	kind string
	id   int64
}

func mapDialogs(result tg.MessagesDialogsClass, limit int) (ChatPage, error) {
	var (
		dialogs  []tg.DialogClass
		messages []tg.MessageClass
		chats    []tg.ChatClass
		users    []tg.UserClass
		total    int
	)
	switch value := result.(type) {
	case *tg.MessagesDialogs:
		dialogs, messages, chats, users = value.Dialogs, value.Messages, value.Chats, value.Users
		total = len(dialogs)
	case *tg.MessagesDialogsSlice:
		dialogs, messages, chats, users = value.Dialogs, value.Messages, value.Chats, value.Users
		total = value.Count
	default:
		return ChatPage{}, fmt.Errorf("%w: unsupported dialog response %T", ErrTelegram, result)
	}

	usersByID := make(map[int64]*tg.User, len(users))
	for _, item := range users {
		if user, ok := item.(*tg.User); ok {
			usersByID[user.GetID()] = user
		}
	}
	chatsByID := make(map[int64]tg.ChatClass, len(chats))
	for _, item := range chats {
		switch chat := item.(type) {
		case *tg.Chat:
			chatsByID[chat.GetID()] = chat
		case *tg.Channel:
			chatsByID[chat.GetID()] = chat
		}
	}
	lastByPeer := make(map[peerIdentity]tg.MessageClass, len(messages))
	for _, message := range messages {
		if identity, ok := identityFromPeer(messagePeer(message)); ok {
			lastByPeer[identity] = message
		}
	}

	items := make([]Chat, 0, len(dialogs))
	for _, item := range dialogs {
		dialog, ok := item.(*tg.Dialog)
		if !ok {
			continue
		}
		identity, ok := identityFromPeer(dialog.GetPeer())
		if !ok {
			continue
		}
		title, username := displayPeer(identity, usersByID, chatsByID)
		preview, sentAt := messageSummary(lastByPeer[identity])
		var lastMessage *time.Time
		if !sentAt.IsZero() {
			lastMessage = &sentAt
		}
		items = append(items, Chat{
			ID:          fmt.Sprintf("%s:%d", identity.kind, identity.id),
			Type:        identity.kind,
			PeerID:      identity.id,
			Title:       title,
			Username:    username,
			Preview:     preview,
			LastMessage: lastMessage,
			UnreadCount: dialog.GetUnreadCount(),
			Pinned:      dialog.GetPinned(),
			HasAvatar:   peerHasAvatar(identity, usersByID, chatsByID),
		})
	}
	return ChatPage{Items: items, Total: total, Limit: limit}, nil
}

func mapMessages(
	result tg.MessagesMessagesClass,
	limit int,
	selfID int64,
	selfName string,
) (MessagePage, error) {
	var (
		messages []tg.MessageClass
		users    []tg.UserClass
		total    int
	)
	switch value := result.(type) {
	case *tg.MessagesMessages:
		messages, users = value.Messages, value.Users
		total = len(messages)
	case *tg.MessagesMessagesSlice:
		messages, users = value.Messages, value.Users
		total = value.Count
	case *tg.MessagesChannelMessages:
		messages, users = value.Messages, value.Users
		total = value.Count
	default:
		return MessagePage{}, fmt.Errorf("%w: unsupported message response %T", ErrTelegram, result)
	}

	usersByID := make(map[int64]*tg.User, len(users))
	for _, item := range users {
		if user, ok := item.(*tg.User); ok {
			usersByID[user.GetID()] = user
		}
	}
	selfTitle := fallback(selfName, "本人")
	if user := usersByID[selfID]; selfID > 0 && user != nil {
		selfTitle = fallback(userDisplayName(user), selfTitle)
	}
	sort.SliceStable(messages, func(i, j int) bool {
		return messages[i].GetID() > messages[j].GetID()
	})
	oldestRawID := 0
	for _, item := range messages {
		id := item.GetID()
		if id > 0 && (oldestRawID == 0 || id < oldestRawID) {
			oldestRawID = id
		}
	}

	items := make([]Message, 0, len(messages))
	for _, item := range messages {
		switch message := item.(type) {
		case *tg.Message:
			sender := "未知用户"
			var senderID int64
			direction := "incoming"
			selfMessage := messageOutgoing(
				message.GetOut(),
				messagePeer(item),
				messageFromPeer(message),
				selfID,
			)
			if selfMessage {
				sender = selfTitle
				senderID = selfID
				direction = "outgoing"
			} else if from, ok := message.GetFromID(); ok {
				sender = senderName(from, usersByID)
				if identity, ok := identityFromPeer(from); ok && identity.kind == "user" {
					senderID = identity.id
				}
			}
			items = append(items, Message{
				ID:        message.GetID(),
				Sender:    sender,
				SenderID:  senderID,
				Text:      message.GetMessage(),
				MediaType: mediaType(message),
				Media:     mediaReference(message),
				SentAt:    unixTime(message.GetDate()),
				Outgoing:  selfMessage,
				Direction: direction,
			})
		case *tg.MessageService:
			sender := "系统"
			var senderID int64
			direction := "incoming"
			selfMessage := messageOutgoing(
				message.GetOut(),
				messagePeer(item),
				messageFromPeer(message),
				selfID,
			)
			if selfMessage {
				sender = selfTitle
				senderID = selfID
				direction = "outgoing"
			}
			items = append(items, Message{
				ID:        message.GetID(),
				Sender:    sender,
				SenderID:  senderID,
				Text:      "服务消息",
				SentAt:    unixTime(message.GetDate()),
				Outgoing:  selfMessage,
				Direction: direction,
				Service:   true,
			})
		}
	}
	page := MessagePage{Items: items, Total: total, Limit: limit}
	// The next request starts at the oldest returned ID with add_offset=-1.
	// Telegram only treats offset_id as inclusive when add_offset is negative,
	// so the frontend must deduplicate that boundary.
	if len(messages) == limit && oldestRawID > 0 {
		page.NextBeforeID = oldestRawID
	}
	return page, nil
}

// Telegram Web uses the fromId identity only for the Saved Messages/self-chat
// case. For every other peer the server's out flag is authoritative.
func messageOutgoing(
	out bool,
	peer tg.PeerClass,
	from tg.PeerClass,
	selfID int64,
) bool {
	if selfID <= 0 || peer == nil {
		return out
	}
	peerIdentity, peerOK := identityFromPeer(peer)
	if !peerOK || peerIdentity.kind != "user" || peerIdentity.id != selfID {
		return out
	}
	fromIdentity, fromOK := identityFromPeer(from)
	if !fromOK && !out {
		// Some legacy Saved Messages rows omit from_id. The peer itself still
		// establishes the self-chat; do not hide these messages from the owner.
		return true
	}
	return fromOK && fromIdentity.kind == "user" && fromIdentity.id == selfID
}

func resolveInputPeer(
	ctx context.Context,
	api *tg.Client,
	peerType string,
	peerID int64,
) (tg.InputPeerClass, error) {
	result, err := api.MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
		OffsetPeer: &tg.InputPeerEmpty{},
		Limit:      100,
	})
	if err != nil {
		return nil, err
	}
	var chats []tg.ChatClass
	var users []tg.UserClass
	switch value := result.(type) {
	case *tg.MessagesDialogs:
		chats, users = value.Chats, value.Users
	case *tg.MessagesDialogsSlice:
		chats, users = value.Chats, value.Users
	default:
		return nil, ErrPeerNotFound
	}

	switch peerType {
	case "user":
		for _, item := range users {
			if user, ok := item.(*tg.User); ok && user.GetID() == peerID {
				return user.AsInputPeer(), nil
			}
		}
	case "chat":
		for _, item := range chats {
			if chat, ok := item.(*tg.Chat); ok && chat.GetID() == peerID {
				return chat.AsInputPeer(), nil
			}
		}
	case "channel":
		for _, item := range chats {
			if channel, ok := item.(*tg.Channel); ok && channel.GetID() == peerID {
				return channel.AsInputPeer(), nil
			}
		}
	}
	return nil, ErrPeerNotFound
}

func messagePeer(message tg.MessageClass) tg.PeerClass {
	switch value := message.(type) {
	case *tg.Message:
		return value.GetPeerID()
	case *tg.MessageService:
		return value.GetPeerID()
	case *tg.MessageEmpty:
		peer, _ := value.GetPeerID()
		return peer
	default:
		return nil
	}
}

func messageFromPeer(message tg.MessageClass) tg.PeerClass {
	switch value := message.(type) {
	case *tg.Message:
		from, _ := value.GetFromID()
		return from
	case *tg.MessageService:
		from, _ := value.GetFromID()
		return from
	default:
		return nil
	}
}

func identityFromPeer(peer tg.PeerClass) (peerIdentity, bool) {
	switch value := peer.(type) {
	case *tg.PeerUser:
		return peerIdentity{kind: "user", id: value.GetUserID()}, true
	case *tg.PeerChat:
		return peerIdentity{kind: "chat", id: value.GetChatID()}, true
	case *tg.PeerChannel:
		return peerIdentity{kind: "channel", id: value.GetChannelID()}, true
	default:
		return peerIdentity{}, false
	}
}

func displayPeer(
	identity peerIdentity,
	users map[int64]*tg.User,
	chats map[int64]tg.ChatClass,
) (string, string) {
	switch identity.kind {
	case "user":
		if user := users[identity.id]; user != nil {
			username, _ := user.GetUsername()
			return userDisplayName(user), username
		}
	case "chat":
		if chat, ok := chats[identity.id].(*tg.Chat); ok {
			return fallback(chat.GetTitle(), "未命名群组"), ""
		}
	case "channel":
		if channel, ok := chats[identity.id].(*tg.Channel); ok {
			username, _ := channel.GetUsername()
			return fallback(channel.GetTitle(), "未命名频道"), username
		}
	}
	return "未命名会话", ""
}

func peerHasAvatar(
	identity peerIdentity,
	users map[int64]*tg.User,
	chats map[int64]tg.ChatClass,
) bool {
	switch identity.kind {
	case "user":
		if user := users[identity.id]; user != nil {
			photo, ok := user.GetPhoto()
			if !ok {
				return false
			}
			_, visible := photo.(*tg.UserProfilePhoto)
			return visible
		}
	case "chat":
		if chat, ok := chats[identity.id].(*tg.Chat); ok {
			_, visible := chat.GetPhoto().(*tg.ChatPhoto)
			return visible
		}
	case "channel":
		if channel, ok := chats[identity.id].(*tg.Channel); ok {
			_, visible := channel.GetPhoto().(*tg.ChatPhoto)
			return visible
		}
	}
	return false
}

func senderName(peer tg.PeerClass, users map[int64]*tg.User) string {
	identity, ok := identityFromPeer(peer)
	if !ok || identity.kind != "user" {
		return "未知用户"
	}
	if user := users[identity.id]; user != nil {
		return userDisplayName(user)
	}
	return "未知用户"
}

func userDisplayName(user *tg.User) string {
	first, _ := user.GetFirstName()
	last, _ := user.GetLastName()
	name := strings.TrimSpace(strings.Join([]string{first, last}, " "))
	if name != "" {
		return name
	}
	if username, _ := user.GetUsername(); username != "" {
		return "@" + username
	}
	return fmt.Sprintf("用户 %d", user.GetID())
}

func messageSummary(message tg.MessageClass) (string, time.Time) {
	switch value := message.(type) {
	case *tg.Message:
		text := strings.TrimSpace(value.GetMessage())
		if text == "" {
			text = mediaType(value)
		}
		return fallback(text, "空消息"), unixTime(value.GetDate())
	case *tg.MessageService:
		return "服务消息", unixTime(value.GetDate())
	default:
		return "", time.Time{}
	}
}

func mediaType(message *tg.Message) string {
	media, ok := message.GetMedia()
	if !ok {
		return ""
	}
	switch value := media.(type) {
	case *tg.MessageMediaPhoto:
		if photo, ok := value.GetPhoto(); ok {
			if item, ok := photo.(*tg.Photo); ok {
				if _, _, size := photoDimensions(item.GetSizes()); size > 0 {
					return "图片"
				}
			}
		}
		return "照片"
	case *tg.MessageMediaDocument:
		if document, ok := value.GetDocument(); ok {
			if item, ok := document.(*tg.Document); ok {
				if kind := documentMediaKind(item); kind.Type != "" {
					return kind.Type
				}
			}
		}
		return "文件"
	case *tg.MessageMediaGeo, *tg.MessageMediaGeoLive:
		return "位置"
	case *tg.MessageMediaContact:
		return "联系人"
	case *tg.MessageMediaPoll:
		return "投票"
	case *tg.MessageMediaWebPage:
		return "链接预览"
	default:
		return "媒体消息"
	}
}

func mediaReference(message *tg.Message) *MediaReference {
	media, ok := message.GetMedia()
	if !ok {
		return nil
	}
	reference := &MediaReference{Type: mediaType(message)}
	switch value := media.(type) {
	case *tg.MessageMediaPhoto:
		reference.Kind = "photo"
		reference.Spoiler = value.Spoiler
		photo, ok := value.GetPhoto()
		if !ok {
			return reference
		}
		item, ok := photo.(*tg.Photo)
		if !ok {
			return reference
		}
		reference.ID = item.GetID()
		reference.DCID = item.GetDCID()
		reference.AccessHash = item.GetAccessHash()
		reference.FileReference = append([]byte(nil), item.GetFileReference()...)
		reference.MimeType = "image/jpeg"
		sizes := item.GetSizes()
		reference.Width, reference.Height, reference.Size = photoDimensions(sizes)
		reference.Visual = hasRasterPhotoSize(sizes)
		if !reference.Spoiler {
			reference.ThumbSize = photoPreviewSize(sizes, mediaPreviewWidth)
			reference.Preview = reference.ThumbSize != "" || reference.Visual
		}
	case *tg.MessageMediaDocument:
		reference.Kind = "document"
		reference.Spoiler = value.Spoiler
		document, ok := value.GetDocument()
		if !ok {
			return reference
		}
		item, ok := document.(*tg.Document)
		if !ok {
			return reference
		}
		reference.ID = item.GetID()
		reference.DCID = item.GetDCID()
		reference.AccessHash = item.GetAccessHash()
		reference.FileReference = append([]byte(nil), item.GetFileReference()...)
		reference.MimeType = item.GetMimeType()
		reference.Size = item.GetSize()
		kind := documentMediaKind(item)
		reference.Kind = fallback(kind.Kind, "document")
		reference.Type = fallback(kind.Type, "文件")
		reference.Visual = kind.Visual
		reference.Playable = kind.Video || kind.Voice
		if thumbs, ok := item.GetThumbs(); ok && !reference.Spoiler {
			reference.ThumbSize = documentPreviewSize(thumbs, mediaPreviewWidth)
		}
		// Telegram thumbnails are raster images even when the document itself is
		// a video, animation, sticker, or PDF. The download response is still
		// checked by magic bytes before it is served to the browser.
		reference.Preview = reference.ThumbSize != "" ||
			(reference.Kind == "image" &&
				safePreviewMIME(reference.MimeType) &&
				reference.Size > 0 &&
				reference.Size <= maxMediaBytes)
		reference.FileName = kind.FileName
		reference.Width = kind.Width
		reference.Height = kind.Height
		reference.Duration = kind.Duration
		reference.Video = kind.Video
		reference.Voice = kind.Voice
		reference.Round = kind.Round
	case *tg.MessageMediaGeo:
		reference.Kind = "geo"
	case *tg.MessageMediaContact:
		reference.Kind = "contact"
	case *tg.MessageMediaPoll:
		reference.Kind = "poll"
	case *tg.MessageMediaWebPage:
		reference.Kind = "web_page"
	default:
		reference.Kind = "other"
	}
	return reference
}

type documentKind struct {
	Kind     string
	Type     string
	FileName string
	Width    int
	Height   int
	Duration int
	Visual   bool
	Video    bool
	Voice    bool
	Round    bool
}

func documentMediaKind(document *tg.Document) documentKind {
	kind := documentKind{}
	mimeType := strings.ToLower(strings.TrimSpace(document.GetMimeType()))
	for _, raw := range document.GetAttributes() {
		switch value := raw.(type) {
		case *tg.DocumentAttributeSticker:
			kind.Kind = "sticker"
			kind.Type = "贴纸"
			kind.Visual = true
		case *tg.DocumentAttributeAnimated:
			if kind.Kind == "" || kind.Kind == "image" {
				kind.Kind = "animation"
				kind.Type = "动图"
				kind.Visual = true
			}
		case *tg.DocumentAttributeVideo:
			kind.Video = true
			kind.Visual = true
			kind.Width = value.GetW()
			kind.Height = value.GetH()
			kind.Duration = int(value.GetDuration() + 0.5)
			kind.Round = value.GetRoundMessage()
			if kind.Round {
				kind.Kind = "video_message"
				kind.Type = "视频消息"
			} else if kind.Kind != "animation" {
				kind.Kind = "video"
				kind.Type = "视频"
			}
		case *tg.DocumentAttributeAudio:
			kind.Voice = value.GetVoice()
			kind.Duration = value.GetDuration()
			if kind.Voice {
				kind.Kind = "voice"
				kind.Type = "语音"
			} else {
				kind.Kind = "audio"
				kind.Type = "音频"
			}
		case *tg.DocumentAttributeImageSize:
			kind.Width = value.GetW()
			kind.Height = value.GetH()
			if kind.Kind == "" {
				kind.Kind = "image"
				kind.Type = "图片"
				kind.Visual = true
			}
		case *tg.DocumentAttributeFilename:
			kind.FileName = strings.TrimSpace(value.GetFileName())
		}
	}
	if kind.Kind == "" {
		switch {
		case strings.HasPrefix(mimeType, "image/"):
			kind.Kind = "image"
			kind.Type = "图片"
			kind.Visual = true
		case strings.HasPrefix(mimeType, "video/"):
			kind.Kind = "video"
			kind.Type = "视频"
			kind.Visual = true
			kind.Video = true
		case strings.HasPrefix(mimeType, "audio/"):
			kind.Kind = "audio"
			kind.Type = "音频"
		default:
			kind.Kind = "document"
			kind.Type = "文件"
		}
	}
	if kind.FileName == "" {
		kind.FileName = genericDocumentName(document)
	}
	return kind
}

func genericDocumentName(document *tg.Document) string {
	extension := strings.ToLower(fileExtension(document.GetMimeType()))
	if extension == "" {
		extension = ".bin"
	}
	return "附件" + extension
}

func fileExtension(mimeType string) string {
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "application/pdf":
		return ".pdf"
	case "application/zip":
		return ".zip"
	case "text/plain":
		return ".txt"
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "video/mp4":
		return ".mp4"
	case "video/webm":
		return ".webm"
	case "audio/ogg":
		return ".ogg"
	case "audio/mpeg", "audio/mp3":
		return ".mp3"
	default:
		return ""
	}
}

func photoDimensions(sizes []tg.PhotoSizeClass) (width, height int, size int64) {
	bestArea := 0
	for _, candidate := range sizes {
		var candidateWidth, candidateHeight int
		var candidateSize int64
		switch value := candidate.(type) {
		case *tg.PhotoSize:
			candidateWidth, candidateHeight = value.W, value.H
			candidateSize = int64(value.Size)
		case *tg.PhotoCachedSize:
			candidateWidth, candidateHeight = value.W, value.H
			candidateSize = int64(len(value.Bytes))
		case *tg.PhotoSizeProgressive:
			candidateWidth, candidateHeight = value.W, value.H
			if len(value.Sizes) > 0 {
				candidateSize = int64(value.Sizes[len(value.Sizes)-1])
			}
		}
		area := candidateWidth * candidateHeight
		if area > bestArea {
			width, height, size, bestArea = candidateWidth, candidateHeight, candidateSize, area
		}
	}
	return width, height, size
}

func photoPreviewSize(sizes []tg.PhotoSizeClass, preferredWidth int) string {
	type candidate struct {
		kind  string
		width int
	}
	items := make([]candidate, 0, len(sizes))
	for _, raw := range sizes {
		switch value := raw.(type) {
		case *tg.PhotoSize:
			if value.GetType() != "" && value.GetW() > 0 {
				items = append(items, candidate{kind: value.GetType(), width: value.GetW()})
			}
		case *tg.PhotoSizeProgressive:
			if value.GetType() != "" && value.GetW() > 0 {
				items = append(items, candidate{kind: value.GetType(), width: value.GetW()})
			}
		case *tg.PhotoCachedSize:
			if value.GetType() != "" && value.GetW() > 0 {
				items = append(items, candidate{kind: value.GetType(), width: value.GetW()})
			}
		case *tg.PhotoStrippedSize:
			if value.GetType() != "" {
				items = append(items, candidate{kind: value.GetType(), width: 1})
			}
		}
	}
	if len(items) == 0 {
		return ""
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].width < items[j].width
	})
	for _, item := range items {
		if item.width >= preferredWidth {
			return item.kind
		}
	}
	return items[len(items)-1].kind
}

func hasRasterPhotoSize(sizes []tg.PhotoSizeClass) bool {
	for _, raw := range sizes {
		switch raw.(type) {
		case *tg.PhotoSize, *tg.PhotoCachedSize, *tg.PhotoSizeProgressive:
			return true
		}
	}
	return false
}

func documentPreviewSize(thumbs []tg.PhotoSizeClass, preferredWidth int) string {
	return photoPreviewSize(thumbs, preferredWidth)
}

func unixTime(seconds int) time.Time {
	if seconds <= 0 {
		return time.Time{}
	}
	return time.Unix(int64(seconds), 0).UTC()
}

func fallback(value, defaultValue string) string {
	if strings.TrimSpace(value) == "" {
		return defaultValue
	}
	return value
}
