(() => {
  const root = document.querySelector("[data-telegram-client]");
  if (!root) {
    return;
  }

  const accountID = Number(root.dataset.accountId);
  if (!Number.isSafeInteger(accountID) || accountID <= 0) {
    return;
  }

  const elements = {
    chatList: root.querySelector("[data-chat-list]"),
    chatsLoading: root.querySelector("[data-chats-loading]"),
    chatsEmpty: root.querySelector("[data-chats-empty]"),
    chatsEmptyTitle: root.querySelector("[data-chats-empty-title]"),
    chatsEmptyCopy: root.querySelector("[data-chats-empty-copy]"),
    reloginAccount: root.querySelector("[data-relogin-account]"),
    chatsError: root.querySelector("[data-chats-error]"),
    search: root.querySelector("[data-chat-search]"),
    clearSearch: root.querySelector("[data-clear-search]"),
    refreshChats: root.querySelector("[data-refresh-chats]"),
    folderCountAll: root.querySelector('[data-folder-count="all"]'),
    folderCountUnread: root.querySelector('[data-folder-count="unread"]'),
    accountAvatar: root.querySelector("[data-account-avatar]"),
    accountName: root.querySelector("[data-account-name]"),
    accountMeta: root.querySelector("[data-account-meta]"),
    accountStatusDot: root.querySelector("[data-account-status-dot]"),
    threadEmpty: root.querySelector("[data-thread-empty]"),
    conversation: root.querySelector("[data-conversation]"),
    conversationAvatar: root.querySelector("[data-conversation-avatar]"),
    conversationTitle: root.querySelector("[data-conversation-title]"),
    conversationMeta: root.querySelector("[data-conversation-meta]"),
    returnFilter: root.querySelector("[data-return-filter]"),
    stickyDate: root.querySelector("[data-sticky-date]"),
    stickyDateLabel: root.querySelector("[data-sticky-date-label]"),
    messageScroll: root.querySelector("[data-message-scroll]"),
    messageList: root.querySelector("[data-message-list]"),
    messagesLoading: root.querySelector("[data-messages-loading]"),
    messagesError: root.querySelector("[data-messages-error]"),
    loadOlder: root.querySelector("[data-load-older]"),
    profilePanel: root.querySelector("[data-profile-panel]"),
    profileAvatar: root.querySelector("[data-profile-avatar]"),
    profileTitle: root.querySelector("[data-profile-title]"),
    profileUsername: root.querySelector("[data-profile-username]"),
    profileType: root.querySelector("[data-profile-type]"),
    profileStatus: root.querySelector("[data-profile-status]"),
    profileStatusRow: root.querySelector("[data-profile-status-row]"),
    profileUnread: root.querySelector("[data-profile-unread]"),
    profileAccount: root.querySelector("[data-profile-account]"),
    profilePhone: root.querySelector("[data-profile-phone]"),
    profilePhoneRow: root.querySelector("[data-profile-phone-row]"),
    profileBio: root.querySelector("[data-profile-bio]"),
    profileHeading: root.querySelector("[data-profile-heading]"),
    profileEdit: root.querySelector("[data-profile-edit]"),
    accountProfile: root.querySelector("[data-account-profile]"),
    profileForm: root.querySelector("[data-profile-form]"),
    profileCancel: root.querySelector("[data-profile-cancel]"),
    profileError: root.querySelector("[data-profile-error]"),
    profileNote: root.querySelector("[data-profile-note]"),
    selectionBar: root.querySelector("[data-selection-bar]"),
    selectionCount: root.querySelector("[data-selection-count]"),
    contextMenu: root.querySelector("[data-context-menu]"),
    appContextMenu: root.querySelector("[data-app-context-menu]"),
    forwardDialog: root.querySelector("[data-forward-dialog]"),
    forwardForm: root.querySelector("[data-forward-form]"),
    forwardSearch: root.querySelector("[data-forward-search]"),
    forwardTarget: root.querySelector("[data-forward-target]"),
    forwardCount: root.querySelector("[data-forward-count]"),
    forwardError: root.querySelector("[data-forward-error]"),
    deleteDialog: root.querySelector("[data-delete-dialog]"),
    deleteForm: root.querySelector("[data-delete-form]"),
    deleteCount: root.querySelector("[data-delete-count]"),
    deleteError: root.querySelector("[data-delete-error]"),
    toast: root.querySelector("[data-toast]"),
  };
  const profileDirty = elements.profileForm
    ? window.TeleNexusDirty?.register(elements.profileForm)
    : null;
  profileDirty?.setActive(false);

  const maxCachedMessagesPerChat = 150;
  const maxCachedChats = 64;
  const messageCacheMaxAge = 30 * 60 * 1000;
  const emptyMessageCache = () => new Map();
  const trimMessageCache = (cache) => {
    const now = Date.now();
    [...cache.entries()]
      .filter(([, entry]) => now - Number(entry.loadedAt || 0) > messageCacheMaxAge)
      .forEach(([key]) => cache.delete(key));
    [...cache.entries()]
      .sort((left, right) => Number(right[1].loadedAt || 0) - Number(left[1].loadedAt || 0))
      .slice(maxCachedChats)
      .forEach(([key]) => cache.delete(key));
  };

  const cachedMessagesFresh = (entry) => (
    Boolean(entry) && Date.now() - Number(entry.loadedAt || 0) <= messageCacheMaxAge
  );

  function newestID(messages) {
    return messages.reduce(
      (newest, message) => Math.max(newest, Number(message?.id) || 0),
      0,
    );
  }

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

  const state = {
    account: null,
    accountVerified: false,
    chats: [],
    filteredChats: [],
    selectedChat: null,
    selectedChatID: "",
    messages: [],
    nextBeforeID: 0,
    nextSinceID: 0,
    activeFolder: "all",
    query: "",
    searchResults: null,
    searchTimer: 0,
    searchRequest: 0,
    selectionMode: false,
    selectedMessageIDs: new Set(),
    contextMessage: null,
    actionMessageIDs: [],
    forwardChats: new Map(),
    forwardSearchTimer: 0,
    forwardSearchRequest: 0,
    permissions: new Set(),
    profile: null,
    profileTarget: null,
    profileRequest: 0,
    profileTrigger: null,
    toastTimer: 0,
    messagesRequest: 0,
    chatsRequest: 0,
    chatNavigationRequest: 0,
    chatsLoading: false,
    focusRefreshTimer: 0,
    lastFocusRefreshAt: 0,
    pendingMessageTarget: 0,
    messagePivotAttempts: 0,
    dateFrame: 0,
    searchFallback: false,
    messageCache: emptyMessageCache(),
  };

  const typeLabels = {
    user: "私聊",
    chat: "群组",
    channel: "频道",
  };

  const statusLabels = {
    online: "在线",
    pending: "待验证",
    paused: "已暂停",
    error: "已掉线",
  };

  const reloginURL = `/accounts?relogin=${encodeURIComponent(accountID)}`;

  const showReturnFilter = () => {
    if (!elements.returnFilter) {
      return;
    }
    const from = new URLSearchParams(window.location.search).get("from");
    elements.returnFilter.hidden = from !== "/messages";
  };

  const showReloginAction = () => {
    if (!elements.reloginAccount) {
      return;
    }
    elements.reloginAccount.href = reloginURL;
    elements.reloginAccount.hidden = false;
  };

  const hideReloginAction = () => {
    if (elements.reloginAccount) {
      elements.reloginAccount.hidden = true;
    }
  };

  const requestJSON = async (path, options = {}) => {
    const headers = new Headers(options.headers || {});
    headers.set("Accept", "application/json");
    if (options.body !== undefined) {
      headers.set("Content-Type", "application/json");
    }
    if (options.method && !["GET", "HEAD", "OPTIONS"].includes(options.method.toUpperCase())) {
      const csrf = document.cookie
        .split(";")
        .map((part) => part.trim())
        .find((part) => part.startsWith("telenexus_csrf="))
        ?.slice("telenexus_csrf=".length);
      if (csrf) {
        headers.set("X-CSRF-Token", decodeURIComponent(csrf));
      }
    }
    const controller = new AbortController();
    const timeout = window.setTimeout(() => controller.abort(), 35000);
    try {
      const response = await fetch(path, {...options, headers, signal: controller.signal});
      const text = await response.text();
      let payload = null;
      if (text) {
        try {
          payload = JSON.parse(text);
        } catch {
          payload = null;
        }
      }
      if (!response.ok) {
        if (response.status === 401) {
          window.location.replace("/login");
        }
        const error = new Error(payload?.error?.message || `请求失败（${response.status}）`);
        error.code = payload?.error?.code || "request_failed";
        error.status = response.status;
        throw error;
      }
      return payload;
    } catch (error) {
      if (error.name === "AbortError") {
        throw new Error("请求超时，请稍后重试");
      }
      throw error;
    } finally {
      window.clearTimeout(timeout);
    }
  };

  const hasPermission = (permission) => state.permissions.has(permission);

  const loadPermissions = async () => {
    const session = await requestJSON("/api/v1/auth/session");
    state.permissions = new Set(
      Array.isArray(session?.permissions) ? session.permissions.filter((item) => typeof item === "string") : [],
    );
    root.dataset.permissions = [...state.permissions].join(" ");
    root.querySelectorAll("[data-context-action='forward'], [data-context-action='delete'], [data-context-action='select'], [data-selection-forward], [data-selection-delete], [data-app-context-action='select']").forEach((button) => {
      const allowed = hasPermission("chat:operate");
      button.toggleAttribute("disabled", !allowed);
      button.setAttribute("aria-disabled", String(!allowed));
    });
  };

  const showNotice = (element, message) => {
    if (!element) {
      return;
    }
    element.textContent = message || "";
    element.hidden = !message;
  };

  const showToast = (message, duration = 2800) => {
    if (!elements.toast) {
      return;
    }
    window.clearTimeout(state.toastTimer);
    elements.toast.textContent = message;
    elements.toast.hidden = false;
    state.toastTimer = window.setTimeout(() => {
      elements.toast.hidden = true;
    }, duration);
  };

  const countryCodes = [
    "+886", "+852", "+853", "+971", "+966", "+972", "+351", "+358",
    "+353", "+420", "+421", "+385", "+386", "+381", "+380", "+61",
    "+62", "+63", "+64", "+65", "+66", "+60", "+49", "+44", "+43",
    "+41", "+39", "+34", "+33", "+32", "+31", "+30", "+27", "+20",
    "+1", "+7", "+86", "+81", "+82",
  ];

  const formatPhone = (phone) => {
    const raw = String(phone || "").trim();
    const digits = raw.replace(/\D/g, "");
    if (!digits) {
      return "未设置";
    }
    const normalized = `+${digits}`;
    const countryCode = countryCodes.find((code) => normalized.startsWith(code)) || "";
    if (!countryCode || normalized.length === countryCode.length) {
      return normalized;
    }
    return `${countryCode} ${normalized.slice(countryCode.length)}`;
  };

  const stableColorIndex = (value) => {
    let hash = 0;
    for (const char of String(value || "Telegram")) {
      hash = (hash * 31 + char.codePointAt(0)) >>> 0;
    }
    return hash % 8;
  };

  const initials = (title) => {
    const words = String(title || "Telegram").trim().split(/\s+/).filter(Boolean);
    if (words.length > 1) {
      return `${Array.from(words[0])[0] || ""}${Array.from(words[1])[0] || ""}`;
    }
    return Array.from(words[0] || "TG").slice(0, 2).join("");
  };

  const chatAvatarURL = (chat) => {
    if (!chat?.has_avatar || !chat.type || !chat.peer_id) {
      return "";
    }
    return `/api/v1/accounts/${encodeURIComponent(accountID)}/chats/` +
      `${encodeURIComponent(chat.type)}/${encodeURIComponent(chat.peer_id)}/avatar`;
  };

  const currentAvatarURL = () => (
    `/api/v1/accounts/${encodeURIComponent(accountID)}/avatar`
  );

  const unavailableAccountCodes = new Set([
    "account_not_online",
    "session_invalid",
    "session_not_found",
  ]);

  const isUnavailableAccountError = (error) => unavailableAccountCodes.has(error?.code);

  const accountAvailable = () => state.account?.status === "online";
  const accountVerified = () => state.accountVerified === true;

  const renderAccountSummary = (account) => {
    if (!account) {
      return;
    }
    const name = account.display_name || account.username || "Telegram 账号";
    const verifiedAt = account.last_verified_at
      ? new Date(account.last_verified_at).getTime()
      : Number.NaN;
    const fresh = Number.isFinite(verifiedAt) && Date.now() - verifiedAt <= 10 * 60 * 1000;
    const online = account.status === "online" &&
      (fresh || (Boolean(account.refresh_deferred) && Number.isFinite(verifiedAt)));
    const stale = !online && ["online", "error"].includes(account.status);
    const statusLabel = stale
      ? "状态待复核"
      : (account.refresh_deferred
        ? "后台校验暂不可达"
        : (statusLabels[account.status] || account.status));
    if (elements.accountName) {
      elements.accountName.textContent = name;
    }
    if (elements.accountMeta) {
      elements.accountMeta.textContent = [
        account.username ? `@${account.username}` : "",
        formatPhone(account.phone_number),
        statusLabel,
      ].filter(Boolean).join(" · ");
    }
    if (accountVerified()) {
      applyAvatar(elements.accountAvatar, name, "tg-avatar-small", currentAvatarURL());
    }
    elements.accountStatusDot?.classList.toggle("is-offline", !online);
    if (elements.profileAccount) {
      elements.profileAccount.textContent = `${name} · ${formatPhone(account.phone_number)}`;
    }
    return online;
  };

  const avatarLoadConcurrency = 1;
  const avatarLoadTimeout = 12000;
  const avatarLoadQueue = [];
  const activeAvatarLoads = new Set();
  const loadedAvatarURLs = new Set();

  const completeAvatarLoad = (image) => {
    if (!activeAvatarLoads.delete(image)) {
      return;
    }
    window.clearTimeout(Number(image.dataset.avatarTimer) || 0);
    delete image.dataset.avatarTimer;
    while (activeAvatarLoads.size < avatarLoadConcurrency && avatarLoadQueue.length > 0) {
      const next = avatarLoadQueue.shift();
      startAvatarLoad(next.image, next.avatarURL);
    }
  };

  const startAvatarLoad = (image, avatarURL) => {
    if (!image.isConnected || activeAvatarLoads.has(image)) {
      return;
    }
    avatarObservers.forEach((observer) => observer.unobserve(image));
    activeAvatarLoads.add(image);
    image.src = avatarURL;
    image.dataset.avatarTimer = String(window.setTimeout(() => {
      image.src = "";
      completeAvatarLoad(image);
    }, avatarLoadTimeout));
  };

  const queueAvatarLoad = (image, avatarURL) => {
    if (activeAvatarLoads.size < avatarLoadConcurrency) {
      startAvatarLoad(image, avatarURL);
      return;
    }
    avatarLoadQueue.push({image, avatarURL});
  };

  const createAvatarObserver = (root) => {
    if (typeof IntersectionObserver !== "function") {
      return null;
    }
    let observer;
    observer = new IntersectionObserver((entries) => {
      entries.forEach((entry) => {
        if (!entry.isIntersecting) {
          return;
        }
        const image = entry.target;
        observer.unobserve(image);
        if (image.dataset.avatarSrc) {
          queueAvatarLoad(image, image.dataset.avatarSrc);
          delete image.dataset.avatarSrc;
        }
      });
    }, {root, rootMargin: "120px"});
    return observer;
  };
  const avatarObserver = createAvatarObserver(null);
  const chatAvatarObserver = createAvatarObserver(elements.chatList);
  const messageAvatarObserver = createAvatarObserver(elements.messageScroll);
  const avatarObservers = [avatarObserver, chatAvatarObserver, messageAvatarObserver].filter(Boolean);

  const mediaPreviewObserver = typeof IntersectionObserver === "function"
    ? new IntersectionObserver((entries) => {
      entries.forEach((entry) => {
        if (!entry.isIntersecting) {
          return;
        }
        const image = entry.target;
        mediaPreviewObserver.unobserve(image);
        if (image.dataset.mediaSrc && !image.src) {
          queueMediaPreview(image, image.dataset.mediaSrc);
        }
      });
    }, {root: elements.messageScroll, rootMargin: "120px"})
    : null;

  const avatarObserverFor = (element) => {
    if (elements.messageScroll?.contains(element)) {
      return messageAvatarObserver;
    }
    if (elements.chatList?.contains(element)) {
      return chatAvatarObserver;
    }
    return avatarObserver;
  };

  const applyAvatar = (element, title, extraClass = "", avatarURL = "") => {
    if (!element) {
      return;
    }
    element.className = `tg-avatar ${extraClass} tg-avatar-color-${stableColorIndex(title)}`.replace(/\s+/g, " ").trim();
    element.replaceChildren();
    const fallback = document.createElement("span");
    fallback.className = "tg-avatar-fallback";
    fallback.textContent = initials(title);
    element.append(fallback);
    if (!avatarURL || !accountVerified()) {
      return;
    }
    if (loadedAvatarURLs.has(avatarURL)) {
      const cachedImage = document.createElement("img");
      cachedImage.alt = "";
      cachedImage.src = avatarURL;
      element.classList.add("has-image");
      element.append(cachedImage);
      return;
    }
    const image = document.createElement("img");
    image.alt = "";
    image.loading = "lazy";
    image.decoding = "async";
    image.addEventListener("load", () => {
      loadedAvatarURLs.add(avatarURL);
      completeAvatarLoad(image);
      element.classList.add("has-image");
    }, {once: true});
    image.addEventListener("error", () => {
      completeAvatarLoad(image);
      avatarObservers.forEach((observer) => observer.unobserve(image));
      element.classList.remove("has-image");
      image.remove();
    }, {once: true});
    element.append(image);
    window.requestAnimationFrame(() => {
      if (!image.isConnected) {
        return;
      }
      const observer = avatarObserverFor(element);
      if (observer) {
        image.dataset.avatarSrc = avatarURL;
        observer.observe(image);
      } else {
        queueAvatarLoad(image, avatarURL);
      }
    });
  };

  const parseDate = (value) => {
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? null : date;
  };

  const startOfDay = (date) => new Date(date.getFullYear(), date.getMonth(), date.getDate());

  const formatListTime = (value) => {
    const date = parseDate(value);
    if (!date) {
      return "";
    }
    const now = new Date();
    const day = startOfDay(date);
    const today = startOfDay(now);
    const difference = Math.round((today - day) / 86400000);
    if (difference === 0) {
      return new Intl.DateTimeFormat("zh-CN", {hour: "2-digit", minute: "2-digit", hour12: false}).format(date);
    }
    if (difference === 1) {
      return "昨天";
    }
    if (difference > 1 && difference < 7) {
      return new Intl.DateTimeFormat("zh-CN", {weekday: "short"}).format(date);
    }
    return new Intl.DateTimeFormat("zh-CN", {year: "2-digit", month: "2-digit", day: "2-digit"}).format(date);
  };

  const formatMessageTime = (value) => {
    const date = parseDate(value);
    if (!date) {
      return "";
    }
    return new Intl.DateTimeFormat("zh-CN", {hour: "2-digit", minute: "2-digit", hour12: false}).format(date);
  };

  const formatDateDivider = (value) => {
    const date = parseDate(value);
    if (!date) {
      return "未知日期";
    }
    const now = new Date();
    const difference = Math.round((startOfDay(now) - startOfDay(date)) / 86400000);
    if (difference === 0) {
      return "今天";
    }
    if (difference === 1) {
      return "昨天";
    }
    return new Intl.DateTimeFormat("zh-CN", {
      year: date.getFullYear() === now.getFullYear() ? undefined : "numeric",
      month: "long",
      day: "numeric",
    }).format(date);
  };

  const dateKey = (value) => {
    const date = parseDate(value);
    if (!date) {
      return "unknown";
    }
    return `${date.getFullYear()}-${date.getMonth()}-${date.getDate()}`;
  };

  const formatPresence = (presence) => {
    if (!presence || typeof presence !== "object") {
      return "最后上线时间不可见";
    }
    const state = String(presence.state || "");
    const lastSeen = parseDate(presence.last_seen_at);
    const privacyRestricted = Boolean(presence.privacy_restricted);
    switch (state) {
      case "online":
        return "在线";
      case "offline": {
        if (privacyRestricted) {
          return "精确最后上线时间受限";
        }
        if (!lastSeen) {
          return "最近上线时间不可见";
        }
        const now = Date.now();
        const difference = Math.max(0, now - lastSeen.getTime());
        if (difference < 60_000) {
          return "最后上线：刚刚";
        }
        if (difference < 3_600_000) {
          return `最后上线：${Math.floor(difference / 60_000)} 分钟前`;
        }
        if (difference < 86_400_000 &&
            startOfDay(lastSeen).getTime() === startOfDay(new Date()).getTime()) {
          return `最后上线：${Math.floor(difference / 3_600_000)} 小时前`;
        }
        return `最后上线：${new Intl.DateTimeFormat("zh-CN", {
          year: lastSeen.getFullYear() === new Date().getFullYear() ? undefined : "numeric",
          month: "2-digit",
          day: "2-digit",
          hour: "2-digit",
          minute: "2-digit",
          hour12: false,
        }).format(lastSeen)}`;
      }
      case "recently":
        return privacyRestricted ? "最近在线 · 精确时间受限" : "最近在线";
      case "last_week":
        return privacyRestricted ? "一周内在线 · 精确时间受限" : "一周内在线";
      case "last_month":
        return privacyRestricted ? "一个月内在线 · 精确时间受限" : "一个月内在线";
      case "hidden":
        return "精确最后上线时间受限";
      default:
        return privacyRestricted
          ? "精确最后上线时间受限"
          : "最后上线时间不可见";
    }
  };

  const mediaLabel = (type) => {
    if (!type) {
      return "";
    }
    const labels = {
      "照片": "照片",
      "图片": "图片",
      "视频": "视频",
      "音频": "音频",
      "文件": "文件",
      "贴纸": "贴纸",
      "动图": "动图",
      "视频消息": "视频消息",
      "语音": "语音",
      photo: "照片",
      image: "图片",
      video: "视频",
      audio: "音频",
      document: "文件",
      sticker: "贴纸",
      animation: "动图",
      video_message: "视频消息",
      gif: "GIF",
      voice: "语音",
    };
    return labels[type] || type;
  };

  const chatMatchesFolder = (chat) => {
    if (state.activeFolder === "unread") {
      return Number(chat.unread_count) > 0;
    }
    if (state.activeFolder === "private") {
      return chat.type === "user";
    }
    if (state.activeFolder === "groups") {
      return chat.type === "chat" || chat.type === "channel";
    }
    return true;
  };

  const chatMatchesQuery = (chat) => {
    if (!state.query) {
      return true;
    }
    const haystack = [chat.title, chat.username, chat.preview].filter(Boolean).join(" ").toLocaleLowerCase();
    return haystack.includes(state.query);
  };

  const normalizeSearchQuery = (value) => String(value || "")
    .trim()
    .replace(/^@+/, "")
    .toLocaleLowerCase();

  const updateFolderCounts = () => {
    const unreadChats = state.chats.filter((chat) => Number(chat.unread_count) > 0).length;
    [
      [elements.folderCountAll, unreadChats],
      [elements.folderCountUnread, unreadChats],
    ].forEach(([element, count]) => {
      if (!element) {
        return;
      }
      element.textContent = String(count);
      element.hidden = count === 0;
    });
  };

  const updateSelectedChatRow = () => {
    elements.chatList?.querySelectorAll(".tg-chat-item").forEach((item) => {
      const selected = item.dataset.chatId === state.selectedChat?.id;
      item.classList.toggle("tg-chat-item-selected", selected);
      item.setAttribute("aria-current", selected ? "true" : "false");
    });
  };

  const makeChatRow = (chat) => {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "tg-chat-item";
    button.dataset.chatId = chat.id || `${chat.type}:${chat.peer_id}`;
    button.setAttribute("aria-label", `打开与 ${chat.title || "未命名会话"} 的聊天`);

    const avatar = document.createElement("span");
    avatar.setAttribute("aria-hidden", "true");
    applyAvatar(avatar, chat.title || chat.username, "", chatAvatarURL(chat));

    const content = document.createElement("span");
    content.className = "tg-chat-content";
    const top = document.createElement("span");
    top.className = "tg-chat-top";
    const title = document.createElement("strong");
    title.className = "tg-chat-title";
    title.textContent = chat.title || "未命名会话";
    const time = document.createElement("time");
    time.className = "tg-chat-time";
    time.dateTime = chat.last_message_at || "";
    time.textContent = formatListTime(chat.last_message_at);
    const timeDetails = document.createElement("span");
    timeDetails.className = "tg-chat-time-details";
    if (chat.pinned) {
      timeDetails.classList.add("is-pinned");
      const pin = document.createElement("span");
      pin.className = "icon icon-pin tg-pin";
      pin.setAttribute("aria-label", "已置顶");
      timeDetails.append(pin);
    }
    timeDetails.append(time);
    top.append(title, timeDetails);

    const bottom = document.createElement("span");
    bottom.className = "tg-chat-bottom";
    const preview = document.createElement("span");
    preview.className = "tg-chat-preview";
    preview.textContent = chat.preview || (chat.username ? `@${chat.username}` : "暂无消息");
    const badges = document.createElement("span");
    badges.className = "tg-chat-badges";
    const unreadCount = Number(chat.unread_count) || 0;
    if (unreadCount > 0) {
      const badge = document.createElement("span");
      badge.className = "tg-unread-badge";
      badge.textContent = unreadCount > 99 ? "99+" : String(unreadCount);
      badge.setAttribute("aria-label", `${unreadCount} 条未读消息`);
      badges.append(badge);
    }
    bottom.append(preview, badges);
    content.append(top, bottom);
    button.append(avatar, content);
    button.addEventListener("click", () => openChat(chat));
    return button;
  };

  const renderChats = () => {
    if (!elements.chatList) {
      return;
    }
    const sourceChats = state.query && state.searchResults
      ? state.searchResults
      : state.chats;
    state.filteredChats = sourceChats.filter(
      (chat) => chatMatchesFolder(chat) && chatMatchesQuery(chat),
    );
    elements.chatList.replaceChildren(...state.filteredChats.map(makeChatRow));
    updateSelectedChatRow();

    const hasChats = state.filteredChats.length > 0;
    elements.chatList.toggleAttribute("hidden", !hasChats);
    elements.chatsEmpty?.toggleAttribute("hidden", hasChats || Boolean(elements.chatsError && !elements.chatsError.hidden));
    if (!hasChats && elements.chatsEmptyTitle && elements.chatsEmptyCopy) {
      if (state.query) {
        elements.chatsEmptyTitle.textContent = "没有搜索结果";
        elements.chatsEmptyCopy.textContent = state.searchFallback
          ? "Telegram 联系人搜索暂时不可用，最近会话中也没有匹配项。"
          : "已搜索最近会话和 Telegram 联系人，请输入用户名、姓名或会话名称。";
      } else {
        const waitingForChats = state.account?.status === "pending";
        elements.chatsEmptyTitle.textContent = waitingForChats
          ? "正在同步会话"
          : (state.activeFolder === "all" ? "暂无会话" : "这个分类暂无会话");
        elements.chatsEmptyCopy.textContent = waitingForChats
          ? "正在复核账号状态并从 Telegram 拉取最新会话。"
          : "Telegram 中没有符合当前筛选条件的聊天。";
      }
    }
  };

  const runSearch = async () => {
    const query = state.query.trim();
    const requestID = ++state.searchRequest;
    if (!query) {
      state.searchResults = null;
      renderChats();
      return;
    }
    if (!accountAvailable()) {
      showToast("账号已掉线，请重新登录后再搜索");
      showReloginAction();
      return;
    }
    if (!accountVerified()) {
      showToast("正在确认真实授权状态，请稍后再搜索");
      return;
    }
    try {
      const params = new URLSearchParams({q: query, limit: "30"});
      const payload = await requestJSON(
        `/api/v1/accounts/${encodeURIComponent(accountID)}/search?${params}`,
      );
      if (requestID !== state.searchRequest) {
        return;
      }
      state.searchResults = Array.isArray(payload?.items) ? payload.items : [];
      state.searchFallback = false;
      renderChats();
    } catch (error) {
      if (requestID !== state.searchRequest) {
        return;
      }
      if (isUnavailableAccountError(error)) {
        markAccountUnavailable(error.message);
        return;
      }
      state.searchResults = state.chats.filter((chat) => chatMatchesQuery(chat));
      state.searchFallback = true;
      renderChats();
      showToast(`联系人搜索失败，已显示最近会话匹配：${error.message}`);
    }
  };

  const updateProfile = (chat, options = {}) => {
    if (!chat) {
      return;
    }
    if (!options.keepProfileEditor && !elements.profileForm?.hidden && profileDirty?.hasDirty()) {
      return;
    }
    if (!options.keepProfileEditor) {
      profileDirty?.deactivate();
    }
    applyAvatar(
      elements.profileAvatar,
      chat.title || chat.username,
      "tg-avatar-profile",
      chatAvatarURL(chat),
    );
    if (elements.profileTitle) {
      elements.profileTitle.textContent = chat.title || "未命名会话";
    }
    if (elements.profileUsername) {
      elements.profileUsername.textContent = chat.username ? `@${chat.username}` : typeLabels[chat.type] || "Telegram";
    }
    if (elements.profileType) {
      elements.profileType.textContent = typeLabels[chat.type] || "会话";
    }
    if (elements.profileStatus) {
      elements.profileStatus.textContent = accountVerified()
        ? "正在读取最后上线状态..."
        : "离线缓存中不读取最后上线状态";
    }
    elements.profileStatusRow?.toggleAttribute("hidden", chat.type !== "user");
    if (elements.profileBio) {
      elements.profileBio.hidden = true;
      elements.profileBio.textContent = "";
    }
    if (elements.profilePhoneRow) {
      elements.profilePhoneRow.hidden = true;
    }
    if (elements.profileUnread) {
      elements.profileUnread.textContent = String(Number(chat.unread_count) || 0);
    }
    if (elements.profileAccount) {
      const accountName = state.account?.display_name || state.account?.username || "Telegram 账号";
      elements.profileAccount.textContent = `${accountName} · ${formatPhone(state.account?.phone_number)}`;
    }
    if (elements.profileHeading) {
      elements.profileHeading.textContent = "聊天信息";
    }
    if (elements.profileNote) {
      elements.profileNote.textContent = accountVerified()
        ? "更多资料正在从 Telegram 读取。"
        : "当前仅展示本地缓存；重新授权后才会读取 Telegram 资料。";
    }
    elements.profileEdit?.setAttribute("hidden", "");
    elements.profileForm?.setAttribute("hidden", "");
  };

  const profileURL = (target) => {
    if (target?.kind === "current") {
      return `/api/v1/accounts/${encodeURIComponent(accountID)}/profile`;
    }
    if (target?.chat) {
      return `/api/v1/accounts/${encodeURIComponent(accountID)}/chats/` +
        `${encodeURIComponent(target.chat.type)}/` +
        `${encodeURIComponent(target.chat.peer_id)}/profile`;
    }
    return "";
  };

  const renderProfile = (profile, target) => {
    state.profile = profile;
    state.profileTarget = target;
    const title = profile.display_name || profile.username || "Telegram";
    const avatarURL = target?.kind === "current"
      ? currentAvatarURL()
      : (profile.has_avatar
        ? `/api/v1/accounts/${encodeURIComponent(accountID)}/chats/` +
          `${encodeURIComponent(profile.type)}/${encodeURIComponent(profile.id)}/avatar`
        : (target?.chat ? chatAvatarURL(target.chat) : ""));
    applyAvatar(elements.profileAvatar, title, "tg-avatar-profile", avatarURL);
    if (elements.profileTitle) {
      elements.profileTitle.textContent = title;
    }
    if (elements.profileUsername) {
      elements.profileUsername.textContent = profile.username
        ? `@${profile.username}`
        : (typeLabels[profile.type] || "Telegram");
    }
    if (elements.profileType) {
      elements.profileType.textContent = typeLabels[profile.type] || "会话";
    }
    if (elements.profileStatus) {
      elements.profileStatus.textContent = profile.presence
        ? formatPresence(profile.presence)
        : "最后上线时间不可见";
    }
    const showsPresence = profile.type === "user" && !profile.is_self;
    elements.profileStatusRow?.toggleAttribute("hidden", !showsPresence);
    if (elements.profilePhone) {
      elements.profilePhone.textContent = formatPhone(profile.phone_number);
    }
    if (elements.profilePhoneRow) {
      elements.profilePhoneRow.hidden = !profile.phone_number;
    }
    if (elements.profileBio) {
      elements.profileBio.textContent = profile.bio || "";
      elements.profileBio.hidden = !profile.bio;
    }
    if (elements.profileUnread) {
      elements.profileUnread.textContent = String(
        Number(target?.chat?.unread_count || state.selectedChat?.unread_count) || 0,
      );
    }
    if (elements.profileAccount) {
      const accountName = state.account?.display_name || state.account?.username || "Telegram 账号";
      elements.profileAccount.textContent = `${accountName} · ${formatPhone(state.account?.phone_number)}`;
    }
    if (elements.profileHeading) {
      elements.profileHeading.textContent = target?.kind === "current" ? "个人资料" : "聊天信息";
    }
    if (!elements.profileForm?.hidden && !profileDirty?.hasDirty()) {
      profileDirty?.setActive(false);
      elements.profileForm.setAttribute("hidden", "");
    }
    if (elements.profileNote) {
      elements.profileNote.textContent = target?.kind === "current"
        ? "这里显示当前已授权账号的 Telegram 资料，可修改名称、用户名和简介。"
        : "这里显示从 Telegram 实时读取的会话资料。";
    }
    elements.profileEdit?.toggleAttribute(
      "hidden",
      !profile.can_edit || !hasPermission("account:write"),
    );
    showNotice(elements.profileError, "");
  };

  const profileTargetKey = (target) => {
    if (target?.kind === "current") {
      return `current:${accountID}`;
    }
    return target?.chat
      ? `${target.chat.type || ""}:${target.chat.peer_id || ""}`
      : "";
  };

  const failProfile = (target, message) => {
    if (profileTargetKey(target) !== profileTargetKey(state.profileTarget)) {
      return;
    }
    if (!elements.profileForm?.hidden && profileDirty?.hasDirty()) {
      showNotice(elements.profileError, message);
      return;
    }
    if (elements.profileStatus) {
      elements.profileStatus.textContent = "最后上线状态暂时不可用";
    }
    if (elements.profileNote) {
      elements.profileNote.textContent = message;
    }
    showNotice(elements.profileError, message);
  };

  const loadProfile = async (target) => {
    const url = profileURL(target);
    if (!url) {
      return;
    }
    if (!accountAvailable()) {
      showToast("账号已掉线，请重新登录后再查看资料");
      showReloginAction();
      return;
    }
    if (!accountVerified()) {
      showToast("正在确认真实授权状态，请稍后再查看资料");
      return;
    }
    const targetKey = profileTargetKey(target);
    const editingOtherTarget = !elements.profileForm?.hidden &&
      profileDirty?.hasDirty() &&
      targetKey !== profileTargetKey(state.profileTarget);
    if (editingOtherTarget && !profileDirty?.confirmLeave()) {
      return;
    }
    if (editingOtherTarget) {
      profileDirty?.deactivate();
      elements.profileForm?.setAttribute("hidden", "");
      elements.profileNote?.removeAttribute("hidden");
    }
    const requestID = ++state.profileRequest;
    state.profileTarget = target;
    setProfileOpen(true);
    if (!elements.profileForm?.hidden && !profileDirty?.hasDirty()) {
      profileDirty?.setActive(false);
      elements.profileForm.setAttribute("hidden", "");
    }
    if (elements.profileStatus) {
      elements.profileStatus.textContent = target.kind === "current"
        ? "当前账号"
        : "正在读取最后上线状态...";
    }
    elements.profileStatusRow?.toggleAttribute(
      "hidden",
      target.kind === "current" || target.chat?.type !== "user",
    );
    showNotice(elements.profileError, "");
    if (elements.profileNote) {
      elements.profileNote.textContent = "正在从 Telegram 读取资料...";
    }
    try {
      const profile = await requestJSON(url);
      if (requestID !== state.profileRequest) {
        return;
      }
      renderProfile(profile, target);
    } catch (error) {
      if (requestID !== state.profileRequest) {
        return;
      }
      if (isUnavailableAccountError(error)) {
        markAccountUnavailable(error.message);
        return;
      }
      failProfile(target, `资料读取失败：${error.message}`);
      showToast(error.message);
    }
  };

  const openProfileEditor = () => {
    if (
      !state.profile?.can_edit ||
      !hasPermission("account:write") ||
      !elements.profileForm
    ) {
      return;
    }
    elements.profileForm.reset();
    elements.profileForm.elements.namedItem("first_name").value = state.profile.first_name || "";
    elements.profileForm.elements.namedItem("last_name").value = state.profile.last_name || "";
    elements.profileForm.elements.namedItem("username").value = state.profile.username
      ? `@${state.profile.username}`
      : "";
    elements.profileForm.elements.namedItem("bio").value = state.profile.bio || "";
    profileDirty?.setActive(true);
    elements.profileForm.removeAttribute("hidden");
    elements.profileNote?.setAttribute("hidden", "");
    showNotice(elements.profileError, "");
    elements.profileForm.elements.namedItem("first_name")?.focus();
  };

  const selectChat = (chat, options = {}) => {
    if (!chat) {
      return;
    }
    const switchingChat = state.selectedChat &&
      (state.selectedChat.id || `${state.selectedChat.type}:${state.selectedChat.peer_id}`) !==
        (chat.id || `${chat.type}:${chat.peer_id}`);
    if (switchingChat &&
        !elements.profileForm?.hidden &&
        !profileDirty?.confirmLeave()) {
      updateSelectedChatRow();
      return;
    }
    if (switchingChat && !elements.profileForm?.hidden) {
      profileDirty?.deactivate();
    }
    const keepProfileOpen = Boolean(
      options.keepProfileOpen &&
      elements.profilePanel &&
      !elements.profilePanel.hidden,
    );
    if (state.selectedChat &&
        (state.selectedChat.id || `${state.selectedChat.type}:${state.selectedChat.peer_id}`) ===
          (chat.id || `${chat.type}:${chat.peer_id}`)) {
      state.selectedChat = chat;
      updateSelectedChatRow();
      if (keepProfileOpen) {
        updateProfile(state.selectedChat, {keepProfileEditor: true});
        setProfileOpen(true);
      }
      return;
    }
    state.selectedChat = chat;
    state.selectedChatID = chat.id || `${chat.type}:${chat.peer_id}`;
    const chatKey = messageCacheKey(chat);
    const cachedEntry = state.messageCache.get(chatKey);
    const cached = cachedMessagesFresh(cachedEntry) ? cachedEntry : null;
    if (cachedEntry && !cached) {
      state.messageCache.delete(chatKey);
    }
    resetMediaPreviews();
    state.messages = cached?.messages || [];
    state.nextBeforeID = Number(cached?.nextBeforeID) || 0;
    state.nextSinceID = Number(cached?.nextSinceID) || newestID(state.messages);
    state.messagesRequest += 1;
    setSelectionMode(false);
    hideContextMenu();
    root.dataset.mobileView = "chat";
    elements.messageList?.replaceChildren();
    elements.stickyDate?.setAttribute("hidden", "");

    elements.threadEmpty?.setAttribute("hidden", "");
    elements.conversation?.removeAttribute("hidden");
    applyAvatar(
      elements.conversationAvatar,
      chat.title || chat.username,
      "tg-avatar-medium",
      chatAvatarURL(chat),
    );
    if (elements.conversationTitle) {
      elements.conversationTitle.textContent = chat.title || "未命名会话";
    }
    if (elements.conversationMeta) {
      elements.conversationMeta.textContent = chat.username
        ? `@${chat.username}`
        : (typeLabels[chat.type] || "Telegram");
    }
    updateProfile(chat);
    if (accountVerified() && elements.profilePanel && !elements.profilePanel.hidden) {
      loadProfile({kind: "chat", chat});
    }
    updateSelectedChatRow();
    const haveCachedMessages = Boolean(cached?.messages?.length);
    // Loading is owned by the message request, not by chat selection. A
    // deferred or unavailable request must not leave an endless spinner.
    elements.messagesLoading?.setAttribute("hidden", "");
    elements.loadOlder?.setAttribute("hidden", "");
    if (haveCachedMessages) {
      renderMessages();
      window.requestAnimationFrame(() => {
        restoreMessageViewport(cached || {});
      });
    }
    if (!options.deferMessages && accountAvailable() && accountVerified()) {
      loadMessages(haveCachedMessages ? "latest" : "initial", false, {
        restore: haveCachedMessages,
        restoreScrollTop: cached?.scrollTop,
        anchorMessageID: cached?.anchorMessageID,
        anchorOffset: cached?.anchorOffset,
      });
    } else if (!haveCachedMessages) {
      showNotice(elements.messagesError, "正在确认真实授权状态，暂不发起 Telegram 请求。");
    }
    if (keepProfileOpen) {
      updateProfile(state.selectedChat, {keepProfileEditor: true});
      setProfileOpen(true);
    }
  };

  const messageCacheKey = (chat = state.selectedChat) => {
    const peerKey = String(chat?.id || `${chat?.type || ""}:${chat?.peer_id || ""}`);
    return `account:${accountID}:chat:${peerKey}`;
  };

  const normalizedMessage = (message) => {
    const normalized = sanitizeCachedMessage(message);
    return normalized ? {
      ...normalized,
      media: message?.media ? normalized.media : null,
    } : null;
  };

  const mediaChanged = (previous, incoming) => {
    const before = previous?.media || null;
    const after = incoming?.media || null;
    if (!before || !after) {
      return Boolean(before) !== Boolean(after);
    }
    return before.kind !== after.kind ||
      before.type !== after.type ||
      before.visual !== after.visual ||
      before.preview !== after.preview ||
      before.playable !== after.playable ||
      before.spoiler !== after.spoiler ||
      before.file_name !== after.file_name ||
      before.mime_type !== after.mime_type ||
      before.size !== after.size ||
      before.width !== after.width ||
      before.height !== after.height ||
      before.duration !== after.duration;
  };

  const mergeMessageItems = (current, incoming) => {
    const byID = new Map();
    incoming.forEach((message) => {
      const normalized = normalizedMessage(message);
      if (normalized) {
        byID.set(normalized.id, normalized);
      }
    });
    current.forEach((message) => {
      const normalized = normalizedMessage(message);
      if (normalized && !byID.has(normalized.id)) {
        byID.set(normalized.id, normalized);
      }
    });
    return [...byID.values()].sort((left, right) => left.id - right.id);
  };

  const cachedWindowNextBeforeID = (allMessages, retainedMessages, serverNextBeforeID) => {
    if (retainedMessages.length < allMessages.length) {
      return Number(retainedMessages[0]?.id) || 0;
    }
    return Number(serverNextBeforeID) || 0;
  };

  const captureMessageViewport = () => {
    const viewport = elements.messageScroll;
    if (!viewport || !elements.messageList) {
      return {anchorMessageID: 0, anchorOffset: 0};
    }
    const top = viewport.getBoundingClientRect().top;
    const rows = [...elements.messageList.querySelectorAll("[data-message-id]")];
    const visible = rows.find((row) => row.getBoundingClientRect().bottom > top + 1);
    return {
      anchorMessageID: Number(visible?.dataset.messageId) || 0,
      anchorOffset: visible
        ? visible.getBoundingClientRect().top - top
        : 0,
    };
  };

  const restoreMessageViewport = (entry) => {
    const viewport = elements.messageScroll;
    if (!viewport) {
      return;
    }
    const anchorID = Number(entry?.anchorMessageID) || 0;
    if (anchorID > 0 && elements.messageList) {
      const anchor = elements.messageList.querySelector(
        `[data-message-id="${CSS.escape(String(anchorID))}"]`,
      );
      if (anchor) {
        const offset = viewport.getBoundingClientRect().top;
        viewport.scrollTop += anchor.getBoundingClientRect().top - offset -
          (Number(entry.anchorOffset) || 0);
        return;
      }
    }
    viewport.scrollTop = Number(entry?.scrollTop) || 0;
  };

  const anchoredMessageWindow = (allMessages, limit, anchorID = 0) => {
    if (allMessages.length <= limit) {
      return allMessages;
    }
    const anchorIndex = allMessages.findIndex(
      (message) => Number(message.id) === Number(anchorID),
    );
    if (anchorIndex < 0) {
      return allMessages.slice(-limit);
    }
    const start = Math.min(
      Math.max(0, anchorIndex - Math.floor(limit / 3)),
      allMessages.length - limit,
    );
    return allMessages.slice(start, start + limit);
  };

  const cacheCurrentMessages = (viewport = captureMessageViewport()) => {
    const chat = state.selectedChat;
    if (!chat) {
      return;
    }
    const key = messageCacheKey(chat);
    const existing = state.messageCache.get(key);
    if (!existing && state.messages.length === 0) {
      return;
    }
    const allMessages = state.messages
      .map(normalizedMessage)
      .filter(Boolean);
    const messages = anchoredMessageWindow(
      allMessages,
      maxCachedMessagesPerChat,
      existing?.anchorMessageID || viewport.anchorMessageID,
    );
    state.messageCache.set(key, {
      messages,
      nextBeforeID: cachedWindowNextBeforeID(allMessages, messages, state.nextBeforeID),
      nextSinceID: state.nextSinceID || newestID(allMessages),
      scrollTop: elements.messageScroll?.scrollTop || 0,
      anchorMessageID: viewport.anchorMessageID,
      anchorOffset: viewport.anchorOffset,
      loadedAt: Date.now(),
    });
    trimMessageCache(state.messageCache);
  };

  const cacheConversation = (chat, entry) => {
    if (!chat) {
      return;
    }
    const allMessages = entry.messages
      .map(normalizedMessage)
      .filter(Boolean);
    const messages = anchoredMessageWindow(
      allMessages,
      maxCachedMessagesPerChat,
      entry.anchorMessageID,
    );
    state.messageCache.set(messageCacheKey(chat), {
      messages,
      nextBeforeID: cachedWindowNextBeforeID(
        allMessages,
        messages,
        entry.nextBeforeID,
      ),
      nextSinceID: Number(entry.nextSinceID) || newestID(allMessages),
      scrollTop: Number(entry.scrollTop) || 0,
      anchorMessageID: Number(entry.anchorMessageID) || 0,
      anchorOffset: Number(entry.anchorOffset) || 0,
      loadedAt: Date.now(),
    });
    trimMessageCache(state.messageCache);
  };

  const mergeLatestMessageItems = (current, incoming) => {
    const oldestIncomingID = Math.min(...incoming.map((message) => Number(message.id)));
    const retainedOlder = incoming.length === 0
      ? current
      : current.filter((message) => Number(message.id) < oldestIncomingID);
    return mergeMessageItems(retainedOlder, incoming);
  };

  const mergeIncrementalMessageItems = (current, added, latestWindow) => {
    const merged = mergeMessageItems(current, added);
    if (!Array.isArray(latestWindow)) {
      return merged;
    }
    if (latestWindow.length === 0) {
      return added.length === 0 ? merged : mergeMessageItems(current, added);
    }
    const latestByID = new Map(
      latestWindow.map((message) => [Number(message.id), message]),
    );
    const addedByID = new Map(added.map((message) => [Number(message.id), message]));
    const windowOldest = latestWindow.reduce(
      (oldest, message) => Math.min(oldest, Number(message.id) || Infinity),
      Infinity,
    );
    const addedNewest = Math.max(...added.map((message) => Number(message.id) || 0));
    return merged
      .filter((message) => {
        const id = Number(message.id);
        if (addedByID.has(id) && !latestByID.has(id)) {
          return false;
        }
        if (id >= windowOldest && !latestByID.has(id)) {
          return false;
        }
        return true;
      })
      .map((message) => latestByID.get(Number(message.id)) || message);
  };

  const requestMessagePage = async (chat, params) => requestJSON(
    `/api/v1/accounts/${encodeURIComponent(accountID)}/chats/` +
      `${encodeURIComponent(chat.type)}/${encodeURIComponent(chat.peer_id)}/messages?${params}`,
  );

  const loadIncrementalPages = async (chat, sinceID) => {
    let cursor = Number(sinceID) || 0;
    let beforeID = 0;
    let usingSince = true;
    let complete = false;
    const added = [];
    let latestWindow = null;
    let nextSinceID = cursor;
    for (let page = 0; page < 20; page += 1) {
      const params = new URLSearchParams({limit: "50"});
      if (usingSince) {
        params.set("since_id", String(sinceID));
      } else {
        params.set("before_id", String(beforeID));
      }
      const payload = await requestMessagePage(chat, params);
      const allPageItems = Array.isArray(payload?.items)
        ? payload.items.slice().reverse()
        : [];
      if (usingSince && latestWindow === null && Array.isArray(payload?.latest_items)) {
        latestWindow = payload.latest_items.slice().reverse();
      }
      const pageItems = allPageItems.filter(
        (message) => Number(message.id) > sinceID,
      );
      added.push(...pageItems);
      nextSinceID = Math.max(
        nextSinceID,
        usingSince ? Number(payload?.next_since_id) || 0 : 0,
        ...pageItems.map((message) => Number(message.id) || 0),
      );
      const oldestPageID = Number(allPageItems[0]?.id) || 0;
      const moreOlder = allPageItems.length >= 50 && oldestPageID > sinceID;
      const nextBefore = Number(payload?.next_before_id) || oldestPageID;
      if (!usingSince && (!moreOlder || nextBefore <= sinceID)) {
        complete = true;
        break;
      }
      if (usingSince && !payload?.has_more && !moreOlder) {
        complete = true;
        break;
      }
      if (nextBefore <= sinceID) {
        throw new Error("增量刷新未覆盖全部新增消息，请稍后重试");
      }
      beforeID = nextBefore;
      usingSince = false;
    }
    if (!complete) {
      throw new Error("增量刷新未覆盖全部新增消息，请稍后重试");
    }
    return {added, latestWindow, nextSinceID};
  };

  const mediaPreviewURL = (message, chat) => {
    if (!message?.media?.preview || !chat?.type || !chat?.peer_id) {
      return "";
    }
    return `/api/v1/accounts/${encodeURIComponent(accountID)}/chats/` +
      `${encodeURIComponent(chat.type)}/` +
      `${encodeURIComponent(chat.peer_id)}/messages/` +
      `${encodeURIComponent(message.id)}/media`;
  };

  const formatFileSize = (value) => {
    const bytes = Number(value);
    if (!Number.isFinite(bytes) || bytes <= 0) {
      return "";
    }
    if (bytes < 1024) {
      return `${bytes} B`;
    }
    if (bytes < 1024 * 1024) {
      return `${(bytes / 1024).toFixed(1)} KB`;
    }
    if (bytes < 1024 * 1024 * 1024) {
      return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
    }
    return `${(bytes / 1024 / 1024 / 1024).toFixed(1)} GB`;
  };

  const mediaPreviewConcurrency = 1;
  const mediaPreviewTimeout = 12000;
  const maxMediaPreviewBytes = 5 << 20;
  const mediaPreviewQueue = [];
  const activeMediaPreviews = new Set();
  const loadedMediaPreviewURLs = new Map();

  function completeMediaPreview(image) {
    if (!activeMediaPreviews.delete(image)) {
      return;
    }
    window.clearTimeout(Number(image.dataset.mediaTimer) || 0);
    delete image.dataset.mediaTimer;
    pumpMediaPreview();
  }

  const startMediaPreview = async (image, url) => {
    if (!image.isConnected || activeMediaPreviews.has(image)) {
      return;
    }
    const existingObjectURL = loadedMediaPreviewURLs.get(url);
    if (existingObjectURL) {
      image.src = existingObjectURL;
      return;
    }
    activeMediaPreviews.add(image);
    image.dataset.mediaURL = url;
    const controller = new AbortController();
    const timeout = window.setTimeout(() => controller.abort(), mediaPreviewTimeout);
    image.dataset.mediaTimer = String(timeout);
    try {
      const response = await fetch(url, {
        credentials: "same-origin",
        cache: "force-cache",
        signal: controller.signal,
      });
      if (!response.ok) {
        throw new Error("图片预览请求失败");
      }
      const contentType = String(response.headers.get("Content-Type") || "")
        .split(";", 1)[0]
        .trim()
        .toLowerCase();
      const blob = await response.blob();
      if (!contentType.startsWith("image/") || blob.size <= 0 ||
          blob.size > maxMediaPreviewBytes) {
        throw new Error("图片预览格式或大小不受支持");
      }
      if (!image.isConnected) {
        return;
      }
      const previewSource = image.dataset.mediaSrc || image.currentSrc || image.src;
      const objectURL = URL.createObjectURL(blob);
      loadedMediaPreviewURLs.set(previewSource || url, objectURL);
      image.src = objectURL;
    } catch {
      if (image.isConnected) {
        image.dispatchEvent(new Event("error"));
      }
    } finally {
      completeMediaPreview(image);
    }
  };

  function pumpMediaPreview() {
    while (mediaPreviewQueue.length > 0 && !mediaPreviewQueue[0].image.isConnected) {
      mediaPreviewQueue.shift();
    }
    if (!accountVerified()) {
      return;
    }
    while (activeMediaPreviews.size < mediaPreviewConcurrency && mediaPreviewQueue.length > 0) {
      const next = mediaPreviewQueue.shift();
      if (next.image.isConnected) {
        startMediaPreview(next.image, next.url);
      }
    }
  }

  const queueMediaPreview = (image, url) => {
    if (!accountVerified()) {
      return;
    }
    if (loadedMediaPreviewURLs.has(url)) {
      image.src = loadedMediaPreviewURLs.get(url);
      return;
    }
    if (
      activeMediaPreviews.has(image) ||
      mediaPreviewQueue.some((entry) => entry.image === image || entry.url === url)
    ) {
      return;
    }
    mediaPreviewQueue.push({image, url});
    pumpMediaPreview();
  };

  const flushMediaPreviewQueue = () => {
    mediaPreviewQueue.length = 0;
    activeMediaPreviews.forEach((image) => {
      window.clearTimeout(Number(image.dataset.mediaTimer) || 0);
      delete image.dataset.mediaTimer;
    });
    activeMediaPreviews.clear();
    loadedMediaPreviewURLs.forEach((objectURL) => URL.revokeObjectURL(objectURL));
    loadedMediaPreviewURLs.clear();
  };

  const resetMediaPreviews = () => {
    flushMediaPreviewQueue();
    mediaPreviewObserver?.disconnect();
  };

  const observeMountedMediaPreviews = () => {
    if (!elements.messageList || !mediaPreviewObserver) {
      return;
    }
    elements.messageList.querySelectorAll(".tg-media-preview img").forEach((image) => {
      if (!image.dataset.mediaSrc || image.src) {
        return;
      }
      mediaPreviewObserver.observe(image);
    });
  };

  const createMediaPreview = (message, chat) => {
    const media = message.media;
    if (!media) {
      if (!message.media_type) {
        return null;
      }
      const fallback = document.createElement("div");
      fallback.className = "tg-file-card";
      const icon = document.createElement("span");
      icon.className = "icon icon-paperclip";
      icon.setAttribute("aria-hidden", "true");
      const copy = document.createElement("span");
      copy.className = "tg-file-copy";
      const name = document.createElement("strong");
      name.textContent = mediaLabel(message.media_type) || "文件";
      const meta = document.createElement("small");
      meta.textContent = "附件";
      copy.append(name, meta);
      fallback.append(icon, copy);
      return fallback;
    }
    if (!accountVerified()) {
      return mediaThumbnailFallback(message);
    }
    if (media.preview && !media.spoiler && mediaPreviewURL(message, chat)) {
      const figure = document.createElement("figure");
      figure.hidden = false;
      figure.className = "tg-media-preview";
      const caption = document.createElement("figcaption");
      caption.textContent = media.file_name || media.type || "图片";
      const image = document.createElement("img");
      image.alt = media.type || "图片附件";
      image.loading = "lazy";
      image.decoding = "async";
      const previewURL = mediaPreviewURL(message, chat);
      image.addEventListener("load", () => completeMediaPreview(image), {once: true});
      image.addEventListener("error", () => {
        completeMediaPreview(image);
        image.remove();
        const failedPreview = mediaThumbnailFallback(message);
        if (failedPreview) {
          if (figure.isConnected) {
            figure.replaceWith(failedPreview);
          } else {
            figure.append(failedPreview);
            figure.classList.add("is-fallback");
          }
        } else {
          const fallback = document.createElement("span");
          fallback.className = "tg-media-preview-error";
          fallback.textContent = "图片预览暂时无法加载";
          if (figure.isConnected) {
            figure.replaceWith(fallback);
          } else {
            figure.append(fallback);
          }
        }
        caption.hidden = true;
      }, {once: true});
      figure.append(image);
      figure.append(caption);
      if (loadedMediaPreviewURLs.has(previewURL)) {
        image.src = loadedMediaPreviewURLs.get(previewURL);
        image.hidden = false;
        figure.classList.add("has-loaded-media");
        return figure;
      }
      image.dataset.mediaSrc = previewURL;
      return figure;
    }
    return mediaThumbnailFallback(message);
  };

  const mediaThumbnailFallback = (message) => {
    const media = message?.media;
    if (!media || media.kind === "web_page" ||
        (!media.kind && !media.type && !media.file_name && !media.mime_type)) {
      return null;
    }
    const card = document.createElement("div");
    card.className = "tg-file-card";
    const icon = document.createElement("span");
    icon.className = media.kind === "video" || media.kind === "video_message"
      ? "icon icon-play"
      : media.kind === "voice" || media.kind === "audio"
        ? "icon icon-mic"
        : media.kind === "sticker" || media.kind === "animation"
          ? "icon icon-image"
          : "icon icon-paperclip";
    icon.setAttribute("aria-hidden", "true");
    const copy = document.createElement("span");
    copy.className = "tg-file-copy";
    const name = document.createElement("strong");
    name.textContent = media.file_name || media.type || mediaLabel(message.media_type) || "文件";
    const meta = document.createElement("small");
    meta.textContent = [
      media.mime_type || "",
      formatFileSize(media.size),
      media.duration ? `${media.duration} 秒` : "",
    ].filter(Boolean).join(" · ") || "文件信息";
    copy.append(name, meta);
    card.append(icon, copy);
    return card;
  };

  const sameMessageGroup = (left, right) => {
    const leftDate = parseDate(left?.sent_at)?.getTime() || 0;
    const rightDate = parseDate(right?.sent_at)?.getTime() || 0;
    return Boolean(
      left &&
      right &&
      left.sender === right.sender &&
      left.outgoing === right.outgoing &&
      dateKey(left.sent_at) === dateKey(right.sent_at) &&
      Math.abs(rightDate - leftDate) < 5 * 60 * 1000,
    );
  };

  function createMessageRow(message, previous, next, chat) {
    const row = document.createElement("article");
    row.className = `tg-message-row${message.outgoing ? " is-outgoing" : ""}`;
    row.dataset.messageId = String(message.id);
    row.classList.toggle("is-selected", state.selectedMessageIDs.has(Number(message.id)));
    const consecutive = sameMessageGroup(previous, message);
    const nextConsecutive = sameMessageGroup(message, next);
    row.classList.toggle("is-consecutive", consecutive);
    row.classList.toggle("is-group-first", !consecutive);
    row.classList.toggle("is-group-last", !nextConsecutive);

    if (!message.outgoing && (chat.type === "chat" || chat.type === "channel")) {
      const avatar = document.createElement("span");
      const senderAvatarURL = Number(message.sender_id) > 0
        ? `/api/v1/accounts/${encodeURIComponent(accountID)}/chats/user/` +
          `${encodeURIComponent(message.sender_id)}/avatar`
        : "";
      applyAvatar(
        avatar,
        message.sender || chat.title,
        `tg-message-avatar${consecutive ? " is-placeholder" : ""}`,
        senderAvatarURL,
      );
      avatar.setAttribute("aria-hidden", "true");
      row.append(avatar);
    }

    const column = document.createElement("div");
    column.className = "tg-message-column";
    if (!message.outgoing && !consecutive && (chat.type === "chat" || chat.type === "channel")) {
      const author = document.createElement("span");
      author.className = "tg-message-author";
      author.textContent = message.sender || "未知用户";
      column.append(author);
    }

    const bubble = document.createElement("div");
    bubble.className = "tg-bubble";
    const text = document.createElement("p");
    text.className = "tg-message-text";
    const media = createMediaPreview(message, chat);
    text.textContent = message.text || (media ? "" : mediaLabel(message.media_type) || "空消息");
    text.hidden = !text.textContent;
    bubble.append(text);
    if (media) {
      bubble.append(media);
    } else if (message.media_type) {
      const label = document.createElement("span");
      label.className = "tg-message-media";
      label.textContent = mediaLabel(message.media_type);
      bubble.append(label);
    }

    const meta = document.createElement("div");
    meta.className = "tg-message-meta";
    const time = document.createElement("time");
    time.dateTime = message.sent_at || "";
    time.textContent = formatMessageTime(message.sent_at);
    meta.append(time);
    if (message.outgoing) {
      const check = document.createElement("span");
      check.className = "icon icon-check-check tg-message-check";
      check.setAttribute("aria-label", "已发送");
      meta.append(check);
    }
    bubble.append(meta);
    column.append(bubble);
    row.append(column);
    row.addEventListener("click", () => {
      if (state.selectionMode) {
        toggleMessageSelection(Number(message.id));
      }
    });
    return row;
  }

  const renderMessages = () => {
    if (!elements.messageList || !state.selectedChat) {
      return;
    }
    const nodes = [];
    let previous = null;
    let previousDateKey = "";
    state.messages.forEach((message, index) => {
      const currentDateKey = dateKey(message.sent_at);
      if (currentDateKey !== previousDateKey) {
        const divider = document.createElement("div");
        divider.className = "tg-date-divider";
        const label = document.createElement("span");
        label.textContent = formatDateDivider(message.sent_at);
        divider.dataset.dateLabel = label.textContent;
        divider.append(label);
        nodes.push(divider);
        previousDateKey = currentDateKey;
        previous = null;
      }
      nodes.push(createMessageRow(message, previous, state.messages[index + 1], state.selectedChat));
      previous = message;
    });
    if (nodes.length === 0) {
      const empty = document.createElement("p");
      empty.className = "tg-message-empty";
      empty.textContent = "这个聊天还没有可显示的消息。";
      nodes.push(empty);
    }
    elements.messageList.replaceChildren(...nodes);
    updateSelectionUI();
    scheduleStickyDate();
    window.requestAnimationFrame(observeMountedMediaPreviews);
  };

  const swapOlderMessages = (incoming) => {
    const previousHeight = elements.messageScroll?.scrollHeight || 0;
    const previousTop = elements.messageScroll?.scrollTop || 0;
    const merged = mergeMessageItems(state.messages, incoming);
    state.messages = merged;
    renderMessages();
    if (elements.messageScroll) {
      elements.messageScroll.scrollTop =
        elements.messageScroll.scrollHeight - previousHeight + previousTop;
    }
  };

  const updateStickyDate = () => {
    state.dateFrame = 0;
    if (!elements.stickyDate || !elements.stickyDateLabel || !elements.messageScroll || !elements.messageList) {
      return;
    }
    const visibleTop = elements.messageScroll.getBoundingClientRect().top +
      parseFloat(getComputedStyle(elements.messageScroll).paddingTop || "0");
    let activeDivider = null;
    elements.messageList.querySelectorAll(".tg-date-divider").forEach((divider) => {
      if (divider.getBoundingClientRect().top <= visibleTop + 1) {
        activeDivider = divider;
      }
    });
    elements.stickyDate.hidden = !activeDivider;
    elements.stickyDateLabel.textContent = activeDivider?.dataset.dateLabel || "";
  };

  function scheduleStickyDate() {
    if (state.dateFrame) {
      return;
    }
    state.dateFrame = window.requestAnimationFrame(updateStickyDate);
  }

  const findMessage = (id) => state.messages.find((message) => Number(message.id) === Number(id));

  const updateSelectionUI = () => {
    const count = state.selectedMessageIDs.size;
    elements.selectionBar?.toggleAttribute("hidden", !state.selectionMode);
    if (elements.selectionCount) {
      elements.selectionCount.textContent = String(count);
    }
    root.querySelectorAll("[data-selection-forward], [data-selection-delete]").forEach((button) => {
      button.disabled = count === 0;
    });
    root.querySelector("[data-selection-delete]")?.toggleAttribute("disabled", count === 0);
    root.querySelector("[data-toggle-selection]")?.setAttribute(
      "aria-pressed",
      String(state.selectionMode),
    );
    elements.messageList?.querySelectorAll("[data-message-id]").forEach((row) => {
      const selected = state.selectedMessageIDs.has(Number(row.dataset.messageId));
      row.querySelector(".tg-select-control")?.remove();
      if (state.selectionMode) {
        const control = document.createElement("span");
        control.className = "tg-select-control";
        control.setAttribute("aria-hidden", "true");
        const icon = document.createElement("span");
        icon.className = `icon ${selected ? "icon-circle-check" : "icon-check-check"}`;
        control.append(icon);
        row.prepend(control);
      }
      row.classList.toggle("is-selected", selected);
      row.classList.toggle("is-selectable", state.selectionMode);
      row.setAttribute("aria-selected", String(selected));
    });
  };

  const setSelectionMode = (active) => {
    state.selectionMode = active;
    if (!active) {
      state.selectedMessageIDs.clear();
    }
    updateSelectionUI();
  };

  const toggleMessageSelection = (messageID) => {
    if (!Number.isFinite(messageID)) {
      return;
    }
    if (state.selectedMessageIDs.has(messageID)) {
      state.selectedMessageIDs.delete(messageID);
    } else {
      state.selectedMessageIDs.add(messageID);
    }
    updateSelectionUI();
  };

  const hideContextMenu = () => {
    const activeMenu = !elements.contextMenu?.hidden
      ? elements.contextMenu
      : (!elements.appContextMenu?.hidden ? elements.appContextMenu : null);
    const focusedInside = activeMenu?.contains(document.activeElement);
    elements.contextMenu?.setAttribute("hidden", "");
    elements.appContextMenu?.setAttribute("hidden", "");
    state.contextMessage = null;
    if (focusedInside) {
      root.focus({preventScroll: true});
    }
  };

  const placeContextMenu = (menu, event) => {
    if (!menu) {
      return;
    }
    menu.hidden = false;
    const menuRect = menu.getBoundingClientRect();
    const left = Math.min(event.clientX, window.innerWidth - menuRect.width - 8);
    const top = Math.min(event.clientY, window.innerHeight - menuRect.height - 8);
    menu.style.left = `${Math.max(8, left)}px`;
    menu.style.top = `${Math.max(8, top)}px`;
    window.requestAnimationFrame(() => {
      menu.querySelector("button:not([disabled])")?.focus({preventScroll: true});
    });
  };

  const openContextMenu = (event, message) => {
    if (!message) {
      state.actionMessageIDs = [];
      placeContextMenu(elements.appContextMenu, event);
      return;
    }
    state.contextMessage = message;
    const canDelete = accountAvailable() && hasPermission("chat:operate");
    const deleteAction = elements.contextMenu?.querySelector("[data-context-action='delete']");
    deleteAction?.toggleAttribute("disabled", !canDelete);
    deleteAction?.setAttribute(
      "title",
      canDelete
        ? (message.service
          ? "Telegram 通常会拒绝删除这类服务消息"
          : "")
        : "账号离线或当前用户没有删除消息权限",
    );
    placeContextMenu(elements.contextMenu, event);
  };

  const copyMessageText = async (message) => {
    const text = message?.text || "";
    if (!text) {
      return;
    }
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      const area = document.createElement("textarea");
      area.value = text;
      area.setAttribute("readonly", "");
      area.style.position = "fixed";
      area.style.opacity = "0";
      root.append(area);
      area.select();
      document.execCommand("copy");
      area.remove();
    }
    showToast("消息文本已复制");
  };

  const openForwardDialog = (messageIDs) => {
    if (!accountAvailable()) {
      showToast("账号已掉线，请重新登录后再转发");
      showReloginAction();
      return;
    }
    if (!hasPermission("chat:operate")) {
      showToast("当前账号没有转发消息权限");
      return;
    }
    if (!state.selectedChat || !elements.forwardDialog || !elements.forwardTarget) {
      return;
    }
    const availableIDs = new Set(state.messages.map((message) => Number(message.id)));
    const ids = [...new Set(messageIDs.map(Number).filter((id) => id > 0 && availableIDs.has(id)))];
    if (ids.length === 0) {
      return;
    }
    state.actionMessageIDs = ids;
    state.forwardChats.clear();
    state.forwardSearchRequest += 1;
    window.clearTimeout(state.forwardSearchTimer);
    if (elements.forwardSearch) {
      elements.forwardSearch.value = "";
    }
    const currentID = `${state.selectedChat.type}:${state.selectedChat.peer_id}`;
    state.chats.forEach((chat) => {
      const value = `${chat.type}:${chat.peer_id}`;
      if (value === currentID) {
        return;
      }
      state.forwardChats.set(value, chat);
    });
    renderForwardTargets();
    if (state.forwardChats.size === 0) {
      showToast("没有可用的转发目标");
      return;
    }
    if (elements.forwardCount) {
      elements.forwardCount.textContent = String(ids.length);
    }
    showNotice(elements.forwardError, "");
    elements.forwardDialog.showModal();
  };

  const renderForwardTargets = () => {
    if (!elements.forwardTarget) {
      return;
    }
    const query = normalizeSearchQuery(elements.forwardSearch?.value || "");
    const targets = [...state.forwardChats.entries()].filter(([, chat]) => {
      if (!query) {
        return true;
      }
      return [chat.title, chat.username, `@${chat.username || ""}`]
        .filter(Boolean)
        .join(" ")
        .toLocaleLowerCase()
        .includes(query);
    });
    elements.forwardTarget.replaceChildren(
      ...targets.map(([value, chat]) => {
        const option = document.createElement("option");
        option.value = value;
        option.textContent = chat.username
          ? `${chat.title || chat.username} · @${chat.username}`
          : (chat.title || value);
        return option;
      }),
    );
    elements.forwardTarget.disabled = targets.length === 0;
    if (targets.length === 0) {
      showNotice(elements.forwardError, query
        ? "没有匹配的转发目标，请尝试完整用户名或姓名。"
        : "没有可用的转发目标。");
    } else {
      showNotice(elements.forwardError, "");
    }
  };

  const searchForwardTargets = async () => {
    const query = String(elements.forwardSearch?.value || "").trim();
    const requestID = ++state.forwardSearchRequest;
    if (!query || !state.selectedChat) {
      renderForwardTargets();
      return;
    }
    if (!accountAvailable()) {
      showNotice(elements.forwardError, "账号已掉线，请重新登录后再搜索联系人");
      showReloginAction();
      return;
    }
    try {
      const params = new URLSearchParams({q: query, limit: "30"});
      const payload = await requestJSON(
        `/api/v1/accounts/${encodeURIComponent(accountID)}/search?${params}`,
      );
      if (requestID !== state.forwardSearchRequest) {
        return;
      }
      const currentID = `${state.selectedChat.type}:${state.selectedChat.peer_id}`;
      const resultChats = Array.isArray(payload?.items) ? payload.items : [];
      resultChats.forEach((chat) => {
        const value = `${chat.type}:${chat.peer_id}`;
        if (value !== currentID && chat.type && Number(chat.peer_id) > 0) {
          state.forwardChats.set(value, chat);
        }
      });
      renderForwardTargets();
    } catch (error) {
      if (requestID === state.forwardSearchRequest) {
        if (isUnavailableAccountError(error)) {
          markAccountUnavailable(error.message);
          return;
        }
        renderForwardTargets();
        showNotice(elements.forwardError, `联系人搜索失败：${error.message}`);
      }
    }
  };

  elements.forwardSearch?.addEventListener("input", () => {
    renderForwardTargets();
    window.clearTimeout(state.forwardSearchTimer);
    state.forwardSearchTimer = window.setTimeout(searchForwardTargets, 320);
  });

  const openDeleteDialog = (messageIDs) => {
    if (!accountAvailable()) {
      showToast("账号已掉线，请重新登录后再删除消息");
      showReloginAction();
      return;
    }
    if (!hasPermission("chat:operate")) {
      showToast("当前账号没有删除消息权限");
      return;
    }
    if (!elements.deleteDialog) {
      return;
    }
    const requested = new Set(messageIDs.map(Number).filter((id) => id > 0));
    const ids = state.messages
      .filter((message) => requested.has(Number(message.id)))
      .map((message) => Number(message.id));
    if (ids.length === 0) {
      showToast("没有可删除的消息");
      return;
    }
    const serviceOnly = state.messages
      .filter((message) => requested.has(Number(message.id)))
      .every((message) => message.service);
    state.actionMessageIDs = ids;
    if (elements.deleteCount) {
      elements.deleteCount.textContent = String(ids.length);
    }
    const safeScope = elements.deleteForm?.querySelector('input[name="scope"][value="me"]');
    if (safeScope) {
      safeScope.checked = true;
    }
    const allScope = elements.deleteForm?.querySelector('input[name="scope"][value="all"]');
    const isChannel = state.selectedChat?.type === "channel";
    if (isChannel) {
      state.actionMessageIDs = [];
      showToast("Telegram 不支持仅删除频道消息的当前账号副本");
      return;
    }
    if (allScope) {
      allScope.disabled = false;
      allScope.closest("label")?.classList.remove("is-disabled");
    }
    showNotice(elements.deleteError, "");
    if (serviceOnly) {
      showNotice(
        elements.deleteError,
        "这类 Login Code 等服务消息受 Telegram 限制，通常会拒绝删除；提交后将以 Telegram 的返回结果为准。",
      );
    }
    elements.deleteDialog.showModal();
  };

  const openMessageProfile = (message) => {
    if (!accountVerified()) {
      updateProfile(state.selectedChat);
      setProfileOpen(true);
      return;
    }
    if (message.outgoing || state.selectedChat?.type === "user") {
      if (message.outgoing) {
        loadProfile({kind: "current"});
      } else {
        loadProfile({kind: "chat", chat: state.selectedChat});
      }
      return;
    }
    if (Number(message.sender_id) > 0) {
      loadProfile({
        kind: "chat",
        chat: {
          type: "user",
          peer_id: Number(message.sender_id),
          title: message.sender,
          unread_count: 0,
        },
      });
      return;
    }
    loadProfile({kind: "chat", chat: state.selectedChat});
  };

  const scrollToBottom = () => {
    window.requestAnimationFrame(() => {
      if (elements.messageScroll) {
        elements.messageScroll.scrollTop = elements.messageScroll.scrollHeight;
      }
    });
  };

  const requestMessagePivot = (messageID) => {
    if (!Number.isSafeInteger(messageID) || messageID <= 0) {
      return;
    }
    state.pendingMessageTarget = messageID;
    state.messagePivotAttempts = 0;
    loadMessages("pivot", false, {
      pivotMessageID: messageID,
      restore: false,
    }).catch((error) => {
      if (state.pendingMessageTarget === messageID) {
        abortMessagePivot(`消息定位失败：${error.message}`);
      }
    });
  };

  const abortMessagePivot = (message) => {
    state.pendingMessageTarget = 0;
    state.messagePivotAttempts = 0;
    if (message) {
      showToast(message);
    }
  };

  const highlightPendingMessage = () => {
    const messageID = state.pendingMessageTarget;
    if (!messageID || !elements.messageList || !elements.messageScroll) {
      return false;
    }
    const target = elements.messageList.querySelector(
      `[data-message-id="${CSS.escape(String(messageID))}"]`,
    );
    if (!target) {
      return false;
    }
    state.pendingMessageTarget = 0;
    state.messagePivotAttempts = 0;
    root.querySelectorAll(".tg-message-row.is-located").forEach((row) => {
      row.classList.remove("is-located");
    });
    target.classList.add("is-located");
    target.scrollIntoView({block: "center", behavior: "auto"});
    target.tabIndex = -1;
    target.focus({preventScroll: true});
    showToast(`已定位消息 #${messageID}`);
    return true;
  };

  const continueMessagePivot = () => {
    if (highlightPendingMessage()) {
      return;
    }
    const remaining = state.pendingMessageTarget;
    if (!remaining) {
      return;
    }
    if (state.nextBeforeID <= 0) {
      abortMessagePivot(`未在当前会话中找到消息 #${remaining}`);
      return;
    }
    if (state.messagePivotAttempts >= 40) {
      abortMessagePivot("目标消息超出可追溯范围，请缩小检索时间范围");
      return;
    }
    state.messagePivotAttempts += 1;
    loadMessages("older").catch((error) => {
      if (state.pendingMessageTarget === remaining) {
        abortMessagePivot(`消息定位失败：${error.message}`);
      }
    });
  };

  async function loadMessages(mode = "latest", notify = false, options = {}) {
    const chat = state.selectedChat;
    if (!chat) {
      return;
    }
    if (!accountAvailable()) {
      elements.messagesLoading?.setAttribute("hidden", "");
      showNotice(elements.messagesError, "账号已掉线，请重新登录后再读取消息");
      showReloginAction();
      return;
    }
    if (!accountVerified()) {
      elements.messagesLoading?.setAttribute("hidden", "");
      showNotice(elements.messagesError, "正在确认真实授权状态，暂不发起 Telegram 请求。");
      return;
    }
    const requestID = ++state.messagesRequest;
    const chatKey = messageCacheKey(chat);
    const latestPage = mode === "latest";
    const replacePage = mode === "initial";
    const requestedTop = Number(options.restoreScrollTop);
    const previousHeight = elements.messageScroll?.scrollHeight || 0;
    const previousTop = options.restore && Number.isFinite(requestedTop)
      ? requestedTop
      : elements.messageScroll?.scrollTop || 0;
    const previousViewport = captureMessageViewport();
    const previousMessages = state.messages;
    elements.messagesLoading?.toggleAttribute("hidden", !replacePage);
    elements.loadOlder?.setAttribute("disabled", "");
    showNotice(elements.messagesError, "");
    if (replacePage) {
      elements.messageList?.replaceChildren();
      elements.stickyDate?.setAttribute("hidden", "");
    }

    try {
      const incremental = latestPage && !options.pivotMessageID &&
        state.nextSinceID > 0;
      const params = new URLSearchParams({limit: "50"});
      let payload;
      let added = [];
      let latestWindow = null;
      if (incremental) {
        const result = await loadIncrementalPages(chat, state.nextSinceID);
        added = result.added;
        latestWindow = result.latestWindow;
        state.nextSinceID = result.nextSinceID;
        payload = {items: added, latest_items: latestWindow};
      } else {
        if (options.pivotMessageID) {
          params.set("before_id", String(options.pivotMessageID + 1));
        } else if (!latestPage && state.nextBeforeID > 0) {
          params.set("before_id", String(state.nextBeforeID));
        }
        payload = await requestMessagePage(chat, params);
        added = Array.isArray(payload?.items) ? payload.items.slice().reverse() : [];
        if (latestPage && state.nextSinceID === 0) {
          state.nextSinceID = newestID(added) || state.nextSinceID;
        }
      }
      if (requestID !== state.messagesRequest || messageCacheKey() !== chatKey) {
        return;
      }
      const items = added;
      const previousByID = new Map(previousMessages.map((message) => [Number(message.id), message]));
      const newItems = items.filter((message) => !previousByID.has(Number(message.id)));
      const changed = newItems.length > 0 || items.some((message) => {
        const previous = previousByID.get(Number(message.id));
        return previous && (
          previous.text !== message.text ||
          previous.media_type !== message.media_type ||
          mediaChanged(previous, message) ||
          previous.outgoing !== message.outgoing ||
          previous.sent_at !== message.sent_at
        );
      });
      const nextMessages = options.pivotMessageID
        ? mergeMessageItems([], items)
        : incremental
          ? mergeIncrementalMessageItems(previousMessages, items, latestWindow)
          : latestPage
          ? mergeLatestMessageItems(previousMessages, items)
          : mergeMessageItems(previousMessages, items);
      if (replacePage) {
        const latestRequestedID = items.length > 0
          ? Math.min(...items.map((message) => Number(message.id)))
          : Infinity;
        state.messages = nextMessages.filter(
          (message) => Number(message.id) >= latestRequestedID -
            maxCachedMessagesPerChat,
        );
      } else {
        state.messages = nextMessages;
      }
      const messagesChanged = JSON.stringify(state.messages) !== JSON.stringify(previousMessages);
      if (incremental) {
        state.nextSinceID = Number(payload?.next_since_id) || newestID(state.messages);
      } else if (!latestPage || state.nextBeforeID === 0 || items.length > 0) {
        state.nextBeforeID = Number(payload?.next_before_id) || 0;
      }
      if (changed || messagesChanged) {
        renderMessages();
      }
      elements.loadOlder?.toggleAttribute("hidden", state.nextBeforeID <= 0);
      const restoringAnchor = options.restore && Number(options.anchorMessageID) > 0;
      if (restoringAnchor) {
        restoreMessageViewport({
          anchorMessageID: options.anchorMessageID,
          anchorOffset: options.anchorOffset,
          scrollTop: previousTop,
        });
      } else if (replacePage && previousMessages.length === 0) {
        scrollToBottom();
      } else if (latestPage && previousMessages.length === 0) {
        scrollToBottom();
      } else if (!latestPage && elements.messageScroll) {
        elements.messageScroll.scrollTop = elements.messageScroll.scrollHeight - previousHeight + previousTop;
      } else if (elements.messageScroll &&
          (changed || messagesChanged || options.restore)) {
        elements.messageScroll.scrollTop = previousTop;
      }
      if (replacePage && latestPage && previousMessages.length > 0) {
        state.nextSinceID = newestID(state.messages) || state.nextSinceID;
      }
      cacheCurrentMessages(previousViewport);
      scheduleStickyDate();
      if (state.pendingMessageTarget) {
        window.requestAnimationFrame(() => {
          continueMessagePivot();
        });
      } else if (notify && !changed && !messagesChanged) {
        showToast("当前会话没有新消息");
      }
    } catch (error) {
      if (requestID === state.messagesRequest) {
        if (isUnavailableAccountError(error)) {
          markAccountUnavailable(error.message);
          abortMessagePivot();
          return;
        }
        abortMessagePivot(`消息定位失败：${error.message}`);
        showNotice(elements.messagesError, error.message);
        showToast(error.message);
      }
    } finally {
      if (requestID === state.messagesRequest) {
        elements.messagesLoading?.setAttribute("hidden", "");
        if (state.nextBeforeID > 0) {
          elements.loadOlder?.removeAttribute("disabled");
        }
      }
    }
  }

  const restoreServerConversation = async (chat) => {
    if (!chat) {
      return false;
    }
    const chatKey = messageCacheKey(chat);
    if (cachedMessagesFresh(state.messageCache.get(chatKey))) {
      return false;
    }
    try {
      const payload = await requestJSON(
        `/api/v1/accounts/${encodeURIComponent(accountID)}/chats/` +
          `${encodeURIComponent(chat.type)}/${encodeURIComponent(chat.peer_id)}/messages/cache`,
      );
      if (!payload || !Array.isArray(payload.items)) {
        return false;
      }
      const allMessages = mergeMessageItems([],
        payload.items.slice().reverse(),
      );
      const messages = anchoredMessageWindow(
        allMessages,
        maxCachedMessagesPerChat,
      );
      cacheConversation(chat, {
        messages,
        nextBeforeID: cachedWindowNextBeforeID(
          allMessages,
          messages,
          payload.next_before_id,
        ),
        scrollTop: Number.MAX_SAFE_INTEGER,
        nextSinceID: newestID(allMessages),
      });
      return true;
    } catch (error) {
      if (error.code !== "chat_cache_not_found" && error.code !== "chat_not_found" &&
          !isUnavailableAccountError(error)) {
        showToast(`会话缓存读取失败：${error.message}`);
      }
      return false;
    }
  };

  const openChat = async (chat) => {
    if (!chat) {
      return;
    }
    const chatID = chat.id || `${chat.type}:${chat.peer_id}`;
    const navigationID = ++state.chatNavigationRequest;
    const chatKey = messageCacheKey(chat);
    state.selectedChatID = chatID;
    const cached = cachedMessagesFresh(state.messageCache.get(chatKey));
    if (cached) {
      selectChat(chat, {deferMessages: true});
      loadMessages("latest", false, {
        restore: true,
        restoreScrollTop: cached.scrollTop,
        anchorMessageID: cached.anchorMessageID,
        anchorOffset: cached.anchorOffset,
      });
      return;
    }
    selectChat(chat, {deferMessages: true});
    const restored = await restoreServerConversation(chat);
    if (navigationID !== state.chatNavigationRequest ||
        state.selectedChatID !== chatID) {
      return;
    }
    if (restored) {
      selectChat(chat, {deferMessages: true});
    }
    if (accountAvailable() && accountVerified()) {
      loadMessages(restored ? "latest" : "initial", false, {
        restore: restored,
        restoreScrollTop: restored
          ? state.messageCache.get(chatKey)?.scrollTop
          : undefined,
        anchorMessageID: restored
          ? state.messageCache.get(chatKey)?.anchorMessageID
          : 0,
        anchorOffset: restored
          ? state.messageCache.get(chatKey)?.anchorOffset
          : 0,
      });
    } else if (!restored) {
      showNotice(elements.messagesError, "正在确认真实授权状态，暂不发起 Telegram 请求。");
    }
  };

  const parseChatTarget = (targetChat, targetMessage) => {
    const normalizedTarget = String(targetChat || "");
    const targetParts = normalizedTarget.split(":");
    const targetType = targetParts.length === 2 ? targetParts[0] : "";
    const rawPeerID = targetParts.length === 2 ? targetParts[1] : "";
    const targetPeerID = Number(rawPeerID);
    const messageID = Number(String(targetMessage || ""));
    return {
      targetChat: normalizedTarget,
      type: targetType,
      peerID: targetPeerID,
      messageID,
      valid: ["user", "chat", "channel"].includes(targetType) &&
        /^[1-9][0-9]*$/.test(rawPeerID) &&
        Number.isSafeInteger(targetPeerID) &&
        targetPeerID > 0,
    };
  };

  const requestedChatFromURL = () => {
    const params = new URLSearchParams(window.location.search);
    return parseChatTarget(
      params.get("chat") || "",
      params.get("message") || "",
    );
  };

  const openTargetChatFromURL = async () => {
    const target = requestedChatFromURL();
    if (!target.targetChat) {
      return false;
    }
    if (!target.valid) {
      showToast("消息定位参数无效，已显示最近会话");
      return false;
    }
    const chat = state.chats.find((item) =>
      item.type === target.type && Number(item.peer_id) === target.peerID
    ) || {
      id: `${target.type}:${target.peerID}`,
      type: target.type,
      peer_id: target.peerID,
      title: "定位到的会话",
      username: "",
      preview: "",
      last_message_at: "",
      unread_count: 0,
      pinned: false,
      has_avatar: false,
    };
    state.pendingMessageTarget = Number.isSafeInteger(target.messageID) &&
      target.messageID > 0
      ? target.messageID
      : 0;
    state.messagePivotAttempts = 0;
    const targetAlreadyLoaded = Boolean(
      state.selectedChat &&
      state.selectedChatID === (chat.id || `${chat.type}:${chat.peer_id}`) &&
      cachedMessagesFresh(state.messageCache.get(messageCacheKey(chat))),
    );
    if (targetAlreadyLoaded) {
      selectChat(chat, {deferMessages: true, keepProfileOpen: true});
    } else {
      await openChat(chat);
    }
    if (state.pendingMessageTarget && !highlightPendingMessage()) {
      requestMessagePivot(state.pendingMessageTarget);
    }
    return true;
  };

  const loadChats = async (notify = false, options = {}) => {
    if (state.chatsLoading) {
      return false;
    }
    if (!accountAvailable() && state.account?.status !== "online") {
      const unavailable = state.account?.status === "error" && !state.account.refresh_deferred;
      if (unavailable) {
        markAccountUnavailable(
          state.account.status_reason || "该账号当前不可用，请重新登录后再查看会话",
        );
        return false;
      }
    }
    if (!accountVerified()) {
      return false;
    }
    if (!accountAvailable()) {
      return false;
    }
    const requestID = ++state.chatsRequest;
    state.chatsLoading = true;
    elements.chatsLoading?.removeAttribute("hidden");
    elements.chatsEmpty?.setAttribute("hidden", "");
    elements.refreshChats?.setAttribute("disabled", "");
    showNotice(elements.chatsError, "");
    try {
      const payload = await requestJSON(`/api/v1/accounts/${encodeURIComponent(accountID)}/chats?limit=100`);
      if (requestID !== state.chatsRequest) {
        return false;
      }
      hideReloginAction();
      const incomingChats = Array.isArray(payload?.items) ? payload.items : [];
      const cachedByID = new Map(state.chats.map((chat) => [chat.id, chat]));
      state.chats = incomingChats.map((chat) => {
        const cached = cachedByID.get(chat.id);
        return cached ? {...cached, ...chat, has_avatar: chat.has_avatar || cached.has_avatar} : chat;
      });
      updateFolderCounts();
      renderChats();
      const requestedChat = requestedChatFromURL();
      if (!state.selectedChat && !requestedChat.targetChat && state.chats.length > 0) {
        openChat(state.chats[0]);
      } else if (state.selectedChat) {
        state.selectedChat = state.chats.find((chat) => chat.id === state.selectedChat.id) ||
          state.selectedChat;
        if (options.skipMessageRefresh) {
          selectChat(state.selectedChat, {deferMessages: true});
        } else {
          openChat(state.selectedChat);
        }
      }
      if (state.query) {
        runSearch();
      }
      if (notify) {
        showToast("会话已刷新");
      }
      return true;
    } catch (error) {
      if (requestID !== state.chatsRequest) {
        return false;
      }
      updateFolderCounts();
      if (isUnavailableAccountError(error)) {
        markAccountUnavailable(error.message);
        return false;
      }
      if (state.chats.length > 0) {
        renderChats();
        if (state.account?.refresh_deferred) {
          showToast("Telegram 暂时不可达，已保留缓存会话并在后台重试");
          return false;
        }
      }
      state.chats = [];
      state.filteredChats = [];
      renderChats();
      elements.chatList?.setAttribute("hidden", "");
      elements.chatsEmpty?.setAttribute("hidden", "");
      showNotice(elements.chatsError, error.message);
      showToast(error.message);
      return false;
    } finally {
      if (requestID === state.chatsRequest) {
        state.chatsLoading = false;
      }
      elements.chatsLoading?.setAttribute("hidden", "");
      if (accountAvailable()) {
        elements.refreshChats?.removeAttribute("disabled");
      } else {
        elements.refreshChats?.setAttribute("disabled", "");
      }
    }
  };

  const refreshOnFocus = () => {
    if (document.visibilityState === "hidden" || !state.selectedChat ||
        !accountVerified()) {
      return;
    }
    const now = Date.now();
    if (now - state.lastFocusRefreshAt < 30000) {
      return;
    }
    state.lastFocusRefreshAt = now;
    window.clearTimeout(state.focusRefreshTimer);
    state.focusRefreshTimer = window.setTimeout(() => {
      if (document.visibilityState !== "hidden" && state.selectedChat && accountVerified()) {
        loadChats(false, {skipMessageRefresh: true})
          .then((refreshed) => (refreshed ? loadMessages("latest", false) : null))
          .catch((error) => {
            showToast(`增量刷新失败：${error.message}`, 6000);
          });
      }
    }, 250);
  };

  const loadAccount = async (verify = false) => {
    try {
      const accountURL = `/api/v1/accounts/${encodeURIComponent(accountID)}`;
      let account = await requestJSON(accountURL);
      state.account = account;
      const verifiedAt = account.last_verified_at
        ? new Date(account.last_verified_at).getTime()
        : Number.NaN;
      const needsVerification = verify || (
        ["online", "error"].includes(account.status) &&
        (!Number.isFinite(verifiedAt) || Date.now() - verifiedAt > 10 * 60 * 1000)
      );
      if (needsVerification) {
        try {
          const refreshed = await requestJSON(
            `/api/v1/accounts/${encodeURIComponent(accountID)}/refresh`,
            {method: "POST", body: JSON.stringify({})},
          );
          account = refreshed?.item || refreshed || account;
          const outcome = Array.isArray(refreshed?.outcomes) ? refreshed.outcomes[0] : null;
          if (outcome?.deferred) {
            account = {...account, refresh_deferred: true};
          }
        } catch (error) {
          account = {...account, refresh_deferred: true, refresh_error: error.message};
        }
        state.account = account;
      }
      const name = account.display_name || account.username || "Telegram 账号";
      const checkedAt = account.last_verified_at
        ? new Date(account.last_verified_at).getTime()
        : Number.NaN;
      const fresh = Number.isFinite(checkedAt) && Date.now() - checkedAt <= 10 * 60 * 1000;
      const online = account.status === "online" && fresh;
      const stale = !online && ["online", "error"].includes(account.status);
      const statusLabel = stale
        ? "状态待复核"
        : (account.refresh_deferred
          ? "后台校验暂不可达"
          : (statusLabels[account.status] || account.status));
      renderAccountSummary({...account, refresh_deferred: account.refresh_deferred});
      account = {...account, status: online ? "online" : (account.status || "error")};
      state.account = account;
      state.accountVerified = online;
      renderAccountSummary(account);
      if (!online) {
        elements.refreshChats?.setAttribute("disabled", "");
        elements.chatsLoading?.setAttribute("hidden", "");
        elements.chatList?.setAttribute("hidden", "");
        elements.chatsEmpty?.removeAttribute("hidden");
        if (elements.chatsEmptyTitle) {
          elements.chatsEmptyTitle.textContent = account.refresh_deferred
            ? "会话暂时无法读取"
            : stale
              ? "账号状态待复核"
              : "账号已掉线";
        }
        if (elements.chatsEmptyCopy) {
          elements.chatsEmptyCopy.textContent = account.refresh_deferred
            ? "Telegram 状态复核暂未完成；本地缓存仍可查看，正在尝试同步最新会话。"
            : stale
              ? "最近一次真实校验已过期且尚未复核，请先在账号列表刷新状态，再打开账号 Web。"
              : "请返回账号列表重新登录后再查看会话。";
        }
        showReloginAction();
        showNotice(
          elements.chatsError,
          account.refresh_deferred
            ? "账号状态复核暂未完成；可先查看已缓存会话，正在后台重试同步。"
            : stale
              ? "最新状态尚未确认，未发送任何聊天、头像或资料请求。"
              : "该账号的 Telegram 授权已失效，未发送任何聊天请求。",
        );
      } else {
        hideReloginAction();
        if (state.selectedChat) {
          selectChat(state.selectedChat, {keepProfileOpen: true});
        }
      }
      return online;
    } catch (error) {
      if (elements.accountName) {
        elements.accountName.textContent = isUnavailableAccountError(error)
          ? "账号当前不可用"
          : "账号读取失败";
      }
      if (elements.accountMeta) {
        elements.accountMeta.textContent = isUnavailableAccountError(error)
          ? "请回到账号列表重新校验或重新登录"
          : error.message;
      }
      elements.accountStatusDot?.classList.add("is-offline");
      elements.chatsLoading?.setAttribute("hidden", "");
      elements.chatsEmpty?.removeAttribute("hidden");
      if (elements.chatsEmptyTitle) {
        elements.chatsEmptyTitle.textContent = isUnavailableAccountError(error)
          ? "账号当前不可用"
          : "账号读取失败";
      }
      if (elements.chatsEmptyCopy) {
        elements.chatsEmptyCopy.textContent = isUnavailableAccountError(error)
          ? error.message
          : "请检查服务状态后刷新页面。";
      }
      showNotice(
        elements.chatsError,
        isUnavailableAccountError(error)
          ? "该账号当前不可用，未发送任何聊天或头像请求。"
          : error.message,
      );
      return false;
    }
  };

  const markAccountUnavailable = (reason) => {
    const message = String(reason || "该账号当前不可用，请重新登录后再查看会话");
    if (!elements.profileForm?.hidden && !profileDirty?.confirmLeave()) {
      return;
    }
    profileDirty?.deactivate();
    state.account = {
      ...(state.account || {id: accountID}),
      status: "error",
      status_reason: message,
    };
    state.accountVerified = false;
    state.chats = [];
    state.filteredChats = [];
    state.messages = [];
    state.nextBeforeID = 0;
    state.selectedChat = null;
    state.searchResults = null;
    state.messagesRequest += 1;
    state.profileRequest += 1;
    state.searchRequest += 1;
    state.forwardSearchRequest += 1;
    window.clearTimeout(state.searchTimer);
    window.clearTimeout(state.forwardSearchTimer);
    elements.chatList?.setAttribute("hidden", "");
    elements.chatsEmpty?.removeAttribute("hidden");
    elements.chatsLoading?.setAttribute("hidden", "");
    elements.chatList?.replaceChildren();
    if (elements.chatsEmptyTitle) {
      elements.chatsEmptyTitle.textContent = "账号已掉线";
    }
    if (elements.chatsEmptyCopy) {
      elements.chatsEmptyCopy.textContent = "请重新登录该账号后再查看会话。";
    }
    elements.refreshChats?.setAttribute("disabled", "");
    elements.accountStatusDot?.classList.add("is-offline");
    if (elements.accountMeta) {
      elements.accountMeta.textContent = "Telegram 授权已失效";
    }
    elements.conversation?.setAttribute("hidden", "");
    elements.threadEmpty?.removeAttribute("hidden");
    elements.profilePanel?.setAttribute("hidden", "");
    elements.selectionBar?.setAttribute("hidden", "");
    elements.messageList?.replaceChildren();
    elements.messagesLoading?.setAttribute("hidden", "");
    if (elements.forwardDialog?.open) {
      elements.forwardDialog.close();
    }
    if (elements.deleteDialog?.open) {
      elements.deleteDialog.close();
    }
    root.dataset.mobileView = "list";
    showReloginAction();
    showNotice(elements.chatsError, `该账号当前不可用：${message}`);
  };

  const setProfileOpen = (open) => {
    if (!elements.profilePanel) {
      return;
    }
    if (open && !elements.profilePanel.hidden) {
      return;
    }
    if (!open && !elements.profileForm?.hidden && !profileDirty?.confirmLeave()) {
      return;
    }
    if (!open) {
      state.profileRequest += 1;
      profileDirty?.deactivate();
      const previousTrigger = state.profileTrigger;
      elements.profilePanel.hidden = true;
      root.querySelectorAll("[data-toggle-profile], [data-account-menu], [data-account-profile]").forEach((button) => {
        button.setAttribute("aria-expanded", "false");
      });
      if (previousTrigger?.isConnected) {
        previousTrigger.focus({preventScroll: true});
      } else {
        root.querySelector("[data-toggle-profile]")?.focus({preventScroll: true});
      }
      state.profileTrigger = null;
      return;
    }
    const trigger = document.activeElement?.closest?.(
        "[data-toggle-profile], [data-account-menu], [data-account-profile]",
      );
    if (trigger) {
      state.profileTrigger = trigger;
    }
    elements.profilePanel.hidden = false;
    root.querySelectorAll("[data-toggle-profile], [data-account-menu], [data-account-profile]").forEach((button) => {
      button.setAttribute("aria-expanded", "true");
    });
    elements.profilePanel.querySelector("[data-close-profile]")?.focus();
  };

  root.querySelector("[data-back-to-list]")?.addEventListener("click", () => {
    root.dataset.mobileView = "list";
  });
  showReturnFilter();
  root.querySelector("[data-open-list]")?.addEventListener("click", () => {
    root.dataset.mobileView = "list";
  });
  root.querySelectorAll("[data-toggle-profile]").forEach((button) => {
    button.addEventListener("click", () => {
      const shouldOpen = elements.profilePanel?.hidden ?? true;
      if (!shouldOpen) {
        setProfileOpen(false);
        return;
      }
      if (state.selectedChat) {
        updateProfile(state.selectedChat);
        setProfileOpen(true);
        if (accountVerified()) {
          loadProfile({kind: "chat", chat: state.selectedChat});
        }
      } else {
        setProfileOpen(true);
      }
    });
  });
  root.querySelector("[data-account-menu]")?.addEventListener("click", () => {
    if (!elements.profilePanel?.hidden &&
        profileTargetKey(state.profileTarget) !== `current:${accountID}` &&
        !elements.profileForm?.hidden &&
        profileDirty?.hasDirty() &&
        !profileDirty?.confirmLeave()) {
      return;
    }
    if (accountVerified()) {
      loadProfile({kind: "current"});
    } else {
      showToast("当前仅展示本地缓存；重新授权后可查看账号资料");
    }
  });
  elements.accountProfile?.addEventListener("click", () => {
    if (!elements.profilePanel?.hidden &&
        profileTargetKey(state.profileTarget) !== `current:${accountID}` &&
        !elements.profileForm?.hidden &&
        profileDirty?.hasDirty() &&
        !profileDirty?.confirmLeave()) {
      return;
    }
    if (accountVerified()) {
      loadProfile({kind: "current"});
    } else {
      showToast("当前仅展示本地缓存；重新授权后可查看账号资料");
    }
  });
  root.querySelector("[data-close-profile]")?.addEventListener("click", () => setProfileOpen(false));
  elements.profileEdit?.addEventListener("click", openProfileEditor);
  elements.profileCancel?.addEventListener("click", () => {
    if (!profileDirty?.confirmLeave()) {
      return;
    }
    profileDirty?.deactivate();
    elements.profileForm?.setAttribute("hidden", "");
    elements.profileNote?.removeAttribute("hidden");
    showNotice(elements.profileError, "");
  });
  elements.profileForm?.addEventListener("submit", async (event) => {
    event.preventDefault();
    const submit = elements.profileForm.querySelector("button[type='submit']");
    const data = new FormData(elements.profileForm);
    submit?.setAttribute("disabled", "");
    showNotice(elements.profileError, "");
    try {
      const saved = await requestJSON(
        `/api/v1/accounts/${encodeURIComponent(accountID)}/profile`,
        {
          method: "PUT",
          headers: {"Content-Type": "application/json"},
          body: JSON.stringify({
            first_name: String(data.get("first_name") || "").trim(),
            last_name: String(data.get("last_name") || "").trim(),
            username: String(data.get("username") || "").trim(),
            bio: String(data.get("bio") || "").trim(),
          }),
        },
      );
      if (saved?.account) {
        state.account = saved.account;
      }
      profileDirty?.markClean();
      profileDirty?.setActive(false);
      renderProfile(saved.profile, {kind: "current"});
      loadAccount();
      showToast("个人资料已更新");
    } catch (error) {
      showNotice(elements.profileError, error.message);
      profileDirty?.setActive(true);
    } finally {
      submit?.removeAttribute("disabled");
    }
  });

  root.querySelector("[data-toggle-selection]")?.addEventListener("click", () => {
    setSelectionMode(!state.selectionMode);
  });
  root.querySelector("[data-exit-selection]")?.addEventListener("click", () => {
    setSelectionMode(false);
  });
  root.querySelector("[data-selection-forward]")?.addEventListener("click", () => {
    openForwardDialog([...state.selectedMessageIDs]);
  });
  root.querySelector("[data-selection-delete]")?.addEventListener("click", () => {
    openDeleteDialog([...state.selectedMessageIDs]);
  });

  root.addEventListener("contextmenu", (event) => {
    event.preventDefault();
    const row = event.target.closest("[data-message-id]");
    const message = row ? findMessage(row.dataset.messageId) : null;
    hideContextMenu();
    openContextMenu(event, message);
  });

  [elements.contextMenu, elements.appContextMenu].forEach((menu) => {
    menu?.addEventListener("keydown", (event) => {
      const items = [...menu.querySelectorAll("button:not([disabled])")];
      if (items.length === 0) {
        return;
      }
      const currentIndex = Math.max(0, items.indexOf(document.activeElement));
      let nextIndex = currentIndex;
      if (event.key === "ArrowDown") {
        nextIndex = (currentIndex + 1) % items.length;
      } else if (event.key === "ArrowUp") {
        nextIndex = (currentIndex - 1 + items.length) % items.length;
      } else if (event.key === "Home") {
        nextIndex = 0;
      } else if (event.key === "End") {
        nextIndex = items.length - 1;
      } else if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        items[currentIndex].click();
        return;
      } else {
        return;
      }
      event.preventDefault();
      items[nextIndex].focus({preventScroll: true});
    });
  });

  elements.appContextMenu?.addEventListener("click", (event) => {
    const action = event.target.closest("[data-app-context-action]")?.dataset.appContextAction;
    if (!action) {
      return;
    }
    hideContextMenu();
    if (action === "refresh") {
      loadChats(true);
      return;
    }
    if (action === "select") {
      if (!state.selectedChat) {
        showToast("请先打开一个会话");
        return;
      }
      setSelectionMode(true);
      return;
    }
    if (action === "profile") {
      loadProfile({kind: "current"});
      return;
    }
    root.dataset.mobileView = "list";
  });

  elements.contextMenu?.addEventListener("click", (event) => {
    const action = event.target.closest("[data-context-action]")?.dataset.contextAction;
    const message = state.contextMessage;
    if (!action || !message) {
      return;
    }
    const messageIDs = state.selectionMode && state.selectedMessageIDs.size > 0
      ? [...state.selectedMessageIDs]
      : [Number(message.id)];
    hideContextMenu();
    switch (action) {
    case "copy":
      copyMessageText(message);
      break;
    case "profile":
      openMessageProfile(message);
      break;
    case "forward":
      openForwardDialog(messageIDs);
      break;
    case "select":
      setSelectionMode(true);
      toggleMessageSelection(Number(message.id));
      break;
    case "delete":
      openDeleteDialog(messageIDs);
      break;
    }
  });

  root.querySelectorAll("[data-close-dialog]").forEach((button) => {
    button.addEventListener("click", () => button.closest("dialog")?.close());
  });

  elements.forwardForm?.addEventListener("submit", async (event) => {
    event.preventDefault();
    const submit = elements.forwardForm.querySelector("button[type='submit']");
    const target = elements.forwardChats.get(elements.forwardTarget?.value || "");
    if (!target || !state.selectedChat) {
      showNotice(elements.forwardError, "请选择有效的转发目标。");
      return;
    }
    submit?.setAttribute("disabled", "");
    showNotice(elements.forwardError, "");
    try {
      await requestJSON(
        `/api/v1/accounts/${encodeURIComponent(accountID)}/chats/` +
          `${encodeURIComponent(state.selectedChat.type)}/` +
          `${encodeURIComponent(state.selectedChat.peer_id)}/messages/forward`,
        {
          method: "POST",
          headers: {"Content-Type": "application/json"},
          body: JSON.stringify({
            message_ids: state.actionMessageIDs,
            to_type: target.type,
            to_id: target.peer_id,
          }),
        },
      );
      elements.forwardDialog.close();
      setSelectionMode(false);
      showToast(`已转发 ${state.actionMessageIDs.length} 条消息`);
    } catch (error) {
      showNotice(elements.forwardError, error.message);
    } finally {
      submit?.removeAttribute("disabled");
    }
  });

  elements.deleteForm?.addEventListener("submit", async (event) => {
    event.preventDefault();
    const submit = elements.deleteForm.querySelector("button[type='submit']");
    if (!state.selectedChat) {
      return;
    }
    submit?.setAttribute("disabled", "");
    showNotice(elements.deleteError, "");
    const scope = String(new FormData(elements.deleteForm).get("scope") || "me");
    try {
      const result = await requestJSON(
        `/api/v1/accounts/${encodeURIComponent(accountID)}/chats/` +
          `${encodeURIComponent(state.selectedChat.type)}/` +
          `${encodeURIComponent(state.selectedChat.peer_id)}/messages/delete`,
        {
          method: "POST",
          headers: {"Content-Type": "application/json"},
          body: JSON.stringify({message_ids: state.actionMessageIDs, scope}),
        },
      );
      const deleted = new Set(state.actionMessageIDs);
      state.messages = state.messages.filter((message) => !deleted.has(Number(message.id)));
      elements.deleteDialog.close();
      setSelectionMode(false);
      renderMessages();
      cacheCurrentMessages();
      showToast(`已删除 ${deleted.size} 条消息`);
      if (result?.warning) {
        showToast(result.warning, 8000);
      }
    } catch (error) {
      if (isUnavailableAccountError(error)) {
        elements.deleteDialog?.close();
        markAccountUnavailable(error.message);
        return;
      }
      const message = error.code === "message_delete_forbidden"
        ? "Telegram 不允许删除该消息。Login Code 等服务消息不能删除；其他消息可能受保护或当前账号无权限。"
        : error.code === "message_delete_rejected"
          ? "Telegram 未接受这次删除，请确认消息仍存在且当前账号有删除权限"
          : error.code === "message_delete_failed"
            ? "Telegram 消息删除操作未完成，请稍后重试"
            : error.message;
      showNotice(elements.deleteError, message);
      showToast(message, 8000);
      elements.deleteError?.scrollIntoView({block: "nearest"});
      elements.deleteError?.focus?.();
    } finally {
      submit?.removeAttribute("disabled");
    }
  });

  document.addEventListener("click", (event) => {
    if (!event.target.closest("[data-context-menu], [data-app-context-menu]")) {
      hideContextMenu();
    }
  });

  root.querySelectorAll("[data-folder]").forEach((button) => {
    button.addEventListener("click", () => {
      state.activeFolder = button.dataset.folder || "all";
      root.querySelectorAll("[data-folder]").forEach((item) => {
        const active = item === button;
        item.classList.toggle("tg-rail-folder-active", active);
        item.setAttribute("aria-selected", String(active));
      });
      renderChats();
    });
  });

  elements.search?.addEventListener("input", () => {
    state.query = normalizeSearchQuery(elements.search.value);
    elements.clearSearch?.toggleAttribute("hidden", !elements.search.value);
    state.searchResults = null;
    state.searchFallback = false;
    renderChats();
    window.clearTimeout(state.searchTimer);
    if (state.query) {
      state.searchTimer = window.setTimeout(runSearch, 320);
    } else {
      state.searchRequest += 1;
    }
  });

  elements.clearSearch?.addEventListener("click", () => {
    if (!elements.search) {
      return;
    }
    elements.search.value = "";
    state.query = "";
    state.searchResults = null;
    state.searchFallback = false;
    state.searchRequest += 1;
    window.clearTimeout(state.searchTimer);
    elements.clearSearch.hidden = true;
    renderChats();
    elements.search.focus();
  });

  elements.refreshChats?.addEventListener("click", () => loadChats(true));
  document.addEventListener("visibilitychange", refreshOnFocus);
  window.addEventListener("focus", refreshOnFocus);
  elements.loadOlder?.addEventListener("click", () => loadMessages("older"));
  elements.messageScroll?.addEventListener("scroll", () => {
    hideContextMenu();
    scheduleStickyDate();
    cacheCurrentMessages();
  }, {passive: true});
  window.addEventListener("resize", () => {
    hideContextMenu();
    scheduleStickyDate();
  }, {passive: true});
  root.querySelector("[data-message-composer]")?.addEventListener("submit", (event) => {
    event.preventDefault();
    showToast("当前是只读视图，消息发送功能尚未启用");
  });

  document.addEventListener("keydown", (event) => {
    if (event.key !== "Escape") {
      return;
    }
    if (!elements.contextMenu?.hidden || !elements.appContextMenu?.hidden) {
      hideContextMenu();
      return;
    }
    if (state.selectionMode) {
      setSelectionMode(false);
      return;
    }
    if (elements.profilePanel && !elements.profilePanel.hidden) {
      setProfileOpen(false);
    }
  });

  loadPermissions()
    .catch((error) => {
      showToast(error.message);
    })
    .then(() => loadAccount(true))
    .then((verified) => {
      if (!verified) {
        return false;
      }
      return loadChats().then(() => true);
    })
    .then((loaded) => (
      loaded ? openTargetChatFromURL() : false
    ))
    .catch((error) => {
      showToast(error.message);
    });
})();
