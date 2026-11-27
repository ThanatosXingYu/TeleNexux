package static

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

func TestTelegramClientScriptBehaviors(t *testing.T) {
	content, err := os.ReadFile("telegram_client.js")
	if err != nil {
		t.Fatalf("read telegram_client.js: %v", err)
	}
	script := string(content)

	for _, behavior := range []string{
		`/api/v1/accounts/${encodeURIComponent(accountID)}/chats?limit=100`,
		`/api/v1/accounts/${encodeURIComponent(accountID)}/refresh`,
		`const loadAccount = async (verify = false) => {`,
		`if (options.body !== undefined) {`,
		`headers.set("Content-Type", "application/json")`,
		`X-CSRF-Token`,
		`const needsVerification = verify || (`,
		`.then(() => loadAccount(true))`,
		`account.refresh_deferred`,
		`const mergeLatestMessageItems = (current, incoming) => {`,
		`const retainedOlder = incoming.length === 0`,
		`current.filter((message) => Number(message.id) < oldestIncomingID)`,
		`root.dataset.mobileView = "chat"`,
		`before_id`,
		`setProfileOpen`,
		`const unavailableAccountCodes = new Set`,
		`"account_not_online"`,
		`isUnavailableAccountError`,
		`markAccountUnavailable`,
		`if (!accountAvailable()) {`,
		`data-relogin-account`,
		`/accounts?relogin=`,
		"`/api/v1/accounts/${encodeURIComponent(accountID)}/avatar`",
		`element.hidden = count === 0`,
		`classList.toggle("tg-rail-folder-active", active)`,
		`showToast("当前是只读视图，消息发送功能尚未启用")`,
		`/search?`,
		`chatAvatarURL`,
		`contextmenu`,
		`event.key === "ArrowDown"`,
		`items[nextIndex].focus({preventScroll: true})`,
		`data-app-context-menu`,
		`placeContextMenu(elements.appContextMenu, event)`,
		`state.actionMessageIDs = []`,
		`setSelectionMode(true)`,
		`/messages/forward`,
		`data-forward-search`,
		`searchForwardTargets`,
		`renderForwardTargets`,
		`/search?${params}`,
		`permissions: new Set()`,
		`hasPermission`,
		`loadPermissions`,
		`/api/v1/auth/session`,
		`!hasPermission("account:write")`,
		`/messages/delete`,
		`openProfileEditor`,
		`data-account-profile`,
		`elements.accountProfile?.addEventListener`,
		`/profile`,
		`formatPhone`,
		`avatarObserver`,
		`createAvatarObserver(elements.chatList)`,
		`createAvatarObserver(elements.messageScroll)`,
		`avatarLoadConcurrency`,
		`const avatarLoadConcurrency = 1`,
		`queueAvatarLoad`,
		`window.requestAnimationFrame`,
		`element.append(image)`,
		`image.loading = "lazy"`,
		`tg-avatar-fallback`,
		`classList.add("has-image")`,
		`normalizeSearchQuery`,
		`.replace(/^@+/, "")`,
		`state.searchFallback = true`,
		`已搜索最近会话和 Telegram 联系人`,
		`最近一次真实校验已过期`,
		`.slice(maxCachedChats)`,
		`const messageCacheMaxAge = 30 * 60 * 1000`,
		`const allMessages = mergeMessageItems([]`,
		`tg-select-control`,
		`scope}`,
		`result?.warning`,
		`error: "已掉线"`,
		`textContent`,
		`messageCache: emptyMessageCache()`,
		`anchoredMessageWindow(`,
		`const restoreServerConversation = async (chat) => {`,
		`/messages/cache`,
		`payload.items.slice().reverse()`,
		`const normalizeMediaMetadata = (media) => {`,
		`media: normalizeMediaMetadata(message.media)`,
		`const mediaChanged = (previous, incoming) => {`,
		`mediaChanged(previous, message)`,
		`const cached = cachedMessagesFresh(state.messageCache.get(chatKey));`,
		`selectChat(chat, {deferMessages: true});`,
		`selectChat(state.selectedChat, {keepProfileOpen: true})`,
		`const restored = await restoreServerConversation(chat);`,
		`loadMessages(restored ? "latest" : "initial"`,
		`const cachedWindowNextBeforeID = (allMessages, retainedMessages, serverNextBeforeID) => {`,
		`nextBeforeID: cachedWindowNextBeforeID(`,
		`if (!accountAvailable()) {`,
		`markAccountUnavailable(`,
		`state.profileRequest += 1;`,
		`state.profileTrigger = trigger;`,
		`const previousTrigger = state.profileTrigger;`,
		`previousTrigger.focus({preventScroll: true})`,
		`if (!open) {`,
		`state.profileRequest += 1;`,
		`root.querySelectorAll("[data-toggle-profile], [data-account-menu], [data-account-profile]")`,
		`该账号当前不可用，请重新登录后再查看会话`,
		`loadMessages("older")`,
		`mediaPreviewURL(message, chat)`,
		`media.mime_type`,
		`"照片": "照片"`,
		`name.textContent = media.file_name || media.type || mediaLabel(message.media_type) || "文件"`,
		`const mediaThumbnailFallback = (message) => {`,
		`figure.replaceWith(failedPreview);`,
		`direction: String(message.direction || ""),`,
		"return `account:${accountID}:chat:${peerKey}`;",
		`meta.textContent = [`,
		`formatPresence(profile.presence)`,
		`const requestID = ++state.profileRequest;`,
		`if (requestID !== state.profileRequest) {`,
		"failProfile(target, `资料读取失败：${error.message}`);",
		`mediaPreviewObserver.observe(image)`,
		`mediaPreviewObserver.unobserve(image)`,
		`activeMediaPreviews.forEach((image) => {`,
		`loadedMediaPreviewURLs.set(previewSource || url, objectURL)`,
		"if (loadedMediaPreviewURLs.has(previewURL)) {",
		"image.src = loadedMediaPreviewURLs.get(previewURL);",
		`URL.revokeObjectURL(objectURL)`,
		`!contentType.startsWith("image/") || blob.size <= 0`,
		`window.requestAnimationFrame(observeMountedMediaPreviews)`,
		`const refreshOnFocus = () => {`,
		`state.lastFocusRefreshAt < 30000`,
		`document.addEventListener("visibilitychange", refreshOnFocus);`,
		`window.addEventListener("focus", refreshOnFocus);`,
		`const requestID = ++state.chatsRequest;`,
		`if (state.chatsLoading) {`,
		`state.chatsLoading = true;`,
		`openTargetChatFromURL`,
		`const parseChatTarget = (targetChat, targetMessage) => {`,
		`const requestedChatFromURL = () => {`,
		`requestMessagePivot`,
		`highlightPendingMessage`,
		`params.get("chat")`,
		`params.get("message")`,
		`data-return-filter`,
		`const showReturnFilter = () => {`,
		`elements.returnFilter.hidden = from !== "/messages"`,
		`"is-located"`,
		`image.dataset.mediaSrc = previewURL`,
		`const previewSource = image.dataset.mediaSrc || image.currentSrc || image.src;`,
		"if (accountVerified()) {\n          loadProfile({kind: \"chat\", chat: state.selectedChat});",
		"const openMessageProfile = (message) => {\n    if (!accountVerified()) {",
		"离线缓存中不读取最后上线状态",
		"当前仅展示本地缓存；重新授权后才会读取 Telegram 资料。",
		"当前仅展示本地缓存；重新授权后可查看账号资料",
		`text.hidden = !text.textContent`,
	} {
		if !strings.Contains(script, behavior) {
			t.Errorf("telegram_client.js missing behavior %q", behavior)
		}
	}
	if strings.Contains(script, "loadedMediaPreviews") {
		t.Error("media preview cache must use the object URL map as its only loaded-state source")
	}

	for _, forbidden := range []string{
		"innerHTML",
		"insertAdjacentHTML",
		"eval(",
		"document.write(",
		"localStorage",
		"sessionStorage",
	} {
		if strings.Contains(script, forbidden) {
			t.Errorf("telegram_client.js must not use %q", forbidden)
		}
	}
	if !strings.Contains(script, "trimMessageCache(state.messageCache)") {
		t.Error("telegram_client.js must keep the message cache bounded and account-scoped")
	}
	restoreCache := strings.Index(script, "const restoreServerConversation = async (chat) => {")
	openChat := strings.Index(script, "const openChat = async (chat) => {")
	loadPermissions := strings.Index(script, "loadPermissions()")
	loadAccount := strings.Index(script, ".then(() => loadAccount(true))")
	if restoreCache < 0 || openChat < 0 || loadPermissions < 0 || loadAccount < 0 ||
		restoreCache > openChat || loadPermissions > loadAccount {
		t.Fatal("server-backed chat cache and initialization order are invalid")
	}
}

func TestTelegramClientDelegatesMessageDeletionToTelegram(t *testing.T) {
	content, err := os.ReadFile("telegram_client.js")
	if err != nil {
		t.Fatalf("read telegram_client.js: %v", err)
	}
	script := string(content)
	for _, behavior := range []string{
		`deleteAction?.toggleAttribute("disabled", !canDelete)`,
		`const canDelete = accountAvailable() && hasPermission("chat:operate")`,
		`filter((message) => requested.has(Number(message.id)))`,
		`error.code === "message_delete_forbidden"`,
		`error.code === "message_delete_failed"`,
		`Login Code 等服务消息不能删除；其他消息可能受保护或当前账号无权限`,
		`Telegram 不支持仅删除频道消息的当前账号副本`,
	} {
		if !strings.Contains(script, behavior) {
			t.Errorf("telegram_client.js missing deletion behavior %q", behavior)
		}
	}
	for _, forbidden := range []string{
		`!message.service &&`,
		`Boolean(message.service)`,
		`服务消息不能通过普通消息操作删除`,
	} {
		if strings.Contains(script, forbidden) {
			t.Errorf("telegram_client.js must delegate message deletion to Telegram, found %q", forbidden)
		}
	}
}

func TestTelegramClientAvatarObserverUsesOwnInstance(t *testing.T) {
	content, err := os.ReadFile("telegram_client.js")
	if err != nil {
		t.Fatalf("read telegram_client.js: %v", err)
	}
	script := string(content)

	if !strings.Contains(script, "observer.unobserve(image)") {
		t.Fatal("avatar observer must unobserve through its own instance")
	}
	applyAvatar := strings.Index(script, "const applyAvatar =")
	if applyAvatar < 0 {
		t.Fatal("avatar application behavior is missing")
	}
	applyAvatarBody := script[applyAvatar:]
	appendImage := strings.Index(applyAvatarBody, "element.append(image)")
	requestFrame := strings.Index(applyAvatarBody, "window.requestAnimationFrame")
	if appendImage < 0 || requestFrame < 0 {
		t.Fatal("avatar mounting or observation behavior is missing")
	}
	if appendImage > requestFrame {
		t.Fatal("avatar image must be mounted before scheduling observation")
	}
}

func TestTelegramClientVerifiesAccountBeforeChatRequests(t *testing.T) {
	content, err := os.ReadFile("telegram_client.js")
	if err != nil {
		t.Fatalf("read telegram_client.js: %v", err)
	}
	script := string(content)

	start := strings.Index(script, "loadPermissions()")
	if start < 0 {
		t.Fatal("client initialization is missing")
	}
	initialization := script[start:]
	verify := strings.Index(initialization, "loadAccount(true)")
	loadChats := strings.Index(initialization, "loadChats()")
	if verify < 0 || loadChats < 0 || verify > loadChats {
		t.Fatal("account must be verified before the initial chat request")
	}

	bodyStart := strings.Index(script, "const loadAccount = async")
	if bodyStart < 0 {
		t.Fatal("loadAccount behavior is missing")
	}
	body := script[bodyStart:]
	refresh := strings.Index(body, "/refresh`")
	onlineCheck := strings.Index(body, "const online = account.status === \"online\" && fresh")
	if refresh < 0 || onlineCheck < 0 || refresh > onlineCheck {
		t.Fatal("loadAccount must persist a Telegram refresh before deciding online status")
	}
}

func TestTelegramClientLatestRefreshUsesNewestServerWindow(t *testing.T) {
	content, err := os.ReadFile("telegram_client.js")
	if err != nil {
		t.Fatalf("read telegram_client.js: %v", err)
	}
	script := string(content)

	bodyStart := strings.Index(script, "async function loadMessages(mode = \"latest\", notify = false, options = {}) {")
	if bodyStart < 0 {
		t.Fatal("loadMessages behavior is missing")
	}
	body := script[bodyStart:]
	previousMessages := strings.Index(body, "const previousMessages = state.messages;")
	merge := strings.Index(body, "? mergeLatestMessageItems(previousMessages, items)")
	if previousMessages < 0 || merge < 0 || previousMessages > merge {
		t.Fatal("latest refresh must merge the newest authoritative server window")
	}

	mergeStart := strings.Index(script, "const mergeLatestMessageItems = (current, incoming) => {")
	if mergeStart < 0 {
		t.Fatal("mergeLatestMessageItems behavior is missing")
	}
	mergeBody := script[mergeStart:]
	retain := strings.Index(mergeBody, "const retainedOlder = current.filter(")
	if retain >= 0 {
		t.Fatal("latest responses must preserve history when the newest server window is empty")
	}
	emptyWindow := strings.Index(mergeBody, "const retainedOlder = incoming.length === 0")
	retainOlder := strings.Index(
		mergeBody,
		"current.filter((message) => Number(message.id) < oldestIncomingID)",
	)
	mergeItems := strings.Index(mergeBody, "return mergeMessageItems(retainedOlder, incoming);")
	if emptyWindow < 0 || retainOlder < 0 || mergeItems < 0 ||
		emptyWindow > retainOlder || retainOlder > mergeItems {
		t.Fatal("latest responses must discard messages inside the server window that were deleted by Telegram")
	}
}

func TestTelegramClientDefinesMessageHelpersBeforeFirstUse(t *testing.T) {
	content, err := os.ReadFile("telegram_client.js")
	if err != nil {
		t.Fatalf("read telegram_client.js: %v", err)
	}
	script := string(content)
	definition := strings.Index(script, "function newestID(messages) {")
	firstUse := strings.Index(script, "newestID(state.messages)")
	if definition < 0 || firstUse < 0 || definition > firstUse {
		t.Fatal("newestID must be defined before selectChat can use it")
	}
	for _, helper := range []string{
		"const captureMessageViewport = () => {",
		"const restoreMessageViewport = (entry) => {",
		"const anchoredMessageWindow = (allMessages, limit, anchorID = 0) => {",
	} {
		if !strings.Contains(script, helper) {
			t.Errorf("telegram_client.js missing viewport helper %q", helper)
		}
	}
}

func TestTelegramClientMessageLoadingIsOwnedByActiveRequest(t *testing.T) {
	content, err := os.ReadFile("telegram_client.js")
	if err != nil {
		t.Fatalf("read telegram_client.js: %v", err)
	}
	script := string(content)

	selectStart := strings.Index(script, "  const selectChat = (chat, options = {}) => {")
	selectEnd := strings.Index(script[selectStart:], "  const messageCacheKey =")
	if selectStart < 0 || selectEnd <= 0 {
		t.Fatal("chat selection behavior is missing")
	}
	selectBody := script[selectStart : selectStart+selectEnd]
	if !strings.Contains(
		selectBody,
		`elements.messagesLoading?.setAttribute("hidden", "");`,
	) {
		t.Fatal("selecting a chat must not leave a loading spinner without an active message request")
	}
	if strings.Contains(
		selectBody,
		`elements.messagesLoading?.toggleAttribute("hidden", false);`,
	) {
		t.Fatal("chat selection must not start a loading state before a message request begins")
	}

	loadStart := strings.Index(script, "async function loadMessages(mode = \"latest\", notify = false, options = {}) {")
	loadEnd := strings.Index(script[loadStart:], "  const restoreServerConversation = async (chat) => {")
	if loadStart < 0 || loadEnd <= 0 {
		t.Fatal("message loading behavior is missing")
	}
	loadBody := script[loadStart : loadStart+loadEnd]
	beginRequest := strings.Index(loadBody, "const requestID = ++state.messagesRequest;")
	turnOn := strings.Index(loadBody, `elements.messagesLoading?.toggleAttribute("hidden", !replacePage);`)
	turnOff := strings.LastIndex(loadBody, `elements.messagesLoading?.setAttribute("hidden", "");`)
	if beginRequest < 0 || turnOn < 0 || turnOff < 0 || beginRequest > turnOn || turnOn > turnOff {
		t.Fatal("message loading must begin after request ownership and end in the active request's finally path")
	}
	if !strings.Contains(loadBody, "finally {") ||
		strings.Index(loadBody, "finally {") > turnOff {
		t.Fatal("message loading must be cleared by the request's finally path")
	}
}

func TestTelegramClientProfileSurvivesInPlaceRefresh(t *testing.T) {
	content, err := os.ReadFile("telegram_client.js")
	if err != nil {
		t.Fatalf("read telegram_client.js: %v", err)
	}
	script := string(content)
	selectStart := strings.Index(script, "  const selectChat = (chat, options = {}) => {")
	selectEnd := strings.Index(script[selectStart:], "  const messageCacheKey =")
	if selectStart < 0 || selectEnd <= 0 {
		t.Fatal("chat selection behavior is missing")
	}
	selectChatBehavior := strings.TrimSuffix(strings.TrimSpace(
		script[selectStart:selectStart+selectEnd],
	), "};") + "};"

	testScript := `
const assert = require("node:assert/strict");
let updateProfileCalls = 0;
let setProfileOpenCalls = 0;
let updateSelectedChatRowCalls = 0;
const state = {
  selectedChat: {id: "user:101", type: "user", peer_id: 101, title: "Ada"},
  selectedChatID: "user:101",
  profileRequest: 0,
  messageCache: new Map(),
  messages: [],
  nextBeforeID: 0,
  messagesRequest: 0,
};
const elements = {
  profilePanel: {hidden: false},
};
const profileDirty = {
  hasDirty: () => false,
  confirmLeave: () => true,
  deactivate: () => {},
};
const root = {dataset: {}};
const updateSelectedChatRow = () => {
  updateSelectedChatRowCalls += 1;
};
const updateProfile = () => {
  updateProfileCalls += 1;
};
const setProfileOpen = (open) => {
  setProfileOpenCalls += 1;
  assert.equal(open, true);
  elements.profilePanel.hidden = false;
};
const accountVerified = () => true;
const accountAvailable = () => true;
function newestID(messages) {
  return messages.reduce(
    (newest, message) => Math.max(newest, Number(message?.id) || 0),
    0,
  );
}
const messageCacheKey = () => "unused";
const cachedMessagesFresh = () => false;
const resetMediaPreviews = () => {};
const setSelectionMode = () => {};
const hideContextMenu = () => {};
const applyAvatar = () => {};
const chatAvatarURL = () => "";
const loadProfile = () => {};
const renderMessages = () => {};
const loadMessages = () => {};
const showNotice = () => {};
const typeLabels = {user: "私聊"};

` + selectChatBehavior + `

const refreshed = {id: "user:101", type: "user", peer_id: 101, title: "Ada refreshed"};
selectChat(refreshed, {keepProfileOpen: true});
assert.equal(updateProfileCalls, 1, "open profile must be refreshed in place");
assert.equal(setProfileOpenCalls, 1, "open profile must remain open");
assert.equal(updateSelectedChatRowCalls, 1, "selected row must still refresh");
assert.equal(state.selectedChat, refreshed, "refreshed chat data must replace the cached selection");

updateProfileCalls = 0;
setProfileOpenCalls = 0;
elements.profilePanel.hidden = true;
selectChat(refreshed, {keepProfileOpen: true});
assert.equal(updateProfileCalls, 0, "closed profile must not refresh");
assert.equal(setProfileOpenCalls, 0, "closed profile must not open itself");

updateProfileCalls = 0;
setProfileOpenCalls = 0;
elements.profilePanel.hidden = false;
selectChat({id: "user:202", type: "user", peer_id: 202, title: "Grace"}, {
  keepProfileOpen: true,
});
assert.equal(updateProfileCalls, 2, "switching chats must update the open profile");
assert.equal(setProfileOpenCalls, 1, "switching chats must keep the profile open");
`
	cmd := exec.Command("node", "-e", testScript)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("telegram_client.js profile refresh behavior failed: %v\n%s", err, output)
	}
}

func TestTelegramClientTargetChatParsing(t *testing.T) {
	content, err := os.ReadFile("telegram_client.js")
	if err != nil {
		t.Fatalf("read telegram_client.js: %v", err)
	}
	script := string(content)
	start := strings.Index(script, "  const parseChatTarget = (targetChat, targetMessage) => {")
	end := strings.Index(script[start:], "  const openTargetChatFromURL = async () => {")
	if start < 0 || end <= 0 {
		t.Fatal("message target parsing behavior is missing")
	}
	parseBehavior := script[start : start+end]

	testScript := `
const assert = require("node:assert/strict");
` + parseBehavior + `

assert.deepEqual(parseChatTarget("channel:42", "99"), {
  targetChat: "channel:42",
  type: "channel",
  peerID: 42,
  messageID: 99,
  valid: true,
});
assert.equal(parseChatTarget("user:7", "").valid, true);
assert.equal(parseChatTarget("user:7", "").messageID, 0);
assert.equal(parseChatTarget("user:7", "0").messageID, 0);
assert.equal(parseChatTarget("user:7", "-1").messageID, -1);
assert.equal(parseChatTarget("user:7:9", "1").valid, false);
assert.equal(parseChatTarget("unknown:7", "1").valid, false);
assert.equal(parseChatTarget("user:0", "1").valid, false);
assert.equal(parseChatTarget("user:07", "1").valid, false);
assert.equal(parseChatTarget("user:not-a-number", "1").valid, false);
assert.equal(parseChatTarget("", "").valid, false);
`
	cmd := exec.Command("node", "-e", testScript)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("telegram_client.js target parsing behavior failed: %v\n%s", err, output)
	}
}

func TestTelegramClientFormatsPrivacyRestrictedPresence(t *testing.T) {
	content, err := os.ReadFile("telegram_client.js")
	if err != nil {
		t.Fatalf("read telegram_client.js: %v", err)
	}
	script := string(content)
	start := strings.Index(script, "  const parseDate = (value) => {")
	end := strings.Index(script[start:], "  const mediaLabel = (type) => {")
	if start < 0 || end <= 0 {
		t.Fatal("presence formatting behavior is missing")
	}

	testScript := `
const assert = require("node:assert/strict");
` + script[start:start+end] + `
assert.equal(
  formatPresence({state: "recently", privacy_restricted: true}),
  "最近在线 · 精确时间受限",
);
assert.equal(
  formatPresence({state: "offline", privacy_restricted: true}),
  "精确最后上线时间受限",
);
assert.equal(
  formatPresence({
    state: "offline",
    last_seen_at: "2026-11-20T10:00:00Z",
    privacy_restricted: true,
  }),
  "精确最后上线时间受限",
);
assert.equal(formatPresence({state: "hidden"}), "精确最后上线时间受限");
`
	cmd := exec.Command("node", "-e", testScript)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("telegram_client.js presence formatting failed: %v\n%s", err, output)
	}
}

func TestTelegramClientPreservesRestoredScrollWithoutChanges(t *testing.T) {
	content, err := os.ReadFile("telegram_client.js")
	if err != nil {
		t.Fatalf("read telegram_client.js: %v", err)
	}
	script := string(content)
	start := strings.Index(script, "  async function loadMessages(mode = \"latest\", notify = false, options = {}) {")
	end := strings.Index(script[start:], "  const restoreServerConversation = async (chat) => {")
	if start < 0 || end <= 0 {
		t.Fatal("message loading behavior is missing")
	}
	body := script[start : start+end]

	for _, required := range []string{
		"const previousTop = options.restore && Number.isFinite(requestedTop)",
		"const previousMessages = state.messages;",
		"const messagesChanged = JSON.stringify(state.messages) !== JSON.stringify(previousMessages);",
		"if (!latestPage || state.nextBeforeID === 0 || items.length > 0) {",
		"elements.loadOlder?.toggleAttribute(\"hidden\", state.nextBeforeID <= 0);",
		"if (replacePage && previousMessages.length === 0) {",
		"scrollToBottom();",
		"} else if (latestPage && previousMessages.length === 0) {",
		"} else if (!latestPage && elements.messageScroll) {",
		"} else if (elements.messageScroll &&",
		"(changed || messagesChanged || options.restore)) {",
		"elements.messageScroll.scrollTop = previousTop;",
		"cacheCurrentMessages(previousViewport);",
		"scheduleStickyDate();",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("loadMessages missing scroll behavior %q", required)
		}
	}
	if strings.Contains(
		body,
		"} else if (elements.messageScroll) {\n        elements.messageScroll.scrollTop = previousTop;",
	) {
		t.Fatal("latest refresh must not overwrite scrollTop when the message window is unchanged")
	}

	cacheCall := strings.Index(body, "      cacheCurrentMessages(previousViewport);")
	restoreCall := strings.Index(body, "} else if (elements.messageScroll &&")
	if cacheCall < 0 || restoreCall < 0 || cacheCall < restoreCall {
		t.Fatal("message cache must be captured after restoring the intended scroll position")
	}
}

func TestTelegramClientCompletesMediaSlotWhenPreviewLeavesDocument(t *testing.T) {
	content, err := os.ReadFile("telegram_client.js")
	if err != nil {
		t.Fatalf("read telegram_client.js: %v", err)
	}
	script := string(content)

	start := strings.Index(script, "  const startMediaPreview = async (image, url) => {")
	if start < 0 {
		t.Fatal("media preview loader behavior is missing")
	}
	end := strings.Index(script[start:], "  function pumpMediaPreview() {")
	if end <= 0 {
		t.Fatal("media preview queue behavior is missing")
	}
	body := script[start : start+end]
	finally := strings.LastIndex(body, "finally {")
	if finally < 0 {
		t.Fatal("media preview loader must release its concurrency slot in finally")
	}
	if !strings.Contains(body[finally:], "completeMediaPreview(image);") {
		t.Fatal("detached media previews must release the active preview slot")
	}
}

func TestTelegramClientProfileLoadingRequiresVerifiedAccount(t *testing.T) {
	content, err := os.ReadFile("telegram_client.js")
	if err != nil {
		t.Fatalf("read telegram_client.js: %v", err)
	}
	script := string(content)

	selectStart := strings.Index(script, "  const selectChat = (chat, options = {}) => {")
	selectEnd := strings.Index(script[selectStart:], "  const messageCacheKey =")
	if selectStart < 0 || selectEnd <= 0 {
		t.Fatal("chat selection behavior is missing")
	}
	selectBody := script[selectStart : selectStart+selectEnd]
	guardedLoad := "if (accountVerified() && elements.profilePanel && !elements.profilePanel.hidden) {"
	if !strings.Contains(selectBody, guardedLoad) {
		t.Fatal("selecting a chat must not request Telegram profile data before verification")
	}
	if strings.Contains(selectBody, "\n    loadProfile({kind: \"chat\", chat});") {
		t.Fatal("chat selection must not call loadProfile outside the verified guard")
	}

	profileStart := strings.Index(script, "  const openMessageProfile = (message) => {")
	profileEnd := strings.Index(script[profileStart:], "  const scrollToBottom = () => {")
	if profileStart < 0 || profileEnd <= 0 {
		t.Fatal("message profile behavior is missing")
	}
	profileBody := script[profileStart : profileStart+profileEnd]
	offlineGuard := strings.Index(profileBody, "if (!accountVerified()) {")
	localProfile := strings.Index(profileBody, "updateProfile(state.selectedChat);")
	networkProfile := strings.Index(profileBody, "loadProfile(")
	if offlineGuard < 0 || localProfile < 0 || networkProfile < 0 ||
		offlineGuard > localProfile || localProfile > networkProfile {
		t.Fatal("message actions must show local profile data before any verified Telegram request")
	}

	toggleStart := strings.Index(
		script,
		"root.querySelectorAll(\"[data-toggle-profile]\").forEach((button) => {",
	)
	toggleEnd := strings.Index(script[toggleStart:], "  root.querySelector(\"[data-account-menu]\")")
	if toggleStart < 0 || toggleEnd <= 0 {
		t.Fatal("profile toggle behavior is missing")
	}
	toggleBody := script[toggleStart : toggleStart+toggleEnd]
	showLocal := strings.Index(toggleBody, "setProfileOpen(true);")
	verifiedGuard := strings.Index(toggleBody, "if (accountVerified()) {")
	requestProfile := strings.Index(
		toggleBody,
		"loadProfile({kind: \"chat\", chat: state.selectedChat});",
	)
	if showLocal < 0 || verifiedGuard < 0 || requestProfile < 0 ||
		showLocal > verifiedGuard || verifiedGuard > requestProfile {
		t.Fatal("profile toggle must show local data first and require verification before a request")
	}

	loadStart := strings.Index(script, "  const loadProfile = async (target) => {")
	loadEnd := strings.Index(script[loadStart:], "  const openProfileEditor = () => {")
	if loadStart < 0 || loadEnd <= 0 {
		t.Fatal("profile loading behavior is missing")
	}
	if !strings.Contains(
		script[loadStart:loadStart+loadEnd],
		`target.kind === "current" || target.chat?.type !== "user",`,
	) {
		t.Fatal("last-seen loading state must only be shown for a user peer")
	}
}

func TestTelegramClientMessageWindowMergeBehavior(t *testing.T) {
	content, err := os.ReadFile("telegram_client.js")
	if err != nil {
		t.Fatalf("read telegram_client.js: %v", err)
	}
	script := string(content)
	mergeStart := strings.Index(script, "  const mergeMessageItems = (current, incoming) => {")
	mergeEnd := strings.Index(script, "  const requestMessagePage = async (chat, params) => requestJSON(")
	if mergeStart < 0 || mergeEnd <= mergeStart {
		t.Fatal("message merge behavior block is missing")
	}
	functions := script[mergeStart:mergeEnd] +
		"\nglobalThis.__mergeMessageItems = mergeMessageItems;" +
		"\nglobalThis.__mergeLatestMessageItems = mergeLatestMessageItems;" +
		"\nglobalThis.__mergeIncrementalMessageItems = mergeIncrementalMessageItems;" +
		"\nglobalThis.__cachedWindowNextBeforeID = cachedWindowNextBeforeID;"

	testScript := `
const assert = require("node:assert/strict");
const normalizeMediaMetadata = (media) => {
  if (!media || typeof media !== "object") {
    return null;
  }
  return {
    type: String(media.type || ""),
    kind: String(media.kind || ""),
    visual: Boolean(media.visual),
    preview: Boolean(media.preview),
    playable: Boolean(media.playable),
    mime_type: String(media.mime_type || ""),
    file_name: String(media.file_name || ""),
    duration: Number(media.duration) || 0,
    size: Number(media.size) || 0,
    width: Number(media.width) || 0,
    height: Number(media.height) || 0,
    spoiler: Boolean(media.spoiler),
    video: Boolean(media.video),
    voice: Boolean(media.voice),
    round: Boolean(media.round),
  };
};
const sanitizeCachedMessage = (message) => {
  const id = Number(message?.id);
  if (!Number.isSafeInteger(id) || id <= 0) {
    return null;
  }
  return {
    id,
    sender: String(message.sender || ""),
    sender_id: Number(message.sender_id) || 0,
    text: String(message.text || ""),
    media_type: String(message.media_type || ""),
    media: normalizeMediaMetadata(message.media),
    sent_at: String(message.sent_at || ""),
    outgoing: Boolean(message.outgoing),
    direction: String(message.direction || ""),
    service: message.service === true,
  };
};
const normalizedMessage = (message) => {
  const normalized = sanitizeCachedMessage(message);
  return normalized ? {
    ...normalized,
    media: message?.media ? normalized.media : null,
  } : null;
};
const items = (ids, text = "server") => ids.map((id) => ({
  id,
  sender: "",
  text,
  sent_at: new Date(id * 1000).toISOString(),
  outgoing: false,
}));

const current = items([8, 9, 10, 11], "cached");
assert.deepEqual(
  __mergeLatestMessageItems(current, items([9, 10])).map((item) => item.id),
  [8, 9, 10],
  "latest response must be authoritative inside its ID window",
);
assert.deepEqual(
  __mergeLatestMessageItems(current, items([])).map((item) => item.id),
  [8, 9, 10, 11],
  "an empty latest response must not erase locally retained history",
);
assert.deepEqual(
  __mergeMessageItems(current, items([7, 9])).map((item) => item.id),
  [7, 8, 9, 10, 11],
  "older pages must union into the current history",
);
const allMessages = items(Array.from({length: 300}, (_, index) => index + 1));
const retainedMessages = allMessages.slice(-150);
assert.equal(
  __cachedWindowNextBeforeID(allMessages, retainedMessages, 0),
  151,
  "truncated caches must load history from the oldest retained message",
);
const shortMessages = items(Array.from({length: 20}, (_, index) => index + 1));
assert.equal(
  __cachedWindowNextBeforeID(shortMessages, shortMessages, 0),
  0,
  "complete caches must keep the server's no-more-history marker",
);
assert.equal(
  __cachedWindowNextBeforeID(shortMessages, shortMessages, 1),
  1,
  "complete caches must keep the server cursor",
);
const added = items([170, 169, 101, 100], "incoming");
assert.deepEqual(
  __mergeIncrementalMessageItems(items([90, 168]), added, items([169, 170])).map((m) => m.id),
  [90, 100, 101, 168, 169, 170],
  "older incremental pages are outside the newest authoritative window",
);
const retained = items([1, 2, 3], "history");
const merged = __mergeIncrementalMessageItems(
  retained,
  added,
  null,
);
assert.deepEqual(
  merged.map((item) => item.id),
  [1, 2, 3, 100, 101, 169, 170],
  "incremental pages must fill the gap while preserving older history",
);
assert.deepEqual(
  __mergeIncrementalMessageItems(
    merged,
    items([101]),
    null,
  ).map((item) => item.id),
  [1, 2, 3, 100, 101, 169, 170],
  "a continuation without a new authoritative window must preserve the gap fill",
);
assert.deepEqual(
  __mergeIncrementalMessageItems(
    merged,
    [],
    items([170]),
  ).map((item) => item.id),
  [1, 2, 3, 100, 101, 169, 170],
  "an authoritative window refresh must remove deleted messages inside that window",
);
`
	cmd := exec.Command("node", "-e", functions+"\n"+testScript)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("telegram_client.js merge behavior failed: %v\n%s", err, output)
	}
}

func TestTelegramClientUsesWebGeometry(t *testing.T) {
	content, err := os.ReadFile("../css/telegram_client.css")
	if err != nil {
		t.Fatalf("read telegram_client.css: %v", err)
	}
	css := string(content)

	for _, expected := range []string{
		"--tg-rail-width: 72px",
		"--tg-chatlist-width: 360px",
		"--tg-chat-width: 696px",
		"--tg-topbar-height: 48px",
		"--tg-input-height: 48px",
		"--tg-row-height: 72px",
		"--tg-column-radius: 24px",
	} {
		if !strings.Contains(css, expected) {
			t.Errorf("telegram_client.css missing geometry %q", expected)
		}
	}
}

func TestTelegramClientMediaStylesAndTemplatePresenceRow(t *testing.T) {
	styles, err := os.ReadFile("../css/telegram_client.css")
	if err != nil {
		t.Fatalf("read telegram_client.css: %v", err)
	}
	for _, selector := range []string{
		".tg-media-preview {",
		".tg-media-preview img {",
		".tg-media-preview-error {",
		".tg-file-card {",
		".tg-file-copy {",
		"contain: layout paint;",
		".tg-profile-body .tg-avatar img,",
	} {
		if !strings.Contains(string(styles), selector) {
			t.Errorf("telegram_client.css missing %q", selector)
		}
	}
	template, err := os.ReadFile("../../templates/telegram_client.html")
	if err != nil {
		t.Fatalf("read telegram_client.html: %v", err)
	}
	if !strings.Contains(string(template), "data-profile-status-row") ||
		!strings.Contains(string(template), "最后上线") {
		t.Fatal("profile template must expose the last-seen row")
	}
}

func TestTelegramClientIconsExist(t *testing.T) {
	css, err := os.ReadFile("../css/telegram_client.css")
	if err != nil {
		t.Fatalf("read telegram_client.css: %v", err)
	}
	pattern := regexp.MustCompile(`url\("/static/img/icons/([a-z0-9-]+\.svg)"\)`)
	matches := pattern.FindAllStringSubmatch(string(css), -1)
	if len(matches) == 0 {
		t.Fatal("telegram_client.css does not reference any SVG icons")
	}
	for _, match := range matches {
		iconPath := "../img/icons/" + match[1]
		if _, err := os.Stat(iconPath); err != nil {
			t.Errorf("icon %q is referenced but missing: %v", iconPath, err)
		}
	}
}
