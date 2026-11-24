package telegramchat

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/gotd/td/telegram/thumbnail"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"github.com/gotd/td/tgmock"
)

func TestAvatarLocationUsesSmallestUsefulThumbnail(t *testing.T) {
	photo := &tg.Photo{
		Sizes: []tg.PhotoSizeClass{
			&tg.PhotoSize{Type: "s", W: 64, H: 64, Size: 100},
			&tg.PhotoSize{Type: "m", W: 320, H: 320, Size: 1_000},
			&tg.PhotoSize{Type: "x", W: 800, H: 800, Size: 5_000},
		},
	}
	photo.SetFlags()

	location, err := avatarLocation(photo)
	if err != nil {
		t.Fatalf("avatarLocation() error = %v", err)
	}
	if location.ThumbSize != "m" {
		t.Fatalf("avatar thumbnail = %q, want m", location.ThumbSize)
	}
}

func TestAvatarLocationRejectsEmptyPhotos(t *testing.T) {
	_, err := avatarLocation(&tg.Photo{
		Sizes: []tg.PhotoSizeClass{&tg.PhotoSizeEmpty{}},
	})
	if !errors.Is(err, ErrNoAvatar) {
		t.Fatalf("avatarLocation() error = %v, want ErrNoAvatar", err)
	}
}

func TestNewAvatarRejectsEmptyResponse(t *testing.T) {
	_, err := newAvatar(nil)
	if !errors.Is(err, ErrNoAvatar) {
		t.Fatalf("newAvatar(nil) error = %v, want ErrNoAvatar", err)
	}
}

func TestNewAvatarAcceptsImagePayload(t *testing.T) {
	avatar, err := newAvatar(testPNG())
	if err != nil {
		t.Fatalf("newAvatar() error = %v", err)
	}
	if avatar.ContentType != "image/png" {
		t.Fatalf("content type = %q, want image/png", avatar.ContentType)
	}
}

func TestNewAvatarRejectsIncompleteImagePayload(t *testing.T) {
	if _, err := newAvatar([]byte("\x89PNG\r\n\x1a\n")); !errors.Is(err, ErrNoAvatar) {
		t.Fatalf("newAvatar() error = %v, want ErrNoAvatar", err)
	}
}

func TestNewMediaPreviewRejectsIncompleteImagePayload(t *testing.T) {
	if _, err := newMediaPreview([]byte("\x89PNG\r\n\x1a\n")); !errors.Is(err, ErrNoMediaPreview) {
		t.Fatalf("newMediaPreview() error = %v, want ErrNoMediaPreview", err)
	}
}

func TestNewMediaPreviewAcceptsCompleteImagePayload(t *testing.T) {
	preview, err := newMediaPreview(testPNG())
	if err != nil {
		t.Fatalf("newMediaPreview() error = %v", err)
	}
	if preview.ContentType != "image/png" || !bytes.Equal(preview.Data, testPNG()) {
		t.Fatalf("preview = %q, %x", preview.ContentType, preview.Data)
	}
}

func TestUserPresenceMapsOfficialStatuses(t *testing.T) {
	lastSeen := int(time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC).Unix())
	tests := []struct {
		name   string
		status tg.UserStatusClass
		state  string
		seen   bool
	}{
		{name: "online", status: &tg.UserStatusOnline{Expires: lastSeen + 60}, state: "online"},
		{name: "offline", status: &tg.UserStatusOffline{WasOnline: lastSeen}, state: "offline", seen: true},
		{name: "recently", status: &tg.UserStatusRecently{}, state: "recently"},
		{name: "last week", status: &tg.UserStatusLastWeek{}, state: "last_week"},
		{name: "last month", status: &tg.UserStatusLastMonth{}, state: "last_month"},
		{name: "hidden", status: &tg.UserStatusEmpty{}, state: "hidden"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			presence := userPresence(test.status)
			if presence == nil || presence.State != test.state {
				t.Fatalf("userPresence() = %+v, want state %q", presence, test.state)
			}
			if test.seen && (presence.LastSeenAt == nil || presence.LastSeenAt.Unix() != int64(lastSeen)) {
				t.Fatalf("last seen = %v, want %d", presence.LastSeenAt, lastSeen)
			}
		})
	}
}

func TestNewMediaPreviewAcceptsOnlyImagePayloads(t *testing.T) {
	preview, err := newMediaPreview(testPNG())
	if err != nil {
		t.Fatalf("newMediaPreview() error = %v", err)
	}
	if preview.ContentType != "image/png" {
		t.Fatalf("content type = %q, want image/png", preview.ContentType)
	}
	for _, payload := range [][]byte{nil, []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>"), []byte("%PDF-1.7")} {
		if _, err := newMediaPreview(payload); !errors.Is(err, ErrNoMediaPreview) {
			t.Fatalf("newMediaPreview(%q) error = %v, want ErrNoMediaPreview", payload, err)
		}
	}
}

func TestCacheMessagesResultCachesPeerIdentity(t *testing.T) {
	service := &Service{peers: make(map[string]cachedPeer)}
	user := &tg.User{ID: 42, AccessHash: 7}
	user.SetFlags()
	result := &tg.MessagesChannelMessages{
		Users: []tg.UserClass{user},
	}

	service.cacheMessagesResult(9, result, time.Now())

	peer, ok := service.readPeer(9, "user", 42, time.Now())
	if !ok {
		t.Fatal("message user was not cached")
	}
	if got := peer.(*tg.InputPeerUser).AccessHash; got != 7 {
		t.Fatalf("cached access hash = %d, want 7", got)
	}
}

func TestResolveInputPeerUsesSelfPeerForCurrentAccount(t *testing.T) {
	service := &Service{peers: make(map[string]cachedPeer)}
	peer, err := service.resolveInputPeer(
		context.Background(),
		nil,
		850003,
		"user",
		850003,
	)
	if err != nil {
		t.Fatalf("resolveInputPeer() error = %v", err)
	}
	if _, ok := peer.(*tg.InputPeerSelf); !ok {
		t.Fatalf("resolveInputPeer() = %T, want inputPeerSelf", peer)
	}
	if !peerMatches(&tg.PeerUser{UserID: 850003}, peer, 850003) {
		t.Fatal("inputPeerSelf must match the current user peer")
	}
	if peerMatches(&tg.PeerUser{UserID: 42}, peer, 850003) {
		t.Fatal("inputPeerSelf must not match another user")
	}
}

func TestMediaPreviewCacheBoundsEntriesAndCopiesData(t *testing.T) {
	service := &Service{media: make(map[string]cachedMediaPreview)}
	now := time.Now()
	for index := 0; index < mediaCacheEntries; index++ {
		key := fmt.Sprintf("key-%d", index)
		service.writeMediaPreview(key, MediaPreview{Data: []byte(fmt.Sprintf("data-%d", index))}, now)
	}
	service.writeMediaPreview("new", MediaPreview{Data: []byte("new")}, now.Add(time.Second))
	if len(service.media) != mediaCacheEntries {
		t.Fatalf("media cache size = %d, want %d", len(service.media), mediaCacheEntries)
	}
	preview, ok := service.readMediaPreview("new", now.Add(time.Second))
	if !ok {
		t.Fatal("new preview must be readable")
	}
	preview.Data[0] = 'X'
	again, ok := service.readMediaPreview("new", now.Add(time.Second))
	if !ok || string(again.Data) != "new" {
		t.Fatalf("cached preview was mutated: %q", again.Data)
	}
}

func TestDeleteMediaPreviewRemovesStaleSpoilerPreview(t *testing.T) {
	service := &Service{media: make(map[string]cachedMediaPreview)}
	now := time.Now()
	service.writeMediaPreview("photo", MediaPreview{Data: []byte("cached")}, now)

	service.deleteMediaPreview("photo")

	if _, ok := service.readMediaPreview("photo", now); ok {
		t.Fatal("spoiler media must invalidate the old preview")
	}
}

func TestMediaPreviewCacheEnforcesByteBudget(t *testing.T) {
	service := &Service{media: make(map[string]cachedMediaPreview)}
	now := time.Now()
	first := make([]byte, mediaCacheBytes/2)
	second := make([]byte, mediaCacheBytes/2+1)
	service.writeMediaPreview("first", MediaPreview{Data: first}, now)
	service.writeMediaPreview("second", MediaPreview{Data: second}, now.Add(time.Second))

	if _, ok := service.readMediaPreview("first", now.Add(2*time.Second)); ok {
		t.Fatal("byte budget must evict the oldest preview")
	}
	if cached, ok := service.readMediaPreview("second", now.Add(2*time.Second)); !ok ||
		len(cached.Data) != len(second) {
		t.Fatalf("latest preview missing after byte-budget eviction: %d, %t", len(cached.Data), ok)
	}
}

func TestDocumentPreviewRequiresVisibleThumbnail(t *testing.T) {
	document := &tg.Document{
		ID:       17,
		MimeType: "video/mp4",
		Attributes: []tg.DocumentAttributeClass{
			&tg.DocumentAttributeVideo{W: 1280, H: 720},
		},
	}
	document.SetThumbs([]tg.PhotoSizeClass{
		&tg.PhotoSize{Type: "m", W: 320, H: 180, Size: 100},
	})
	document.SetFlags()
	if !documentMediaKind(document).Visual {
		t.Fatal("video document must be visual")
	}
	media := &tg.MessageMediaDocument{}
	media.SetDocument(document)
	location, err := mediaThumbnailLocation(media)
	if err != nil {
		t.Fatalf("mediaThumbnailLocation() error = %v", err)
	}
	if location == nil {
		t.Fatal("video thumbnail location is nil")
	}
}

func TestDocumentPreviewReturnsPDFThumbnailWithoutImageMIME(t *testing.T) {
	document := &tg.Document{
		ID:       18,
		MimeType: "application/pdf",
		Size:     10 << 20,
	}
	document.SetThumbs([]tg.PhotoSizeClass{
		&tg.PhotoSize{Type: "m", W: 320, H: 180, Size: 100},
	})
	document.SetFlags()
	location, err := documentPreviewLocation(document)
	if err != nil {
		t.Fatalf("documentPreviewLocation() error = %v", err)
	}
	if location == nil {
		t.Fatal("PDF thumbnail location is nil")
	}
}

func TestDocumentPreviewFallsBackToSafeSmallImage(t *testing.T) {
	document := &tg.Document{
		ID:       19,
		MimeType: "image/jpeg",
		Size:     2048,
	}
	document.SetFlags()
	location, err := documentPreviewLocation(document)
	if err != nil {
		t.Fatalf("documentPreviewLocation() error = %v", err)
	}
	if _, ok := location.(*tg.InputDocumentFileLocation); !ok {
		t.Fatalf("location = %T, want inputDocumentFileLocation", location)
	}
}

func TestDocumentPreviewRejectsLargeSafeImageWithoutThumbnail(t *testing.T) {
	document := &tg.Document{
		ID:       20,
		MimeType: "image/png",
		Size:     maxMediaBytes + 1,
	}
	document.SetFlags()
	if _, err := documentPreviewLocation(document); !errors.Is(err, ErrNoMediaPreview) {
		t.Fatalf("documentPreviewLocation() error = %v, want ErrNoMediaPreview", err)
	}
}

func TestDocumentPreviewDoesNotUseFullVideoAsImageFallback(t *testing.T) {
	document := &tg.Document{
		ID:       21,
		MimeType: "video/mp4",
		Size:     2048,
		Attributes: []tg.DocumentAttributeClass{
			&tg.DocumentAttributeVideo{W: 1280, H: 720},
		},
	}
	document.SetFlags()
	if _, err := documentPreviewLocation(document); !errors.Is(err, ErrNoMediaPreview) {
		t.Fatalf("documentPreviewLocation() error = %v, want ErrNoMediaPreview", err)
	}
}

func TestDocumentPreviewDoesNotDownloadUnsafeVisualMediaWithoutThumbnail(t *testing.T) {
	for _, mimeType := range []string{
		"image/svg+xml",
		"image/heic",
		"application/xhtml+xml",
	} {
		document := &tg.Document{
			ID:       22,
			MimeType: mimeType,
			Size:     2048,
			Attributes: []tg.DocumentAttributeClass{
				&tg.DocumentAttributeImageSize{W: 1280, H: 720},
			},
		}
		document.SetFlags()
		if _, err := documentPreviewLocation(document); !errors.Is(err, ErrNoMediaPreview) {
			t.Fatalf("documentPreviewLocation(%s) error = %v, want ErrNoMediaPreview", mimeType, err)
		}
	}
}

func TestMediaThumbnailLocationRejectsSpoilerMedia(t *testing.T) {
	photo := &tg.Photo{
		ID: 24,
		Sizes: []tg.PhotoSizeClass{
			&tg.PhotoSize{Type: "m", W: 320, H: 180},
		},
	}
	photo.SetFlags()
	media := &tg.MessageMediaPhoto{Spoiler: true}
	media.SetPhoto(photo)
	media.SetFlags()
	if !mediaSpoiler(media) {
		t.Fatal("photo with spoiler flag must be recognized")
	}
	document := &tg.Document{ID: 25, MimeType: "image/jpeg"}
	document.SetFlags()
	documentMedia := &tg.MessageMediaDocument{Spoiler: true}
	documentMedia.SetDocument(document)
	documentMedia.SetFlags()
	if !mediaSpoiler(documentMedia) {
		t.Fatal("document with spoiler flag must be recognized")
	}
}

func TestClassifyDeleteErrorMapsForbidden(t *testing.T) {
	for _, code := range []string{tg.ErrMessageDeleteForbidden, "SELF_DELETE_RESTRICTED"} {
		err := classifyDeleteError(tgerr.New(403, code))
		if !errors.Is(err, ErrDeleteForbidden) {
			t.Fatalf("classifyDeleteError(%s) error = %v, want ErrDeleteForbidden", code, err)
		}
	}
}

func TestClassifyDeleteErrorMapsRejectedMessages(t *testing.T) {
	for _, code := range []string{tg.ErrMessageIDInvalid, tg.ErrChatAdminRequired} {
		err := classifyDeleteError(tgerr.New(400, code))
		if !errors.Is(err, ErrDeleteRejected) {
			t.Fatalf("classifyDeleteError(%s) error = %v, want ErrDeleteRejected", code, err)
		}
	}
}

func TestInlineThumbnailExpandsStrippedThumbnailWithMatchingLocation(t *testing.T) {
	document := &tg.Document{ID: 21, MimeType: "application/octet-stream"}
	document.SetThumbs([]tg.PhotoSizeClass{
		&tg.PhotoStrippedSize{Type: "s", Bytes: []byte{1, 1, 1}},
	})
	document.SetFlags()
	media := &tg.MessageMediaDocument{}
	media.SetDocument(document)
	location := &tg.InputDocumentFileLocation{
		ID:        document.GetID(),
		ThumbSize: "s",
	}
	data, ok, err := inlineThumbnail(media, location)
	if err != nil || !ok || len(data) == 0 {
		t.Fatalf("inlineThumbnail() = %d bytes, %t, %v", len(data), ok, err)
	}
	location.ThumbSize = "m"
	if _, ok, err := inlineThumbnail(media, location); err != nil || ok {
		t.Fatalf("mismatched stripped thumbnail = %t, %v, want false, nil", ok, err)
	}
}

func TestInlineThumbnailAcceptsValidStrippedThumbnail(t *testing.T) {
	data, err := thumbnail.Expand([]byte{1, 1, 1})
	if err != nil {
		t.Fatalf("thumbnail.Expand() error = %v", err)
	}
	document := &tg.Document{ID: 23, MimeType: "image/jpeg"}
	document.SetThumbs([]tg.PhotoSizeClass{
		&tg.PhotoStrippedSize{Type: "s", Bytes: []byte{1, 1, 1}},
	})
	document.SetFlags()
	media := &tg.MessageMediaDocument{}
	media.SetDocument(document)
	location := &tg.InputDocumentFileLocation{ID: document.GetID(), ThumbSize: "s"}

	decoded, ok, err := inlineThumbnail(media, location)
	if err != nil || !ok || string(decoded) != string(data) {
		t.Fatalf("inlineThumbnail() = %d bytes, %t, %v", len(decoded), ok, err)
	}
}

func TestInlineThumbnailUsesCachedPhotoBytesWithoutDownload(t *testing.T) {
	photo := &tg.Photo{
		ID: 22,
		Sizes: []tg.PhotoSizeClass{
			&tg.PhotoCachedSize{Type: "m", W: 320, H: 180, Bytes: []byte("cached-image")},
		},
	}
	media := &tg.MessageMediaPhoto{}
	media.SetPhoto(photo)
	location := &tg.InputPhotoFileLocation{ID: photo.GetID(), ThumbSize: "m"}

	data, ok, err := inlineThumbnail(media, location)
	if err != nil || !ok || string(data) != "cached-image" {
		t.Fatalf("inlineThumbnail() = %q, %t, %v", data, ok, err)
	}
	location.ThumbSize = "x"
	if _, ok, err := inlineThumbnail(media, location); err != nil || ok {
		t.Fatalf("mismatched cached thumbnail = %t, %v, want false, nil", ok, err)
	}
}

func TestPhotoThumbnailLocationHandlesOnlyStrippedPreview(t *testing.T) {
	photo := &tg.Photo{
		ID: 27,
		Sizes: []tg.PhotoSizeClass{
			&tg.PhotoStrippedSize{Type: "s", Bytes: []byte{1, 1, 1}},
		},
	}
	photo.SetFlags()
	location, err := photoThumbnailLocation(photo)
	if err != nil {
		t.Fatalf("photoThumbnailLocation() error = %v", err)
	}
	if location.GetThumbSize() != "s" {
		t.Fatalf("thumbnail = %q, want s", location.GetThumbSize())
	}
}

func TestDeleteMessagesByIDReturnsAfterSuccessfulTelegramRPC(t *testing.T) {
	for _, revoke := range []bool{false, true} {
		t.Run(fmt.Sprintf("revoke=%t", revoke), func(t *testing.T) {
			mock := tgmock.NewRequire(t)
			request := &tg.MessagesDeleteMessagesRequest{
				Revoke: revoke,
				ID:     []int{391, 392},
			}
			request.SetFlags()
			mock.ExpectCall(request).ThenResult(&tg.MessagesAffectedMessages{Pts: 10, PtsCount: 2})
			api := tg.NewClient(mock)
			peer := &tg.InputPeerUser{UserID: 777000, AccessHash: 9}
			if err := deleteMessagesByID(
				context.Background(),
				api,
				peer,
				[]int{391, 392},
				revoke,
			); err != nil {
				t.Fatalf("deleteMessagesByID() error = %v", err)
			}
		})
	}
}

func TestDeleteMessagesByIDAcceptsUnchangedTelegramState(t *testing.T) {
	mock := tgmock.NewRequire(t)
	request := &tg.MessagesDeleteMessagesRequest{ID: []int{391}}
	request.SetFlags()
	mock.ExpectCall(request).ThenResult(&tg.MessagesAffectedMessages{Pts: 10, PtsCount: 0})
	api := tg.NewClient(mock)
	peer := &tg.InputPeerUser{UserID: 777000, AccessHash: 9}
	if err := deleteMessagesByID(context.Background(), api, peer, []int{391}, false); err != nil {
		t.Fatalf("deleteMessagesByID() error = %v, want idempotent success", err)
	}
}

func TestDeleteMessagesByIDUsesOnlyMessageIDsForNonChannelPeers(t *testing.T) {
	for _, peer := range []tg.InputPeerClass{
		&tg.InputPeerUser{UserID: 777000, AccessHash: 9},
		&tg.InputPeerChat{ChatID: 42},
	} {
		mock := tgmock.NewRequire(t)
		request := &tg.MessagesDeleteMessagesRequest{ID: []int{391}}
		request.SetFlags()
		mock.ExpectCall(request).ThenResult(&tg.MessagesAffectedMessages{})
		api := tg.NewClient(mock)
		if err := deleteMessagesByID(context.Background(), api, peer, []int{391}, false); err != nil {
			t.Fatalf("deleteMessagesByID(%T) error = %v", peer, err)
		}
	}
}

func TestDeleteMessagesByIDSendsProtectionDecisionToTelegram(t *testing.T) {
	for _, code := range []string{
		tg.ErrMessageDeleteForbidden,
		"SELF_DELETE_RESTRICTED",
	} {
		t.Run(code, func(t *testing.T) {
			mock := tgmock.NewRequire(t)
			request := &tg.MessagesDeleteMessagesRequest{ID: []int{391}}
			request.SetFlags()
			mock.ExpectCall(request).ThenRPCErr(tgerr.New(403, code))
			api := tg.NewClient(mock)
			peer := &tg.InputPeerUser{UserID: 777000, AccessHash: 9}

			err := deleteMessagesByID(context.Background(), api, peer, []int{391}, false)
			if !errors.Is(err, ErrDeleteForbidden) {
				t.Fatalf("deleteMessagesByID() error = %v, want ErrDeleteForbidden", err)
			}
		})
	}
}

func TestDeleteMessagesByIDUsesSelectedChannelMessageIDs(t *testing.T) {
	mock := tgmock.NewRequire(t)
	request := &tg.ChannelsDeleteMessagesRequest{
		Channel: &tg.InputChannel{ChannelID: 410, AccessHash: 82},
		ID:      []int{390, 391},
	}
	mock.ExpectCall(request).ThenResult(&tg.MessagesAffectedMessages{})
	api := tg.NewClient(mock)
	peer := &tg.InputPeerChannel{ChannelID: 410, AccessHash: 82}

	if err := deleteMessagesByID(
		context.Background(),
		api,
		peer,
		[]int{390, 391},
		false,
	); err != nil {
		t.Fatalf("deleteMessagesByID(channel) error = %v", err)
	}
}

func TestClassifyDeleteErrorMapsMessageIDInvalid(t *testing.T) {
	err := classifyDeleteError(tgerr.New(400, "MSG_ID_INVALID"))
	if !errors.Is(err, ErrDeleteRejected) {
		t.Fatalf("classifyDeleteError() error = %v, want ErrDeleteRejected", err)
	}
}

func TestClassifyDeleteResultPreservesUnclassifiedErrors(t *testing.T) {
	err := classifyDeleteResult(errors.New("unclassified Telegram delete failure"), nil)
	if !errors.Is(err, ErrDeleteFailed) {
		t.Fatalf("classifyDeleteResult() error = %v, want ErrDeleteFailed", err)
	}
}

func TestClassifyDeleteResultKeepsFloodWaitClassification(t *testing.T) {
	err := classifyDeleteResult(tgerr.New(420, "FLOOD_WAIT_17"), nil)
	if wait, ok := tgerr.AsFloodWait(err); !ok || wait != 17*time.Second {
		t.Fatalf("classifyDeleteResult() error = %v, want 17s flood wait", err)
	}
}

func TestClassifyDeleteResultTreatsEmptyAffectedMessagesAsAccepted(t *testing.T) {
	if err := classifyDeleteResult(nil, &tg.MessagesAffectedMessages{}); err != nil {
		t.Fatalf("classifyDeleteResult() error = %v, want nil", err)
	}
}

func testPNG() []byte {
	return []byte{
		'\x89', 'P', 'N', 'G', '\r', '\n', '\x1a', '\n',
		'0', '0', '0', '0',
		'I', 'E', 'N', 'D', '\xae', 'B', '`', '\x82',
	}
}

func TestConversationCacheIsAccountScopedAndCopied(t *testing.T) {
	service := &Service{history: make(map[string]cachedConversation)}
	now := time.Now().UTC()
	service.writeConversationCache(9, "user", 42, MessagePage{
		Items: []Message{{
			ID:        7,
			Text:      "cached",
			Direction: "incoming",
		}},
		NextBeforeID: 6,
	}, now)

	cached, ok := service.CachedConversation(9, "user", 42)
	if !ok || len(cached.Items) != 1 || cached.NextBeforeID != 6 ||
		!cached.UpdatedAt.Equal(now) {
		t.Fatalf("CachedConversation() = %+v, %t", cached, ok)
	}
	cached.Items[0].Text = "mutated by caller"
	again, ok := service.CachedConversation(9, "user", 42)
	if !ok || again.Items[0].Text != "cached" {
		t.Fatalf("conversation cache was mutated: %+v", again)
	}
	if _, ok := service.CachedConversation(10, "user", 42); ok {
		t.Fatal("conversation cache must be account scoped")
	}
}

func TestConversationCacheRemovesOnlyConfirmedMessageIDs(t *testing.T) {
	service := &Service{history: make(map[string]cachedConversation)}
	service.writeConversationCache(9, "user", 42, MessagePage{
		Items: []Message{
			{ID: 7, Text: "first"},
			{ID: 8, Text: "second"},
		},
		NextBeforeID: 6,
	}, time.Now())

	service.RemoveCachedMessages(9, "user", 42, []int{7})
	cached, ok := service.CachedConversation(9, "user", 42)
	if !ok || len(cached.Items) != 1 || cached.Items[0].ID != 8 ||
		cached.NextBeforeID != 6 {
		t.Fatalf("cached conversation after delete = %+v, %t", cached, ok)
	}
}

func TestConversationCacheIsBoundedAndExpires(t *testing.T) {
	service := &Service{history: make(map[string]cachedConversation)}
	now := time.Now().UTC()
	items := make([]Message, conversationCacheItems+5)
	for index := range items {
		items[index].ID = index + 1
	}
	service.writeConversationCache(9, "user", 42, MessagePage{Items: items}, now)
	cached, ok := service.CachedConversation(9, "user", 42)
	if !ok || len(cached.Items) != conversationCacheItems {
		t.Fatalf("bounded cache has %d items, want %d", len(cached.Items), conversationCacheItems)
	}
	if cached.Items[0].ID != 6 || cached.Items[len(cached.Items)-1].ID != conversationCacheItems+5 {
		t.Fatalf("bounded cache kept unexpected message window: %+v", cached.Items)
	}

	for index := 0; index < conversationCacheLimit+5; index++ {
		service.writeConversationCache(10, "user", int64(index+100), MessagePage{
			Items: []Message{{ID: index + 1}},
		}, now)
	}
	if len(service.history) != conversationCacheLimit {
		t.Fatalf("conversation cache has %d entries, want %d", len(service.history), conversationCacheLimit)
	}

	expiredAt := now.Add(-conversationCacheTTL - time.Second)
	service.writeConversationCache(11, "user", 1, MessagePage{
		Items: []Message{{ID: 7}},
	}, expiredAt)
	if _, ok := service.CachedConversation(11, "user", 1); ok {
		t.Fatal("expired conversation cache entry must not be served")
	}
}

func TestMergeConversationCacheKeepsHistoryAndAppliesLatestWindow(t *testing.T) {
	service := &Service{history: make(map[string]cachedConversation)}
	now := time.Now().UTC()
	service.writeConversationCache(9, "user", 42, MessagePage{
		Items: []Message{
			{ID: 8, Text: "older"},
			{ID: 9, Text: "cached"},
		},
		NextBeforeID: 8,
	}, now.Add(-time.Minute))
	service.mergeConversationCache(9, "user", 42, MessagePage{
		Items: []Message{
			{ID: 10, Text: "newer"},
			{ID: 9, Text: "edited"},
		},
		LatestItems: []Message{
			{ID: 10, Text: "newer"},
			{ID: 9, Text: "edited"},
		},
		Limit: 50,
	}, now)

	cached, ok := service.CachedConversation(9, "user", 42)
	if !ok || len(cached.Items) != 3 {
		t.Fatalf("merged cache = %+v, %t; want messages 8..10", cached, ok)
	}
	if cached.Items[0].ID != 10 || cached.Items[0].Text != "newer" ||
		cached.Items[1].ID != 9 || cached.Items[1].Text != "edited" ||
		cached.Items[2].ID != 8 {
		t.Fatalf("merged cache order = %+v", cached.Items)
	}
}
