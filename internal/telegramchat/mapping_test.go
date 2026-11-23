package telegramchat

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gotd/td/tg"
)

func TestMapDialogsBuildsStableChatItems(t *testing.T) {
	user := &tg.User{ID: 42, FirstName: "Ada", LastName: "Lovelace", Username: "ada"}
	user.SetFlags()
	channel := &tg.Channel{ID: 84, Title: "Telegram News", Username: "telegram"}
	channel.SetFlags()
	message := &tg.Message{
		ID:      7,
		PeerID:  &tg.PeerUser{UserID: 42},
		Message: "hello",
		Date:    1_700_000_000,
	}
	message.SetFlags()
	userDialog := &tg.Dialog{Peer: &tg.PeerUser{UserID: 42}, UnreadCount: 3, Pinned: true}
	userDialog.SetFlags()
	result := &tg.MessagesDialogs{
		Dialogs: []tg.DialogClass{
			userDialog,
			&tg.Dialog{Peer: &tg.PeerChannel{ChannelID: 84}},
		},
		Messages: []tg.MessageClass{message},
		Users:    []tg.UserClass{user},
		Chats:    []tg.ChatClass{channel},
	}

	page, err := mapDialogs(result, 50)
	if err != nil {
		t.Fatalf("mapDialogs() error = %v", err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(page.Items))
	}
	if page.Items[0].ID != "user:42" || page.Items[0].Title != "Ada Lovelace" {
		t.Fatalf("user dialog = %+v", page.Items[0])
	}
	if page.Items[0].Preview != "hello" || page.Items[0].UnreadCount != 3 || !page.Items[0].Pinned {
		t.Fatalf("user message metadata = %+v", page.Items[0])
	}
	if page.Items[1].ID != "channel:84" || page.Items[1].Title != "Telegram News" {
		t.Fatalf("channel dialog = %+v", page.Items[1])
	}
	if page.Items[1].LastMessage != nil {
		t.Fatalf("channel without a summary message must not invent a timestamp: %+v", page.Items[1])
	}
	encoded, err := json.Marshal(page.Items[1])
	if err != nil {
		t.Fatalf("marshal channel dialog: %v", err)
	}
	if strings.Contains(string(encoded), "last_message_at") {
		t.Fatalf("missing timestamp must be omitted, got %s", encoded)
	}
}

func TestMapMessagesSortsNewestFirstAndPaginates(t *testing.T) {
	user := &tg.User{ID: 42, FirstName: "Ada"}
	user.SetFlags()
	older := &tg.Message{
		ID:      5,
		PeerID:  &tg.PeerUser{UserID: 42},
		FromID:  &tg.PeerUser{UserID: 42},
		Message: "older",
		Out:     true,
	}
	older.SetFlags()
	newer := &tg.Message{
		ID:      8,
		PeerID:  &tg.PeerUser{UserID: 42},
		FromID:  &tg.PeerUser{UserID: 42},
		Message: "newer",
	}
	newer.SetFlags()
	result := &tg.MessagesMessages{
		Messages: []tg.MessageClass{
			older,
			newer,
		},
		Users: []tg.UserClass{user},
	}

	page, err := mapMessages(result, 2, 0, "")
	if err != nil {
		t.Fatalf("mapMessages() error = %v", err)
	}
	if len(page.Items) != 2 || page.Items[0].ID != 8 || page.Items[1].ID != 5 {
		t.Fatalf("message order = %+v", page.Items)
	}
	if page.Items[0].Sender != "Ada" || page.NextBeforeID != 5 {
		t.Fatalf("message page = %+v", page)
	}
	if page.Items[0].Outgoing || !page.Items[1].Outgoing {
		t.Fatalf("message directions = %+v", page.Items)
	}
	if page.Items[0].Direction != "incoming" || page.Items[1].Direction != "outgoing" {
		t.Fatalf("explicit directions = %+v", page.Items)
	}
}

func TestMapMessagesMarksServiceMessages(t *testing.T) {
	service := &tg.MessageService{
		ID:     10,
		PeerID: &tg.PeerUser{UserID: 777000},
		Date:   1_700_000_000,
		Action: &tg.MessageActionEmpty{},
	}
	service.SetFlags()

	page, err := mapMessages(&tg.MessagesMessages{
		Messages: []tg.MessageClass{service},
	}, 1, 0, "")
	if err != nil {
		t.Fatalf("mapMessages() error = %v", err)
	}
	if len(page.Items) != 1 || !page.Items[0].Service {
		t.Fatalf("service message = %+v", page.Items)
	}
	if page.Items[0].Direction != "incoming" {
		t.Fatalf("service direction = %+v", page.Items[0])
	}
}

func TestMapMessagesMarksOutgoingServiceMessagesWithSelfIdentity(t *testing.T) {
	service := &tg.MessageService{
		ID:     10,
		PeerID: &tg.PeerUser{UserID: 42},
		Date:   1_700_000_000,
		Out:    true,
		Action: &tg.MessageActionEmpty{},
	}
	service.SetFlags()

	page, err := mapMessages(&tg.MessagesMessages{
		Messages: []tg.MessageClass{service},
	}, 1, 850003, "Current Account")
	if err != nil {
		t.Fatalf("mapMessages() error = %v", err)
	}
	if len(page.Items) != 1 ||
		page.Items[0].Sender != "Current Account" ||
		page.Items[0].SenderID != 850003 ||
		page.Items[0].Direction != "outgoing" ||
		!page.Items[0].Service {
		t.Fatalf("outgoing service message = %+v", page.Items)
	}
}

func TestMapMessagesIncludesMediaMetadataWithoutBrowserSecrets(t *testing.T) {
	message := &tg.Message{
		ID:      9,
		FromID:  &tg.PeerUser{UserID: 42},
		Message: "report",
	}
	message.SetFlags()
	documentMedia := &tg.MessageMediaDocument{}
	documentMedia.SetDocument(&tg.Document{
		ID:            7001,
		AccessHash:    8002,
		FileReference: []byte("private-reference"),
		DCID:          2,
		MimeType:      "application/pdf",
		Size:          2048,
		Attributes: []tg.DocumentAttributeClass{
			&tg.DocumentAttributeFilename{FileName: "report.pdf"},
		},
	})
	message.SetMedia(documentMedia)
	result := &tg.MessagesMessages{Messages: []tg.MessageClass{message}}

	page, err := mapMessages(result, 1, 0, "")
	if err != nil {
		t.Fatalf("mapMessages() error = %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Media == nil {
		t.Fatalf("mapped messages = %+v", page.Items)
	}
	media := page.Items[0].Media
	if media.Kind != "document" ||
		media.ID != 7001 ||
		media.MimeType != "application/pdf" ||
		media.FileName != "report.pdf" ||
		media.Size != 2048 {
		t.Fatalf("mapped media = %+v", media)
	}
	encoded, err := json.Marshal(page.Items[0])
	if err != nil {
		t.Fatalf("marshal mapped message: %v", err)
	}
	if strings.Contains(string(encoded), "private-reference") ||
		strings.Contains(string(encoded), "access_hash") {
		t.Fatalf("browser message leaked media reference: %s", encoded)
	}
}

func TestMapMessagesAllowsRasterThumbnailForNonImageDocument(t *testing.T) {
	message := &tg.Message{
		ID:      9,
		FromID:  &tg.PeerUser{UserID: 42},
		Message: "report",
	}
	message.SetFlags()
	document := &tg.Document{
		ID:       7001,
		MimeType: "application/pdf",
		Size:     2048,
		Attributes: []tg.DocumentAttributeClass{
			&tg.DocumentAttributeFilename{FileName: "report.pdf"},
		},
	}
	document.SetThumbs([]tg.PhotoSizeClass{
		&tg.PhotoSize{Type: "m", W: 320, H: 180, Size: 100},
	})
	document.SetFlags()
	documentMedia := &tg.MessageMediaDocument{}
	documentMedia.SetDocument(document)
	message.SetMedia(documentMedia)

	page, err := mapMessages(&tg.MessagesMessages{Messages: []tg.MessageClass{message}}, 1, 0, "")
	if err != nil {
		t.Fatalf("mapMessages() error = %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Media == nil || !page.Items[0].Media.Preview {
		t.Fatalf("mapped media preview = %+v", page.Items)
	}
}

func TestMapMessagesUsesOutgoingFlagForPrivateMessages(t *testing.T) {
	outgoing := &tg.Message{
		ID:      12,
		Out:     true,
		Message: "sent by the account",
	}
	outgoing.SetFlags()
	incoming := &tg.Message{
		ID:      11,
		FromID:  &tg.PeerUser{UserID: 42},
		Message: "sent by the peer",
	}
	incoming.SetFlags()
	result := &tg.MessagesMessages{Messages: []tg.MessageClass{incoming, outgoing}}

	page, err := mapMessages(result, 2, 0, "")
	if err != nil {
		t.Fatalf("mapMessages() error = %v", err)
	}
	if len(page.Items) != 2 || !page.Items[0].Outgoing || page.Items[1].Outgoing {
		t.Fatalf("outgoing flags = %+v, want newest outgoing and older incoming", page.Items)
	}
}

func TestMapMessagesFillsSelfSenderForOutgoingMessagesWithoutFromID(t *testing.T) {
	outgoing := &tg.Message{
		ID:      12,
		Out:     true,
		Message: "sent by the account",
	}
	outgoing.SetFlags()

	page, err := mapMessages(
		&tg.MessagesMessages{Messages: []tg.MessageClass{outgoing}},
		1,
		850003,
		"Fixture User",
	)
	if err != nil {
		t.Fatalf("mapMessages() error = %v", err)
	}
	if len(page.Items) != 1 ||
		page.Items[0].Sender != "Fixture User" ||
		page.Items[0].SenderID != 850003 ||
		page.Items[0].Direction != "outgoing" {
		t.Fatalf("outgoing sender = %+v, want current account identity", page.Items)
	}
}

func TestMapMessagesUsesAuthoritativeSelfIdentityFromResponseUsers(t *testing.T) {
	self := &tg.User{ID: 850003, FirstName: "Current", LastName: "Account"}
	self.SetFlags()
	outgoing := &tg.Message{
		ID:      12,
		Out:     true,
		Message: "sent by the account",
	}
	outgoing.SetFlags()

	page, err := mapMessages(
		&tg.MessagesMessages{
			Messages: []tg.MessageClass{outgoing},
			Users:    []tg.UserClass{self},
		},
		1,
		self.ID,
		"stale local name",
	)
	if err != nil {
		t.Fatalf("mapMessages() error = %v", err)
	}
	if len(page.Items) != 1 ||
		page.Items[0].Sender != "Current Account" ||
		page.Items[0].SenderID != self.ID ||
		page.Items[0].Direction != "outgoing" {
		t.Fatalf("outgoing sender = %+v, want response user identity", page.Items)
	}
}

func TestMapMessagesDoesNotAttributeIncomingMessagesWithoutFromIDToSelf(t *testing.T) {
	incoming := &tg.Message{
		ID:      13,
		Message: "sender omitted",
	}
	incoming.SetFlags()

	page, err := mapMessages(
		&tg.MessagesMessages{Messages: []tg.MessageClass{incoming}},
		1,
		850003,
		"Fixture User",
	)
	if err != nil {
		t.Fatalf("mapMessages() error = %v", err)
	}
	if len(page.Items) != 1 ||
		page.Items[0].Sender != "未知用户" ||
		page.Items[0].SenderID != 0 ||
		page.Items[0].Outgoing ||
		page.Items[0].Direction != "incoming" {
		t.Fatalf("incoming sender = %+v, want unknown non-self sender", page.Items)
	}
}

func TestMapMessagesTreatsSelfChatMessagesAsOutgoingFromSelf(t *testing.T) {
	message := &tg.Message{
		ID:      14,
		PeerID:  &tg.PeerUser{UserID: 850003},
		FromID:  &tg.PeerUser{UserID: 850003},
		Message: "message in saved chat",
	}
	message.SetFlags()

	page, err := mapMessages(
		&tg.MessagesMessages{Messages: []tg.MessageClass{message}},
		1,
		850003,
		"Fixture User",
	)
	if err != nil {
		t.Fatalf("mapMessages() error = %v", err)
	}
	if len(page.Items) != 1 ||
		!page.Items[0].Outgoing ||
		page.Items[0].SenderID != 850003 ||
		page.Items[0].Direction != "outgoing" {
		t.Fatalf("self chat message = %+v, want outgoing self identity", page.Items)
	}
}

func TestMapMessagesTreatsLegacySelfChatMessageWithoutFromIDAsOutgoing(t *testing.T) {
	message := &tg.Message{
		ID:      14,
		PeerID:  &tg.PeerUser{UserID: 850003},
		Message: "legacy saved-chat message",
	}
	message.SetFlags()

	page, err := mapMessages(
		&tg.MessagesMessages{Messages: []tg.MessageClass{message}},
		1,
		850003,
		"Fixture User",
	)
	if err != nil {
		t.Fatalf("mapMessages() error = %v", err)
	}
	if len(page.Items) != 1 ||
		!page.Items[0].Outgoing ||
		page.Items[0].SenderID != 850003 ||
		page.Items[0].Direction != "outgoing" {
		t.Fatalf("legacy self chat message = %+v, want outgoing self identity", page.Items)
	}
}

func TestMapMessagesDoesNotTreatOutgoingRegularMessageAsSelfChat(t *testing.T) {
	message := &tg.Message{
		ID:      15,
		PeerID:  &tg.PeerUser{UserID: 42},
		FromID:  &tg.PeerUser{UserID: 850003},
		Message: "sent to another user",
	}
	message.SetFlags()

	page, err := mapMessages(
		&tg.MessagesMessages{Messages: []tg.MessageClass{message}},
		1,
		850003,
		"Fixture User",
	)
	if err != nil {
		t.Fatalf("mapMessages() error = %v", err)
	}
	if len(page.Items) != 1 ||
		page.Items[0].Outgoing ||
		page.Items[0].Direction != "incoming" {
		t.Fatalf("regular saved-chat message = %+v, want authoritative out flag", page.Items)
	}
}

func TestMapMessagesNextPageCursorFollowsTelegramHistorySemantics(t *testing.T) {
	message := func(id int) *tg.Message {
		item := &tg.Message{ID: id, Message: "message"}
		item.SetFlags()
		return item
	}

	first, err := mapMessages(&tg.MessagesMessages{
		Messages: []tg.MessageClass{message(9), message(8)},
	}, 2, 0, "")
	if err != nil {
		t.Fatalf("first mapMessages() error = %v", err)
	}
	if first.NextBeforeID != 8 {
		t.Fatalf("NextBeforeID = %d, want oldest returned ID 8", first.NextBeforeID)
	}

	second, err := mapMessages(&tg.MessagesMessages{
		Messages: []tg.MessageClass{message(7), message(6)},
	}, 2, 0, "")
	if err != nil {
		t.Fatalf("second mapMessages() error = %v", err)
	}
	seen := make(map[int]bool)
	for _, item := range append(first.Items, second.Items...) {
		if seen[item.ID] {
			t.Fatalf("message %d repeated across adjacent pages", item.ID)
		}
		seen[item.ID] = true
	}
	if len(seen) != 4 {
		t.Fatalf("pages contained %d unique messages, want 4", len(seen))
	}
}

func TestMapMessagesCursorUsesRawPageWhenEmptyMessagesAreFiltered(t *testing.T) {
	visible := &tg.Message{ID: 8, Message: "visible"}
	visible.SetFlags()
	page, err := mapMessages(&tg.MessagesMessages{
		Messages: []tg.MessageClass{
			visible,
			&tg.MessageEmpty{ID: 7},
		},
	}, 2, 0, "")
	if err != nil {
		t.Fatalf("mapMessages() error = %v", err)
	}
	if len(page.Items) != 1 || page.NextBeforeID != 7 {
		t.Fatalf("page = %+v, want one visible message and raw cursor 7", page)
	}
}

func TestMessageHistoryRequestOmitsOffsetForLatestPage(t *testing.T) {
	peer := &tg.InputPeerUser{UserID: 42}
	latest := messageHistoryRequest(peer, 0, 50)
	if latest.OffsetID != 0 || latest.AddOffset != 0 || latest.Limit != 50 {
		t.Fatalf(
			"latest request = offset_id %d, add_offset %d, limit %d; want 0, 0, 50",
			latest.OffsetID,
			latest.AddOffset,
			latest.Limit,
		)
	}
	older := messageHistoryRequest(peer, 151, 50)
	if older.OffsetID != 151 || older.AddOffset != -1 {
		t.Fatalf(
			"older request = offset_id %d, add_offset %d; want 151, -1",
			older.OffsetID,
			older.AddOffset,
		)
	}
}

func TestHistoryPageRequestsUseOfficialOffsetSemantics(t *testing.T) {
	peer := &tg.InputPeerUser{UserID: 42, AccessHash: 7}
	request := messageHistoryRequest(peer, 151, 50)
	if request.Peer != peer {
		t.Fatalf("history peer = %#v, want %#v", request.Peer, peer)
	}
	if request.OffsetID != 151 || request.AddOffset != -1 || request.Limit != 50 {
		t.Fatalf(
			"history request = offset_id %d, add_offset %d, limit %d; want 151, -1, 50",
			request.OffsetID,
			request.AddOffset,
			request.Limit,
		)
	}
}

func TestPhotoPreviewSizeAcceptsCachedAndStrippedThumbnails(t *testing.T) {
	tests := []struct {
		name  string
		sizes []tg.PhotoSizeClass
		want  string
	}{
		{
			name: "cached",
			sizes: []tg.PhotoSizeClass{
				&tg.PhotoCachedSize{Type: "m", W: 320, H: 180},
			},
			want: "m",
		},
		{
			name: "stripped",
			sizes: []tg.PhotoSizeClass{
				&tg.PhotoStrippedSize{Type: "s", Bytes: []byte{1, 1, 1}},
			},
			want: "s",
		},
		{
			name: "largest fallback",
			sizes: []tg.PhotoSizeClass{
				&tg.PhotoCachedSize{Type: "s", W: 64, H: 64},
				&tg.PhotoSize{Type: "m", W: 320, H: 180},
			},
			want: "m",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := photoPreviewSize(test.sizes, mediaPreviewWidth); got != test.want {
				t.Fatalf("photoPreviewSize() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestDocumentMediaKindRecognizesSafeImageMIMEWithoutAttributes(t *testing.T) {
	for _, mimeType := range []string{"image/jpeg", "image/png", "image/webp", "image/gif"} {
		document := &tg.Document{MimeType: mimeType}
		document.SetFlags()
		kind := documentMediaKind(document)
		if kind.Kind != "image" || kind.Type != "图片" || !kind.Visual {
			t.Fatalf("documentMediaKind(%s) = %+v, want image", mimeType, kind)
		}
	}
}

func TestDocumentMediaKindKeepsGenericFilesAsDocuments(t *testing.T) {
	document := &tg.Document{MimeType: "application/pdf"}
	document.SetFlags()
	kind := documentMediaKind(document)
	if kind.Kind != "document" || kind.Type != "文件" || kind.Visual {
		t.Fatalf("documentMediaKind() = %+v, want document", kind)
	}
}

func TestDocumentMediaKindUsesVideoAndAudioMIMEFallbacks(t *testing.T) {
	tests := []struct {
		mimeType string
		kind     string
		visual   bool
		video    bool
	}{
		{mimeType: "video/mp4", kind: "video", visual: true, video: true},
		{mimeType: "audio/ogg", kind: "audio"},
	}
	for _, test := range tests {
		document := &tg.Document{MimeType: test.mimeType}
		document.SetFlags()
		kind := documentMediaKind(document)
		if kind.Kind != test.kind || kind.Visual != test.visual || kind.Video != test.video {
			t.Fatalf("documentMediaKind(%s) = %+v", test.mimeType, kind)
		}
	}
}

func TestMediaReferenceAllowsThumbnailPreviewForVisualDocuments(t *testing.T) {
	document := &tg.Document{ID: 17, MimeType: "application/pdf"}
	document.SetThumbs([]tg.PhotoSizeClass{
		&tg.PhotoSize{Type: "m", W: 320, H: 180},
	})
	document.SetFlags()
	media := &tg.MessageMediaDocument{}
	media.SetDocument(document)
	message := &tg.Message{Media: media}
	message.SetFlags()
	reference := mediaReference(message)
	if reference == nil || !reference.Preview {
		t.Fatalf("mediaReference() = %+v, want PDF thumbnail preview", reference)
	}
}

func TestMediaReferenceMarksSpoilerPhotosWithoutPreview(t *testing.T) {
	photo := &tg.Photo{
		ID: 17,
		Sizes: []tg.PhotoSizeClass{
			&tg.PhotoSize{Type: "m", W: 320, H: 180},
		},
	}
	media := &tg.MessageMediaPhoto{Spoiler: true}
	media.SetPhoto(photo)
	message := &tg.Message{Media: media}
	message.SetFlags()

	reference := mediaReference(message)
	if reference == nil || !reference.Spoiler || reference.Preview {
		t.Fatalf("mediaReference() = %+v, want spoiler without preview", reference)
	}
}

func TestMediaReferenceKeepsStrippedPhotoPreview(t *testing.T) {
	photo := &tg.Photo{
		ID: 28,
		Sizes: []tg.PhotoSizeClass{
			&tg.PhotoStrippedSize{Type: "s", Bytes: []byte{1, 1, 1}},
		},
	}
	photo.SetFlags()
	media := &tg.MessageMediaPhoto{}
	media.SetPhoto(photo)
	media.SetFlags()
	message := &tg.Message{}
	message.SetMedia(media)

	reference := mediaReference(message)
	if reference == nil || reference.ThumbSize != "s" || !reference.Preview {
		t.Fatalf("mediaReference() = %+v, want stripped photo preview", reference)
	}
}
