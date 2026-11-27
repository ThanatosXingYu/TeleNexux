(() => {
  const shell = document.querySelector(".app-shell");
  if (!shell) {
    return;
  }

  const statusLabels = {
    online: "在线",
    pending: "待验证",
    paused: "已暂停",
    error: "已掉线",
  };
  const verificationTTL = 10 * 60 * 1000;
  const peerLabels = {
    user: "私聊",
    chat: "群组",
    channel: "频道",
  };
  const correlationTypeDetails = {
    crypto_address: {label: "链上地址", icon: "activity"},
    link: {label: "相同链接", icon: "paperclip"},
    content: {label: "相同文本", icon: "message-square-text"},
    domain: {label: "相同域名", icon: "activity"},
    sender: {label: "相同发送者", icon: "user-round"},
  };
  const correlationStatusLabels = {
    pending: "待核查",
    reviewed: "已核查",
    ignored: "忽略",
    recheck: "需复核",
  };
  const countryCodes = [
    "+886", "+852", "+853", "+971", "+966", "+972", "+351",
    "+358", "+353", "+420", "+421", "+385", "+386", "+381", "+380",
    "+61", "+62", "+63", "+64", "+65", "+66", "+60", "+49", "+44",
    "+43", "+41", "+39", "+34", "+33", "+32", "+31", "+30", "+27",
    "+20", "+1", "+7", "+86", "+81", "+82",
  ];

  const csrfToken = () => {
    const prefix = "telenexus_csrf=";
    return document.cookie
      .split(";")
      .map((part) => part.trim())
      .find((part) => part.startsWith(prefix))
      ?.slice(prefix.length);
  };

  const api = async (path, options = {}) => {
    const headers = new Headers(options.headers || {});
    headers.set("Accept", "application/json");
    if (options.body !== undefined) {
      headers.set("Content-Type", "application/json");
    }
    if (options.method && !["GET", "HEAD", "OPTIONS"].includes(options.method.toUpperCase())) {
      const token = csrfToken();
      if (token) {
        headers.set("X-CSRF-Token", decodeURIComponent(token));
      }
    }
    const response = await fetch(path, {...options, headers});
    const text = response.status === 204 ? "" : await response.text();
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
  };

  const showNotice = (element, message = "", isError = false) => {
    if (!element) {
      return;
    }
    element.textContent = message;
    element.hidden = !message;
    element.classList.toggle("form-notice-error", isError);
  };

  const showToast = (message) => {
    const toast = document.querySelector("[data-business-toast]");
    if (!toast) {
      return;
    }
    toast.textContent = message;
    toast.hidden = false;
    window.clearTimeout(Number(toast.dataset.timer) || 0);
    toast.dataset.timer = String(window.setTimeout(() => {
      toast.hidden = true;
    }, 2600));
  };

  const formatDate = (value) => {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) {
      return "—";
    }
    return new Intl.DateTimeFormat("zh-CN", {
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      hour12: false,
    }).format(date);
  };

  const formatDay = (value) => {
    const date = new Date(`${value}T00:00:00`);
    if (Number.isNaN(date.getTime())) {
      return value || "—";
    }
    return new Intl.DateTimeFormat("zh-CN", {
      month: "2-digit",
      day: "2-digit",
    }).format(date);
  };

  const formatPhone = (phone) => {
    const raw = String(phone || "").trim();
    const digits = raw.replace(/\D/g, "");
    if (!digits) {
      return "未设置";
    }
    if (/^\+\d+\s+\d+$/.test(raw)) {
      return raw;
    }
    const normalized = `+${digits}`;
    const countryCode = countryCodes.find((code) => normalized.startsWith(code)) || "";
    return countryCode && normalized.length > countryCode.length
      ? `${countryCode} ${normalized.slice(countryCode.length)}`
      : normalized;
  };

  const payloadItems = (payload) => {
    if (Array.isArray(payload)) {
      return payload;
    }
    return Array.isArray(payload?.items) ? payload.items : [];
  };

  const element = (tag, className = "", text = "") => {
    const node = document.createElement(tag);
    if (className) {
      node.className = className;
    }
    if (text) {
      node.textContent = text;
    }
    return node;
  };

  const appendCell = (row, content) => {
    const cell = document.createElement("td");
    if (content instanceof Node) {
      cell.append(content);
    } else {
      cell.textContent = String(content ?? "");
    }
    row.append(cell);
  };

  const setText = (selector, value, root = document) => {
    const target = root.querySelector(selector);
    if (target) {
      target.textContent = String(value);
    }
  };

  const renderOperationExplanation = (root, explanation) => {
    if (!root) {
      return;
    }
    const details = {
      happened: explanation?.happened || "",
      impact: explanation?.impact || "",
      trust: explanation?.trust || "",
      next: explanation?.next || "",
    };
    Object.entries(details).forEach(([key, value]) => {
      setText(`[data-explanation-${key}]`, value, root);
    });
    root.dataset.tone = explanation?.tone || "warning";
    root.toggleAttribute("hidden", !Object.values(details).some(Boolean));
  };

  const accountLabel = (account) => (
    account?.display_name || account?.username || formatPhone(account?.phone_number)
  );

  const accountMapFrom = (items) => new Map(
    (Array.isArray(items) ? items : []).map((account) => [Number(account.id), account]),
  );

  const accountDisplayStatus = (account) => {
    const status = String(account?.status || "pending");
    const verifiedAt = account?.last_verified_at
      ? new Date(account.last_verified_at).getTime()
      : Number.NaN;
    if (
      status === "online" &&
      (!Number.isFinite(verifiedAt) || Date.now() - verifiedAt > verificationTTL)
    ) {
      return {key: "stale", label: "状态待确认"};
    }
    return {key: status, label: statusLabels[status] || status || "未知"};
  };

  const loadAccounts = async () => {
    const payload = await api("/api/v1/accounts?limit=100");
    return Array.isArray(payload?.items) ? payload.items : [];
  };

  const fillSelect = (select, items, placeholder) => {
    if (!select) {
      return;
    }
    const options = [];
    if (placeholder) {
      options.push(new Option(placeholder, ""));
    }
    items.forEach((item) => options.push(new Option(item.label, item.value)));
    select.replaceChildren(...options);
    select.disabled = items.length === 0;
  };

  const createEmptyCopy = (message) => element("p", "business-empty-copy", message);
  const batchTimelineLink = (id) => {
    const link = element("a", "text-link", "批次时间线");
    link.href = `/monitor?batch=${encodeURIComponent(id)}`;
    return link;
  };

  const collectionStateLabel = (state) => ({
    normal: "采集正常",
    empty: "尚无采集",
    partial: "部分完成",
    failed: "采集失败",
    gap: "采集缺口",
  }[state] || "采集状态未知");

  const listenerErrorCopy = (value) => {
    const message = String(value || "").trim();
    if (!message) {
      return "—";
    }
    const normalized = message.toUpperCase();
    if ([
      "SESSION_REVOKED",
      "SESSION_EXPIRED",
      "SESSION_PASSWORD_NEEDED",
      "AUTH_KEY_UNREGISTERED",
      "AUTH_KEY_INVALID",
      "AUTH_KEY_NOT_FOUND",
      "AUTH_KEY_DUPLICATED",
      "AUTH_BYTES_INVALID",
      "USER_DEACTIVATED",
    ].some((marker) => normalized.includes(marker))) {
      return "授权已失效，实时监听未连接；轮询仍会补漏，请重新登录该账号。";
    }
    if (normalized.includes("FLOOD_WAIT") || normalized.includes("RATE LIMITED")) {
      return "Telegram 暂时限流，实时监听未连接；轮询会按周期重试，请稍后查看。";
    }
    if ([
      "TIMEOUT",
      "DEADLINE EXCEEDED",
      "CONNECTION",
      "NETWORK",
      "EOF",
      "UNREACHABLE",
      "DISCONNECTED",
    ].some((marker) => normalized.includes(marker))) {
      return "Telegram 连接暂时不可用；轮询仍会补漏，系统会自动重连。";
    }
    return "实时监听遇到异常；轮询仍会补漏，请稍后查看监控健康状态。";
  };

  const collectionErrorCopy = (value) => {
    const message = String(value || "").trim();
    if (!message) {
      return "";
    }
    const normalized = message.toUpperCase();
    if ([
      "SESSION_REVOKED",
      "SESSION_EXPIRED",
      "SESSION_PASSWORD_NEEDED",
      "AUTH_KEY_UNREGISTERED",
      "AUTH_KEY_INVALID",
      "AUTH_KEY_NOT_FOUND",
      "AUTH_KEY_DUPLICATED",
      "AUTH_BYTES_INVALID",
      "USER_DEACTIVATED",
    ].some((marker) => normalized.includes(marker))) {
      return "授权已失效，采集需重新登录后恢复。";
    }
    if (normalized.includes("FLOOD_WAIT") || normalized.includes("RATE LIMITED")) {
      return "Telegram 限流，采集将退避重试。";
    }
    if ([
      "TIMEOUT",
      "DEADLINE EXCEEDED",
      "CONNECTION",
      "NETWORK",
      "EOF",
      "UNREACHABLE",
      "DISCONNECTED",
    ].some((marker) => normalized.includes(marker))) {
      return "连接暂时不可用，采集将自动重试。";
    }
    if (normalized.includes("BACKLOG") || normalized.includes("CHECKPOINT")) {
      return "checkpoint 暂未推进，仍有历史消息待补采。";
    }
    if (normalized.includes("INDEX")) {
      return "采集已完成，但消息索引需要检查。";
    }
    return "采集失败，请查看批次时间线。";
  };

  const renderChart = (container, items, emptyMessage) => {
    if (!container) {
      return;
    }
    const values = Array.isArray(items) ? items : [];
    container.replaceChildren();
    if (values.length === 0) {
      container.append(createEmptyCopy(emptyMessage));
      return;
    }
    const maxCount = Math.max(1, ...values.map((item) => Number(item.count) || 0));
    const chart = element("div", "business-chart-bars");
    values.forEach((item) => {
      const column = element("div", "business-chart-column");
      column.title = `${formatDay(item.date)}：${Number(item.count) || 0} 条`;
      const track = element("div", "business-chart-track");
      const bar = element("span", "business-chart-bar");
      const count = Number(item.count) || 0;
      bar.style.height = `${Math.max(count > 0 ? 8 : 2, Math.round(count / maxCount * 100))}%`;
      track.append(bar);
      column.append(element("strong", "business-chart-value", String(count)), track);
      column.append(element("small", "", formatDay(item.date)));
      chart.append(column);
    });
    container.append(chart);
  };

  const renderReportComparison = (container, items, emptyMessage) => {
    if (!container) {
      return;
    }
    const values = Array.isArray(items) ? items : [];
    container.replaceChildren();
    if (values.length === 0) {
      container.append(createEmptyCopy(emptyMessage));
      return;
    }
    const maxCount = Math.max(
      1,
      ...values.flatMap((item) => [
        Number(item.count) || 0,
        Number(item.previous_count) || 0,
      ]),
    );
    const chart = element("div", "business-chart-bars report-comparison-chart");
    values.forEach((item) => {
      const currentCount = Number(item.count) || 0;
      const previousCount = Number(item.previous_count) || 0;
      const column = element(
        "div",
        `business-chart-column${item.collection_state && item.collection_state !== "normal" ? " is-incomplete" : ""}`,
      );
      column.title = `${formatDay(item.date)}：当前 ${currentCount} 条，上一周期 ${previousCount} 条${
        item.collection_state === "failed" ? "，采集失败"
          : item.collection_state === "gap" ? "，存在采集缺口"
            : item.collection_state === "partial" ? "，部分批次未完成"
              : item.collection_state === "empty" ? "，尚无采集批次"
                : ""
      }`;
      const pair = element("div", "report-chart-pair");
      for (const [className, count] of [
        ["current", currentCount],
        ["previous", previousCount],
      ]) {
        const track = element("div", "business-chart-track report-chart-track");
        const bar = element("span", `business-chart-bar ${className}`);
        bar.style.height = `${Math.max(count > 0 ? 8 : 2, Math.round(count / maxCount * 100))}%`;
        track.append(bar);
        pair.append(track);
      }
      const valuesCopy = element("span", "report-chart-values");
      valuesCopy.append(
        element("strong", "report-chart-current", String(currentCount)),
        element("span", "report-chart-previous", String(previousCount)),
      );
      column.append(valuesCopy, pair, element("small", "", formatDay(item.date)));
      if (item.collection_state && item.collection_state !== "normal") {
        column.append(
          element(
            "span",
            "report-chart-gap",
            collectionStateLabel(item.collection_state),
          ),
        );
      }
      chart.append(column);
    });
    container.append(chart);
  };

  const renderCompactAccount = (account) => {
    const row = document.createElement("a");
    row.className = "business-compact-row";
    const status = accountDisplayStatus(account);
    row.href = status.key === "online"
      ? `/accounts/${encodeURIComponent(account.id)}/web`
      : "/accounts";
    const icon = element("span", "business-row-icon");
    icon.append(element("span", "icon icon-user-round"));
    const copy = element("span", "business-row-copy");
    copy.append(
      element("strong", "", accountLabel(account)),
      element("small", "", `${formatPhone(account.phone_number)} · ${account.username ? `@${account.username}` : "未设置用户名"}`),
    );
    row.append(
      icon,
      copy,
      element("span", `badge ${status.key === "online" ? "badge-blue" : "badge-neutral"}`,
        status.label),
    );
    return row;
  };

  const renderCompactAlert = (alert) => {
    const row = document.createElement("a");
    row.className = "business-compact-row";
    row.href = `/monitor/alerts?state=${encodeURIComponent(alert.state || "pending")}` +
      `&alert=${encodeURIComponent(alert.id)}`;
    const icon = element("span", "business-row-icon business-row-icon-alert");
    icon.append(element("span", "icon icon-bell-ring"));
    const copy = element("span", "business-row-copy");
    copy.append(
      element("strong", "", alert.rule_name || "监控规则"),
      element("small", "", alert.rule_version ? `规则 v${alert.rule_version}` : "规则版本未知"),
      element("small", "", alert.message_preview || alert.peer_title || "监控命中"),
    );
    row.append(icon, copy, element("time", "business-row-time", formatDate(alert.created_at)));
    return row;
  };

  const auditOutcome = (value) => ({
    success: {label: "成功", className: "badge-green"},
    denied: {label: "拒绝", className: "badge-orange"},
    failure: {label: "失败", className: "badge-red"},
  })[value] || {label: value || "未知", className: "badge-neutral"};

  const auditResourceLabel = (type) => ({
    account: "账号",
    chat: "会话",
    monitor_rule: "监控规则",
    monitor_alert: "监控告警",
    notification_delivery: "通知投递",
    account_group: "账号分组",
    legal_hold: "法律保留",
    case: "调查案件",
    telegram_login: "Telegram 登录",
    api: "其他接口",
  })[type] || type || "接口";

  const auditActionLabel = (method, route) => {
    const path = String(route || "").replace(/^\/api\/v1\//, "")
      .replace(/\/\d+(?=\/|$)/g, "/{id}");
    const actions = {
      "POST auth/login": "登录管理台",
      "POST auth/setup": "初始化管理员",
      "POST auth/logout": "退出登录",
      "GET audit/events": "读取操作审计",
      "GET auth/access": "查看角色权限",
      "GET auth/users": "读取本地用户",
      "POST auth/users": "创建本地用户",
      "PATCH auth/users/{username}": "修改本地用户",
      "GET accounts": "读取账号列表",
      "POST accounts": "添加账号",
      "GET accounts/{id}": "读取账号",
      "PUT accounts/{id}": "修改账号",
      "DELETE accounts/{id}": "删除账号",
      "POST accounts/refresh": "批量校验账号",
      "POST accounts/{id}/refresh": "校验账号",
      "POST accounts/{id}/restore": "恢复账号",
      "PUT accounts/{id}/proxy": "配置账号代理",
      "DELETE accounts/{id}/proxy": "移除账号代理",
      "POST accounts/{id}/proxy/check": "校验账号代理",
      "PUT accounts/{id}/profile": "更新 Telegram 资料",
      "GET accounts/{id}/chats": "读取会话",
      "GET accounts/{id}/search": "搜索会话",
      "GET accounts/{id}/chats/{peerType}/{peerID}/messages": "读取聊天记录",
      "POST accounts/{id}/chats/{peerType}/{peerID}/messages/delete": "删除消息",
      "POST accounts/{id}/chats/{peerType}/{peerID}/messages/forward": "转发消息",
      "GET monitor/alerts": "读取告警列表",
      "GET monitor/alerts/{id}": "读取告警详情",
      "GET monitor/alerts/{id}/events": "读取告警历史",
      "PATCH monitor/alerts/{id}": "更新告警",
      "POST monitor/alerts/{id}/resolve": "解决告警",
      "GET monitor/rules": "读取监控规则",
      "POST monitor/rules": "创建监控规则",
      "POST monitor/rules/preview": "预览监控规则",
      "GET monitor/rules/{id}/versions": "读取规则版本",
      "PATCH monitor/rules/{id}": "更新监控规则",
      "PUT monitor/rules/{id}": "更新监控规则",
      "DELETE monitor/rules/{id}": "删除监控规则",
      "POST monitor/notifications/{id}/retry": "重新投递通知",
      "PUT monitor/notifications/silence": "设置通知静默",
      "DELETE monitor/notifications/silence": "解除通知静默",
      "GET cases": "读取调查案件",
      "GET cases/{id}": "读取调查案件",
      "POST cases": "创建调查案件",
      "PATCH cases/{id}": "更新调查案件",
      "POST cases/{id}/events": "追加案件记录",
      "POST cases/{id}/snapshots": "保存案件快照",
      "POST cases/{id}/references": "添加案件引用",
      "DELETE cases/{id}/references/{referenceID}": "移除案件引用",
      "GET retention": "读取留存策略",
      "PUT retention": "修改留存策略",
      "GET retention/legal-holds": "读取法律保留",
      "POST retention/legal-holds": "添加法律保留",
      "DELETE retention/legal-holds/{id}": "解除法律保留",
      "GET messages": "搜索消息",
      "POST messages/cleanup": "请求清理消息",
      "GET groups": "读取账号分组",
      "POST groups": "创建账号分组",
      "PUT groups/{id}/accounts": "更新分组成员",
      "DELETE groups/{id}": "删除账号分组",
      "GET settings": "读取系统配置",
      "PUT settings": "修改系统配置",
      "GET evidence/manifest": "读取证据摘要",
    };
    return actions[`${method} ${path}`] || ({
      GET: "读取数据", POST: "执行操作", PUT: "更新资源", PATCH: "修改资源", DELETE: "删除资源",
    })[method] || method || "请求";
  };

  const auditResourceLink = (item) => {
    const type = item.resource_type || "";
    const id = String(item.resource_id || "");
    if (!id) {
      return null;
    }
    const link = element("a", "text-link");
    if (type === "account") {
      link.href = `/accounts/${encodeURIComponent(id)}`;
      link.textContent = `打开账号 ${id}`;
    } else if (type === "chat") {
      const [accountID] = id.split("/");
      if (!accountID) return null;
      link.href = `/accounts/${encodeURIComponent(accountID)}/web`;
      link.textContent = `打开会话账号 ${accountID}`;
    } else if (type === "monitor_alert") {
      link.href = `/monitor/alerts?alert=${encodeURIComponent(id)}`;
      link.textContent = "打开告警记录";
    } else if (type === "monitor_rule") {
      link.href = "/monitor/tasks";
      link.textContent = "打开监控任务";
    } else if (type === "notification_delivery") {
      link.href = "/monitor/alerts?state=pending&delivery=failed";
      link.textContent = "查看通知投递";
    } else if (type === "account_group") {
      link.href = "/accounts/groups";
      link.textContent = "打开账号分组";
    } else {
      return null;
    }
    return link;
  };

  const initAudit = () => {
    const root = document.querySelector("[data-audit-filter]");
    if (!root) {
      return;
    }
    const list = document.querySelector("[data-audit-list]");
    const empty = document.querySelector("[data-audit-empty]");
    const error = document.querySelector("[data-audit-error]");
    const permission = document.querySelector("[data-audit-permission]");
    const summary = document.querySelector("[data-audit-summary]");
    const pagination = document.querySelector("[data-audit-pagination]");
    const pageLabel = document.querySelector("[data-audit-page]");
    const previous = document.querySelector("[data-audit-prev]");
    const next = document.querySelector("[data-audit-next]");
    const refresh = document.querySelector("[data-audit-refresh]");
    const dialog = document.querySelector("#audit-detail-dialog");
    const detailTitle = dialog?.querySelector("[data-audit-detail-title]");
    const detailSubtitle = dialog?.querySelector("[data-audit-detail-subtitle]");
    const detailFacts = dialog?.querySelector("[data-audit-detail-facts]");
    const detailLinks = dialog?.querySelector("[data-audit-detail-links]");
    const pageSize = 40;
    let offset = 0;
    let loading = false;
    let canRead = true;

    const toRFC3339 = (value) => {
      if (!value) return "";
      const date = new Date(value);
      return Number.isNaN(date.getTime()) ? "" : date.toISOString();
    };

    const openDetail = (item) => {
      if (!dialog || !detailFacts || !detailLinks) {
        return;
      }
      const outcome = auditOutcome(item.outcome);
      if (detailTitle) {
        detailTitle.textContent = `${auditActionLabel(item.method, item.route)} · #${item.sequence}`;
      }
      if (detailSubtitle) {
        detailSubtitle.textContent = `${item.actor || "未知操作人"} · ${formatDate(item.occurred_at)}`;
      }
      const facts = [
        ["操作人", item.actor || "—"],
        ["角色", item.role || "—"],
        ["结果", outcome.label],
        ["请求", `${item.method || "—"} ${item.route || "—"}`],
        ["资源", `${auditResourceLabel(item.resource_type)}${item.resource_id ? ` · ${item.resource_id}` : ""}`],
        ["HTTP 状态", String(item.status_code ?? "—")],
        ["客户端地址", item.client_ip || "—"],
        ["请求 ID", item.request_id || "—"],
        ["发生时间", formatDate(item.occurred_at)],
      ];
      detailFacts.replaceChildren(...facts.map(([label, value]) => {
        const row = element("div");
        row.append(element("dt", "", label), element("dd", "", value));
        return row;
      }));
      const link = auditResourceLink(item);
      detailLinks.replaceChildren(
        link || element("p", "muted", "该审计记录没有可直接跳转的资源。"),
      );
      dialog.showModal();
    };

    const render = (payload) => {
      const items = Array.isArray(payload?.items) ? payload.items : [];
      list.replaceChildren(...items.map((item) => {
        const article = element("article", "audit-timeline-item");
        article.dataset.outcome = item.outcome || "failure";
        const marker = element("span", "audit-timeline-marker");
        marker.setAttribute("aria-hidden", "true");
        const body = element("div", "audit-timeline-copy");
        const heading = element("div", "audit-timeline-heading");
        const outcome = auditOutcome(item.outcome);
        heading.append(
          element("strong", "", auditActionLabel(item.method, item.route)),
          element("span", `badge ${outcome.className}`, outcome.label),
        );
        body.append(
          heading,
          element("p", "", `${item.actor || "未知操作人"} · ${item.role || "未知角色"} · ${auditResourceLabel(item.resource_type)}${item.resource_id ? ` ${item.resource_id}` : ""}`),
          element("small", "", `${formatDate(item.occurred_at)} · ${item.method || "—"} · HTTP ${item.status_code ?? "—"}`),
        );
        const actions = element("div", "audit-timeline-actions");
        const detail = element("button", "text-button", "详情");
        detail.type = "button";
        detail.addEventListener("click", () => openDetail(item));
        actions.append(detail);
        const resourceLink = auditResourceLink(item);
        if (resourceLink) {
          actions.append(resourceLink);
        }
        body.append(actions);
        article.append(marker, body);
        return article;
      }));
      const loaded = offset + items.length;
      const pageIndex = Math.floor(offset / pageSize) + 1;
      if (pageLabel) pageLabel.textContent = `第 ${pageIndex} 页`;
      pagination?.toggleAttribute("hidden", items.length < pageSize && offset === 0);
      if (previous) previous.disabled = offset === 0;
      if (next) next.disabled = items.length < pageSize;
      if (summary) {
        summary.textContent = items.length
          ? `当前显示第 ${offset + 1}–${loaded} 条记录。`
          : "当前筛选没有可显示的操作记录。";
      }
      empty?.toggleAttribute("hidden", items.length > 0);
    };

    const load = async () => {
      if (loading || !canRead) {
        return;
      }
      loading = true;
      refresh?.setAttribute("disabled", "");
      showNotice(error);
      permission?.setAttribute("hidden", "");
      try {
        const data = new FormData(root);
        const query = new URLSearchParams({limit: String(pageSize), offset: String(offset)});
        for (const [key, value] of data.entries()) {
          const text = String(value || "").trim();
          if (text) query.set(key, key === "from" || key === "to" ? toRFC3339(text) : text);
        }
        render(await api(`/api/v1/audit/events?${query}`));
      } catch (requestError) {
        if (requestError.status === 403) {
          canRead = false;
          list.replaceChildren();
          empty?.setAttribute("hidden", "");
          pagination?.setAttribute("hidden", "");
          permission?.removeAttribute("hidden");
          if (summary) summary.textContent = "当前角色无权读取操作审计。";
          return;
        }
        showNotice(error, requestError.message, true);
      } finally {
        loading = false;
        refresh?.removeAttribute("disabled");
      }
    };

    root.addEventListener("submit", (event) => {
      event.preventDefault();
      offset = 0;
      load();
    });
    root.addEventListener("reset", () => {
      offset = 0;
      window.setTimeout(load, 0);
    });
    previous?.addEventListener("click", () => {
      offset = Math.max(0, offset - pageSize);
      load();
    });
    next?.addEventListener("click", () => {
      offset += pageSize;
      load();
    });
    refresh?.addEventListener("click", load);
    dialog?.querySelectorAll("[data-audit-detail-close]").forEach((button) => {
      button.addEventListener("click", () => dialog.close());
    });
    dialog?.addEventListener("click", (event) => {
      if (event.target === dialog) dialog.close();
    });
    load();
  };

  const initGlobalNotifications = () => {
    const panel = document.querySelector("#notification-panel");
    const trigger = document.querySelector("[data-open-notifications]");
    const list = document.querySelector("[data-notification-list]");
    if (!panel || !trigger || !list) {
      return;
    }
    const empty = document.querySelector("[data-notification-empty]");
    const emptyTitle = document.querySelector("[data-notification-empty-title]");
    const emptyCopy = document.querySelector("[data-notification-empty-copy]");
    const summary = document.querySelector("[data-notification-summary]");
    const note = document.querySelector("[data-notification-note]");
    const silenceControls = panel.querySelector("[data-silence-controls]");
    const silenceEnd = panel.querySelector("[data-silence-end]");
    let lastSilence = null;
    let changingSilence = false;
    const error = document.querySelector("[data-notification-error]");
    let loading = false;
    let permissions = null;

    const loadPermissions = async () => {
      if (permissions) {
        return permissions;
      }
      try {
        const session = await api("/api/v1/auth/session");
        permissions = new Set(
          Array.isArray(session?.permissions)
            ? session.permissions.filter((item) => typeof item === "string")
            : [],
        );
      } catch {
        permissions = new Set();
      }
      return permissions;
    };

    const deliveryLabel = (item) => {
      if (item.state === "failed") {
        return `最终失败${item.attempt_count ? ` · 已尝试 ${item.attempt_count} 次` : ""}`;
      }
      if (item.state === "queued") {
        if (item.channel_kind === "webhook" && lastSilence?.active) {
          return `静默期间排队 · ${formatDate(lastSilence.until)} 后恢复领取`;
        }
        return `等待投递${item.attempt_count ? ` · 已尝试 ${item.attempt_count} 次` : ""}${
          item.next_attempt_at ? ` · 下次 ${formatDate(item.next_attempt_at)}` : ""
        }`;
      }
      return "站内可查看";
    };

    const renderItem = (item, canRetry) => {
      const card = element("article", "notification-center-item");
      const heading = element("div", "notification-center-item-heading");
      heading.append(
        element("strong", "", item.rule_name || "监控告警"),
        element(
          "span",
          `badge ${item.severity === "critical" || item.severity === "high" ? "badge-red" : "badge-blue"}`,
          item.severity === "critical" ? "严重" : item.severity === "high" ? "高" : item.severity === "low" ? "低" : "中",
        ),
      );
      const details = element("div", "notification-center-item-copy");
      details.append(
        element("p", "", item.peer_title || "监控会话"),
        element("small", "", `${item.channel_name || "通知渠道"} · ${deliveryLabel(item)}`),
        element("small", "", `告警时间 ${formatDate(item.alert_created_at)}`),
      );
      if (item.error_text) {
        details.append(element("small", "notification-delivery-error", item.error_text));
      }
      const actions = element("div", "notification-center-item-actions");
      const alertLink = element("a", "text-link", "查看告警");
      alertLink.href = `/monitor/alerts?state=${encodeURIComponent(item.alert_state || "pending")}` +
        `&alert=${encodeURIComponent(item.alert_id)}`;
      actions.append(alertLink);
      if (item.batch_id) {
        const batchLink = element("a", "text-link", "批次详情");
        batchLink.href = `/monitor?batch=${encodeURIComponent(item.batch_id)}`;
        actions.append(batchLink);
      }
      if (item.retryable && canRetry) {
        const retry = element("button", "button button-secondary button-compact", "重新排队");
        retry.type = "button";
        retry.addEventListener("click", async () => {
          retry.disabled = true;
          showNotice(error);
          try {
            await api(`/api/v1/monitor/notifications/${encodeURIComponent(item.id)}/retry`, {
              method: "POST",
              body: "{}",
            });
            showToast("通知投递已重新排队");
            await load();
          } catch (requestError) {
            showNotice(error, requestError.message, true);
          } finally {
            retry.disabled = false;
          }
        });
        actions.append(retry);
      }
      card.append(heading, details, actions);
      return card;
    };

    const renderSilence = (silence, canOperate) => {
      lastSilence = silence || null;
      if (note) {
        note.textContent = silence?.active
          ? `外部投递静默至 ${formatDate(silence.until)}（${silence.actor}）。站内告警可查看，已领取的投递可能仍会送达。`
          : silence ? "外部投递已开启。" : "外部投递静默状态暂不可用。";
        note.hidden = false;
      }
      if (silenceControls) {
        silenceControls.hidden = !canOperate || !silence;
        silenceControls.querySelector("button[type=submit]").textContent = silence?.active ? "更新时长" : "开启静默";
      }
      if (silenceEnd) silenceEnd.hidden = !silence?.active;
    };

    const render = (center, canRetry) => {
      const data = center?.summary || {};
      renderSilence(center?.silence, canRetry);
      setText("[data-notification-pending]", Number(data.pending_alerts) || 0);
      setText("[data-notification-acknowledged]", Number(data.acknowledged_alerts) || 0);
      setText("[data-notification-queued]", Number(data.queued_deliveries) || 0);
      setText("[data-notification-failed]", Number(data.failed_deliveries) || 0);
      summary?.removeAttribute("hidden");
      const items = Array.isArray(center?.items) ? center.items : [];
      list.replaceChildren(...items.slice(0, 8).map((item) => renderItem(item, canRetry)));
      const count = Number(data.pending_alerts) + Number(data.failed_deliveries);
      trigger.classList.toggle("has-unread-notifications", count > 0);
      empty?.toggleAttribute("hidden", items.length > 0);
      if (emptyTitle && emptyCopy) {
        emptyTitle.textContent = "暂无新通知";
        emptyCopy.textContent = "当前没有待处理告警或异常通知投递。";
      }
      renderOperationExplanation(
        document.querySelector("[data-notification-explanation]"),
        Number(data.failed_deliveries) > 0
          ? {
            happened: `${Number(data.failed_deliveries) || 0} 条通知投递最终失败${Number(data.queued_deliveries) > 0 ? `，另有 ${Number(data.queued_deliveries) || 0} 条仍在排队` : ""}。`,
            impact: "受影响的是外部通知送达；对应告警仍保留在站内通知中心和告警记录中。",
            trust: "站内告警和采集证据仍可供核查；不能把外部渠道未收到当作未发生告警。",
            next: "打开投递失败的告警检查渠道配置；可重试的记录会提供“重新排队”入口。",
            tone: "danger",
          }
          : Number(data.queued_deliveries) > 0
            ? {
              happened: `${Number(data.queued_deliveries) || 0} 条通知仍在等待投递。`,
              impact: "外部渠道可能暂时没有收到这些告警，但站内告警仍可查看。",
              trust: "当前告警数据可信；尚未完成的是外部投递阶段。",
              next: "等待后台重试，或在告警记录中核对下次投递时间。",
              tone: "warning",
            }
            : null,
      );
    };

    const load = async () => {
      if (loading) {
        return;
      }
      loading = true;
      showNotice(error);
      try {
        const [center, auth] = await Promise.all([
          api("/api/v1/monitor/notifications"),
          loadPermissions(),
        ]);
        render(center, auth.has("monitor:operate"));
        trigger.setAttribute("aria-label", "通知");
      } catch (requestError) {
        renderSilence(null, false);
        if (requestError.status === 403) {
          trigger.hidden = true;
          return;
        }
        trigger.classList.remove("has-unread-notifications");
        summary?.setAttribute("hidden", "");
        list.replaceChildren();
        empty?.removeAttribute("hidden");
        if (emptyTitle && emptyCopy) {
          emptyTitle.textContent = "通知读取失败";
          emptyCopy.textContent = "当前无法确认告警和投递状态，请稍后重试。";
        }
        if (note) {
          note.hidden = true;
        }
        showNotice(error, requestError.message, true);
        renderOperationExplanation(
          document.querySelector("[data-notification-explanation]"),
          {
            happened: `通知中心读取失败：${requestError.message}`,
            impact: "当前无法确认待处理告警、排队投递和最终失败数量。",
            trust: "不能根据空面板判断没有告警；已有站内记录仍以告警页面为准。",
            next: "稍后重新打开通知中心，或直接打开告警记录页面核对。",
            tone: "danger",
          },
        );
      } finally {
        loading = false;
      }
    };

    const changeSilence = async (end) => {
      if (!silenceControls || changingSilence || !permissions?.has("monitor:operate")) return;
      changingSilence = true;
      const controls = [...silenceControls.elements];
      controls.forEach((control) => { control.disabled = true; });
      silenceControls.setAttribute("aria-busy", "true");
      try {
        const minutes = Number(silenceControls.elements.namedItem("minutes").value);
        const state = await api("/api/v1/monitor/notifications/silence", end
          ? {method: "DELETE"}
          : {method: "PUT", body: JSON.stringify({minutes})});
        renderSilence(state, true);
        await load();
      } catch (requestError) {
        showNotice(error, requestError.message, true);
      } finally {
        controls.forEach((control) => { control.disabled = false; });
        silenceControls.removeAttribute("aria-busy");
        changingSilence = false;
      }
    };
    silenceControls?.addEventListener("submit", (event) => {
      event.preventDefault();
      void changeSilence(false);
    });
    silenceEnd?.addEventListener("click", () => { void changeSilence(true); });
    trigger.addEventListener("click", () => {
      void load();
      trigger.setAttribute("aria-expanded", "true");
    });
    document.querySelectorAll("[data-close-panel]").forEach((button) => {
      button.addEventListener("click", () => {
        if (panel.contains(button)) {
          trigger.setAttribute("aria-expanded", "false");
        }
      });
    });
    panel.addEventListener("click", (event) => {
      if (event.target === panel) {
        trigger.setAttribute("aria-expanded", "false");
      }
    });
    document.addEventListener("visibilitychange", () => {
      if (!document.hidden) {
        load();
      }
    });
    window.addEventListener("focus", load);
    load();
    window.setInterval(load, 30000);
  };

  const initDashboard = () => {
    const root = document.querySelector("[data-dashboard]");
    if (!root) {
      return;
    }
    let loading = false;
    const itemsFrom = (payload) => (
      Array.isArray(payload) || Array.isArray(payload?.items) ? payloadItems(payload) : null
    );

    const setPosture = (selector, label, tone, copy) => {
      const badge = root.querySelector(selector);
      if (badge) {
        badge.textContent = label;
        badge.className = `badge ${tone}`;
      }
      if (copy) {
        setText(selector.replace("-state", "-copy"), copy, root);
      }
    };

    const queueItem = (label, detail, href, tone, priority) => {
      const row = element("a", "dashboard-queue-item");
      row.href = href;
      row.dataset.priority = String(priority);
      const icon = element("span", `dashboard-queue-icon ${tone}`);
      icon.append(element("span", "icon icon-activity"));
      const copy = element("span", "dashboard-queue-copy");
      copy.append(element("strong", "", label), element("small", "", detail));
      const priorityLabel = element("span", "dashboard-queue-priority", `P${priority}`);
      priorityLabel.title = `优先级 P${priority}`;
      row.append(
        icon,
        copy,
        priorityLabel,
        element("span", "icon icon-chevron-down dashboard-queue-arrow"),
      );
      return row;
    };

    const renderPosture = (
      accountHealth,
      targets,
      center,
      searchHealth,
      evidenceManifest,
      evidenceManifestFetched,
    ) => {
      const healthItems = itemsFrom(accountHealth);
      const hasHealth = healthItems !== null;
      const collectable = hasHealth
        ? healthItems.filter((item) => item.conclusion === "collectable").length
        : 0;
      const degraded = hasHealth
        ? healthItems.filter((item) => item.conclusion === "degraded").length
        : 0;
      const unavailable = hasHealth
        ? healthItems.filter((item) => item.conclusion === "uncollectable").length
        : 0;
      const accountTone = !hasHealth
        ? "badge-neutral"
        : unavailable > 0 ? "badge-red" : degraded > 0 ? "badge-orange" : "badge-green";
      setPosture(
        "[data-dashboard-posture-account-state]",
        hasHealth ? (unavailable > 0 ? "不可采集" : degraded > 0 ? "降级" : "可采集") : "不可用",
        accountTone,
        hasHealth
          ? `${collectable} 个可采集 · ${degraded} 个降级 · ${unavailable} 个不可采集`
          : "账号健康接口暂时不可用。",
      );

      const targetItems = itemsFrom(targets);
      const backlog = targetItems
        ? targetItems.filter((item) => item.backlog_detected).length
        : 0;
      const flood = targetItems
        ? targetItems.filter((item) => item.flood_wait).length
        : 0;
      const targetFailures = targetItems
        ? targetItems.filter((item) => Number(item.consecutive_failures) > 0).length
        : 0;
      const collectionIssues = flood > 0 || backlog > 0 || targetFailures > 0;
      const collectionTone = !targetItems
        ? "badge-neutral"
        : collectionIssues ? "badge-orange" : targetItems.length ? "badge-green" : "badge-neutral";
      setPosture(
        "[data-dashboard-posture-collection-state]",
        targetItems
          ? collectionIssues ? "需关注" : targetItems.length ? "正常" : "未启用"
          : "不可用",
        collectionTone,
        targetItems
          ? targetItems.length
            ? `${targetItems.length} 个采集目标 · ${backlog} 个积压 · ${flood} 个限流 · ${targetFailures} 个失败`
            : "尚未启用采集目标；请先创建监控规则并完成首次采集。"
          : "采集目标接口暂时不可用。",
      );

      const pending = Number(center?.summary?.pending_alerts) || 0;
      const failedDeliveries = Number(center?.summary?.failed_deliveries) || 0;
      const hasNotificationCenter = center?.summary && typeof center.summary === "object";
      const searchDegraded = searchHealth?.needs_rebuild || searchHealth?.status === "degraded";
      const evidenceState = evidenceManifestFetched
        ? String(evidenceManifest?.data_state || "").toLowerCase()
        : "";
      const hasEvidenceManifest = ["complete", "incomplete", "empty"].includes(evidenceState);
      const incompleteBatches = evidenceState === "incomplete"
        ? (Array.isArray(evidenceManifest?.incomplete_batches)
          ? evidenceManifest.incomplete_batches.length
          : (Number(evidenceManifest?.partial_batches) || 0) +
            (Number(evidenceManifest?.failed_batches) || 0))
        : 0;
      const evidenceIncomplete = evidenceState === "incomplete" || incompleteBatches > 0;
      const evidenceEmpty = evidenceState === "empty";
      const evidenceCopy = !hasEvidenceManifest
        ? "完整性状态不可用"
        : evidenceIncomplete
          ? `${incompleteBatches} 个不完整批次；消息量不能直接解释为业务变化`
          : evidenceEmpty
            ? "近 7 天没有可核验证据"
            : "完整性正常";
      const alertTone = failedDeliveries > 0
        ? "badge-red"
        : evidenceIncomplete
          ? "badge-red"
          : searchDegraded
          ? "badge-orange"
          : pending > 0
            ? "badge-orange"
            : hasNotificationCenter && searchHealth && hasEvidenceManifest
              ? evidenceEmpty ? "badge-neutral" : "badge-green"
              : "badge-neutral";
      setPosture(
        "[data-dashboard-posture-alert-state]",
        !hasNotificationCenter
          ? "不可用"
          : failedDeliveries > 0
            ? "通知失败"
            : evidenceIncomplete
              ? "证据缺口"
            : searchDegraded
              ? "索引降级"
              : pending > 0
                ? "待处理"
                : !hasEvidenceManifest
                  ? "证据不可用"
                  : evidenceEmpty
                    ? "空范围"
                    : searchHealth
                      ? "正常"
                      : "部分可用",
        alertTone,
        hasNotificationCenter
          ? `${pending} 个待处理告警 · ${failedDeliveries} 个投递失败${
            searchHealth ? ` · 搜索索引${searchDegraded ? "需要检查" : "正常"}` : " · 搜索索引状态不可用"
          } · 证据${evidenceCopy}${
            evidenceIncomplete ? "；请以异常批次详情为准" : ""
          }`
          : "通知中心接口暂时不可用。",
      );
      const sections = [
        {
          label: "账号",
          available: hasHealth,
          abnormal: unavailable + degraded,
        },
        {
          label: "采集",
          available: targetItems !== null,
          abnormal: backlog + flood + targetFailures,
        },
        {
          label: "告警与证据",
          available: Boolean(hasNotificationCenter && hasEvidenceManifest),
          abnormal: pending + failedDeliveries + (searchDegraded ? 1 : 0) +
            (evidenceIncomplete ? 1 : 0),
        },
      ];
      const unavailableSections = sections.filter((section) => !section.available);
      const abnormalSections = sections.filter((section) => (
        section.available && section.abnormal > 0
      ));
      const summary = unavailableSections.length
        ? `${sections.length - unavailableSections.length} 个状态段可用，${unavailableSections.map((section) => section.label).join("、")}暂不可用。`
        : abnormalSections.length
          ? `${abnormalSections.map((section) => section.label).join("、")}需要关注；各项状态以对应页面为准。`
          : "账号、采集、告警与搜索索引状态均正常。";
      setText("[data-dashboard-posture-summary]", summary, root);
      const posture = root.querySelector("[data-dashboard-posture-state]");
      if (posture) {
        posture.className = unavailableSections.length
          ? "badge badge-neutral"
          : abnormalSections.length
            ? "badge badge-orange"
            : "badge badge-green";
        posture.textContent = unavailableSections.length
          ? "部分可用"
          : abnormalSections.length
            ? "需关注"
            : "正常";
      }
    };

    const renderQueue = (
      accountHealth,
      targets,
      center,
      evidenceManifest,
      evidenceManifestFetched,
    ) => {
      const queue = root.querySelector("[data-dashboard-queue]");
      if (!queue) {
        return;
      }
      const items = [];
      const healthItems = itemsFrom(accountHealth);
      if (healthItems) {
        healthItems
          .filter((item) => item.conclusion !== "collectable")
          .forEach((item) => {
            const unavailable = item.conclusion === "uncollectable";
            items.push(queueItem(
              unavailable ? "账号不可采集" : "账号采集降级",
              `账号 ${item.account_id} · ${item.reason || "需要检查授权、代理或采集链路"}`,
              `/accounts/${encodeURIComponent(item.account_id)}`,
              unavailable ? "stat-red" : "stat-orange",
              unavailable ? 1 : 4,
            ));
          });
      }
      const targetItems = itemsFrom(targets);
      if (targetItems) {
        targetItems.forEach((target) => {
          if (target.flood_wait) {
            items.push(queueItem(
              "采集目标限流",
              `${target.peer_title || target.peer_id} · 账号 ${target.account_id} · FloodWait`,
              "/monitor",
              "stat-orange",
              2,
            ));
          } else if (target.backlog_detected) {
            items.push(queueItem(
              "采集批次积压",
              `${target.peer_title || target.peer_id} · 账号 ${target.account_id} · 批次 ${target.last_batch_id || "未知"}`,
              `/monitor?batch=${encodeURIComponent(target.last_batch_id || "")}`,
              "stat-orange",
              3,
            ));
          } else if (Number(target.consecutive_failures) > 0) {
            items.push(queueItem(
              "采集连续失败",
              `${target.peer_title || target.peer_id} · 账号 ${target.account_id} · ${target.last_error ? collectionErrorCopy(target.last_error) : `${target.consecutive_failures} 次失败`}`,
              "/monitor",
              "stat-orange",
              4,
            ));
          } else if (!target.last_successful_at || Number(target.checkpoint_delay_seconds) >= 3600) {
            items.push(queueItem("采集延迟",
              `账号 ${target.account_id} · ${target.last_successful_at ? formatDuration(target.checkpoint_delay_seconds) + " 未成功采集" : "尚无成功批次"}`,
              "/monitor#monitor-target-health", "stat-orange", 3));
          }
        });
      }
      const failedDeliveries = Number(center?.summary?.failed_deliveries) || 0;
      if (failedDeliveries > 0) {
        items.push(queueItem(
          "通知投递失败",
          `${failedDeliveries} 条通知投递失败，告警仍可在站内查看`,
          "/monitor/alerts?state=pending&delivery=failed",
          "stat-red",
          2,
        ));
      }
      const evidenceState = evidenceManifestFetched
        ? String(evidenceManifest?.data_state || "").toLowerCase()
        : "";
      if (!evidenceManifestFetched || !["complete", "incomplete", "empty"].includes(evidenceState)) {
        items.push(queueItem(
          "证据完整性不可用",
          "当前无法核验近 7 天证据批次；消息量不能直接解释为业务变化",
          "/reports",
          "stat-orange",
          3,
        ));
      } else if (evidenceState === "incomplete") {
        const incompleteBatches = Array.isArray(evidenceManifest?.incomplete_batches)
          ? evidenceManifest.incomplete_batches.length
          : (Number(evidenceManifest?.partial_batches) || 0) +
            (Number(evidenceManifest?.failed_batches) || 0);
        items.push(queueItem(
          "证据批次不完整",
          `${incompleteBatches || "部分"} 个批次存在缺口；消息量不能直接解释为业务变化`,
          "/reports",
          "stat-red",
          2,
        ));
      }
      const pending = Number(center?.summary?.pending_alerts) || 0;
      if (pending > 0) {
        items.push(queueItem(
          "待处理告警",
          `${pending} 条告警等待确认或解决`,
          "/monitor/alerts?state=pending",
          "stat-red",
          5,
        ));
      }
      items.sort((left, right) => Number(left.dataset.priority) - Number(right.dataset.priority));
      const visible = items.slice(0, 8);
      queue.replaceChildren(
        ...(visible.length
          ? visible
          : [createEmptyCopy("当前没有需要立即处理的账号、采集或通知异常。")]),
      );
      setText(
        "[data-dashboard-queue-summary]",
        visible.length ? `按优先级显示 ${visible.length} 项，共发现 ${items.length} 项。` : "当前没有待处理异常。",
        root,
      );
    };

    const updateDashboard = async () => {
      if (loading) {
        return;
      }
      loading = true;
      try {
        const results = await Promise.allSettled([
          api("/api/v1/dashboard"),
          loadAccounts(),
          api("/api/v1/reports?days=7"),
          api("/api/v1/monitor/alerts?state=pending&limit=5"),
          api("/api/v1/health"),
          api("/api/v1/accounts/health"),
          api("/api/v1/monitor/targets"),
          api("/api/v1/monitor/notifications"),
          api("/api/v1/search/health"),
          api("/api/v1/evidence/manifest?days=7"),
        ]);
        const value = (index, fallback = null) => (
          results[index]?.status === "fulfilled" ? results[index].value : fallback
        );
        const dashboard = value(0);
        const accounts = value(1, []);
        const report = value(2, {});
        const alerts = value(3, {});
        const health = value(4, {});
        const accountHealth = value(5, null);
        const targets = value(6, null);
        const center = value(7);
        const searchHealth = value(8);
        const evidenceManifest = value(9);
        const evidenceManifestFetched = results[9]?.status === "fulfilled";
        const accountCount = dashboard?.account_count ?? "—";
        const onlineCount = dashboard?.online_count ?? "—";
        const monitorCount = dashboard?.monitor_count ?? "—";
        const todayCount = dashboard?.today_messages ?? "—";
        const alertCount = dashboard?.pending_alerts ?? "—";

        setText("[data-dashboard-account-count]", accountCount, root);
        setText("[data-dashboard-online-count]", onlineCount, root);
        setText("[data-dashboard-monitor-count]", monitorCount, root);
        setText("[data-dashboard-rule-count]", monitorCount, root);
        setText("[data-dashboard-message-count]", todayCount, root);
        setText("[data-dashboard-today-count]", todayCount, root);
        setText("[data-dashboard-alert-count]", alertCount, root);
        setText("[data-dashboard-summary]", dashboard
          ? `${accountCount} 个账号 · ${onlineCount} 个在线 · ${monitorCount} 条监控规则`
          : "平台统计读取失败，可在待处理队列中刷新。", root);
        setText("[data-dashboard-address]", window.location.host, root);
        setText("[data-dashboard-updated]", !dashboard ? "读取失败" : `更新于 ${new Intl.DateTimeFormat("zh-CN", {
          hour: "2-digit",
          minute: "2-digit",
          hour12: false,
        }).format(new Date())}`, root);

        const serviceStatus = String(health?.status || "error");
        const healthLabel = !health.status ? "状态未知" : serviceStatus === "ok" ? "正常" : serviceStatus === "degraded" ? "部分可用" : "异常";
        setText("[data-dashboard-service]", serviceStatus === "ok" ? "服务运行正常" : `服务${healthLabel}`, root);
        setText("[data-dashboard-health]", healthLabel, root);
        setText("[data-dashboard-telegram]", !dashboard ? "状态未知" : dashboard.telegram_ready ? "已配置" : "未配置", root);
        renderPosture(
          accountHealth,
          targets,
          center,
          searchHealth,
          evidenceManifest,
          evidenceManifestFetched,
        );
        renderQueue(
          accountHealth,
          targets,
          center,
          evidenceManifest,
          evidenceManifestFetched,
        );

        const accountTask = root.querySelector("[data-dashboard-account-task]");
        if (accountTask) {
          accountTask.textContent = !dashboard ? "状态未知" : accountCount > 0 ? `${onlineCount} 个在线` : "待接入";
          accountTask.className = `badge ${onlineCount > 0 ? "badge-blue" : "badge-neutral"}`;
        }
        const monitorTask = root.querySelector("[data-dashboard-monitor-task]");
        if (monitorTask) {
          monitorTask.textContent = !dashboard ? "状态未知" : monitorCount > 0 ? `${monitorCount} 条启用` : "待创建";
          monitorTask.className = `badge ${monitorCount > 0 ? "badge-blue" : "badge-neutral"}`;
        }
        const messageTask = root.querySelector("[data-dashboard-message-task]");
        if (messageTask) {
          messageTask.textContent = !dashboard ? "状态未知" : todayCount > 0 ? `${todayCount} 条今日消息` : "暂无数据";
          messageTask.className = `badge ${todayCount > 0 ? "badge-blue" : "badge-neutral"}`;
        }

        renderChart(
          root.querySelector("[data-dashboard-chart]"),
          report?.by_day,
          value(2) ? "最近 7 天还没有索引消息。" : "本次未能读取消息趋势。",
        );
        const accountList = root.querySelector("[data-dashboard-accounts]");
        if (accountList) {
          const recent = accounts
            .slice()
            .sort((left, right) => new Date(right.updated_at) - new Date(left.updated_at))
            .slice(0, 4);
          accountList.replaceChildren(
            ...(recent.length
              ? recent.map(renderCompactAccount)
              : [createEmptyCopy(value(1) ? "还没有 Telegram 账号。" : "本次未能读取账号列表。")]),
          );
        }
        const alertList = root.querySelector("[data-dashboard-alerts]");
        const alertItems = Array.isArray(alerts?.items) ? alerts.items : [];
        if (alertList) {
          alertList.replaceChildren(
            ...(alertItems.length
              ? alertItems.slice(0, 4).map(renderCompactAlert)
              : [createEmptyCopy(value(3) ? "当前没有待处理告警。" : "本次未能读取待处理告警。")]),
          );
        }
      } catch (error) {
        setText("[data-dashboard-summary]", error.message, root);
        setText("[data-dashboard-service]", "数据读取失败", root);
      } finally {
        loading = false;
      }
    };
    root.querySelector("[data-dashboard-refresh]")?.addEventListener("click", updateDashboard);
    updateDashboard();
  };

  const initGroups = () => {
    const grid = document.querySelector("[data-groups-grid]");
    if (!grid) {
      return;
    }
    const empty = document.querySelector("[data-groups-empty]");
    const error = document.querySelector("[data-groups-error]");
    const createDialog = document.getElementById("group-create-dialog");
    const createForm = document.querySelector("[data-group-form]");
    const createNotice = document.querySelector("[data-group-form-notice]");
    const membersDialog = document.getElementById("group-members-dialog");
    const membersForm = document.querySelector("[data-group-members-form]");
    const membersTitle = document.querySelector("[data-group-members-title]");
    const membersNotice = document.querySelector("[data-group-members-notice]");
    let contactGroup = null;
    let groupAccounts = [];

    const closeDialog = (dialog) => {
      if (dialog?.open) {
        dialog.close();
      }
    };
    const load = async () => {
      showNotice(error);
      try {
        const [groupsPayload, accounts] = await Promise.all([
          api("/api/v1/groups"),
          loadAccounts(),
        ]);
        const groups = Array.isArray(groupsPayload?.items) ? groupsPayload.items : [];
        const accountMap = accountMapFrom(accounts);
        groupAccounts = accounts;
        grid.replaceChildren();
        const assigned = new Set();
        groups.forEach((group) => {
          (group.account_ids || []).forEach((id) => assigned.add(Number(id)));
          const card = element("article", "business-entity-card");
          card.dataset.color = String(group.color || "blue");
          const heading = element("div", "business-entity-heading");
          const icon = element("span", "business-entity-icon");
          icon.append(element("span", "icon icon-folder-users"));
          const copy = element("span", "business-row-copy");
          copy.append(
            element("strong", "", group.name),
            element("small", "", `${group.account_count || 0} 个账号`),
          );
          heading.append(icon, copy);
          const names = (group.account_ids || [])
            .map((id) => accountMap.get(Number(id)))
            .filter(Boolean)
            .slice(0, 4)
            .map(accountLabel);
          const chips = element("div", "business-chip-list");
          if (names.length === 0) {
            chips.append(element("span", "business-chip is-muted", "尚未分配账号"));
          } else {
            names.forEach((name) => chips.append(element("span", "business-chip", name)));
            if ((group.account_ids || []).length > names.length) {
              chips.append(element("span", "business-chip", `+${group.account_ids.length - names.length}`));
            }
          }
          const actions = element("div", "business-entity-actions");
          const assign = element("button", "button button-secondary button-compact", "分配账号");
          assign.type = "button";
          assign.addEventListener("click", () => {
            contactGroup = group;
            if (membersTitle) {
              membersTitle.textContent = `分配账号到 ${group.name}`;
            }
            const selected = new Set((group.account_ids || []).map(Number));
            const list = document.querySelector("[data-group-account-options]");
            list?.replaceChildren(...groupAccounts.map((account) => {
              const label = document.createElement("label");
              label.className = "business-check-row";
              const input = document.createElement("input");
              input.type = "checkbox";
              input.value = String(account.id);
              input.checked = selected.has(Number(account.id));
              const text = element("span", "business-check-copy");
              text.append(
                element("strong", "", accountLabel(account)),
                element("small", "", `${formatPhone(account.phone_number)} · ${accountDisplayStatus(account).label}`),
              );
              label.append(input, text);
              return label;
            }));
            showNotice(membersNotice);
            membersDialog?.showModal();
          });
          const remove = element("button", "button button-danger-ghost button-compact", "删除");
          remove.type = "button";
          remove.addEventListener("click", async () => {
            if (!window.confirm(`删除分组“${group.name}”？账号本身不会被删除。`)) {
              return;
            }
            remove.disabled = true;
            try {
              await api(`/api/v1/groups/${encodeURIComponent(group.id)}`, {method: "DELETE"});
              showToast("分组已删除");
              await load();
            } catch (requestError) {
              showNotice(error, requestError.message, true);
            } finally {
              remove.disabled = false;
            }
          });
          actions.append(assign, remove);
          card.append(heading, chips, actions);
          grid.append(card);
        });
        grid.toggleAttribute("hidden", groups.length === 0);
        empty?.toggleAttribute("hidden", groups.length > 0);
        setText("[data-group-count]", groups.length);
        setText("[data-group-account-count]", assigned.size);
      } catch (requestError) {
        showNotice(error, requestError.message, true);
      }
    };

    document.querySelectorAll("[data-group-create]").forEach((button) => {
      button.addEventListener("click", () => {
        createForm?.reset();
        showNotice(createNotice);
        createDialog?.showModal();
      });
    });
    document.querySelectorAll("[data-group-close]").forEach((button) => {
      button.addEventListener("click", () => closeDialog(createDialog));
    });
    document.querySelectorAll("[data-group-members-close]").forEach((button) => {
      button.addEventListener("click", () => closeDialog(membersDialog));
    });
    createForm?.addEventListener("submit", async (event) => {
      event.preventDefault();
      const submit = createForm.querySelector("button[type='submit']");
      const data = new FormData(createForm);
      submit?.setAttribute("disabled", "");
      showNotice(createNotice);
      try {
        await api("/api/v1/groups", {
          method: "POST",
          body: JSON.stringify({
            name: String(data.get("name") || "").trim(),
            color: String(data.get("color") || "blue"),
          }),
        });
        closeDialog(createDialog);
        showToast("分组已创建");
        await load();
      } catch (requestError) {
        showNotice(createNotice, requestError.message, true);
      } finally {
        submit?.removeAttribute("disabled");
      }
    });
    membersForm?.addEventListener("submit", async (event) => {
      event.preventDefault();
      if (!contactGroup) {
        return;
      }
      const submit = membersForm.querySelector("button[type='submit']");
      const accountIDs = [...membersForm.querySelectorAll("input[type='checkbox']:checked")]
        .map((input) => Number(input.value))
        .filter((id) => id > 0);
      submit?.setAttribute("disabled", "");
      showNotice(membersNotice);
      try {
        await api(`/api/v1/groups/${encodeURIComponent(contactGroup.id)}/accounts`, {
          method: "PUT",
          body: JSON.stringify({account_ids: accountIDs}),
        });
        closeDialog(membersDialog);
        contactGroup = null;
        showToast("分组账号已更新");
        await load();
      } catch (requestError) {
        showNotice(membersNotice, requestError.message, true);
      } finally {
        submit?.removeAttribute("disabled");
      }
    });
    load();
  };

  const formatDuration = (seconds) => {
    const value = Math.max(0, Number(seconds) || 0);
    if (value === 0) {
      return "0 秒";
    }
    if (value < 60) {
      return `${Math.round(value)} 秒`;
    }
    if (value < 3600) {
      return `${Math.round(value / 60)} 分钟`;
    }
    if (value < 86400) {
      return `${Math.round(value / 3600)} 小时`;
    }
    return `${Math.round(value / 86400)} 天`;
  };

  const createMonitorStatus = (status, notice) => {
    const collection = status?.collection || {};
    setText("[data-monitor-state]", status?.running ? "运行中" : "空闲");
    setText("[data-monitor-started]", formatDate(status?.last_started_at));
    setText("[data-monitor-finished]", formatDate(status?.last_finished_at));
    setText("[data-monitor-next]", formatDate(status?.next_run_at));
    const mode = status?.mode === "event_driven_with_poll_fallback"
      ? "实时监听 + 轮询补漏"
      : "周期轮询";
    setText("[data-monitor-mode]", mode);
    setText(
      "[data-monitor-trigger-counts]",
      `${Number(status?.update_driven_runs) || 0} / ${Number(status?.poll_runs) || 0}`,
    );
    setText(
      "[data-monitor-listeners]",
      `${Number(status?.connected_listeners) || 0} / ${Number(status?.listener_count) || 0}`,
    );
    setText("[data-monitor-update-queue]", status?.queued_update_events ?? "0");
    setText("[data-monitor-targets]", collection.target_count ?? "0");
    setText("[data-monitor-queued]", status?.queued_targets ?? "0");
    setText("[data-monitor-backlog]", collection.backlog_target_count ?? "0");
    setText("[data-monitor-delay]", formatDuration(collection.max_checkpoint_delay_seconds));
    setText("[data-monitor-failures]", collection.consecutive_failures ?? "0");
    setText("[data-monitor-flood]", collection.flood_wait_target_count ?? "0");
    setText("[data-monitor-success]", formatDate(collection.last_successful_at));
    setText("[data-monitor-delivery-queued]", collection.queued_deliveries ?? "0");
    setText("[data-monitor-delivery-failed]", collection.failed_deliveries ?? "0");
    setText("[data-monitor-delivery-oldest]", formatDate(collection.oldest_queued_at));
    setText(
      "[data-monitor-error]",
      status?.last_error ? "监控调度遇到异常，请查看下方健康详情。" : "—",
    );
    if (status?.last_error) {
      showNotice(notice, "监控调度遇到异常；已完成的采集结果不受影响，请查看下方健康详情。", true);
    } else if (Number(collection.backlog_target_count) > 0) {
      showNotice(notice, "部分监控目标仍有历史消息积压，checkpoint 暂未推进。", true);
    } else if (Number(collection.flood_wait_target_count) > 0) {
      showNotice(notice, "部分目标受到 Telegram FloodWait 限制，将按周期重试。", true);
    } else if (Number(collection.failed_deliveries) > 0) {
      showNotice(notice, "存在最终失败的通知投递，请检查通知渠道和告警详情。", true);
    } else if (Number(collection.queued_deliveries) > 0) {
      showNotice(notice, "部分通知仍在等待投递；告警已保留在站内，可稍后查看投递状态。", true);
    }
  };

  const initMonitor = () => {
    const body = document.querySelector("[data-monitor-rules-body]");
    if (!body) {
      return;
    }
    const wrap = document.querySelector("[data-monitor-rules-wrap]");
    const empty = document.querySelector("[data-monitor-rules-empty]");
    const healthBody = document.querySelector("[data-monitor-health-body]");
    const healthWrap = document.querySelector("[data-monitor-health-wrap]");
    const healthEmpty = document.querySelector("[data-monitor-health-empty]");
    const healthState = document.querySelector("[data-monitor-health-state]");
    const accountBody = document.querySelector("[data-monitor-account-body]");
    const accountWrap = document.querySelector("[data-monitor-account-wrap]");
    const accountEmpty = document.querySelector("[data-monitor-account-empty]");
    const accountState = document.querySelector("[data-monitor-account-state]");
    const listenerBody = document.querySelector("[data-monitor-listener-body]");
    const listenerWrap = document.querySelector("[data-monitor-listener-wrap]");
    const listenerEmpty = document.querySelector("[data-monitor-listener-empty]");
    const listenerState = document.querySelector("[data-monitor-listener-state]");
    const alertList = document.querySelector("[data-monitor-alerts]");
    const notice = document.querySelector("[data-monitor-notice]");
    const overview = document.querySelector(".monitor-health-overview");
    const overviewState = document.querySelector("[data-monitor-overview-state]");
    const overviewSummary = document.querySelector("[data-monitor-overview-summary]");
    const overviewAttention = document.querySelector("[data-monitor-overview-attention]");
    const overviewAttentionCopy = document.querySelector("[data-monitor-overview-attention-copy]");
    const overviewFlood = document.querySelector("[data-monitor-overview-flood]");
    const overviewBacklog = document.querySelector("[data-monitor-overview-backlog]");
    const overviewDelivery = document.querySelector("[data-monitor-overview-delivery]");
    const overviewDelay = document.querySelector("[data-monitor-overview-delay]");
    const batchDialog = document.getElementById("collection-batch-dialog");
    const batchTitle = batchDialog?.querySelector("[data-collection-batch-title]");
    const batchSummary = batchDialog?.querySelector("[data-collection-batch-summary]");
    const batchFacts = batchDialog?.querySelector("[data-collection-batch-facts]");
    const batchTimeline = batchDialog?.querySelector("[data-collection-batch-timeline]");
    const batchAlerts = batchDialog?.querySelector("[data-collection-batch-alerts]");
    const batchAlertsWrap = batchDialog?.querySelector("[data-collection-batch-alerts-wrap]");
    const batchError = batchDialog?.querySelector("[data-collection-batch-error]");
    let accounts = [];
    let loading = false;
    const refresh = document.querySelector("[data-monitor-refresh]");
    const explanation = document.querySelector("[data-monitor-overview-explanation]");

    const renderRules = (rules) => {
      const accountMap = accountMapFrom(accounts);
      body.replaceChildren();
      rules.forEach((rule) => {
        const account = accountMap.get(Number(rule.account_id));
        const row = document.createElement("tr");
        appendCell(row, rule.name);
        appendCell(row, account ? accountLabel(account) : `账号 ${rule.account_id}`);
        appendCell(row, `${rule.peer_title || peerLabels[rule.peer_type] || "会话"} · ${peerLabels[rule.peer_type] || rule.peer_type}`);
        const keywordText = Array.isArray(rule.keywords) && rule.keywords.length
          ? rule.keywords.join("、")
          : "全部消息";
        appendCell(
          row,
          Number(rule.cooldown_seconds) > 0
            ? `${keywordText} · 冷却 ${Number(rule.cooldown_seconds)} 秒`
            : keywordText,
        );
        appendCell(row, formatDate(rule.last_run_at));
        appendCell(row, rule.last_error
          ? element("span", "badge badge-red", "运行异常")
          : element("span", "badge badge-blue", "运行中"));
        body.append(row);
      });
      wrap?.toggleAttribute("hidden", rules.length === 0);
      empty?.toggleAttribute("hidden", rules.length > 0);
    };

    const renderHealth = (targets) => {
      const accountMap = accountMapFrom(accounts);
      healthBody.replaceChildren();
      const sortedTargets = targets.slice().sort((left, right) => {
        const rank = (target) => {
          if (target.flood_wait) {
            return 0;
          }
          if (target.backlog_detected) {
            return 1;
          }
          if (Number(target.consecutive_failures) > 0) {
            return 2;
          }
          if (!target.last_successful_at) {
            return 3;
          }
          return 4;
        };
        return rank(left) - rank(right);
      });
      sortedTargets.forEach((target) => {
        const account = accountMap.get(Number(target.account_id));
        const row = document.createElement("tr");
        appendCell(row, `${account ? accountLabel(account) : `账号 ${target.account_id}`} · ${target.peer_title || peerLabels[target.peer_type] || target.peer_type}`);
        appendCell(row, target.last_successful_at
          ? formatDate(target.last_successful_at)
          : element("span", "badge badge-red", "从未成功"));
        appendCell(row, target.last_successful_at
          ? formatDuration(target.checkpoint_delay_seconds)
          : "—");
        appendCell(row, target.consecutive_failures
          ? element("span", "badge badge-red", String(target.consecutive_failures))
          : element("span", "badge badge-blue", "0"));
        const batch = element("span", "", target.backlog_detected ? "积压" : "已追平");
        if (target.flood_wait) {
          batch.append(" · FloodWait");
        }
        if (target.next_collection_at) {
          batch.append(` · 冷却至 ${formatDate(target.next_collection_at)}`);
        }
        if (!target.last_batch_at) {
          batch.append(" · 尚无批次");
        } else if (target.last_batch_status === "failure_window") {
          batch.append(
            ` · 失败窗口尝试 ${Number(target.last_batch_attempts) || 0} 次 · ${formatDate(target.last_batch_at)}`,
          );
        } else {
          batch.append(
            ` · 最近批次 ${Number(target.last_batch_fetched) || 0} 条 · ${formatDate(target.last_batch_at)}`,
          );
        }
        appendCell(row, batch);
        appendCell(row, target.last_error
          ? element("span", "badge badge-red", collectionErrorCopy(target.last_error))
          : "—");
        const actionCell = document.createElement("td");
        if (target.last_batch_id) {
          const button = element("button", "text-button", "批次详情");
          button.type = "button";
          button.dataset.batchDetail = target.last_batch_id;
          actionCell.append(button);
        } else {
          actionCell.textContent = "—";
        }
        row.append(actionCell);
        healthBody.append(row);
      });
      healthWrap?.toggleAttribute("hidden", targets.length === 0);
      healthEmpty?.toggleAttribute("hidden", targets.length > 0);
      const attention = targets.some((target) =>
        target.consecutive_failures > 0 || target.backlog_detected || target.flood_wait);
      if (healthState) {
        healthState.className = attention ? "badge badge-orange" : "badge badge-green";
        healthState.textContent = attention ? "需关注" : targets.length ? "正常" : "无目标";
      }
      const attentionCount = targets.filter((target) =>
        target.consecutive_failures > 0 || target.backlog_detected || target.flood_wait
      ).length;
      const floodCount = targets.filter((target) => target.flood_wait).length;
      const backlogCount = targets.filter((target) => target.backlog_detected).length;
      const maxDelay = targets.reduce(
        (maximum, target) => Math.max(maximum, Number(target.checkpoint_delay_seconds) || 0),
        0,
      );
      const failedAccounts = new Set(targets.filter((target) =>
        Number(target.consecutive_failures) > 0 || Number(target.account_consecutive_failures) > 0
      ).map((target) => String(target.account_id))).size;
      setText("[data-monitor-overview-attention]", failedAccounts);
      setText(
        "[data-monitor-overview-attention-copy]",
        targets.length
          ? `${targets.length} 个目标中，先展示异常目标`
          : "尚无启用的采集目标",
      );
      setText("[data-monitor-overview-flood]", floodCount);
      const knownBacklog = targets.reduce((sum, target) => sum + Number(target.known_backlog_messages || 0), 0);
      const backlogLabel = backlogCount ? (knownBacklog ? `≥${knownBacklog}` : "待核对") : "0";
      const delayLabel = targets.some((target) => target.last_successful_at) ? formatDuration(maxDelay) : "—";
      setText("[data-monitor-overview-backlog]", backlogLabel);
      setText("[data-monitor-overview-delay]", delayLabel);
      const metrics = overview?.querySelectorAll(".monitor-health-metric");
      if (metrics && metrics.length === 5) {
        metrics[0].dataset.tone = !targets.length
          ? "neutral"
          : failedAccounts > 0
            ? "orange"
            : "green";
        metrics[1].dataset.tone = !targets.length
          ? "neutral"
          : floodCount > 0
            ? "red"
            : "green";
        metrics[2].dataset.tone = !targets.length
          ? "neutral"
          : backlogCount > 0
            ? "orange"
            : "green";
        const delayTone = !targets.length
          ? "neutral"
          : maxDelay >= 3600
            ? "red"
            : maxDelay >= 300
              ? "orange"
              : "green";
        metrics[4].dataset.tone = delayTone;
        const labels = [
          `失败账号 ${failedAccounts} 个`,
          `FloodWait ${floodCount} 个`,
          `积压消息 ${backlogLabel}，涉及 ${backlogCount} 个目标`,
          "",
          `最长采集延迟 ${delayLabel}`,
        ];
        metrics.forEach((metric, index) => {
          if (labels[index]) {
            metric.setAttribute("aria-label", labels[index]);
          }
        });
      }
    };

    const renderOverviewState = (targets, status, center) => {
      if (!overviewState) {
        return;
      }
      const targetItems = Array.isArray(targets) ? targets : null;
      const summary = center?.summary || {};
      const failedDeliveries = Number(summary.failed_deliveries) || 0;
      const queuedDeliveries = Number(summary.queued_deliveries) || 0;
      const targetAttention = targetItems
        ? targetItems.filter((target) =>
          target.flood_wait || target.backlog_detected || Number(target.consecutive_failures) > 0
        ).length
        : null;
      setText(
        "[data-monitor-overview-delivery]",
        center?.summary ? failedDeliveries : "—",
      );
      const deliveryMetric = document.querySelector("[data-monitor-overview-delivery]");
      if (deliveryMetric) {
        const metric = deliveryMetric.closest(".monitor-health-metric");
        metric.dataset.tone =
          !center?.summary
            ? "orange"
            : failedDeliveries > 0
              ? "red"
              : queuedDeliveries > 0
                ? "orange"
                : "green";
        metric.setAttribute(
          "aria-label",
          center?.summary
            ? `通知投递失败 ${failedDeliveries} 条，等待投递 ${queuedDeliveries} 条`
            : "通知投递状态不可用",
        );
      }
      const unavailable = !targetItems || !status || !center?.summary;
      const notEnabled = !unavailable && targetItems.length === 0;
      const attention = unavailable ||
        targetAttention > 0 ||
        failedDeliveries > 0 ||
        queuedDeliveries > 0 ||
        Boolean(status?.last_error);
      overviewState.className = unavailable
        ? "badge badge-neutral"
        : attention
          ? "badge badge-orange"
          : notEnabled
            ? "badge badge-neutral"
            : "badge badge-green";
      overviewState.textContent = unavailable
        ? "部分不可用"
        : attention
          ? "需关注"
          : notEnabled
            ? "未启用"
            : "采集正常";
      setText(
        "[data-monitor-overview-summary]",
        unavailable
          ? "部分健康数据暂时不可用；已有明细保留，请按下方原因处理。"
          : attention
            ? [
              `有 ${targetAttention || 0} 个采集目标需要关注`,
              failedDeliveries ? `${failedDeliveries} 条通知投递失败` : "",
              queuedDeliveries ? `${queuedDeliveries} 条通知等待投递` : "",
            ].filter(Boolean).join("，") + "。"
            : notEnabled
              ? "尚未启用采集目标；当前没有可核验的可采集状态，请先创建监控规则。"
              : "账号调度、采集目标和通知投递均未发现异常。",
      );
      overview?.toggleAttribute("aria-busy", loading);
    };

    const renderAccounts = (accountStates) => {
      if (!accountBody) {
        return;
      }
      const accountMap = accountMapFrom(accounts);
      accountBody.replaceChildren();
      const priority = (item) => Number(Boolean(item.flood_wait || item.consecutive_failures > 0));
      accountStates.slice().sort((a, b) => priority(b) - priority(a)).forEach((item) => {
        const account = accountMap.get(Number(item.account_id));
        const row = document.createElement("tr");
        appendCell(row, account ? accountLabel(account) : `账号 ${item.account_id}`);
        const nextRun = item.next_collection_at
          ? new Date(item.next_collection_at).getTime()
          : 0;
        let state = element("span", "badge badge-neutral", "等待调度");
        if (item.running) {
          state = element("span", "badge badge-blue", "采集处理中");
        } else if (item.flood_wait || nextRun > Date.now()) {
          state = element("span", "badge badge-red", "退避中");
        } else if (Number(item.consecutive_failures) > 0) {
          state = element("span", "badge badge-red", "需关注");
        }
        appendCell(row, state);
        appendCell(
          row,
          `${Number(item.processed_targets) || 0} / ${Number(item.target_count) || 0}`,
        );
        appendCell(row, Number(item.queued_targets) || 0);
        appendCell(row, item.next_collection_at ? formatDate(item.next_collection_at) : "立即");
        appendCell(
          row,
          Number(item.consecutive_failures)
            ? element("span", "badge badge-red", String(item.consecutive_failures))
            : element("span", "badge badge-blue", "0"),
        );
        appendCell(
          row,
          item.last_error
            ? element("span", "badge badge-red", collectionErrorCopy(item.last_error))
            : "—",
        );
        accountBody.append(row);
      });
      accountWrap?.toggleAttribute("hidden", accountStates.length === 0);
      accountEmpty?.toggleAttribute("hidden", accountStates.length > 0);
      if (accountState) {
        const running = accountStates.some((item) => item.running);
        const attention = accountStates.some((item) =>
          item.flood_wait || item.consecutive_failures > 0);
        accountState.className = attention
          ? "badge badge-red"
          : running
            ? "badge badge-blue"
            : "badge badge-neutral";
        accountState.textContent = attention
          ? "需关注"
          : running
            ? "运行中"
            : accountStates.length
              ? "等待调度"
              : "无账号";
      }
    };

    const renderListeners = (listeners) => {
      if (!listenerBody) {
        return;
      }
      const accountMap = accountMapFrom(accounts);
      listenerBody.replaceChildren();
      listeners.forEach((listener) => {
        const account = accountMap.get(Number(listener.account_id));
        const row = document.createElement("tr");
        appendCell(row, account ? accountLabel(account) : `账号 ${listener.account_id}`);
        appendCell(row, listener.connected
          ? element("span", "badge badge-blue", "已连接")
          : element("span", "badge badge-red", "未连接"));
        appendCell(row, `${Number(listener.events_observed) || 0} 次`);
        appendCell(
          row,
          `${Number(listener.disconnections) || 0} 次断开 · ${Number(listener.gap_recovery_count) || 0} 次补漏`,
        );
        appendCell(row, listener.last_event_at ? formatDate(listener.last_event_at) : "—");
        appendCell(row, listenerErrorCopy(listener.last_error));
        listenerBody.append(row);
      });
      listenerWrap?.toggleAttribute("hidden", listeners.length === 0);
      listenerEmpty?.toggleAttribute("hidden", listeners.length > 0);
      if (listenerState) {
        const disconnected = listeners.some((listener) => !listener.connected);
        listenerState.className = disconnected ? "badge badge-red" : "badge badge-blue";
        listenerState.textContent = disconnected
          ? "需关注"
          : listeners.length
            ? "正常"
            : "等待连接";
      }
    };

    const batchStatusLabel = (status) => ({
      completed: "已完成",
      partial: "部分成功",
      failed: "失败",
      failure_window: "失败窗口",
    }[status] || status || "未知");

    const timelineStateLabel = (state) => ({
      healthy: "正常",
      degraded: "需关注",
      unavailable: "失败",
      not_applicable: "未发生",
    }[state] || "未知");

    const renderBatchFacts = (detail, edge) => {
      if (!batchFacts) {
        return;
      }
      const account = accountMapFrom(accounts).get(Number(detail.account_id));
      const facts = [
        ["账号", account ? accountLabel(account) : `账号 ${detail.account_id}`],
        ["会话", `${detail.peer_title || peerLabels[detail.peer_type] || detail.peer_type} · ${detail.peer_id}`],
        ["来源", detail.source || "未记录"],
        ["状态", batchStatusLabel(detail.status)],
        ["读取范围", `checkpoint ${detail.checkpoint_before} → ${detail.checkpoint_after}`],
        ["当前 Checkpoint", detail.checkpoint_current === null || detail.checkpoint_current === undefined
          ? "当前没有该会话的 checkpoint；目标可能已移除，历史批次仍保留"
          : `当前账本 ${detail.checkpoint_current}；${Number(detail.checkpoint_current) === Number(detail.checkpoint_after)
            ? "与该批次结束位置一致"
            : Number(detail.checkpoint_current) > Number(detail.checkpoint_after)
              ? "之后已有新批次推进"
              : "当前账本落后于该批次，需检查重放或修复状态"}`],
        ["读取结果", `${detail.fetched_count} 条消息 · ${detail.event_count} 个证据事件 · ${detail.inserted_count} 条新投影`],
        ["证据序列", detail.evidence_first_sequence || detail.evidence_last_sequence
          ? `${detail.evidence_first_sequence} — ${detail.evidence_last_sequence}`
          : "本批次没有证据事件"],
        ["索引快照", detail.index_detail || "未记录"],
        ["当前监听", edge.listener_connected
          ? "已连接；这是当前状态，不代表批次执行时点"
          : listenerErrorCopy(edge.listener_error || "listener disconnected")],
        ["内容哈希", detail.payload_sha256 || "未记录"],
      ];
      batchFacts.replaceChildren(...facts.map(([label, value]) => {
        const group = document.createElement("div");
        group.append(element("dt", "", label), element("dd", "", value));
        return group;
      }));
    };

    const renderBatchTimeline = (items) => {
      if (!batchTimeline) {
        return;
      }
      batchTimeline.replaceChildren(...(items || []).map((item) => {
        const line = document.createElement("li");
        line.className = "collection-timeline-item";
        line.dataset.state = item.state || "not_applicable";
        line.dataset.phase = item.code || "unknown";
        const marker = element("span", "collection-timeline-marker");
        marker.setAttribute("aria-hidden", "true");
        const copy = element("div", "collection-timeline-copy");
        const heading = element("div", "collection-timeline-heading");
        heading.append(
          element("strong", "", item.label || "阶段"),
          element("time", "", item.at ? formatDate(item.at) : timelineStateLabel(item.state)),
        );
        copy.append(heading, element("p", "", item.detail || "未记录"));
        line.append(marker, copy);
        return line;
      }));
    };

    const openBatch = async (batchID, trigger) => {
      if (!batchDialog || !batchID) {
        return;
      }
      showNotice(batchError);
      if (batchTitle) {
        batchTitle.textContent = `批次 ${batchID}`;
      }
      if (batchSummary) {
        batchSummary.textContent = "正在读取真实采集记录...";
      }
      batchFacts?.replaceChildren();
      batchTimeline?.replaceChildren();
      batchAlerts?.replaceChildren();
      batchAlertsWrap?.toggleAttribute("hidden", true);
      if (typeof batchDialog.showModal === "function") {
        batchDialog.showModal();
      } else {
        batchDialog.setAttribute("open", "");
      }
      if (trigger) {
        trigger.disabled = true;
      }
      try {
        const payload = await api(`/api/v1/monitor/batches/${encodeURIComponent(batchID)}`);
        const detail = payload?.batch || payload || {};
        const edge = payload?.edge || {};
        if (batchTitle) {
          batchTitle.textContent = `批次 ${detail.batch_id || batchID}`;
        }
        if (batchSummary) {
          batchSummary.textContent = `${batchStatusLabel(detail.status)} · ${formatDate(detail.started_at)} — ${formatDate(detail.finished_at)}`;
        }
        renderBatchFacts(detail, edge);
        renderBatchTimeline(detail.timeline);
        const alerts = Array.isArray(detail.alerts) ? detail.alerts : [];
        batchAlertsWrap?.toggleAttribute("hidden", alerts.length === 0);
        if (batchAlerts) {
          batchAlerts.replaceChildren(...alerts.map((alert) => {
            const item = document.createElement("div");
            item.className = "business-list-item";
            const heading = element("div", "business-list-heading");
            heading.append(
              element("strong", "", `${alert.rule_name || "监控规则"} v${alert.rule_version || "?"}`),
              element("span", "badge badge-neutral", alert.delivery_state === "failed"
                ? "通知失败"
                : alert.delivery_state === "queued"
                  ? "等待投递"
                  : alert.delivery_state === "delivered"
                    ? "通知已投递"
                    : "无投递记录"),
            );
            item.append(
              heading,
              element("p", "", `告警 #${alert.id} · 消息 ${alert.message_id} · ${alert.severity || "medium"} · ${alert.state}`),
              element("small", "", alert.delivery_error || `${Number(alert.delivery_attempts) || 0} 次投递尝试`),
            );
            return item;
          }));
        }
      } catch (requestError) {
        if (batchSummary) {
          batchSummary.textContent = "批次详情读取失败";
        }
        showNotice(batchError, requestError.message, true);
      } finally {
        if (trigger) {
          trigger.disabled = false;
        }
      }
    };

    batchDialog?.querySelectorAll("[data-collection-batch-close]").forEach((button) => {
      button.addEventListener("click", () => batchDialog.close());
    });
    healthBody?.addEventListener("click", (event) => {
      const button = event.target.closest("[data-batch-detail]");
      if (button) {
        openBatch(button.dataset.batchDetail, button);
      }
    });

    const load = async () => {
      if (loading) {
        return;
      }
      loading = true;
      overview?.setAttribute("aria-busy", "true");
      refresh.disabled = true;
      showNotice(notice);
      try {
        const [
          rulesResult,
          alertsResult,
          statusResult,
          targetsResult,
          accountsResult,
          centerResult,
        ] = await Promise.allSettled([
          api("/api/v1/monitor/rules?enabled=true"),
          api("/api/v1/monitor/alerts?state=pending&limit=5"),
          api("/api/v1/monitor/status"),
          api("/api/v1/monitor/targets"),
          loadAccounts(),
          api("/api/v1/monitor/notifications"),
        ]);
        accounts = accountsResult.status === "fulfilled" ? accountsResult.value : [];
        const rules = rulesResult.status === "fulfilled" &&
          Array.isArray(rulesResult.value?.items) ? rulesResult.value.items : [];
        const alerts = alertsResult.status === "fulfilled" &&
          Array.isArray(alertsResult.value?.items) ? alertsResult.value.items : [];
        const targets = targetsResult.status === "fulfilled" &&
          Array.isArray(targetsResult.value?.items) ? targetsResult.value.items : [];
        const center = centerResult.status === "fulfilled" ? centerResult.value : null;
        const status = statusResult.status === "fulfilled" ? statusResult.value : null;
        const available = (result) => result.status === "fulfilled";
        const hideSection = (table, noItems, badge) => {
          table.hidden = true;
          noItems.hidden = true;
          if (badge) {
            badge.textContent = "读取失败";
            badge.className = "badge badge-neutral";
          }
        };
        if (available(rulesResult)) renderRules(rules);
        else hideSection(wrap, empty);
        if (available(targetsResult)) renderHealth(targets);
        else {
          hideSection(healthWrap, healthEmpty, healthState);
          for (const metric of [overviewAttention, overviewFlood, overviewBacklog, overviewDelay]) {
            metric.textContent = "—";
            const tile = metric.closest(".monitor-health-metric");
            tile.removeAttribute("aria-label");
            tile.dataset.tone = "neutral";
          }
          overviewAttentionCopy.textContent = "采集目标读取失败";
        }
        renderOverviewState(
          targetsResult.status === "fulfilled" ? targets : null,
          status,
          center,
        );
        setText("[data-monitor-rule-count]", available(rulesResult) ? rules.length : "—");
        setText("[data-monitor-pending-count]", center?.summary?.pending_alerts ?? "—");
        if (status) {
          createMonitorStatus(status, notice);
          renderAccounts(Array.isArray(status.accounts)
            ? status.accounts
            : []);
          renderListeners(Array.isArray(status.listeners)
            ? status.listeners
            : []);
        } else {
          setText("[data-monitor-state]", "读取失败");
          document.querySelector("[data-monitor-scheduler-facts]")?.querySelectorAll("dd")
            .forEach((fact) => { fact.textContent = "—"; });
          hideSection(accountWrap, accountEmpty, accountState);
          hideSection(listenerWrap, listenerEmpty, listenerState);
        }
        if (alertList) {
          alertList.replaceChildren(
            ...(alerts.length
              ? alerts.slice(0, 4).map(renderCompactAlert)
              : [createEmptyCopy(available(alertsResult) ? "当前没有待处理告警。" : "待处理告警读取失败。")]),
          );
        }
        const sectionErrors = [
          [rulesResult, "监控规则"],
          [alertsResult, "待处理告警"],
          [statusResult, "调度和监听状态"],
          [accountsResult, "账号名称"],
          [targetsResult, "采集目标"],
          [centerResult, "通知中心"],
        ]
          .filter(([result]) => result.status === "rejected")
          .map(([, label]) => label);
        renderOperationExplanation(explanation, sectionErrors.length ? {
          happened: "部分监控数据读取失败。",
          impact: sectionErrors.join("、"),
          trust: "仍有数值的项目来自本次读取。缺失的指标无法用于判断采集是否正常。",
          next: "点击“刷新状态”重新读取，持续失败时查看服务状态。",
        } : null);
      } catch (requestError) {
        showNotice(notice, requestError.message, true);
      } finally {
        loading = false;
        refresh.disabled = false;
        overview?.setAttribute("aria-busy", "false");
      }
    };

    refresh.addEventListener("click", load);
    document.querySelector("[data-monitor-run]")?.addEventListener("click", async (event) => {
      const button = event.currentTarget;
      button.disabled = true;
      showNotice(notice);
      try {
        const status = await api("/api/v1/monitor/run", {method: "POST", body: "{}"});
        createMonitorStatus(status, notice);
        showToast("监控任务已启动");
        window.setTimeout(load, 1500);
      } catch (requestError) {
        showNotice(notice, requestError.message, true);
      } finally {
        button.disabled = false;
      }
    });
    const batchParameter = new URLSearchParams(window.location.search).get("batch")?.trim() || "";
    load()
      .then(() => {
        if (batchParameter && batchParameter.length <= 128) {
          openBatch(batchParameter);
        }
      })
      .catch((requestError) => showNotice(notice, requestError.message, true));
    window.setInterval(() => {
      if (!document.hidden) {
        load();
      }
    }, 15000);
  };

  const initMonitorTasks = () => {
    const body = document.querySelector("[data-tasks-body]");
    if (!body) {
      return;
    }
    const wrap = document.querySelector("[data-tasks-wrap]");
    const empty = document.querySelector("[data-tasks-empty]");
    const error = document.querySelector("[data-tasks-error]");
    const channelBody = document.querySelector("[data-channel-list-body]");
    const channelError = document.querySelector("[data-channel-list-error]");
    const dialog = document.getElementById("monitor-rule-dialog");
    const form = document.querySelector("[data-monitor-rule-form]");
    const formNotice = document.querySelector("[data-monitor-rule-notice]");
    const dialogTitle = document.querySelector("[data-rule-dialog-title]");
    const accountSelect = document.querySelector("[data-monitor-account]");
    const chatSelect = document.querySelector("[data-monitor-chat]");
    const channelSelect = document.querySelector("[data-monitor-channel]");
    const previewButton = document.querySelector("[data-rule-preview]");
    const previewResults = document.querySelector("[data-rule-preview-results]");
    const previewSummary = document.querySelector("[data-rule-preview-summary]");
    const previewSamples = document.querySelector("[data-rule-preview-samples]");
    const historyDialog = document.getElementById("monitor-rule-history-dialog");
    const versionList = document.querySelector("[data-rule-version-list]");
    const historyError = document.querySelector("[data-rule-history-error]");
    const channelDialog = document.getElementById("notification-channel-dialog");
    const channelForm = document.querySelector("[data-notification-channel-form]");
    const channelNotice = document.querySelector("[data-notification-channel-notice]");
    let accounts = [];
    let channels = [];
    let chatRequest = 0;
    let editingRule = null;

    const loadChats = async () => {
      if (!chatSelect) {
        return;
      }
      const requestID = ++chatRequest;
      const accountID = Number(accountSelect?.value);
      fillSelect(chatSelect, [], "正在读取会话...");
      chatSelect.disabled = true;
      if (!Number.isFinite(accountID) || accountID <= 0) {
        fillSelect(chatSelect, [], "请选择在线账号");
        return;
      }
      try {
        const payload = await api(`/api/v1/accounts/${encodeURIComponent(accountID)}/chats?limit=100`);
        if (requestID !== chatRequest) {
          return;
        }
        const chats = Array.isArray(payload?.items) ? payload.items : [];
        fillSelect(chatSelect, chats.map((chat) => ({
          value: `${chat.type}:${chat.peer_id}:${chat.title || ""}`,
          label: `${chat.title || "未命名会话"} · ${peerLabels[chat.type] || chat.type}`,
        })), "请选择监听取话");
      } catch (requestError) {
        if (requestID === chatRequest) {
          fillSelect(chatSelect, [], "会话读取失败");
          showNotice(formNotice, requestError.message, true);
        }
      }
    };

    const renderRules = (rules) => {
      const accountMap = accountMapFrom(accounts);
      body.replaceChildren();
      rules.forEach((rule) => {
        const account = accountMap.get(Number(rule.account_id));
        const row = document.createElement("tr");
        const ruleIdentity = element("span", "business-cell-stack");
        ruleIdentity.append(
          element("strong", "", rule.name),
          element("small", "", `v${rule.version || 1} · 责任人 ${rule.owner || "未设置"}`),
        );
        appendCell(row, ruleIdentity);
        const peer = element("span", "business-cell-stack");
        peer.append(
          element("strong", "", rule.peer_title || peerLabels[rule.peer_type] || "会话"),
          element("small", "", `${account ? accountLabel(account) : `账号 ${rule.account_id}`} · ${peerLabels[rule.peer_type] || rule.peer_type}`),
        );
        appendCell(row, peer);
        const terms = element("span", "business-cell-stack");
        terms.append(element(
          "strong",
          "",
          Array.isArray(rule.keywords) && rule.keywords.length
            ? rule.keywords.join("、")
            : "全部消息",
        ));
        if (Array.isArray(rule.exclude_keywords) && rule.exclude_keywords.length) {
          terms.append(element("small", "", `排除：${rule.exclude_keywords.join("、")}`));
        }
        appendCell(row, terms);
        appendCell(row, rule.notification_channel_name || "站内通知");
        appendCell(row, formatDate(rule.updated_at));
        const toggle = document.createElement("input");
        toggle.type = "checkbox";
        toggle.checked = Boolean(rule.enabled);
        toggle.setAttribute("aria-label", `${rule.enabled ? "停用" : "启用"}规则 ${rule.name}`);
        toggle.addEventListener("change", async () => {
          toggle.disabled = true;
          try {
            await api(`/api/v1/monitor/rules/${encodeURIComponent(rule.id)}`, {
              method: "PUT",
              body: JSON.stringify({enabled: toggle.checked}),
            });
            showToast(toggle.checked ? "规则已启用" : "规则已停用");
            await load();
          } catch (requestError) {
            toggle.checked = !toggle.checked;
            showNotice(error, requestError.message, true);
          } finally {
            toggle.disabled = false;
          }
        });
        appendCell(row, toggle);
        const actions = element("span", "business-actions");
        const edit = element("button", "button button-secondary button-compact", "编辑");
        edit.type = "button";
        edit.addEventListener("click", () => openRuleDialog(rule));
        const history = element("button", "button button-secondary button-compact", "版本");
        history.type = "button";
        history.addEventListener("click", () => openRuleHistory(rule));
        const remove = element("button", "button button-danger-ghost button-compact", "删除");
        remove.type = "button";
        remove.addEventListener("click", async () => {
          if (!window.confirm(`删除监控规则“${rule.name}”？`)) {
            return;
          }
          remove.disabled = true;
          try {
            await api(`/api/v1/monitor/rules/${encodeURIComponent(rule.id)}`, {method: "DELETE"});
            showToast("监控规则已删除");
            await load();
          } catch (requestError) {
            showNotice(error, requestError.message, true);
          } finally {
            remove.disabled = false;
          }
        });
        actions.append(edit, history, remove);
        appendCell(row, actions);
        body.append(row);
      });
      wrap?.toggleAttribute("hidden", rules.length === 0);
      empty?.toggleAttribute("hidden", rules.length > 0);
      setText("[data-task-count]", rules.length);
      setText("[data-task-enabled-count]", rules.filter((rule) => rule.enabled).length);
    };

    const renderChannels = (items, rules) => {
      const usage = new Map();
      rules.forEach((rule) => {
        const id = Number(rule.notification_channel_id);
        usage.set(id, (usage.get(id) || 0) + 1);
      });
      channelBody.replaceChildren();
      items.forEach((channel) => {
        const row = document.createElement("tr");
        const identity = element("span", "business-cell-stack");
        identity.append(
          element("strong", "", channel.name || "未命名渠道"),
          element("small", "", channel.kind === "in_app" ? "系统内置" : "Webhook"),
        );
        appendCell(row, identity);
        appendCell(row, channel.kind === "in_app" ? "站内通知" : "Webhook");
        const status = element(
          "span",
          `badge ${
            channel.configured && channel.enabled ? "badge-green" : "badge-red"
          }`,
          channel.configured
            ? channel.enabled ? "可用" : "已停用"
            : "配置缺失",
        );
        appendCell(row, status);
        appendCell(row, formatDate(channel.created_at));
        if (channel.kind === "in_app") {
          appendCell(row, "不可删除");
        } else {
          const references = usage.get(Number(channel.id)) || 0;
          const remove = element(
            "button",
            "button button-danger-ghost button-compact",
            references > 0 ? `使用中 · ${references}` : "删除",
          );
          remove.type = "button";
          remove.disabled = references > 0;
          remove.title = references > 0 ? "请先删除引用此渠道的监控规则" : "";
          remove.addEventListener("click", async () => {
            if (references > 0 ||
                !window.confirm(`删除通知渠道“${channel.name}”？`)) {
              return;
            }
            remove.disabled = true;
            try {
              await api(`/api/v1/monitor/channels/${encodeURIComponent(channel.id)}`, {
                method: "DELETE",
              });
              showToast("通知渠道已删除");
              await load();
            } catch (requestError) {
              showNotice(channelError, requestError.message, true);
            } finally {
              remove.disabled = false;
            }
          });
          appendCell(row, remove);
        }
        channelBody.append(row);
      });
      setText("[data-channel-count]", items.length);
    };

    const load = async () => {
      showNotice(error);
      showNotice(channelError);
      try {
        const [rulesPayload, channelPayload, accountItems] = await Promise.all([
          api("/api/v1/monitor/rules"),
          api("/api/v1/monitor/channels"),
          loadAccounts(),
        ]);
        accounts = accountItems;
        channels = Array.isArray(channelPayload?.items) ? channelPayload.items : [];
        const rules = Array.isArray(rulesPayload?.items) ? rulesPayload.items : [];
        renderRules(rules);
        renderChannels(channels, rules);
      } catch (requestError) {
        showNotice(error, requestError.message, true);
      }
    };

    const parseRuleTerms = (value) => String(value || "")
      .split(/[\n,，]+/)
      .map((item) => item.trim())
      .filter(Boolean);

    const resetRulePreview = () => {
      previewResults?.setAttribute("hidden", "");
      previewSamples?.replaceChildren();
      if (previewSummary) {
        previewSummary.textContent = "尚未预览";
      }
    };

    const renderRulePreview = (preview) => {
      if (!previewResults || !previewSamples) {
        return;
      }
      previewResults.removeAttribute("hidden");
      if (previewSummary) {
        previewSummary.textContent =
          `扫描 ${preview.scanned || 0} 条，命中 ${preview.matched || 0} 条，` +
          `排除 ${preview.excluded || 0} 条；仅展示最近样本。`;
      }
      const sections = [];
      const createSection = (title, items) => {
        if (!Array.isArray(items) || items.length === 0) {
          return;
        }
        const section = element("section", "rule-preview-section");
        section.append(element("h4", "", title));
        items.forEach((item) => {
          const sample = element("article", "rule-preview-sample");
          const meta = element(
            "small",
            "",
            [
              `#${item.message_id}`,
              item.sender || "未知发送者",
              item.matched_keyword ? `命中“${item.matched_keyword}”` : "",
              item.excluded_by ? `排除词“${item.excluded_by}”` : "",
            ].filter(Boolean).join(" · "),
          );
          sample.append(meta, element("p", "", item.text || "无文本内容"));
          section.append(sample);
        });
        sections.push(section);
      };
      createSection("命中样本", preview.samples);
      createSection("被排除样本", preview.excluded_items);
      if (sections.length === 0) {
        sections.push(element("p", "muted", "最近消息中没有符合当前规则的样本。"));
      }
      previewSamples.replaceChildren(...sections);
    };

    const openRuleDialog = (rule = null) => {
      if (!form || !dialog) {
        return;
      }
      editingRule = rule;
      form.reset();
      resetRulePreview();
      showNotice(formNotice);
      if (dialogTitle) {
        dialogTitle.textContent = rule ? "编辑规则" : "新建规则";
      }
      const onlineAccounts = accounts.filter(
        (account) => accountDisplayStatus(account).key === "online",
      );
      const accountChoices = rule ? accounts : onlineAccounts;
      fillSelect(accountSelect, accountChoices.map((account) => ({
        value: String(account.id),
        label: `${accountLabel(account)} · ${formatPhone(account.phone_number)}`,
      })), accountChoices.length ? "请选择账号" : "没有可用账号");
      fillSelect(channelSelect, channels
        .filter((channel) => channel.enabled)
        .map((channel) => ({
          value: String(channel.id),
          label: channel.name,
        })), "请选择通知渠道");
      if (rule) {
        form.elements.namedItem("name").value = rule.name || "";
        form.elements.namedItem("keywords").value =
          Array.isArray(rule.keywords) ? rule.keywords.join("\n") : "";
        form.elements.namedItem("exclude_keywords").value =
          Array.isArray(rule.exclude_keywords) ? rule.exclude_keywords.join("\n") : "";
        form.elements.namedItem("owner").value = rule.owner || "";
        form.elements.namedItem("cooldown_seconds").value = String(rule.cooldown_seconds || 0);
        form.elements.namedItem("notification_channel_id").value =
          String(rule.notification_channel_id || 1);
        form.elements.namedItem("account_id").value = String(rule.account_id || "");
        const peerValue = [
          rule.peer_type,
          String(rule.peer_id),
          rule.peer_title || "",
        ].join(":");
        fillSelect(chatSelect, [{
          value: peerValue,
          label: `${rule.peer_title || peerLabels[rule.peer_type] || "会话"} · ${
            peerLabels[rule.peer_type] || rule.peer_type
          }`,
        }], "当前监听取话");
        chatSelect.value = peerValue;
      } else {
        fillSelect(chatSelect, [], "请选择账号");
        if (accountSelect?.options.length > 1) {
          accountSelect.selectedIndex = 1;
          loadChats();
        }
      }
      dialog.showModal();
    };

    const openRuleHistory = async (rule) => {
      if (!historyDialog || !versionList) {
        return;
      }
      versionList.replaceChildren(element("p", "muted", "正在读取版本历史..."));
      showNotice(historyError);
      historyDialog.showModal();
      try {
        const payload = await api(
          `/api/v1/monitor/rules/${encodeURIComponent(rule.id)}/versions`,
        );
        const versions = Array.isArray(payload?.items) ? payload.items : [];
        if (versions.length === 0) {
          versionList.replaceChildren(element("p", "muted", "暂无版本记录。"));
          return;
        }
        versionList.replaceChildren(...versions.map((version) => {
          const item = element("article", "rule-version-item");
          const header = element("div", "rule-version-header");
          header.append(
            element("strong", "", `版本 ${version.version}`),
            element(
              "span",
              `badge ${version.enabled ? "badge-green" : "badge-neutral"}`,
              version.enabled ? "启用" : "停用",
            ),
          );
          const terms = Array.isArray(version.keywords) && version.keywords.length
            ? `关键词：${version.keywords.join("、")}`
            : "关键词：全部消息";
          const excludes = Array.isArray(version.exclude_keywords) &&
            version.exclude_keywords.length
            ? `排除：${version.exclude_keywords.join("、")}`
            : "排除：无";
          item.append(
            header,
            element("small", "", `操作者 ${version.actor || "system"} · ${formatDate(version.created_at)}`),
            element("p", "", terms),
            element("p", "", excludes),
            element("p", "", `责任人：${version.owner || "未设置"}`),
          );
          return item;
        }));
      } catch (requestError) {
        versionList.replaceChildren();
        showNotice(historyError, requestError.message, true);
      }
    };

    document.querySelectorAll("[data-task-create]").forEach((button) => {
      button.addEventListener("click", () => openRuleDialog());
    });
    document.querySelectorAll("[data-monitor-rule-close]").forEach((button) => {
      button.addEventListener("click", () => {
        dialog?.close();
        editingRule = null;
      });
    });
    document.querySelectorAll("[data-rule-history-close]").forEach((button) => {
      button.addEventListener("click", () => historyDialog?.close());
    });
    document.querySelectorAll("[data-channel-create]").forEach((button) => {
      button.addEventListener("click", () => {
        channelForm?.reset();
        showNotice(channelNotice);
        channelDialog?.showModal();
      });
    });
    document.querySelectorAll("[data-notification-channel-close]").forEach((button) => {
      button.addEventListener("click", () => channelDialog?.close());
    });
    channelForm?.addEventListener("submit", async (event) => {
      event.preventDefault();
      const submit = channelForm.querySelector("button[type='submit']");
      const data = new FormData(channelForm);
      submit?.setAttribute("disabled", "");
      showNotice(channelNotice);
      try {
        await api("/api/v1/monitor/channels", {
          method: "POST",
          body: JSON.stringify({
            name: String(data.get("name") || "").trim(),
            kind: "webhook",
            url: String(data.get("url") || "").trim(),
            secret: String(data.get("secret") || "").trim(),
          }),
        });
        channelDialog?.close();
        showToast("Webhook 通知渠道已添加");
        await load();
      } catch (requestError) {
        showNotice(channelNotice, requestError.message, true);
      } finally {
        submit?.removeAttribute("disabled");
      }
    });
    accountSelect?.addEventListener("change", loadChats);
    previewButton?.addEventListener("click", async () => {
      if (!form) {
        return;
      }
      const data = new FormData(form);
      const [peerType, peerID] = String(data.get("chat") || "").split(":");
      if (!peerType || !Number(peerID)) {
        showNotice(formNotice, "请先选择监听取话。", true);
        return;
      }
      previewButton.disabled = true;
      showNotice(formNotice);
      try {
        const preview = await api("/api/v1/monitor/rules/preview", {
          method: "POST",
          body: JSON.stringify({
            account_id: Number(data.get("account_id")),
            peer_type: peerType,
            peer_id: Number(peerID),
            keywords: parseRuleTerms(data.get("keywords")),
            exclude_keywords: parseRuleTerms(data.get("exclude_keywords")),
            limit: 10,
          }),
        });
        renderRulePreview(preview);
      } catch (requestError) {
        showNotice(formNotice, requestError.message, true);
      } finally {
        previewButton.disabled = false;
      }
    });
    form?.addEventListener("submit", async (event) => {
      event.preventDefault();
      const submit = form.querySelector("button[type='submit']");
      const data = new FormData(form);
      const [peerType, peerID, ...titleParts] = String(data.get("chat") || "").split(":");
      if (!peerType || !Number(peerID)) {
        showNotice(formNotice, "请选择监听取话。", true);
        return;
      }
      const keywords = parseRuleTerms(data.get("keywords"));
      const excludeKeywords = parseRuleTerms(data.get("exclude_keywords"));
      submit?.setAttribute("disabled", "");
      showNotice(formNotice);
      const payload = {
        name: String(data.get("name") || "").trim(),
        account_id: Number(data.get("account_id")),
        peer_type: peerType,
        peer_id: Number(peerID),
        peer_title: titleParts.join(":"),
        keywords,
        exclude_keywords: excludeKeywords,
        owner: String(data.get("owner") || "").trim(),
        cooldown_seconds: Number(data.get("cooldown_seconds")) || 0,
        notification_channel_id: Number(data.get("notification_channel_id")),
      };
      try {
        if (editingRule) {
          await api(`/api/v1/monitor/rules/${encodeURIComponent(editingRule.id)}`, {
            method: "PUT",
            body: JSON.stringify(payload),
          });
        } else {
          await api("/api/v1/monitor/rules", {
            method: "POST",
            body: JSON.stringify(payload),
          });
        }
        dialog?.close();
        showToast(editingRule ? "监控规则已更新" : "监控规则已创建");
        editingRule = null;
        await load();
      } catch (requestError) {
        showNotice(formNotice, requestError.message, true);
      } finally {
        submit?.removeAttribute("disabled");
      }
    });
    load();
  };

  const initAlerts = () => {
    const list = document.querySelector("[data-alerts-list]");
    if (!list) {
      return;
    }
    const empty = document.querySelector("[data-alerts-empty]");
    const error = document.querySelector("[data-alerts-error]");
    const limitNotice = document.querySelector("[data-alert-limit-notice]");
    const state = document.querySelector("[data-alert-state]");
    const delivery = document.querySelector("[data-alert-delivery]");
    const dialog = document.querySelector("#alert-action-dialog");
    const actionForm = document.querySelector("[data-alert-action-form]");
    const actionSelect = document.querySelector("[data-alert-action]");
    const actionSummary = document.querySelector("[data-alert-action-summary]");
    const actionNotice = document.querySelector("[data-alert-action-notice]");
    const severityField = document.querySelector("[data-alert-severity-field]");
    const assigneeField = document.querySelector("[data-alert-assignee-field]");
    const historyDialog = document.querySelector("#alert-history-dialog");
    const historyList = document.querySelector("[data-alert-history-list]");
    const historyError = document.querySelector("[data-alert-history-error]");
    const historyTitle = document.querySelector("[data-alert-history-title]");
    const queryParams = new URLSearchParams(window.location.search);
    const requestedAlertID = Number(queryParams.get("alert"));
    const requestedState = queryParams.get("state");
    if (state && ["pending", "acknowledged", "resolved", ""].includes(requestedState)) {
      state.value = requestedState;
    }
    const requestedDelivery = queryParams.get("delivery");
    if (delivery && ["queued", "failed", "delivered", ""].includes(requestedDelivery)) {
      delivery.value = requestedDelivery;
    }

    const stateMeta = (value) => ({
      pending: { label: "待处理", className: "badge-red", action: "acknowledge" },
      acknowledged: { label: "处理中", className: "badge-blue", action: "resolve" },
      resolved: { label: "已解决", className: "badge-neutral", action: "reopen" },
    }[value] || { label: value || "未知", className: "badge-neutral", action: "note" });
    const severityMeta = (value) => ({
      low: { label: "低", className: "badge-neutral" },
      medium: { label: "中", className: "badge-blue" },
      high: { label: "高", className: "badge-red" },
      critical: { label: "严重", className: "badge-red" },
    }[value] || { label: value || "未分级", className: "badge-neutral" });
    const syncActionFields = () => {
      const action = actionSelect?.value;
      severityField?.toggleAttribute("hidden", action !== "set_severity");
      assigneeField?.toggleAttribute("hidden", action !== "assign");
    };

    const actionLabels = {
      created: "告警创建",
      acknowledged: "确认处理",
      assigned: "分派负责人",
      severity_changed: "调整严重度",
      noted: "添加备注",
      resolved: "标记已解决",
      reopened: "重新打开",
    };
    const historyStateLabels = {
      pending: "待处理",
      acknowledged: "处理中",
      resolved: "已解决",
    };
    const renderHistory = (events, alert) => {
      const items = Array.isArray(events) ? events : [];
      if (historyTitle) {
        historyTitle.textContent = `${alert.rule_name || "监控规则"} · 历史`;
      }
      if (items.length === 0) {
        const empty = element("p", "business-empty-copy", "这条告警还没有可显示的处理记录。");
        historyList?.replaceChildren(empty);
        return;
      }
      historyList?.replaceChildren(...items.map((event) => {
        const item = element("article", "rule-version-item");
        const header = element("div", "rule-version-header");
        header.append(
          element("strong", "", actionLabels[event.action] || event.action || "处理记录"),
          element("small", "", formatDate(event.created_at)),
        );
        const state = event.previous_state === event.next_state
          ? historyStateLabels[event.previous_state] || event.previous_state || "未知"
          : `${historyStateLabels[event.previous_state] || event.previous_state || "未知"} → ${
            historyStateLabels[event.next_state] || event.next_state || "未知"
          }`;
        item.append(
          header,
          element("p", "", `状态：${state}`),
          element("small", "", `操作人：${event.actor || "系统"}${event.note ? ` · ${event.note}` : ""}`),
        );
        return item;
      }));
    };
    const openHistory = async (alert) => {
      if (!historyDialog) {
        return;
      }
      if (historyTitle) {
        historyTitle.textContent = `${alert.rule_name || "监控规则"} · 历史`;
      }
      showNotice(historyError);
      historyList?.replaceChildren(element("p", "business-empty-copy", "正在读取处理记录..."));
      historyDialog.showModal();
      try {
        const payload = await api(
          `/api/v1/monitor/alerts/${encodeURIComponent(alert.id)}/events?limit=100`,
        );
        renderHistory(payload?.items, alert);
      } catch (requestError) {
        historyList?.replaceChildren();
        showNotice(historyError, requestError.message, true);
      }
    };

    const renderAlertCard = (alert) => {
      const card = element("article", "business-list-item");
      card.id = `alert-${Number(alert.id)}`;
      card.dataset.alertId = String(alert.id);
      const icon = element("span", "business-row-icon business-row-icon-alert");
      icon.append(element("span", "icon icon-bell-ring"));
      const copy = element("span", "business-list-copy");
      const heading = element("span", "business-list-heading");
      const currentState = stateMeta(alert.state);
      const severity = severityMeta(alert.severity);
      heading.append(
        element(
          "strong",
          "",
          `${alert.rule_name || "监控规则"}${alert.rule_version ? ` · v${alert.rule_version}` : ""}`,
        ),
        element("span", `badge ${severity.className}`, severity.label),
        element("span", `badge ${currentState.className}`, currentState.label),
      );
      copy.append(
        heading,
        element("p", "", alert.message_preview || "监控命中"),
        element("small", "", `${alert.peer_title || "会话"} · ${alert.notification_channel_name || "站内通知"} · ${formatDate(alert.created_at)}${alert.matched_keyword ? ` · 命中 ${alert.matched_keyword}` : ""}`),
        element("small", "", `负责人：${alert.assigned_to || "未分派"}${alert.resolved_by ? ` · 解决人：${alert.resolved_by} · ${formatDate(alert.resolved_at)}` : alert.acknowledged_by ? ` · 确认人：${alert.acknowledged_by}` : ""}`),
        element("small", "", alert.delivery_state === "delivered"
          ? `投递成功 · ${formatDate(alert.delivery_at)}`
          : alert.delivery_state === "queued"
            ? `等待投递 · 第 ${Number(alert.delivery_attempts) || 0} 次尝试${
              alert.delivery_next_attempt_at
                ? ` · 下次 ${formatDate(alert.delivery_next_attempt_at)}`
                : ""
            }`
            : alert.delivery_state === "failed"
              ? `投递失败${alert.delivery_error ? ` · ${alert.delivery_error}` : ""}`
              : "无投递记录"),
      );
      card.append(icon, copy);
      const processButton = element("button", "button button-secondary button-compact", "处理告警");
      const source = element("details", "case-source-chain");
      source.append(element("summary", "", "证据来源"));
      const chain = element("ol");
      const original = element("a", "text-link", `原始消息 #${alert.message_id}`);
      original.href = `/accounts/${encodeURIComponent(alert.account_id)}/web?${new URLSearchParams({
        chat: `${alert.peer_type}:${alert.peer_id}`, message: String(alert.message_id),
      })}`;
      chain.append(element("li", "", `账号 ${alert.account_id}`),
        element("li", "", `会话 ${alert.peer_title || alert.peer_id}`));
      const message = element("li");
      message.append(original);
      const batch = element("li");
      batch.append(alert.batch_id ? batchTimelineLink(alert.batch_id) : "批次未记录");
      chain.append(message, element("li", "", `证据事件 ${alert.evidence_event_id || "未记录"}`),
        batch, element("li", "", `规则 #${alert.rule_id} · v${alert.rule_version}`),
        element("li", "", alert.delivery_id ? `通知投递 #${alert.delivery_id} · ${alert.notification_channel_name || "未记录渠道"}` : "无通知投递记录"));
      source.append(chain);
      copy.append(source);
      processButton.type = "button";
      processButton.addEventListener("click", () => {
        actionForm.reset();
        actionForm.elements.alert_id.value = String(alert.id);
        actionSelect.value = currentState.action;
        actionForm.elements.severity.value = alert.severity || "medium";
        actionForm.elements.assignee.value = alert.assigned_to || "";
        actionSummary.textContent = `${alert.rule_name || "监控规则"} · ${alert.message_preview || "监控命中"}`;
        showNotice(actionNotice);
        syncActionFields();
        dialog.showModal();
      });
      const historyButton = element("button", "button button-secondary button-compact", "历史");
      historyButton.type = "button";
      historyButton.addEventListener("click", () => openHistory(alert));
      const actions = element("span", "business-actions");
      actions.append(processButton, historyButton);
      card.append(actions);
      return card;
    };

    const load = async () => {
      showNotice(error);
      document.querySelectorAll(".business-list-item.is-targeted").forEach((item) => {
        item.classList.remove("is-targeted");
        item.removeAttribute("aria-current");
      });
      try {
        const query = new URLSearchParams({limit: "100"});
        if (state?.value) {
          query.set("state", state.value);
        }
        if (delivery?.value) {
          query.set("delivery_state", delivery.value);
        }
        const payload = await api(`/api/v1/monitor/alerts?${query}`);
        const items = Array.isArray(payload?.items) ? payload.items : [];
        const visibleItems = items.slice();
        const target = Number.isSafeInteger(requestedAlertID) && requestedAlertID > 0
          ? requestedAlertID
          : 0;
        if (target && !visibleItems.some((alert) => Number(alert.id) === target)) {
          try {
            visibleItems.unshift(await api(
              `/api/v1/monitor/alerts/${encodeURIComponent(target)}`,
            ));
          } catch (requestError) {
            if (requestError?.code !== "alert_not_found") {
              throw requestError;
            }
            showNotice(error, "告警不存在或已不可用。", true);
          }
        }
        list.replaceChildren(...visibleItems.map(renderAlertCard));
        list.toggleAttribute("hidden", visibleItems.length === 0);
        empty?.toggleAttribute("hidden", visibleItems.length > 0);
        setText("[data-alert-visible-count]", visibleItems.length);
        limitNotice?.toggleAttribute("hidden", items.length < 100);
        const targetCard = target
          ? list.querySelector(`[data-alert-id="${target}"]`)
          : null;
        if (targetCard) {
          targetCard.classList.add("is-targeted");
          targetCard.setAttribute("aria-current", "true");
          window.requestAnimationFrame(() => {
            targetCard.scrollIntoView({block: "center", behavior: "smooth"});
            targetCard.querySelector("button")?.focus({preventScroll: true});
          });
        }
      } catch (requestError) {
        showNotice(error, requestError.message, true);
      }
    };
    actionSelect?.addEventListener("change", syncActionFields);
    state?.addEventListener("change", load);
    delivery?.addEventListener("change", load);
    document.querySelectorAll("[data-alert-action-close]").forEach((button) => {
      button.addEventListener("click", () => dialog.close());
    });
    document.querySelectorAll("[data-alert-history-close]").forEach((button) => {
      button.addEventListener("click", () => historyDialog?.close());
    });
    actionForm?.addEventListener("submit", async (event) => {
      event.preventDefault();
      const data = new FormData(actionForm);
      const alertID = Number(data.get("alert_id"));
      const payload = {
        action: String(data.get("action") || ""),
        severity: String(data.get("severity") || ""),
        assignee: String(data.get("assignee") || "").trim(),
        note: String(data.get("note") || "").trim(),
      };
      const submit = actionForm.querySelector('button[type="submit"]');
      submit.disabled = true;
      showNotice(actionNotice);
      try {
        await api(`/api/v1/monitor/alerts/${encodeURIComponent(alertID)}`, {
          method: "PATCH",
          body: JSON.stringify(payload),
        });
        dialog.close();
        showToast("告警处理状态已更新");
        await load();
      } catch (requestError) {
        showNotice(actionNotice, requestError.message, true);
      } finally {
        submit.disabled = false;
      }
    });
    state?.addEventListener("change", load);
    document.querySelector("[data-alerts-refresh]")?.addEventListener("click", load);
    load();
  };

  const initMessages = () => {
    const form = document.querySelector("[data-message-filter]");
    if (!form) {
      return;
    }
    const body = document.querySelector("[data-messages-body]");
    const wrap = document.querySelector("[data-messages-wrap]");
    const empty = document.querySelector("[data-messages-empty]");
    const pagination = document.querySelector("[data-messages-pagination]");
    const error = document.querySelector("[data-messages-index-error]");
    const accountSelect = document.querySelector("[data-message-account]");
    const viewOwner = document.querySelector("[data-message-view-owner]")?.dataset.messageViewOwner || "local";
    const viewSelect = document.querySelector("[data-message-view-select]");
    const viewName = document.querySelector("[data-message-view-name]");
    const viewSave = document.querySelector("[data-message-view-save]");
    const viewDelete = document.querySelector("[data-message-view-delete]");
    const densitySelect = document.querySelector("[data-message-density]");
    const indexState = document.querySelector("[data-search-index-state]");
    const indexError = document.querySelector("[data-search-index-error]");
    const rebuildButton = document.querySelector("[data-search-index-rebuild]");
    const storageKey = `telenexus.messages.views.v1:${viewOwner}`;
    const sessionKey = `telenexus.messages.last-filter.v1:${viewOwner}`;
    const densityKey = `telenexus.messages.density.v1:${viewOwner}`;
    let offset = 0;
    let total = 0;
    let requestID = 0;
    let activeSearch = null;
    let accounts = [];
    let savedViews = [];
    const limit = 50;

    const loadSavedViews = () => {
      try {
        const parsed = JSON.parse(window.localStorage.getItem(storageKey) || "[]");
        savedViews = Array.isArray(parsed)
          ? parsed
            .filter((view) => view && typeof view.name === "string" && view.filter)
            .slice(0, 12)
          : [];
      } catch {
        savedViews = [];
      }
      viewSelect?.replaceChildren(
        element("option", "", "选择视图"),
        ...savedViews.map((view, index) => {
          const option = element("option", "", view.name);
          option.value = String(index);
          return option;
        }),
      );
      if (viewSelect) {
        viewSelect.value = "";
      }
      if (viewDelete) {
        viewDelete.disabled = true;
      }
    };

    const persistSavedViews = () => {
      try {
        window.localStorage.setItem(storageKey, JSON.stringify(savedViews.slice(0, 12)));
      } catch {
        showToast("浏览器无法保存筛选视图");
      }
    };

    const filterState = () => {
      const data = new FormData(form);
      return {
        q: String(data.get("q") || "").trim().slice(0, 100),
        account_id: String(data.get("account_id") || ""),
        peer_id: String(data.get("peer_id") || ""),
        sender: String(data.get("sender") || "").trim(),
        period: String(data.get("period") || ""),
        peer_type: String(data.get("peer_type") || ""),
        from: String(data.get("from") || ""),
        to: String(data.get("to") || ""),
      };
    };

    const applyFilterState = (filter) => {
      if (!filter || typeof filter !== "object") {
        return;
      }
      for (const key of ["q", "account_id", "peer_type", "peer_id", "sender", "period", "from", "to"]) {
        const field = form.elements.namedItem(key);
        if (field) {
          field.value = String(filter[key] || "");
        }
      }
    };

    const applyDensity = (value) => {
      const density = value === "compact" ? "compact" : "standard";
      if (densitySelect) {
        densitySelect.value = density;
      }
      if (wrap) {
        wrap.dataset.density = density;
      }
    };

    const restoreDensity = () => {
      let density = "standard";
      try {
        density = window.localStorage.getItem(densityKey) || "standard";
      } catch {
        // Local storage may be disabled by the browser.
      }
      applyDensity(density);
    };

    const renderHighlightedText = (value, query) => {
      const text = String(value || "空消息");
      const needle = String(query || "").trim();
      const preview = element("span", "business-message-preview");
      if (!needle) {
        preview.textContent = text;
        return preview;
      }
      const lowerText = text.toLocaleLowerCase();
      const lowerNeedle = needle.toLocaleLowerCase();
      let cursor = 0;
      let match = lowerText.indexOf(lowerNeedle);
      if (match < 0) {
        preview.textContent = text;
        return preview;
      }
      while (match >= 0) {
        if (match > cursor) {
          preview.append(document.createTextNode(text.slice(cursor, match)));
        }
        preview.append(element("mark", "", text.slice(match, match + needle.length)));
        cursor = match + needle.length;
        match = lowerText.indexOf(lowerNeedle, cursor);
      }
      if (cursor < text.length) {
        preview.append(document.createTextNode(text.slice(cursor)));
      }
      return preview;
    };

    const rememberSessionFilter = () => {
      try {
        window.sessionStorage.setItem(sessionKey, JSON.stringify({
          ...filterState(),
          offset: Math.max(0, Math.floor(offset / limit) * limit),
        }));
      } catch {
        // Session storage may be disabled by the browser.
      }
    };

    const restoreSessionFilter = () => {
      try {
        const parsed = JSON.parse(window.sessionStorage.getItem(sessionKey) || "null");
        applyFilterState(parsed);
        const restoredOffset = Number(parsed?.offset);
        offset = Number.isSafeInteger(restoredOffset) && restoredOffset >= 0
          ? Math.floor(restoredOffset / limit) * limit
          : 0;
      } catch {
        window.sessionStorage.removeItem(sessionKey);
        offset = 0;
      }
    };

    const renderIndexHealth = (health) => {
      const healthy = health?.status === "healthy" && health?.integrity_ok;
      const missing = Number(health?.missing_count) || 0;
      const orphans = Number(health?.orphan_count) || 0;
      const deleted = Number(health?.deleted_indexed_count) || 0;
      if (indexState) {
        indexState.className = healthy ? "badge badge-blue" : "badge badge-red";
        indexState.textContent = healthy ? "索引一致" : "需要重建";
      }
      setText("[data-search-index-searchable]", Number(health?.searchable_count) || 0);
      setText("[data-search-index-documents]", Number(health?.document_count) || 0);
      setText("[data-search-index-missing]", Number(health?.missing_count) || 0);
      setText("[data-search-index-orphans]", Number(health?.orphan_count) || 0);
      setText("[data-search-index-deleted]", Number(health?.deleted_indexed_count) || 0);
      setText("[data-search-index-checked]", formatDate(health?.checked_at));
      setText(
        "[data-search-index-rebuilt]",
        health?.last_rebuilt_at
          ? `${formatDate(health.last_rebuilt_at)} · 第 ${Number(health.rebuild_count) || 0} 次`
          : "尚未重建",
      );
      const detail = health?.integrity_error || health?.last_rebuild_error || "";
      showNotice(
        indexError,
        detail || (healthy ? "" : "全文索引与消息投影不一致；可按下方说明处理。"),
        !healthy,
      );
      const explanation = document.querySelector("[data-search-index-explanation]");
      if (healthy) {
        renderOperationExplanation(explanation);
        return;
      }
      renderOperationExplanation(explanation, {
        happened: detail || `索引检查发现 ${missing} 条缺失文档和 ${orphans} 条孤立文档。`,
        impact: `消息检索可能漏掉 ${missing} 条可搜索消息${
          orphans ? `，并有 ${orphans} 条索引记录找不到对应消息` : ""
        }${deleted ? `；另有 ${deleted} 条已删除消息仍保留索引文档` : ""}。`,
        trust: "追加式证据事件、原始消息和内容哈希不受全文索引问题影响；受影响的是检索投影，不是证据本身。",
        next: "确认异常数量后执行重建；重建只刷新全文索引，不会修改证据事件数量、正文、批次或内容哈希。",
        tone: "danger",
      });
    };

    const loadIndexHealth = async () => {
      try {
        renderIndexHealth(await api("/api/v1/search/health"));
      } catch (requestError) {
        if (indexState) {
          indexState.className = "badge badge-red";
          indexState.textContent = "状态不可用";
        }
        showNotice(indexError, requestError.message, true);
        renderOperationExplanation(
          document.querySelector("[data-search-index-explanation]"),
          {
            happened: `搜索索引健康检查失败：${requestError.message}`,
            impact: "当前无法确认全文索引是否与消息投影一致，搜索结果可能缺失或过期。",
            trust: "无法确认的是检索索引状态；没有证据表明追加式证据事件或内容哈希已经变化。",
            next: "先重新检查索引；如果检查恢复且仍提示不一致，再执行重建。不要依据当前搜索结果得出完整结论。",
            tone: "danger",
          },
        );
      }
    };

    const queryFromForm = () => {
      const data = filterState();
      const query = new URLSearchParams({limit: String(limit), offset: String(offset)});
      const q = data.q;
      const accountID = data.account_id;
      const peerType = data.peer_type;
      if (q) {
        query.set("q", q);
      }
      if (accountID) {
        query.set("account_id", accountID);
      }
      if (peerType) {
        query.set("peer_type", peerType);
      }
      for (const key of ["peer_id", "sender"]) {
        if (data[key]) query.set(key, data[key]);
      }
      if (["1", "7", "30"].includes(data.period)) {
        const now = Date.now();
        query.set("from", new Date(now - Number(data.period) * 86400000).toISOString());
        query.set("to", new Date(now).toISOString());
        return query;
      }
      for (const key of ["from", "to"]) {
        const value = data[key];
        if (!value) {
          continue;
        }
        const date = new Date(value);
        if (!Number.isNaN(date.getTime())) {
          query.set(key, date.toISOString());
        }
      }
      return query;
    };

    const load = async () => {
      const key = JSON.stringify([filterState(), offset]);
      if (activeSearch?.key === key) return;
      activeSearch?.controller.abort();
      const controller = new AbortController();
      activeSearch = {key, controller};
      const currentRequest = ++requestID;
      const query = queryFromForm();
      form.setAttribute("aria-busy", "true");
      showNotice(error);
      try {
        const payload = await api(`/api/v1/messages?${query}`, {signal: controller.signal});
        if (currentRequest !== requestID) {
          return;
        }
        const items = Array.isArray(payload?.items) ? payload.items : [];
        total = Number(payload?.total) || 0;
        const queryText = query.get("q");
        const accountMap = accountMapFrom(accounts);
        body?.replaceChildren(...items.map((message) => {
          const row = document.createElement("tr");
          appendCell(row, formatDate(message.sent_at));
          appendCell(row, accountLabel(accountMap.get(Number(message.account_id))) || `账号 ${message.account_id}`);
          appendCell(row, `${message.peer_title || peerLabels[message.peer_type] || "会话"} · ${peerLabels[message.peer_type] || message.peer_type}`);
          appendCell(row, message.sender || "未知发送者");
          const text = renderHighlightedText(message.text, queryText);
          appendCell(row, text);
          const actionCell = document.createElement("td");
          if (Number(message.account_id) > 0) {
            const locate = element("a", "text-button", "定位原消息");
            const target = new URLSearchParams({
              chat: `${message.peer_type || "user"}:${message.peer_id}`,
              message: String(message.message_id),
              from: "/messages",
            });
            locate.href = `/accounts/${encodeURIComponent(message.account_id)}/web?${target}`;
            actionCell.append(locate);
            if (message.batch_id) actionCell.append(" · ", batchTimelineLink(message.batch_id));
          } else {
            actionCell.textContent = "—";
          }
          row.append(actionCell);
          return row;
        }));
        wrap?.toggleAttribute("hidden", items.length === 0);
        empty?.toggleAttribute("hidden", items.length > 0);
        setText("[data-message-total]", `共 ${total} 条`);
        pagination?.toggleAttribute("hidden", total <= limit);
        setText("[data-messages-page]", `第 ${Math.floor(offset / limit) + 1} 页`);
        const prev = document.querySelector("[data-messages-prev]");
        const next = document.querySelector("[data-messages-next]");
        if (prev) {
          prev.disabled = offset <= 0;
        }
        if (next) {
          next.disabled = offset + limit >= total;
        }
      } catch (requestError) {
        if (currentRequest === requestID) {
          body?.replaceChildren();
          wrap.hidden = true;
          empty.hidden = true;
          pagination.hidden = true;
          setText("[data-message-total]", "本次检索失败");
          showNotice(error, requestError.message, true);
        }
      } finally {
        if (currentRequest === requestID) {
          activeSearch = null;
          form.removeAttribute("aria-busy");
        }
      }
    };

    form.elements.period.addEventListener("change", () => {
      if (form.elements.period.value) {
        form.elements.from.value = "";
        form.elements.to.value = "";
      }
    });
    for (const field of [form.elements.from, form.elements.to]) {
      field.addEventListener("input", () => { form.elements.period.value = ""; });
    }
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      offset = 0;
      rememberSessionFilter();
      load();
    });
    viewSelect?.addEventListener("change", () => {
      const index = Number(viewSelect.value);
      if (!Number.isInteger(index) || !savedViews[index]) {
        if (viewDelete) {
          viewDelete.disabled = true;
        }
        return;
      }
      applyFilterState(savedViews[index].filter);
      if (viewName) {
        viewName.value = savedViews[index].name;
      }
      if (viewDelete) {
        viewDelete.disabled = false;
      }
      offset = 0;
      rememberSessionFilter();
      load();
    });
    viewSave?.addEventListener("click", () => {
      const name = String(viewName?.value || "").trim();
      if (!name || name.length > 32) {
        showToast("请输入 1 到 32 个字符的视图名称");
        viewName?.focus();
        return;
      }
      const filter = filterState();
      const existing = savedViews.findIndex((view) => view.name === name);
      const entry = {name, filter};
      if (existing >= 0) {
        savedViews[existing] = entry;
      } else {
        if (savedViews.length >= 12) {
          showToast("最多保存 12 个检索视图");
          return;
        }
        savedViews.push(entry);
      }
      persistSavedViews();
      loadSavedViews();
      showToast(existing >= 0 ? "检索视图已更新" : "检索视图已保存");
    });
    viewDelete?.addEventListener("click", () => {
      const index = Number(viewSelect?.value);
      if (!Number.isInteger(index) || !savedViews[index]) {
        return;
      }
      if (!window.confirm(`删除检索视图“${savedViews[index].name}”？`)) {
        return;
      }
      savedViews.splice(index, 1);
      persistSavedViews();
      loadSavedViews();
      showToast("检索视图已删除");
    });
    document.querySelector("[data-messages-prev]")?.addEventListener("click", () => {
      offset = Math.max(0, offset - limit);
      rememberSessionFilter();
      load();
    });
    document.querySelector("[data-messages-next]")?.addEventListener("click", () => {
      if (offset + limit < total) {
        offset += limit;
        rememberSessionFilter();
        load();
      }
    });
    document.querySelector("[data-search-index-refresh]")
      ?.addEventListener("click", loadIndexHealth);
    densitySelect?.addEventListener("change", () => {
      const density = densitySelect.value === "compact" ? "compact" : "standard";
      applyDensity(density);
      try {
        window.localStorage.setItem(densityKey, density);
      } catch {
        showToast("浏览器无法保存密度偏好");
      }
    });
    rebuildButton?.addEventListener("click", async () => {
      rebuildButton.disabled = true;
      showNotice(indexError);
      try {
        renderIndexHealth(await api("/api/v1/search/rebuild", {
          method: "POST",
          body: "{}",
        }));
        showToast("搜索索引已重建");
      } catch (requestError) {
        showNotice(indexError, requestError.message, true);
      } finally {
        rebuildButton.disabled = false;
      }
    });
    loadIndexHealth();
    restoreDensity();
    loadSavedViews();
    loadAccounts()
      .then((items) => {
        accounts = items;
        fillSelect(accountSelect, items.map((account) => ({
          value: String(account.id),
          label: `${accountLabel(account)} · ${formatPhone(account.phone_number)}`,
        })), "全部账号");
        restoreSessionFilter();
        load();
      })
      .catch((requestError) => showNotice(error, requestError.message, true));
  };

  const chainStateLabel = (state) => ({
    available: "可用",
    stale: "已失效",
    missing: "缺失",
    unknown: "无法确认",
  })[state] || "无法确认";

  const chainStateClass = (state) => (
    state === "available" ? "badge badge-green" : "badge badge-orange"
  );

  const chainHash = (value) => (
    String(value || "").trim() || "未记录内容哈希"
  );

  const chainNode = ({
    index,
    title,
    status = "unknown",
    facts = [],
    reason = "",
  }) => {
    const item = element("li", "case-source-node");
    item.dataset.state = status;
    const marker = element("span", "case-source-marker", String(index));
    marker.setAttribute("aria-hidden", "true");
    const body = element("div", "case-source-node-body");
    const heading = element("div", "case-source-node-heading");
    heading.append(
      element("strong", "", title),
      element("span", chainStateClass(status), chainStateLabel(status)),
    );
    body.append(heading);
    const availableFacts = facts.filter(([, value]) => (
      value !== undefined && value !== null && value !== ""
    ));
    if (availableFacts.length) {
      const description = element("dl", "case-source-facts");
      availableFacts.forEach(([label, value]) => {
        description.append(
          element("dt", "", label),
          element("dd", "", value),
        );
      });
      body.append(description);
    }
    if (reason) {
      body.append(element("p", "case-source-reason", reason));
    }
    item.append(marker, body);
    return item;
  };

  const sourceChainLinks = (chain) => {
    const links = element("div", "case-source-links");
    if (
      Number(chain.account?.id) > 0 &&
      Number(chain.conversation?.id) > 0 &&
      Number(chain.message?.id) > 0
    ) {
      const query = new URLSearchParams({
        chat: `${chain.conversation.type || "user"}:${chain.conversation.id}`,
        message: String(chain.message.id),
      });
      const locate = element("a", "text-button", "定位原消息");
      locate.href = `/accounts/${encodeURIComponent(chain.account.id)}/web?${query}`;
      links.append(locate);
    }
    if (chain.batch?.id) {
      const batch = element("a", "text-button", "打开批次时间线");
      batch.href = `/monitor?batch=${encodeURIComponent(chain.batch.id)}`;
      links.append(batch);
    }
    if (chain.delivery?.id) {
      const delivery = element("a", "text-button", "查看通知投递");
      delivery.href = Number(chain.alert_id) > 0
        ? `/monitor/alerts?alert=${encodeURIComponent(chain.alert.id)}`
        : "/monitor/alerts";
      links.append(delivery);
    }
    return links.childElementCount ? links : null;
  };

  const renderSourceChain = (reference, chain) => {
    const wrapper = element("details", "case-source-chain");
    const summary = element("summary", "case-source-chain-summary");
    summary.append(
      element("span", "case-source-summary-title", "展开来源链"),
      element(
        "span",
        chainStateClass(chain?.data_state || reference.data_state),
        chainStateLabel(chain?.data_state || reference.data_state),
      ),
    );
    wrapper.append(summary);
    if (!chain) {
      wrapper.append(element(
        "p",
        "case-source-unavailable",
        "来源链暂时无法读取；引用状态仍以当前记录为准。",
      ));
      return wrapper;
    }

    const list = element("ol", "case-source-list");
    const account = chain.account || {};
    const conversation = chain.conversation || {};
    const message = chain.message || {};
    const evidence = chain.evidence || {};
    const batch = chain.batch || {};
    const rule = chain.rule || {};
    const delivery = chain.delivery || {};
    const phone = account.phone_number ? formatPhone(account.phone_number) : "";
    list.append(
      chainNode({
        index: 1,
        title: "账号",
        status: account.data_state,
        facts: [
          [
            "账号",
            account.display_name ||
              account.username ||
              (account.id ? `#${account.id}` : "未关联"),
          ],
          ["用户名", account.username ? `@${account.username}` : ""],
          ["手机号", phone],
        ],
      }),
      chainNode({
        index: 2,
        title: "会话",
        status: conversation.data_state,
        facts: [
          ["类型", peerLabels[conversation.type] || conversation.type || "未关联"],
          ["会话 ID", conversation.id || ""],
        ],
      }),
      chainNode({
        index: 3,
        title: "原始消息",
        status: message.data_state,
        facts: [["消息 ID", message.id || ""]],
        reason: message.available
          ? ""
          : "消息引用缺少稳定标识，无法从当前记录定位原消息。",
      }),
      chainNode({
        index: 4,
        title: "证据事件",
        status: evidence.data_state,
        facts: [
          ["事件 ID", evidence.event_id || ""],
          ["事件类型", evidence.event_type || ""],
          ["事件版本", evidence.version ? `v${evidence.version}` : ""],
          ["Schema", evidence.schema_version ? `v${evidence.schema_version}` : ""],
          [
            "内容 SHA-256",
            evidence.content_sha256 ? chainHash(evidence.content_sha256) : "",
          ],
          [
            "后续版本",
            evidence.later_event_id
              ? `${evidence.later_event_id} · v${evidence.later_version || "?"}`
              : "",
          ],
        ],
        reason: evidence.available
          ? ""
          : "历史证据不可用，当前消息投影不能替代原始证据。",
      }),
      chainNode({
        index: 5,
        title: "采集批次",
        status: batch.data_state,
        facts: [
          ["批次 ID", batch.id || ""],
          ["状态", batch.status || ""],
          ["开始", batch.started_at ? formatDate(batch.started_at) : ""],
          ["完成", batch.finished_at ? formatDate(batch.finished_at) : ""],
          [
            "清单 SHA-256",
            batch.payload_sha256 ? chainHash(batch.payload_sha256) : "",
          ],
        ],
        reason: batch.available
          ? ""
          : "采集批次不可用或尚未关联，无法判断该证据是否完整采集。",
      }),
      chainNode({
        index: 6,
        title: "规则版本",
        status: rule.data_state,
        facts: [
          ["规则", rule.name || ""],
          ["版本", rule.version ? `v${rule.version}` : ""],
        ],
        reason: rule.available ? "" : "没有找到生成该告警的规则版本。",
      }),
      chainNode({
        index: 7,
        title: "通知投递",
        status: delivery.data_state,
        facts: [
          ["状态", delivery.state || ""],
          [
            "尝试次数",
            delivery.attempts !== undefined ? String(delivery.attempts) : "",
          ],
          [
            "最近尝试",
            delivery.last_attempt_at ? formatDate(delivery.last_attempt_at) : "",
          ],
          [
            "下次尝试",
            delivery.next_attempt_at ? formatDate(delivery.next_attempt_at) : "",
          ],
          ["失败原因", delivery.error || ""],
        ],
        reason: delivery.available
          ? ""
          : "该链路没有可用的通知投递记录；告警仍可在站内查看。",
      }),
    );
    if (chain.reason) {
      wrapper.append(element("p", "case-source-unavailable", chain.reason));
    }
    wrapper.append(list);
    const links = sourceChainLinks(chain);
    if (links) {
      wrapper.append(links);
    }
    return wrapper;
  };

  const inspectEvidenceSource = (eventID) => {
    const panel = element("details", "case-source-chain");
    const summary = element("summary", "", "查看来源链");
    panel.append(summary);
    let loaded = false;
    let pending = false;
    panel.addEventListener("toggle", async () => {
      if (!panel.open || loaded || pending) return;
      pending = true;
      panel.setAttribute("aria-busy", "true");
      panel.replaceChildren(summary, createEmptyCopy("正在读取来源链…"));
      try {
        const query = new URLSearchParams({kind: "evidence", id: eventID});
        const chain = await api(`/api/v1/cases/source-chain?${query}`);
        const content = renderSourceChain({}, chain);
        panel.replaceChildren(summary, ...Array.from(content.children).slice(1));
        loaded = true;
      } catch {
        panel.replaceChildren(summary, createEmptyCopy("来源暂不可用，收起后可重新查看。"));
      } finally {
        pending = false;
        panel.removeAttribute("aria-busy");
      }
    });
    return panel;
  };

  const captureDialog = document.querySelector("[data-case-capture-dialog]");
  let captureSource = null;
  let captureRequest = 0;
  const openCapture = async (source) => {
    if (!captureDialog) return;
    const request = ++captureRequest;
    captureSource = source;
    const select = captureDialog.querySelector("select");
    const submit = captureDialog.querySelector("[type=submit]");
    const notice = captureDialog.querySelector("[data-capture-notice]");
    select.replaceChildren();
    submit.disabled = true;
    setText("[data-capture-scope]", `按保存时的数据生成最近 ${source.days} 天的${source.kind === "report" ? "报表摘要" : "关联线索快照"}。`, captureDialog);
    showNotice(notice, "正在读取可用案件…");
    captureDialog.showModal();
    try {
      const result = await api("/api/v1/cases");
      if (request !== captureRequest || !captureDialog.open) return;
      const cases = payloadItems(result).filter((item) => item.status !== "archived");
      cases.forEach((item) => {
        const option = new Option(item.title, String(item.id));
        option.dataset.version = String(item.version);
        select.add(option);
      });
      submit.disabled = !cases.length;
      showNotice(notice, cases.length ? "" : "没有可写入的案件，请先在调查空间创建案件。");
    } catch (error) {
      if (request === captureRequest) showNotice(notice, error.message, true);
    }
  };
  captureDialog?.querySelector("[data-capture-cancel]").addEventListener("click", () => captureDialog.close());
  captureDialog?.querySelector("form").addEventListener("submit", async (event) => {
    event.preventDefault();
    const form = event.currentTarget;
    const option = form.elements.case_id.selectedOptions[0];
    const submit = form.querySelector("[type=submit]");
    if (submit.disabled || !option || !captureSource) return;
    const request = captureRequest;
    const notice = form.querySelector("[data-capture-notice]");
    submit.disabled = true;
    try {
      const result = await api(`/api/v1/cases/${encodeURIComponent(option.value)}/snapshots`, {
        method: "POST", body: JSON.stringify({...captureSource, expected_version: Number(option.dataset.version)}),
      });
      if (request !== captureRequest) return;
      captureDialog.close();
      showToast(`已归入案件「${option.textContent}」，时间线记录 #${result.sequence}`);
    } catch (error) {
      if (request !== captureRequest) return;
      showNotice(notice, error.message, true);
      submit.disabled = error.code === "case_version_conflict";
    }
  });

  const initCorrelations = () => {
    const list = document.querySelector("[data-correlation-list]");
    if (!list) {
      return;
    }
    const empty = document.querySelector("[data-correlation-empty]");
    const error = document.querySelector("[data-correlation-error]");
    const warning = document.querySelector("[data-correlation-warning]");
    const refresh = document.querySelector("[data-correlation-refresh]");
    const explanation = document.querySelector("[data-correlation-explanation]");
    const days = document.querySelector("[data-correlation-days]");
    const type = document.querySelector("[data-correlation-type]");
    const dispositionNotice = document.querySelector("[data-correlation-disposition-notice]");
    const dispositionDialog = document.getElementById("correlation-disposition-dialog");
    const dispositionForm = document.querySelector("[data-correlation-disposition-form]");
    const dispositionFormNotice = document.querySelector(
      "[data-correlation-disposition-form-notice]",
    );
    let accounts = [];
    let permissions = new Set();
    let requestID = 0;

    const openDisposition = (group) => {
      if (!dispositionForm || !dispositionDialog) {
        return;
      }
      dispositionForm.reset();
      showNotice(dispositionFormNotice);
      dispositionForm.elements.namedItem("group_id").value = group.id || "";
      dispositionForm.elements.namedItem("group_type").value = group.type || "";
      dispositionForm.elements.namedItem("days").value = String(days?.value || "30");
      dispositionForm.elements.namedItem("expected_version").value = String(
        group.disposition?.version || 0,
      );
      dispositionForm.elements.namedItem("matcher_version").value = String(
        group.matcher_version || group.disposition?.matcher_version || 1,
      );
      dispositionForm.elements.namedItem("status").value =
        group.disposition?.status || "reviewed";
      dispositionForm.elements.namedItem("note").value = group.disposition?.note || "";
      setText(
        "[data-correlation-disposition-match]",
        `${correlationTypeDetails[group.type]?.label || "关联线索"} · ${group.match || "未命名线索"}`,
      );
      dispositionDialog.showModal();
      dispositionForm.elements.namedItem("status")?.focus();
    };

    const renderSource = (source) => {
      const account = accounts.find((item) => Number(item.id) === Number(source.account_id));
      const row = element("div", "business-compact-row");
      const icon = element("span", "business-row-icon");
      icon.append(element("span", "icon icon-message-square-text"));
      const copy = element("span", "business-row-copy");
      copy.append(
        element(
          "strong",
          "",
          account ? accountLabel(account) : `账号 ${source.account_id}`,
        ),
        element(
          "small",
          "",
          `${source.peer_title || peerLabels[source.peer_type] || "会话"} · ${source.sender || "未知发送者"} · ${formatDate(source.sent_at)}`,
        ),
        element(
          "small",
          "",
          `消息 #${source.message_id} · 证据 ${String(source.evidence_event_id || "未记录")}`,
        ),
      );
      if (source.text_preview) {
        copy.append(element("p", "business-message-preview", source.text_preview));
      }
      if (
        Number(source.account_id) > 0 &&
        Number(source.peer_id) > 0 &&
        Number(source.message_id) > 0
      ) {
        const query = new URLSearchParams({
          chat: `${source.peer_type}:${source.peer_id}`,
          message: String(source.message_id),
        });
        const locate = element("a", "text-button", "定位原消息");
        locate.href = `/accounts/${encodeURIComponent(source.account_id)}/web?${query}`;
        copy.append(locate);
        if (source.batch_id) copy.append(" · ", batchTimelineLink(source.batch_id));
      }
      if (source.evidence_event_id) copy.append(inspectEvidenceSource(source.evidence_event_id));
      row.append(icon, copy);
      return row;
    };

    const renderGroup = (group) => {
      const details = correlationTypeDetails[group.type] || {
        label: "关联线索",
        icon: "folder-users",
      };
      const card = element("article", "business-list-item");
      const heading = element("div", "business-list-heading");
      const icon = element("span", "business-row-icon");
      icon.append(element("span", `icon icon-${details.icon}`));
      const copy = element("span", "business-list-copy");
      copy.append(
        element("strong", "", group.match || details.label),
        element(
          "small",
          "",
          `${details.label}${group.network_label ? ` · ${group.network_label}` : ""} · ${group.account_count} 个账号 · ${group.source_count} 条来源`,
        ),
        element("p", "", group.confidence_reason || "请结合原始消息人工核验。"),
      );
      if (group.type === "crypto_address" && /^https:\/\/(etherscan\.io|tronscan\.org|mempool\.space)\//.test(group.explorer_url || "")) {
        const explorer = element("a", "button button-secondary button-compact", "在链上浏览器查看");
        explorer.href = group.explorer_url;
        explorer.target = "_blank";
        explorer.rel = "noopener";
        copy.append(explorer);
      }
      heading.append(
        icon,
        copy,
        element(
          "span",
          Number(group.confidence) >= 0.7 ? "badge badge-blue" : "badge badge-neutral",
          `${group.confidence_label || "低"}置信度`,
        ),
      );
      const disposition = element("div", "correlation-disposition");
      const currentStatus = group.disposition?.status || "pending";
      const status = element(
        "span",
        currentStatus === "ignored"
          ? "badge badge-neutral"
          : currentStatus === "recheck"
            ? "badge badge-orange"
            : currentStatus === "reviewed"
              ? "badge badge-green"
              : "badge badge-blue",
        correlationStatusLabels[currentStatus] || currentStatus,
      );
      disposition.append(status);
      if (group.disposition) {
        disposition.append(element(
          "small",
          "",
          [group.disposition.note, group.disposition.disposed_by || "未知", formatDate(group.disposition.disposed_at)].filter(Boolean).join(" · "),
        ));
      }
      if (permissions.has("case:write")) {
        const action = element(
          "button",
          "text-button",
          group.disposition ? "更新处置" : "记录处置",
        );
        action.type = "button";
        action.addEventListener("click", () => openDisposition(group));
        disposition.append(action);
        const capture = element("button", "text-button", "归入案件");
        capture.type = "button";
        const scope = {kind: "correlation", group_id: group.id, group_type: group.type,
          matcher_version: group.matcher_version, days: Number(days.value)};
        capture.addEventListener("click", () => openCapture(scope));
        disposition.append(capture);
      }
      const sources = element("details", "case-source-chain");
      sources.append(element("summary", "", "查看证据来源"));
      (Array.isArray(group.sources) ? group.sources : []).forEach((source) => {
        sources.append(renderSource(source));
      });
      if (group.sources_truncated) {
        sources.append(createEmptyCopy("来源较多，仅显示最近记录。"));
      }
      card.append(heading, disposition, sources);
      return card;
    };

    const load = async () => {
      const currentRequest = ++requestID;
      showNotice(error);
      showNotice(warning);
      refresh.disabled = true;
      list.setAttribute("aria-busy", "true");
      try {
        const query = new URLSearchParams({
          days: String(days?.value || "30"),
          limit: "50",
        });
        if (type?.value) {
          query.set("types", type.value);
        }
        const payload = await api(`/api/v1/correlations?${query}`);
        if (currentRequest !== requestID) {
          return;
        }
        const groups = Array.isArray(payload?.groups) ? payload.groups : [];
        renderOperationExplanation(explanation);
        list.replaceChildren(...groups.map(renderGroup));
        list.toggleAttribute("hidden", groups.length === 0);
        empty?.toggleAttribute("hidden", groups.length > 0);
        setText("[data-correlation-total]", Number(payload?.total_groups) || 0);
        setText(
          "[data-correlation-scanned]",
          `分析 ${Number(payload?.message_count) || 0} 条消息 · ${formatDate(payload?.analyzed_at)}`,
        );
        setText(
          "[data-correlation-note]",
          payload?.governing_note || "关联结果仅用于发现线索，需结合原始消息人工核验。",
        );
        if (payload?.truncated) {
          showNotice(
            warning,
            `消息超过单次分析上限 ${Number(payload.message_limit) || 0} 条，结果仅覆盖最近消息。`,
            true,
          );
        }
      } catch (requestError) {
        if (currentRequest === requestID) {
          list.replaceChildren();
          empty.hidden = true;
          setText("[data-correlation-total]", "—");
          setText("[data-correlation-scanned]", "分析未完成");
          renderOperationExplanation(explanation, {
            happened: "本次关联分析未取得结果。",
            impact: "当前时间和类型筛选下的线索数量、来源和处置状态未知。",
            trust: "读取失败无法证明没有线索。已有证据和人工处置记录仍可核查。",
            next: "点击“重新分析”重试，或打开消息记录核对来源。",
          });
          showNotice(error, requestError.message, true);
        }
      } finally {
        if (currentRequest === requestID) {
          refresh.disabled = false;
          list.removeAttribute("aria-busy");
        }
      }
    };

    document.querySelector("[data-correlation-refresh]")
      ?.addEventListener("click", load);
    days?.addEventListener("change", load);
    type?.addEventListener("change", load);
    document.querySelectorAll("[data-correlation-disposition-close]")
      .forEach((button) => {
        button.addEventListener("click", () => {
          if (dispositionDialog?.open) {
            dispositionDialog.close();
          }
        });
      });
    dispositionDialog?.addEventListener("click", (event) => {
      if (event.target === dispositionDialog) {
        dispositionDialog.close();
      }
    });
    dispositionForm?.addEventListener("submit", async (event) => {
      event.preventDefault();
      const data = new FormData(dispositionForm);
      const submit = dispositionForm.querySelector('button[type="submit"]');
      const status = String(data.get("status") || "").trim();
      if (!correlationStatusLabels[status]) {
        showNotice(dispositionFormNotice, "处置状态无效。", true);
        return;
      }
      submit.disabled = true;
      showNotice(dispositionFormNotice);
      showNotice(dispositionNotice);
      try {
        await api(
          `/api/v1/correlations/${encodeURIComponent(String(data.get("group_id") || ""))}/disposition`,
          {
            method: "POST",
            body: JSON.stringify({
              type: String(data.get("group_type") || ""),
              days: Number(data.get("days")),
              expected_version: Number(data.get("expected_version")),
              matcher_version: Number(data.get("matcher_version")),
              status,
              note: String(data.get("note") || "").trim(),
            }),
          },
        );
        dispositionDialog?.close();
        showToast("关联线索处置已保存");
        await load();
      } catch (requestError) {
        const message = requestError?.code === "correlation_version_conflict"
          ? "该线索已被其他操作更新，请关闭窗口后刷新再处置。"
          : requestError.message;
        showNotice(dispositionFormNotice, message, true);
      } finally {
        submit.disabled = false;
      }
    });
    Promise.all([
      loadAccounts(),
      api("/api/v1/auth/session"),
    ])
      .then(([items, session]) => {
        accounts = items;
        permissions = new Set(
          Array.isArray(session?.permissions) ? session.permissions : [],
        );
        load();
      })
      .catch(() => load());
  };

  const initReports = () => {
    const chart = document.querySelector("[data-report-chart]");
    if (!chart) {
      return;
    }
    const days = document.querySelector("[data-report-days]");
    const tableBody = document.querySelector("[data-report-table-body]");
    const tableWrap = document.querySelector("[data-report-table-wrap]");
    const empty = document.querySelector("[data-report-empty]");
    const error = document.querySelector("[data-report-error]");
    const manifestError = document.querySelector("[data-evidence-manifest-error]");
    const manifestState = document.querySelector("[data-evidence-manifest-state]");
    const manifestIssues = document.querySelector("[data-evidence-manifest-issues]");
    const manifestIssuesWrap = document.querySelector("[data-evidence-manifest-issues-wrap]");
    const manifestIssuesEmpty = document.querySelector("[data-evidence-manifest-empty]");
    const refreshButton = document.querySelector("[data-report-refresh]");
    const captureButton = document.querySelector("[data-report-capture]");
    captureButton?.addEventListener("click", () => openCapture({kind: "report", days: Number(days.value)}));
    let accounts = [];
    let requestID = 0;

    const resetManifest = () => {
      if (manifestState) {
        manifestState.className = "badge badge-neutral";
        manifestState.textContent = "未生成";
      }
      [
        "actor",
        "generated",
        "events",
        "messages",
        "batches",
        "completeness",
        "sequence",
        "observed",
        "sha",
      ].forEach((name) => {
        setText(`[data-evidence-manifest-${name}]`, "—");
      });
      manifestIssues?.replaceChildren();
      manifestIssuesWrap?.setAttribute("hidden", "");
      manifestIssuesEmpty?.setAttribute("hidden", "");
    };

    const load = async () => {
      const currentRequest = ++requestID;
      showNotice(error);
      chart.setAttribute("aria-busy", "true");
      if (captureButton) captureButton.disabled = true;
      days?.setAttribute("disabled", "");
      refreshButton?.setAttribute("disabled", "");
      try {
        const report = await api(`/api/v1/reports?days=${encodeURIComponent(days?.value || "7")}`);
        if (currentRequest !== requestID) {
          return;
        }
        const compareByDay = Array.isArray(report?.compare_by_day)
          ? report.compare_by_day
          : (Array.isArray(report?.by_day) ? report.by_day : []);
        const byAccount = Array.isArray(report?.by_account) ? report.by_account : [];
        setText("[data-report-total]", Number(report?.total) || 0);
        if (captureButton) captureButton.disabled = false;
        setText("[data-report-generated]", `生成于 ${formatDate(report?.generated_at)}`);
        const previousTotal = Number(report?.previous_total) || 0;
        const currentTotal = Number(report?.total) || 0;
        const change = report?.change_percent;
        setText(
          "[data-report-change]",
          change === null || change === undefined
            ? `上一周期 ${previousTotal} 条，暂无可比基数`
            : `${change >= 0 ? "较上一周期增加" : "较上一周期减少"} ${Math.abs(Number(change)).toFixed(1)}%（上一周期 ${previousTotal} 条）`,
        );
        renderCollectionIntegrity(report?.collection, report?.data_state);
        renderReportComparison(
          chart,
          compareByDay,
          "所选时间范围内还没有索引消息。",
        );
        const accountMap = accountMapFrom(accounts);
        const accountList = document.querySelector("[data-report-accounts]");
        if (accountList) {
          accountList.replaceChildren(...(byAccount.length
            ? byAccount.map((item) => {
              const account = accountMap.get(Number(item.account_id));
              const row = element("div", "business-compact-row");
              const icon = element("span", "business-row-icon");
              icon.append(element("span", "icon icon-user-round"));
              const copy = element("span", "business-row-copy");
              copy.append(
                element("strong", "", account ? accountLabel(account) : `账号 ${item.account_id}`),
                element("small", "", account ? formatPhone(account.phone_number) : "本地账号已移除"),
              );
              row.append(icon, copy, element("strong", "business-row-value", String(item.count)));
              return row;
            })
            : [createEmptyCopy("暂无账号消息统计。")]));
        }
        tableBody?.replaceChildren(...compareByDay.map((item) => {
          const row = document.createElement("tr");
          appendCell(row, formatDay(item.date));
          appendCell(row, Number(item.count) || 0);
          appendCell(row, formatDay(item.previous_date));
          appendCell(row, Number(item.previous_count) || 0);
          appendCell(
            row,
            collectionStateBadge(item.collection_state, Number(item.collection_batches) || 0),
          );
          return row;
        }));
        tableWrap?.toggleAttribute("hidden", compareByDay.length === 0);
        empty?.toggleAttribute("hidden", compareByDay.length > 0 || currentTotal > 0);
      } catch (requestError) {
        if (currentRequest !== requestID) {
          return;
        }
        showNotice(error, requestError.message, true);
        setText("[data-report-generated]", "读取失败");
        setText("[data-report-total]", "—");
        setText("[data-report-change]", "当前周期与上一周期均无法读取，请重试。");
        renderCollectionIntegrity(null, "unavailable");
        renderOperationExplanation(
          document.querySelector("[data-report-integrity-explanation]"),
          {
            happened: `报表读取失败：${requestError.message}`,
            impact: "当前周期与上一周期的消息量、账号分布和采集完整性都无法读取。",
            trust: "当前页面不能证明消息为空，也不能证明采集完整；上一轮结果已被清除。",
            next: "重试报表；如果持续失败，先到采集健康页检查批次状态和失败窗口。",
            tone: "danger",
          },
        );
        const accountList = document.querySelector("[data-report-accounts]");
        accountList?.replaceChildren(createEmptyCopy("账号分布暂时无法读取，请重试。"));
        chart.replaceChildren(createEmptyCopy("报表读取失败，请检查采集状态后重试。"));
        tableBody?.replaceChildren();
        tableWrap?.setAttribute("hidden", "");
        empty?.setAttribute("hidden", "");
      } finally {
        if (currentRequest === requestID) {
          chart.removeAttribute("aria-busy");
          days?.removeAttribute("disabled");
          refreshButton?.removeAttribute("disabled");
        }
      }
    };

    const generateManifest = async (event) => {
      const button = event?.currentTarget || document.querySelector("[data-evidence-manifest-generate]");
      if (button) {
        button.disabled = true;
      }
      showNotice(manifestError);
      resetManifest();
      if (manifestState) {
        manifestState.className = "badge badge-neutral";
        manifestState.textContent = "生成中";
      }
      try {
        const daysValue = encodeURIComponent(days?.value || "7");
        const manifest = await api(`/api/v1/evidence/manifest?days=${daysValue}`);
        const state = String(manifest?.data_state || "empty");
        const stateLabels = {
          complete: "完整",
          incomplete: "数据不完整",
          empty: "无证据",
        };
        if (manifestState) {
          manifestState.className = state === "complete"
            ? "badge badge-blue"
            : state === "incomplete"
              ? "badge badge-red"
              : "badge badge-neutral";
          manifestState.textContent = stateLabels[state] || "未知";
        }
        setText("[data-evidence-manifest-actor]", manifest?.generated_by || "—");
        setText("[data-evidence-manifest-generated]", formatDate(manifest?.generated_at));
        setText("[data-evidence-manifest-events]", Number(manifest?.event_count) || 0);
        setText("[data-evidence-manifest-messages]", Number(manifest?.message_count) || 0);
        setText(
          "[data-evidence-manifest-batches]",
          `${Number(manifest?.batch_count) || 0} 批`,
        );
        setText(
          "[data-evidence-manifest-completeness]",
          `完成 ${Number(manifest?.completed_batches) || 0} · 部分 ${Number(manifest?.partial_batches) || 0} · 失败 ${Number(manifest?.failed_batches) || 0}`,
        );
        setText(
          "[data-evidence-manifest-sequence]",
          manifest?.first_sequence || manifest?.last_sequence
            ? `${manifest.first_sequence} — ${manifest.last_sequence}`
            : "—",
        );
        setText(
          "[data-evidence-manifest-observed]",
          manifest?.first_observed_at
            ? `${formatDate(manifest.first_observed_at)} — ${formatDate(manifest.last_observed_at)}`
            : "—",
        );
        setText("[data-evidence-manifest-sha]", manifest?.evidence_sha256 || "—");
        const issues = Array.isArray(manifest?.incomplete_batches)
          ? manifest.incomplete_batches
          : [];
        const accountMap = accountMapFrom(accounts);
        manifestIssues?.replaceChildren(...issues.map((item) => {
          const row = document.createElement("tr");
          const account = accountMap.get(Number(item.account_id));
          appendCell(row, batchTimelineLink(item.batch_id));
          appendCell(row, account ? accountLabel(account) : `账号 ${item.account_id}`);
          appendCell(row, `${peerLabels[item.peer_type] || item.peer_type} · ${item.peer_id}`);
          appendCell(
            row,
            item.status === "failed"
              ? element("span", "badge badge-red", "失败")
              : element("span", "badge badge-red", "部分完成"),
          );
          return row;
        }));
        manifestIssuesWrap?.toggleAttribute("hidden", issues.length === 0);
        manifestIssuesEmpty?.toggleAttribute("hidden", issues.length > 0);
      } catch (requestError) {
        if (manifestState) {
          manifestState.className = "badge badge-red";
          manifestState.textContent = "生成失败";
        }
        showNotice(manifestError, requestError.message, true);
        resetManifest();
        if (manifestState) {
          manifestState.className = "badge badge-red";
          manifestState.textContent = "生成失败";
        }
      } finally {
        if (button) {
          button.disabled = false;
        }
      }
    };
    days?.addEventListener("change", load);
    refreshButton?.addEventListener("click", load);
    document.querySelector("[data-evidence-manifest-generate]")
      ?.addEventListener("click", generateManifest);
    loadAccounts()
      .then((items) => {
        accounts = items;
        load();
      })
      .catch((requestError) => showNotice(error, requestError.message, true));
  };

  const collectionStateBadge = (state, batches) => {
    const labels = {
      normal: "采集正常",
      empty: "尚无采集",
      partial: "部分完成",
      failed: "采集失败",
      gap: "存在缺口",
    };
    const tone = {
      normal: "badge-green",
      partial: "badge-orange",
      failed: "badge-red",
      gap: "badge-red",
    }[state] || "badge-neutral";
    return element(
      "span",
      `badge ${tone}`,
      `${labels[state] || "未知"}${batches ? ` · ${batches} 批` : ""}`,
    );
  };

  const renderCollectionIntegrity = (collection, dataState) => {
    const state = collection?.state || dataState || "normal";
    const stateLabels = {
      normal: "可信",
      empty: "尚无依据",
      partial: "部分不完整",
      failed: "存在失败",
      gap: "存在缺口",
      unavailable: "不可用",
    };
    const badge = document.querySelector("[data-report-integrity-state]");
    if (badge) {
      badge.className = state === "normal"
        ? "badge badge-green"
        : state === "empty"
          ? "badge badge-neutral"
          : state === "partial"
            ? "badge badge-orange"
            : "badge badge-red";
      badge.textContent = stateLabels[state] || "未知";
    }
    setText(
      "[data-report-integrity-title]",
      state === "normal"
        ? "本周期采集完整"
        : state === "empty"
          ? "本周期尚无采集依据"
          : state === "unavailable"
            ? "采集完整性暂时无法读取"
          : "本周期存在采集不完整",
    );
    setText(
      "[data-report-integrity-copy]",
      state === "normal"
        ? "当前趋势基于完整采集批次，可用于观察消息量变化。"
        : state === "empty"
          ? "所选时间范围内没有采集批次，当前消息数量不能用于判断采集是否完整。"
          : state === "unavailable"
            ? "当前趋势和完整性结论均不可用，请重试后再判断消息量变化。"
          : `当前趋势可能受采集失败或缺口影响。仍有部分数据可查看，但不应直接解释为业务量变化。${state === "gap" ? "请优先检查失败窗口与重试状态。" : "请检查对应批次并完成补采。"}`,
    );
    if (state === "unavailable") {
      [
        "[data-report-batch-count]",
        "[data-report-completed-batches]",
        "[data-report-partial-batches]",
        "[data-report-failed-batches]",
        "[data-report-failure-windows]",
        "[data-report-affected-targets]",
        "[data-report-last-incomplete]",
      ].forEach((selector) => setText(selector, "—"));
      return;
    }
    setText("[data-report-batch-count]", Number(collection?.batch_count) || 0);
    setText("[data-report-completed-batches]", Number(collection?.completed_batches) || 0);
    setText("[data-report-partial-batches]", Number(collection?.partial_batches) || 0);
    setText("[data-report-failed-batches]", Number(collection?.failed_batches) || 0);
    setText("[data-report-failure-windows]", Number(collection?.failure_windows) || 0);
    setText("[data-report-affected-targets]", Number(collection?.affected_targets) || 0);
    setText(
      "[data-report-last-incomplete]",
      collection?.last_incomplete_at ? formatDate(collection.last_incomplete_at) : "无",
    );
    const explanation = document.querySelector("[data-report-integrity-explanation]");
    if (state === "normal") {
      renderOperationExplanation(explanation);
    } else if (state === "empty") {
      renderOperationExplanation(explanation, {
        happened: "所选时间范围内没有采集批次。",
        impact: "当前没有足够的采集依据来解释消息量变化。",
        trust: "空状态不等于确认没有消息；只能说明这段时间没有可核验的采集批次。",
        next: "先启用或运行监控采集，再回来比较周期数据。",
        tone: "warning",
      });
    } else {
      renderOperationExplanation(explanation, {
        happened: `本周期有 ${Number(collection?.partial_batches) || 0} 个部分完成批次、${Number(collection?.failed_batches) || 0} 个永久失败批次和 ${Number(collection?.failure_windows) || 0} 个失败窗口。`,
        impact: `影响 ${Number(collection?.affected_targets) || 0} 个采集目标；图上标记为不完整的日期可能缺少消息。`,
        trust: "已有消息仍可查看，但当前趋势不能直接解释为业务量变化，也不能把缺少的消息当作不存在。",
        next: state === "gap"
          ? "先查看失败窗口的尝试次数和下次重试时间，再核对批次时间线是否已追平。"
          : "打开异常批次时间线，确认失败阶段并完成补采后再比较趋势。",
        tone: state === "partial" ? "warning" : "danger",
      });
    }
  };

  const initCases = () => {
    const list = document.querySelector("[data-case-list]");
    if (!list) {
      return;
    }
    const empty = document.querySelector("[data-case-empty]");
    const error = document.querySelector("[data-case-error]");
    const explanation = document.querySelector("[data-case-explanation]");
    const detailEmpty = document.querySelector("[data-case-detail-empty]");
    const detailBody = document.querySelector("[data-case-detail-body]");
    const filter = document.querySelector("[data-case-filter]");
    const createDialog = document.getElementById("case-create-dialog");
    const editDialog = document.getElementById("case-edit-dialog");
    const eventDialog = document.getElementById("case-event-dialog");
    const referenceDialog = document.getElementById("case-reference-dialog");
    const createForm = document.querySelector("[data-case-create-form]");
    const editForm = document.querySelector("[data-case-edit-form]");
    const eventForm = document.querySelector("[data-case-event-form]");
    const referenceForm = document.querySelector("[data-case-reference-form]");
    const createNotice = document.querySelector("[data-case-create-notice]");
    const editNotice = document.querySelector("[data-case-edit-notice]");
    const eventNotice = document.querySelector("[data-case-event-notice]");
    const referenceNotice = document.querySelector("[data-case-reference-notice]");
    const referenceKind = document.querySelector("[data-case-reference-kind]");
    const sourceQuery = document.querySelector("[data-case-source-query]");
    const sourceResults = document.querySelector("[data-case-source-results]");
    const sourceHint = document.querySelector("[data-case-source-hint]");
    const sourceSelected = document.querySelector("[data-case-source-selected]");
    const sourceSelectedCopy = document.querySelector("[data-case-source-selected-copy]");
    const sourceClear = document.querySelector("[data-case-source-clear]");
    const statusLabels = {
      open: "进行中",
      closed: "已关闭",
      archived: "已归档",
    };
    const eventLabels = {
      created: "创建案件",
      updated: "编辑概览",
      status_changed: "变更状态",
      noted: "调查备注",
      conclusion: "人工结论",
      reference_added: "添加引用",
      reference_removed: "移除引用",
    };
    const kindLabels = {
      evidence: "证据事件",
      batch: "采集批次",
      alert: "监控告警",
    };
    let cases = [];
    let selectedCase = null;
    let selectedDetail = null;
    let permissions = new Set();
    let permissionsLoaded = false;
    let loading = false;
    let requestID = 0;
    let sourceRequestID = 0;
    let clueRequestID = 0;
    let sourceTimer = 0;
    const caseClues = {
      accountIDs: new Set(),
      caseID: 0,
      items: [],
      note: "",
      loaded: false,
      loading: false,
      error: "",
    };
    const createDirty = createForm
      ? window.TeleNexusDirty?.register(createForm)
      : null;
    const editDirty = editForm
      ? window.TeleNexusDirty?.register(editForm)
      : null;
    const eventDirty = eventForm
      ? window.TeleNexusDirty?.register(eventForm)
      : null;
    const referenceDirty = referenceForm
      ? window.TeleNexusDirty?.register(referenceForm)
      : null;
    createDirty?.setActive(false);
    editDirty?.setActive(false);
    eventDirty?.setActive(false);
    referenceDirty?.setActive(false);

    const closeDialog = (dialog) => {
      const dirty = dialog === createDialog
        ? createDirty
        : dialog === editDialog
          ? editDirty
          : dialog === eventDialog
            ? eventDirty
            : dialog === referenceDialog
              ? referenceDirty
              : null;
      if (!dirty?.confirmLeave()) {
        return;
      }
      dirty?.deactivate();
      if (dialog?.open) {
        dialog.close();
      }
    };
    const canWrite = () => permissions.has("case:write");
    const showPermission = () => {
      document.querySelectorAll("[data-case-write]").forEach((control) => {
        control.hidden = permissionsLoaded && !canWrite();
      });
    };
    const loadPermissions = async () => {
      try {
        const session = await api("/api/v1/auth/session");
        permissions = new Set(
          Array.isArray(session?.permissions)
            ? session.permissions.filter((item) => typeof item === "string")
            : [],
        );
      } catch {
        permissions = new Set();
      }
      permissionsLoaded = true;
      showPermission();
    };
    const statusBadgeClass = (status) => ({
      open: "badge badge-blue",
      closed: "badge badge-green",
      archived: "badge badge-neutral",
    })[status] || "badge badge-neutral";
    const caseLabel = (item) => item?.title || `案件 #${item?.id || "未知"}`;
    const versionConflict = (requestError) => requestError?.code === "case_version_conflict";
    const explainMutationError = (requestError) => {
      if (versionConflict(requestError)) {
        return "案件已被其他操作更新，请刷新后重新编辑。";
      }
      if (requestError?.code === "case_reference_not_found" ||
          requestError?.code === "invalid_case_reference") {
        return "指定的证据、批次或告警不存在，请核对来源 ID。";
      }
      return requestError?.message || "案件操作失败";
    };
    const showMutationError = (notice, requestError) => {
      showNotice(notice, explainMutationError(requestError), true);
    };
    const renderDetailEmpty = (title, copy) => {
      setText("[data-case-detail-empty-title]", title);
      setText("[data-case-detail-empty-copy]", copy);
      detailEmpty?.removeAttribute("hidden");
      detailBody?.setAttribute("hidden", "");
    };
    const resetDetailEmpty = () => {
      setText(
        "[data-case-detail-empty-title]",
        cases.length ? "选择案件查看详情" : "还没有调查案件",
      );
      setText(
        "[data-case-detail-empty-copy]",
        cases.length
          ? "左侧选择案件后，可查看概览、证据引用和追加式时间线。"
          : "创建案件后，可把证据、批次和告警组织到同一条调查路径中。",
      );
    };

    const renderCaseRow = (item) => {
      const button = element("button", "case-list-item");
      button.type = "button";
      button.dataset.caseId = String(item.id);
      button.setAttribute(
        "aria-current",
        String(Number(selectedCase?.id) === Number(item.id)),
      );
      const icon = element("span", "business-row-icon");
      icon.append(element("span", "icon icon-clipboard-list"));
      const copy = element("span", "business-row-copy");
      copy.append(
        element("strong", "", caseLabel(item)),
        element("small", "", `${item.owner || "未指定负责人"} · ${formatDate(item.updated_at)}`),
        element(
          "small",
          "",
          `${Number(item.reference_count) || 0} 个引用 · ${Number(item.event_count) || 0} 条时间线`,
        ),
      );
      button.append(
        icon,
        copy,
        element("span", statusBadgeClass(item.status), statusLabels[item.status] || "未知"),
      );
      button.addEventListener("click", () => openCase(item.id));
      return button;
    };

    const renderCaseList = () => {
      const visible = filter?.value
        ? cases.filter((item) => item.status === filter.value)
        : cases;
      list.replaceChildren(...visible.map(renderCaseRow));
      list.toggleAttribute("hidden", visible.length === 0);
      empty?.toggleAttribute("hidden", visible.length > 0);
      const openCount = cases.filter((item) => item.status === "open").length;
      setText("[data-case-total]", cases.length);
      setText("[data-case-open-count]", openCount);
      setText(
        "[data-case-summary]",
        cases.length
          ? `${openCount} 个进行中，${cases.length - openCount} 个已关闭或归档。`
          : "当前还没有案件。",
      );
    };

    const renderFactObject = (value) => {
      if (!value || typeof value !== "object" || Array.isArray(value)) {
        return "—";
      }
      const entries = Object.entries(value)
        .filter(([, item]) => item !== null && item !== "" && item !== undefined)
        .slice(0, 4)
        .map(([key, item]) => `${key}: ${
          typeof item === "object" ? JSON.stringify(item) : String(item)
        }`);
      return entries.length ? entries.join(" · ") : "—";
    };

    const renderTimeline = (events) => {
      const timeline = document.querySelector("[data-case-timeline]");
      const timelineEmpty = document.querySelector("[data-case-timeline-empty]");
      timeline?.replaceChildren(...events.map((event) => {
        const item = element("li", "case-timeline-item");
        item.dataset.action = String(event.action || "");
        const marker = element("span", "case-timeline-marker");
        marker.setAttribute("aria-hidden", "true");
        const copy = element("div", "case-timeline-copy");
        const heading = element("div", "case-timeline-heading");
        heading.append(
          element("strong", "", eventLabels[event.action] || event.action || "案件事件"),
          element("time", "", formatDate(event.created_at)),
        );
        copy.append(
          heading,
          element("small", "", `操作人：${event.actor || "未知"}`),
        );
        if (event.note) {
          copy.append(element("p", "", event.note));
        }
        if (event.next_state?.snapshot) {
          const kind = event.next_state.snapshot.kind;
          copy.append(element("p", "", kind === "report" ? "已归入报表摘要，详见概览。" : "已归入关联线索快照，详见相关线索。"));
        } else if (event.previous_state || event.next_state) {
          copy.append(element(
            "small",
            "",
            `状态变化：${renderFactObject(event.previous_state)} → ${renderFactObject(event.next_state)}`,
          ));
        }
        item.append(marker, copy);
        return item;
      }));
      timeline?.toggleAttribute("hidden", events.length === 0);
      timelineEmpty?.toggleAttribute("hidden", events.length > 0);
    };

    const renderConclusions = (events) => {
      const container = document.querySelector("[data-case-conclusion-list]");
      const emptyState = document.querySelector("[data-case-conclusion-empty]");
      const conclusions = events
        .filter((event) => event.action === "conclusion")
        .sort((left, right) => Number(right.sequence) - Number(left.sequence));
      const [latest, ...previous] = conclusions;
      const items = [];
      if (latest) {
        const current = element("article", "case-conclusion-current");
        current.append(
          element("span", "badge badge-green", "当前人工结论"),
          element("p", "case-conclusion-copy", latest.note || "结论内容为空。"),
          element(
            "small",
            "case-conclusion-meta",
            `操作人：${latest.actor || "未知"} · ${formatDate(latest.created_at)} · 事件 #${latest.sequence}`,
          ),
        );
        items.push(current);
      }
      if (previous.length) {
        const history = element("div", "case-conclusion-history");
        history.append(element("h4", "", "历史结论"));
        previous.forEach((event) => {
          const item = element("article", "case-conclusion-item");
          item.append(
            element("p", "case-conclusion-copy", event.note || "结论内容为空。"),
            element(
              "small",
              "case-conclusion-meta",
              `操作人：${event.actor || "未知"} · ${formatDate(event.created_at)} · 事件 #${event.sequence}`,
            ),
          );
          history.append(item);
        });
        items.push(history);
      }
      container?.replaceChildren(...items);
      container?.toggleAttribute("hidden", items.length === 0);
      emptyState?.toggleAttribute("hidden", items.length > 0);
    };

    const renderSnapshots = (events) => {
      const reports = document.querySelector("[data-case-report-snapshots]");
      const clues = document.querySelector("[data-case-clue-snapshots]");
      reports?.replaceChildren();
      clues?.replaceChildren();
      events.slice().reverse().forEach((event) => {
        const snapshot = event.next_state?.snapshot;
        if (!snapshot) return;
        const card = element("article", "case-reference-item");
        const scope = `${formatDate(snapshot.since)} 至 ${formatDate(snapshot.until)}`;
        const meta = `记录 #${event.sequence} · ${event.actor} · 生成于 ${formatDate(snapshot.generated_at)}`;
        if (snapshot.report) {
          const report = snapshot.report;
          const collection = report.collection;
          card.append(element("h3", "", "已保存的报表摘要"), element("small", "", meta),
            element("p", "", scope), element("p", "", `本期 ${report.total} 条消息，上期 ${report.previous_total} 条。`),
            element("p", "", `${collectionStateLabel(collection.state)} · ${collection.batch_count} 个批次 · ${collection.partial_batches} 个部分完成 · ${collection.failed_batches} 个失败 · ${collection.failure_windows} 个失败窗口`));
          reports?.append(card);
        } else if (snapshot.clue) {
          const clue = snapshot.clue;
          card.append(element("h3", "", `已保存的线索 · ${correlationTypeDetails[clue.type]?.label || "关联"}`),
            element("small", "", meta), element("p", "", scope),
            element("small", "", `线索 ${clue.group_id} · 匹配版本 ${clue.matcher_version} · 置信度 ${Math.round(clue.confidence * 100)}%`),
            element("p", "", clue.reason), element("small", "", `${clue.account_count} 个账号 · ${clue.source_count} 条来源${clue.truncated ? " · 分析范围或来源样本已截断" : ""}`));
          clue.sources.forEach((source) => {
            const details = element("details", "case-source-chain");
            details.append(element("summary", "", `账号 ${source.account_id} · ${peerLabels[source.peer_type]} ${source.peer_id} · 消息 #${source.message_id}`),
              element("p", "", `引用时证据 ${source.evidence_event_id || "缺失"} · SHA-256 ${source.content_sha256 || "缺失"}`));
            if (source.evidence_event_id) details.append(inspectEvidenceSource(source.evidence_event_id));
            card.append(details);
          });
          clues?.append(card);
        }
      });
    };

    const sourceDescription = (reference) => {
      const parts = [];
      if (reference.account_id) {
        parts.push(`账号 ${reference.account_id}`);
      }
      if (reference.peer_type && reference.peer_id) {
        parts.push(`${peerLabels[reference.peer_type] || reference.peer_type} ${reference.peer_id}`);
      }
      if (reference.message_id) {
        parts.push(`消息 #${reference.message_id}`);
      }
      if (reference.batch_id) {
        parts.push(`批次 ${reference.batch_id}`);
      }
      if (reference.alert_id) {
        parts.push(`告警 #${reference.alert_id}`);
      }
      if (reference.evidence_event_id) {
        parts.push(`证据 ${reference.evidence_event_id}`);
      }
      return parts.join(" · ") || "来源元数据未提供";
    };

    const referenceLink = (reference) => {
      if (
        reference.kind === "evidence" &&
        Number(reference.account_id) > 0 &&
        Number(reference.peer_id) > 0 &&
        Number(reference.message_id) > 0
      ) {
        const query = new URLSearchParams({
          chat: `${reference.peer_type}:${reference.peer_id}`,
          message: String(reference.message_id),
        });
        return `/accounts/${encodeURIComponent(reference.account_id)}/web?${query}`;
      }
      if (reference.kind === "batch" && reference.batch_id) {
        return `/monitor?batch=${encodeURIComponent(reference.batch_id)}`;
      }
      if (reference.kind === "alert" && Number(reference.alert_id) > 0) {
        return `/monitor/alerts?state=all&alert=${encodeURIComponent(reference.alert_id)}`;
      }
      return "";
    };

    const renderReferences = (references, chains = []) => {
      const container = document.querySelector("[data-case-reference-list]");
      const referencesEmpty = document.querySelector("[data-case-reference-empty]");
      const chainMap = new Map(
        chains
          .filter((chain) => chain && Number(chain.reference_id) > 0)
          .map((chain) => [Number(chain.reference_id), chain]),
      );
      container?.replaceChildren(...references.map((reference) => {
        const row = element("article", "case-reference-item");
        const heading = element("div", "case-reference-heading");
        const icon = element("span", "business-row-icon");
        icon.append(element(
          "span",
          `icon icon-${reference.kind === "alert" ? "bell-ring" : reference.kind === "batch" ? "activity" : "shield-check"}`,
        ));
        const copy = element("span", "business-row-copy");
        copy.append(
          element("strong", "", reference.label || kindLabels[reference.kind] || "案件引用"),
          element("small", "", kindLabels[reference.kind] || reference.kind || "未知来源"),
          element("small", "", sourceDescription(reference)),
        );
        const available = reference.available && reference.data_state === "available";
        const state = element(
          "span",
          available ? "badge badge-green" : "badge badge-orange",
          available ? "来源可用" : "来源不可用",
        );
        heading.append(icon, copy, state);
        const footer = element("div", "case-reference-footer");
        footer.append(element("small", "", `添加人：${reference.added_by || "未知"} · ${formatDate(reference.added_at)}`));
        const link = referenceLink(reference);
        if (link) {
          const locate = element("a", "text-button", reference.kind === "evidence" ? "定位原消息" : "查看来源");
          locate.href = link;
          footer.append(locate);
        }
        if (canWrite() && Number(reference.id) > 0) {
          const remove = element("button", "text-button case-remove-reference", "移除引用");
          remove.type = "button";
          remove.addEventListener("click", async () => {
            if (!window.confirm(`从案件移除引用“${reference.label || kindLabels[reference.kind] || "来源"}”？证据本身不会被删除。`)) {
              return;
            }
            remove.disabled = true;
            showNotice(error);
            try {
              await api(
                `/api/v1/cases/${encodeURIComponent(selectedCase.id)}/references/${encodeURIComponent(reference.id)}`,
                {method: "DELETE"},
              );
              showToast("案件引用已移除");
              await loadCase(selectedCase.id);
            } catch (requestError) {
              showNotice(error, explainMutationError(requestError), true);
            } finally {
              remove.disabled = false;
            }
          });
          footer.append(remove);
        }
        row.append(heading, footer);
        row.append(renderSourceChain(reference, chainMap.get(Number(reference.id))));
        return row;
      }));
      container?.toggleAttribute("hidden", references.length === 0);
      referencesEmpty?.toggleAttribute("hidden", references.length > 0);
    };

    const caseAccountIDs = (references) => new Set(
      references
        .map((reference) => Number(reference.account_id))
        .filter((accountID) => accountID > 0),
    );

    const clueSource = (source) => {
      const row = element("div", "case-clue-source");
      const copy = element("span", "case-clue-source-copy");
      copy.append(
        element(
          "strong",
          "",
          `${source.peer_title || peerLabels[source.peer_type] || "会话"} · 账号 ${source.account_id}`,
        ),
        element("small", "", `${source.sender || "未知发送者"} · ${formatDate(source.sent_at)}`),
      );
      if (source.text_preview) {
        copy.append(element("p", "", source.text_preview));
      }
      row.append(copy);
      if (
        Number(source.account_id) > 0 &&
        Number(source.peer_id) > 0 &&
        Number(source.message_id) > 0
      ) {
        const query = new URLSearchParams({
          chat: `${source.peer_type || "user"}:${source.peer_id}`,
          message: String(source.message_id),
          from: "/cases",
        });
        const locate = element("a", "text-button", "定位原消息");
        locate.href = `/accounts/${encodeURIComponent(source.account_id)}/web?${query}`;
        row.append(locate);
      }
      return row;
    };

    const renderClues = () => {
      const container = document.querySelector("[data-case-clue-list]");
      const emptyState = document.querySelector("[data-case-clue-empty]");
      const errorState = document.querySelector("[data-case-clues-error]");
      const note = document.querySelector("[data-case-clue-note]");
      const refresh = document.querySelector("[data-case-clues-refresh]");
      const groups = caseClues.items.filter((group) => (
        (Array.isArray(group.sources) ? group.sources : [])
          .some((source) => caseClues.accountIDs.has(Number(source.account_id)))
      ));
      if (note) {
        note.textContent = caseClues.note ||
          "关联结果仅用于发现线索，不代表账号属于同一自然人或组织；需结合原始消息人工核验。";
      }
      if (refresh) {
        refresh.disabled = caseClues.loading || !selectedCase;
        refresh.toggleAttribute("aria-busy", caseClues.loading);
      }
      if (!caseClues.accountIDs.size && !caseClues.loading) {
        showNotice(errorState);
        container?.replaceChildren();
        container?.setAttribute("hidden", "");
        emptyState?.removeAttribute("hidden");
        if (emptyState) {
          const heading = emptyState.querySelector("h3");
          const copy = emptyState.querySelector("p");
          if (heading) {
            heading.textContent = "案件还没有可分析的账号来源";
          }
          if (copy) {
            copy.textContent = "添加带账号的证据或告警引用后，再刷新相关线索。";
          }
        }
        return;
      }
      container?.replaceChildren(...groups.map((group) => {
        const details = correlationTypeDetails[group.type] || {
          label: group.type || "关联线索",
          icon: "activity",
        };
        const card = element("article", "case-clue-item");
        const heading = element("div", "case-clue-heading");
        const icon = element("span", "business-row-icon");
        icon.append(element("span", `icon icon-${details.icon}`));
        const copy = element("span", "case-clue-copy");
        copy.append(
          element("strong", "", group.match || details.label),
          element(
            "small",
            "",
            `${details.label}${group.network_label ? ` · ${group.network_label}` : ""} · ${Number(group.account_count) || 0} 个账号 · ${Number(group.source_count) || 0} 条来源`,
          ),
          element("p", "", group.confidence_reason || "请结合原始消息人工核验。"),
        );
        const currentStatus = group.disposition?.status || "pending";
        heading.append(
          icon,
          copy,
          element(
            "span",
            Number(group.confidence) >= 0.7 ? "badge badge-blue" : "badge badge-neutral",
            `${group.confidence_label || "低"}置信度 · ${correlationStatusLabels[currentStatus] || currentStatus}`,
          ),
        );
        const sources = element("div", "case-clue-sources");
        (Array.isArray(group.sources) ? group.sources : []).forEach((source) => {
          sources.append(clueSource(source));
        });
        if (group.sources_truncated) {
          sources.append(createEmptyCopy("来源较多，仅显示部分记录；完整线索仍需在关联分析页复核。"));
        }
        card.append(heading, sources);
        return card;
      }));
      container?.toggleAttribute("hidden", groups.length === 0);
      emptyState?.toggleAttribute("hidden", groups.length > 0);
      if (emptyState && groups.length === 0) {
        const heading = emptyState.querySelector("h3");
        const copy = emptyState.querySelector("p");
        if (heading) {
          heading.textContent = "当前范围内没有相关线索";
        }
        if (copy) {
          copy.textContent = "这可能代表没有发现线索，也可能表示所选时间范围内样例不足；请结合证据完整性判断。";
        }
      }
      if (caseClues.error) {
        showNotice(errorState, caseClues.error, true);
      } else if (groups.length && caseClues.loading) {
        showNotice(errorState, "正在刷新相关线索，当前展示上次读取结果。");
      } else {
        showNotice(errorState);
      }
    };

    const loadClues = async (caseID, force = false) => {
      if (!caseID) {
        return;
      }
      if (!force && caseClues.caseID === Number(caseID) && caseClues.loaded) {
        renderClues();
        return;
      }
      if (!caseClues.accountIDs.size) {
        caseClues.caseID = Number(caseID);
        caseClues.items = [];
        caseClues.note = "";
        caseClues.loaded = true;
        caseClues.error = "";
        renderClues();
        return;
      }
      const currentRequest = ++clueRequestID;
      caseClues.loading = true;
      caseClues.error = "";
      renderClues();
      try {
        const payload = await api("/api/v1/correlations?days=30&limit=50");
        if (
          currentRequest !== clueRequestID ||
          !selectedCase ||
          Number(selectedCase.id) !== Number(caseID)
        ) {
          return;
        }
        caseClues.caseID = Number(caseID);
        caseClues.items = Array.isArray(payload?.groups) ? payload.groups : [];
        caseClues.note = typeof payload?.governing_note === "string"
          ? payload.governing_note
          : "";
        if (caseClues.items.length === 0 && caseClues.accountIDs.size > 0) {
          caseClues.note = [
            caseClues.note,
            "如怀疑存在遗漏，请到关联分析页以更长范围复核，并先确认采集完整性。",
          ].filter(Boolean).join(" ");
        }
        caseClues.loaded = true;
        caseClues.error = "";
      } catch (requestError) {
        if (currentRequest !== clueRequestID) {
          return;
        }
        if (caseClues.caseID !== Number(caseID)) {
          caseClues.items = [];
          caseClues.note = "";
          caseClues.loaded = false;
        }
        caseClues.error = caseClues.loaded
          ? `相关线索刷新失败，当前仍展示上次读取结果：${requestError.message}`
          : `相关线索暂时无法读取：${requestError.message}`;
      } finally {
        if (currentRequest === clueRequestID) {
          caseClues.loading = false;
          renderClues();
        }
      }
    };

    const renderDetail = () => {
      detailEmpty?.toggleAttribute("hidden", Boolean(selectedDetail));
      detailBody?.toggleAttribute("hidden", !selectedDetail);
      if (!selectedDetail) {
        return;
      }
      const item = selectedDetail.case || selectedDetail.Case || {};
      const events = Array.isArray(selectedDetail.events) ? selectedDetail.events : [];
      const references = Array.isArray(selectedDetail.references) ? selectedDetail.references : [];
      const sourceChains = Array.isArray(selectedDetail.source_chains)
        ? selectedDetail.source_chains
        : [];
      setText("[data-case-title]", caseLabel(item));
      setText("[data-case-meta]", `案件 #${item.id || "—"} · 版本 ${item.version || "—"}`);
      const badge = document.querySelector("[data-case-status]");
      if (badge) {
        badge.className = statusBadgeClass(item.status);
        badge.textContent = statusLabels[item.status] || "未知";
      }
      setText("[data-case-overview-summary]", item.summary || "尚未填写摘要。");
      setText("[data-case-owner]", item.owner || "未指定");
      setText("[data-case-created-by]", item.created_by || "—");
      setText("[data-case-created-at]", formatDate(item.created_at));
      setText("[data-case-updated-at]", formatDate(item.updated_at));
      setText("[data-case-reference-count]", Number(item.reference_count ?? references.length) || 0);
      setText("[data-case-event-count]", Number(item.event_count ?? events.length) || 0);
      caseClues.accountIDs = caseAccountIDs(references);
      renderReferences(references, sourceChains);
      renderTimeline(events);
      renderConclusions(events);
      renderSnapshots(events);
      renderClues();
    };

    const setTab = (name) => {
      document.querySelectorAll("[data-case-tab]").forEach((tab) => {
        const active = tab.dataset.caseTab === name;
        tab.classList.toggle("active", active);
        tab.setAttribute("aria-selected", String(active));
        tab.tabIndex = active ? 0 : -1;
      });
      document.querySelectorAll("[data-case-panel]").forEach((panel) => {
        panel.hidden = panel.dataset.casePanel !== name;
      });
    };

    let detailRequest = 0;
    const loadCase = async (caseID) => {
      const version = ++detailRequest;
      try {
        const detail = await api(`/api/v1/cases/${encodeURIComponent(caseID)}`);
        if (version !== detailRequest || Number(selectedCase?.id) !== Number(caseID)) {
          return;
        }
        renderOperationExplanation(explanation);
        selectedDetail = detail || {};
        selectedCase = detail?.case || selectedCase;
        renderDetail();
        renderCaseList();
        await loadClues(caseID);
      } catch (requestError) {
        if (version !== detailRequest || Number(selectedCase?.id) !== Number(caseID)) return;
        selectedDetail = null;
        renderDetailEmpty("案件详情读取失败", "可重新选择本案，或刷新案件列表。");
        showNotice(error, requestError.message, true);
        renderOperationExplanation(explanation, {
          happened: "未能读取所选案件的详情。",
          impact: "本案的证据引用、时间线和人工结论暂时不可核对。",
          trust: "案件列表只提供摘要。此次读取无法确认详情是否完整。",
          next: "重新选择本案或点击“刷新”。",
        });
      }
    };

    const openCase = async (caseID) => {
      const found = cases.find((item) => Number(item.id) === Number(caseID));
      if (!found) {
        return;
      }
      selectedCase = found;
      renderOperationExplanation(explanation);
      selectedDetail = null;
      caseClues.caseID = 0;
      caseClues.items = [];
      caseClues.note = "";
      caseClues.loaded = false;
      caseClues.error = "";
      caseClues.accountIDs = new Set();
      setTab("overview");
      renderCaseList();
      renderDetailEmpty("正在读取案件详情", "正在加载概览、证据引用、时间线和人工结论。");
      showNotice(error);
      await loadCase(caseID);
    };

    const load = async () => {
      if (loading) {
        return;
      }
      loading = true;
      const currentRequest = ++requestID;
      showNotice(error);
      const refresh = document.querySelector("[data-case-refresh]");
      refresh?.setAttribute("disabled", "");
      refresh?.setAttribute("aria-busy", "true");
      try {
        const payload = await api("/api/v1/cases");
        if (currentRequest !== requestID) {
          return;
        }
        cases = Array.isArray(payload?.items) ? payload.items : [];
        renderOperationExplanation(explanation);
        if (
          selectedCase &&
          !cases.some((item) => Number(item.id) === Number(selectedCase.id))
        ) {
          selectedCase = null;
          selectedDetail = null;
        }
        renderCaseList();
        renderDetail();
        if (selectedCase) {
          await loadCase(selectedCase.id);
        } else {
          resetDetailEmpty();
        }
      } catch (requestError) {
        if (currentRequest === requestID) {
          ++detailRequest;
          cases = [];
          selectedCase = null;
          selectedDetail = null;
          setText("[data-case-total]", "—");
          setText("[data-case-open-count]", "—");
          renderOperationExplanation(explanation, {
            happened: "案件列表读取失败。",
            impact: "当前无法确认案件数量、状态和详情。",
            trust: "本次读取没有改变案件及其引用，空白列表不能用于判断案件数量。",
            next: "点击“刷新”重新读取案件列表。",
          });
          showNotice(error, requestError.message, true);
          list.replaceChildren();
          list.toggleAttribute("hidden", true);
          empty?.toggleAttribute("hidden", true);
          setText("[data-case-summary]", "案件列表暂不可用。");
          renderDetailEmpty("案件列表暂时不可用", "请稍后重试，当前页面不会伪造案件数据。");
        }
      } finally {
        refresh?.removeAttribute("disabled");
        refresh?.removeAttribute("aria-busy");
        loading = false;
      }
    };

    const openCreate = () => {
      createForm?.reset();
      showNotice(createNotice);
      createDirty?.setActive(false);
      createDirty?.markClean();
      createDirty?.setActive(true);
      createDialog?.showModal();
      createForm?.elements.namedItem("title")?.focus();
    };
    const openEdit = () => {
      const item = selectedDetail?.case || selectedCase;
      if (!item || !canWrite()) {
        return;
      }
      editForm?.reset();
      editForm.elements.namedItem("expected_version").value = String(item.version || "");
      editForm.elements.namedItem("title").value = item.title || "";
      editForm.elements.namedItem("owner").value = item.owner || "";
      editForm.elements.namedItem("status").value = item.status || "open";
      editForm.elements.namedItem("summary").value = item.summary || "";
      showNotice(editNotice);
      editDirty?.setActive(true);
      editDialog?.showModal();
    };
    const openEvent = (action = "noted") => {
      if (!selectedCase || !canWrite()) {
        return;
      }
      eventForm?.reset();
      const actionField = eventForm?.elements.namedItem("action");
      if (actionField) {
        actionField.value = action;
      }
      showNotice(eventNotice);
      eventDirty?.setActive(false);
      eventDirty?.markClean();
      eventDirty?.setActive(true);
      eventDialog?.showModal();
      eventForm?.elements.namedItem("note")?.focus();
    };
    const updateReferenceField = () => {
      const kind = referenceKind?.value || "evidence";
      document.querySelectorAll("[data-case-reference-field]").forEach((field) => {
        field.hidden = field.dataset.caseReferenceField !== kind;
      });
      clearSourceSelection();
      if (sourceQuery) {
        sourceQuery.value = "";
      }
      sourceResults?.replaceChildren();
      sourceResults?.setAttribute("hidden", "");
      if (sourceHint) {
        sourceHint.textContent = "默认查询最近 7 天，最多返回 50 条定位元数据。";
      }
      searchCaseSources("");
    };
    const referenceField = (kind) => ({
      evidence: "evidence_event_id",
      batch: "batch_id",
      alert: "alert_id",
    })[kind] || "";
    const clearSourceSelection = () => {
      sourceSelected?.setAttribute("hidden", "");
      if (sourceSelectedCopy) {
        sourceSelectedCopy.textContent = "";
      }
    };
    const sourceOptionCopy = (item) => {
      const parts = [
        item.kind === "evidence"
          ? `证据 ${item.id}`
          : item.kind === "batch"
            ? `批次 ${item.id}`
            : `告警 #${item.id}`,
        item.peer_title || `${peerLabels[item.peer_type] || "会话"} ${item.peer_id}`,
        `账号 ${item.account_id}`,
      ];
      if (item.message_id) {
        parts.push(`消息 #${item.message_id}`);
      }
      if (item.status) {
        parts.push(item.status);
      }
      if (item.rule_name) {
        parts.push(item.rule_name);
      }
      if (item.observed_at) {
        parts.push(formatDate(item.observed_at));
      } else if (item.finished_at) {
        parts.push(formatDate(item.finished_at));
      } else if (item.created_at) {
        parts.push(formatDate(item.created_at));
      }
      return parts.filter(Boolean).join(" · ");
    };
    const chooseSource = (item) => {
      const kind = referenceKind?.value || "evidence";
      if (!item || item.kind !== kind) {
        return;
      }
      const field = referenceField(kind);
      const input = referenceForm?.elements.namedItem(field);
      if (input) {
        input.value = String(item.id || "");
      }
      if (sourceSelectedCopy) {
        sourceSelectedCopy.textContent = sourceOptionCopy(item);
      }
      sourceSelected?.removeAttribute("hidden");
      if (sourceResults) {
        sourceResults.hidden = true;
      }
      if (sourceQuery) {
        sourceQuery.value = "";
      }
      if (sourceHint) {
        sourceHint.textContent = "已选择来源；仍可展开手工 ID 修改。";
      }
      showNotice(referenceNotice);
    };
    const renderSourceOptions = (items) => {
      if (!sourceResults) {
        return;
      }
      sourceResults.replaceChildren(...items.map((item) => {
        const button = element("button", "case-source-option");
        button.type = "button";
        button.setAttribute("role", "option");
        button.append(
          element("strong", "", item.kind === "alert" ? `告警 #${item.id}` : item.id),
          element("small", "", sourceOptionCopy(item)),
        );
        button.addEventListener("click", () => chooseSource(item));
        return button;
      }));
      sourceResults.hidden = items.length === 0;
      if (!items.length && sourceHint) {
        sourceHint.textContent = "没有符合条件且仍可引用的来源。";
      }
    };
    const searchCaseSources = async (query) => {
      if (!referenceForm || !sourceResults || !canWrite()) {
        return;
      }
      const currentRequest = ++sourceRequestID;
      const kind = referenceKind?.value || "evidence";
      const params = new URLSearchParams({kind, limit: "50"});
      if (String(query || "").trim()) {
        params.set("q", String(query || "").trim());
      }
      sourceResults.setAttribute("aria-busy", "true");
      try {
        const payload = await api(`/api/v1/cases/sources?${params}`);
        if (currentRequest !== sourceRequestID ||
            kind !== (referenceKind?.value || "evidence")) {
          return;
        }
        renderSourceOptions(Array.isArray(payload?.items) ? payload.items : []);
      } catch (requestError) {
        if (currentRequest !== sourceRequestID) {
          return;
        }
        sourceResults.replaceChildren();
        sourceResults.hidden = true;
        if (sourceHint) {
          sourceHint.textContent = requestError.message || "来源候选读取失败。";
        }
      } finally {
        sourceResults.removeAttribute("aria-busy");
      }
    };
    const openReference = () => {
      if (!selectedCase || !canWrite()) {
        return;
      }
      referenceForm?.reset();
      updateReferenceField();
      showNotice(referenceNotice);
      referenceDirty?.setActive(true);
      referenceDialog?.showModal();
      sourceQuery?.focus();
    };

    document.querySelectorAll("[data-case-create]").forEach((button) => {
      button.addEventListener("click", openCreate);
    });
    document.querySelectorAll("[data-case-dialog-close]").forEach((button) => {
      button.addEventListener("click", () => {
        closeDialog(button.closest("dialog"));
      });
    });
    document.querySelector("[data-case-edit]")?.addEventListener("click", openEdit);
    document.querySelector("[data-case-event-open]")?.addEventListener("click", () => openEvent("noted"));
    document.querySelector("[data-case-conclusion-open]")
      ?.addEventListener("click", () => openEvent("conclusion"));
    document.querySelector("[data-case-clues-refresh]")
      ?.addEventListener("click", () => {
        if (selectedCase) {
          loadClues(selectedCase.id, true);
        }
      });
    document.querySelector("[data-case-reference-open]")?.addEventListener("click", openReference);
    referenceKind?.addEventListener("change", updateReferenceField);
    sourceQuery?.addEventListener("input", () => {
      window.clearTimeout(sourceTimer);
      sourceTimer = window.setTimeout(() => {
        searchCaseSources(sourceQuery.value);
      }, 220);
    });
    sourceClear?.addEventListener("click", () => {
      const field = referenceField(referenceKind?.value || "evidence");
      const input = referenceForm?.elements.namedItem(field);
      if (input) {
        input.value = "";
      }
      clearSourceSelection();
      if (sourceHint) {
        sourceHint.textContent = "默认查询最近 7 天，最多返回 50 条定位元数据。";
      }
      searchCaseSources("");
      sourceQuery?.focus();
    });
    document.querySelector("[data-case-refresh]")?.addEventListener("click", () => load());
    document.querySelectorAll("[data-case-tab]").forEach((tab) => {
      tab.addEventListener("click", () => setTab(tab.dataset.caseTab));
      tab.addEventListener("keydown", (event) => {
        const tabs = [...document.querySelectorAll("[data-case-tab]")];
        const index = tabs.indexOf(tab);
        let nextIndex = index;
        if (event.key === "ArrowRight") {
          nextIndex = (index + 1) % tabs.length;
        } else if (event.key === "ArrowLeft") {
          nextIndex = (index - 1 + tabs.length) % tabs.length;
        } else if (event.key === "Home") {
          nextIndex = 0;
        } else if (event.key === "End") {
          nextIndex = tabs.length - 1;
        } else {
          return;
        }
        event.preventDefault();
        const next = tabs[nextIndex];
        setTab(next.dataset.caseTab);
        next.focus();
      });
    });
    filter?.addEventListener("change", renderCaseList);

    createForm?.addEventListener("submit", async (event) => {
      event.preventDefault();
      const submit = createForm.querySelector('button[type="submit"]');
      const data = new FormData(createForm);
      submit.disabled = true;
      showNotice(createNotice);
      try {
        const payload = await api("/api/v1/cases", {
          method: "POST",
          body: JSON.stringify({
            title: String(data.get("title") || "").trim(),
            owner: String(data.get("owner") || "").trim(),
            summary: String(data.get("summary") || "").trim(),
          }),
        });
        createDirty?.markClean();
        createDirty?.setActive(false);
        closeDialog(createDialog);
        showToast("案件已创建");
        await load();
        if (payload?.case?.id) {
          await openCase(payload.case.id);
        }
      } catch (requestError) {
        showMutationError(createNotice, requestError);
      } finally {
        submit.disabled = false;
      }
    });

    editForm?.addEventListener("submit", async (event) => {
      event.preventDefault();
      const submit = editForm.querySelector('button[type="submit"]');
      const data = new FormData(editForm);
      if (!selectedCase) {
        return;
      }
      submit.disabled = true;
      showNotice(editNotice);
      try {
        await api(`/api/v1/cases/${encodeURIComponent(selectedCase.id)}`, {
          method: "PATCH",
          body: JSON.stringify({
            expected_version: Number(data.get("expected_version")),
            title: String(data.get("title") || "").trim(),
            owner: String(data.get("owner") || "").trim(),
            summary: String(data.get("summary") || "").trim(),
            status: String(data.get("status") || ""),
            note: String(data.get("note") || "").trim(),
          }),
        });
        editDirty?.markClean();
        editDirty?.setActive(false);
        closeDialog(editDialog);
        showToast("案件概览已更新");
        await load();
      } catch (requestError) {
        showMutationError(editNotice, requestError);
      } finally {
        submit.disabled = false;
      }
    });

    eventForm?.addEventListener("submit", async (event) => {
      event.preventDefault();
      const submit = eventForm.querySelector('button[type="submit"]');
      const data = new FormData(eventForm);
      if (!selectedCase) {
        return;
      }
      submit.disabled = true;
      showNotice(eventNotice);
      try {
        await api(`/api/v1/cases/${encodeURIComponent(selectedCase.id)}/events`, {
          method: "POST",
          body: JSON.stringify({
            action: String(data.get("action") || "noted"),
            note: String(data.get("note") || "").trim(),
          }),
        });
        eventDirty?.markClean();
        eventDirty?.setActive(false);
        closeDialog(eventDialog);
        showToast("调查记录已追加");
        await load();
        setTab(String(data.get("action") || "noted") === "conclusion" ? "conclusions" : "timeline");
      } catch (requestError) {
        showMutationError(eventNotice, requestError);
      } finally {
        submit.disabled = false;
      }
    });

    referenceForm?.addEventListener("submit", async (event) => {
      event.preventDefault();
      const submit = referenceForm.querySelector('button[type="submit"]');
      const data = new FormData(referenceForm);
      if (!selectedCase) {
        return;
      }
      const kind = String(data.get("kind") || "");
      const payload = {
        kind,
        label: String(data.get("label") || "").trim(),
      };
      if (kind === "evidence") {
        payload.evidence_event_id = String(data.get("evidence_event_id") || "").trim();
      } else if (kind === "batch") {
        payload.batch_id = String(data.get("batch_id") || "").trim();
      } else if (kind === "alert") {
        payload.alert_id = Number(data.get("alert_id"));
      }
      if (
        (kind === "evidence" && !payload.evidence_event_id) ||
        (kind === "batch" && !payload.batch_id) ||
        (kind === "alert" && (!Number.isFinite(payload.alert_id) || payload.alert_id <= 0))
      ) {
        showNotice(referenceNotice, "请填写所选来源类型的 ID。", true);
        return;
      }
      submit.disabled = true;
      showNotice(referenceNotice);
      try {
        await api(`/api/v1/cases/${encodeURIComponent(selectedCase.id)}/references`, {
          method: "POST",
          body: JSON.stringify(payload),
        });
        referenceDirty?.markClean();
        referenceDirty?.setActive(false);
        closeDialog(referenceDialog);
        clearSourceSelection();
        showToast("案件引用已添加");
        await load();
        setTab("references");
      } catch (requestError) {
        showMutationError(referenceNotice, requestError);
      } finally {
        submit.disabled = false;
      }
    });

    [createDialog, editDialog, eventDialog, referenceDialog].forEach((dialog) => {
      dialog?.addEventListener("cancel", (event) => {
        event.preventDefault();
        closeDialog(dialog);
      });
      dialog?.addEventListener("click", (event) => {
        if (event.target === dialog) {
          closeDialog(dialog);
        }
      });
    });

    loadPermissions()
      .then(load)
      .catch((requestError) => showNotice(error, requestError.message, true));
  };

  initDashboard();
  initGlobalNotifications();
  initAudit();
  initGroups();
  initMonitor();
  initMonitorTasks();
  initAlerts();
  initMessages();
  initCorrelations();
  initReports();
  initCases();
})();
