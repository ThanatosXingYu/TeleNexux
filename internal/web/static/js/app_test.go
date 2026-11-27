package static

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

func TestScriptUsesOnlyReferencedControls(t *testing.T) {
	content, err := os.ReadFile("app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	script := string(content)

	requiredBehavior := []string{
		`sidebarToggle?.addEventListener`,
		`sidebar?.classList.toggle("is-open"`,
		`sidebar?.classList.remove("is-open")`,
		`data-submenu-toggle`,
		`setSubmenuOpen`,
		`aria-expanded`,
		`data-page-tabs`,
		`sessionStorage`,
		`window.sessionStorage.clear()`,
		`data-tab-close`,
		`data-tabs-close-others`,
		`data-login-view-web`,
		`target = "_blank"`,
		`userTrigger?.addEventListener`,
		`document.querySelector("[data-open-search]")`,
		`focusableElements`,
		`openPanelState`,
		`["verification", "最近校验"]`,
		`health-checked-at`,
		`closePanels(true)`,
		`settingsForm.querySelector(`,
		`formValue(authUserCreate, "password")`,
		`querySelectorAll("[data-toggle-breadcrumb]")`,
		`querySelectorAll("[data-toggle-tabs]")`,
		`data-account-profile`,
		`/api/v1/telegram/auth/send-code`,
		`/api/v1/telegram/auth/qr`,
		`startQRAuth`,
		`pollQRAuth`,
		`setAuthMode`,
		`data-auth-step`,
		`requestJSON`,
		`const element = (tag, className = "", text = "") => {`,
		`node.textContent = text`,
		`passwordForm?.addEventListener`,
		`if (!value) {`,
		`showNotice(authUsersNotice, "密码不能为空", true);`,
		`data-login-view-chat`,
		`loadMessages(items[0])`,
		`data-settings-tab`,
		`data-settings-panel`,
		`data-settings-actions`,
		`data-settings-save`,
		`readOnlySettingsTabs`,
		`data-access-roles`,
		`data-access-audit-body`,
		`/api/v1/auth/session`,
		`/api/v1/auth/access`,
		`/api/v1/audit/events?limit=8&method=POST`,
		`permission_catalog`,
		`current_role`,
		`roles.map((role) => {`,
		`catalog.get(permission)`,
		`data-page-setting`,
		`footer: true`,
		`shell.dataset.footer`,
		`accountRefreshWarnings`,
		`/api/v1/accounts/health`,
		`data-account-collectable-count`,
		`data-account-degraded-count`,
		`data-account-uncollectable-count`,
		`data-account-health-list`,
		`accountHealthCoreCapabilities`,
		`accountHealthSupportCapabilities`,
		`createCapabilityCell`,
		`["last_collection_success", "最近成功"],`,
		`const checkedLabel = key === "last_collection_success" ? "最近成功" : "校验于";`,
		`createCapabilityCell(healthCapabilities[key], checkedLabel)`,
		`loadAccountHealth`,
		`账号健康状态暂时不可用`,
		`item.last_verified_at = outcome.verified_at || item.last_verified_at`,
		`refreshed.last_verified_at = outcome.verified_at || refreshed.last_verified_at`,
		`item.refresh_skipped = Boolean(outcome.skipped)`,
		`refresh_skipped`,
		`已跳过`,
		`授权有效`,
		`data-qr-countdown`,
		`countryCode`,
		`openLoginDialog(account)`,
		`reloginAccountID = Number(account?.id) > 0 ? Number(account.id) : 0`,
		`body: JSON.stringify({account_id: reloginAccountID})`,
		`account_id: reloginAccountID`,
		`splitPhone(account.phone_number)`,
		`? formatPhone(phoneNumber)`,
		"phone_number: `+${String(data.get(\"phone_number\") || \"\").replace(/\\D/g, \"\")}`",
		`copyValue(formatPhone(account.phone_number), "手机号", "phone")`,
		`createAccountRowActions(account)`,
		`createAccountActionStack(account)`,
		`createAccountContact(account)`,
		`account-identity-username`,
		`account-status-verified`,
		`data-account-feedback`,
		`accountRowFeedback(account.id)`,
		`setAccountRowFeedback(account.id, feedback, feedbackKind)`,
		`account-action-more`,
		`account-action-menu`,
		`closeAccountActionMenu`,
		`element("span", "", "更多")`,
		`aria-haspopup`,
		`aria-controls`,
		`ArrowDown`,
		`ArrowUp`,
		`Home`,
		`End`,
		`appendMenuAction("账号资料"`,
		`appendMenuAction("重新登录"`,
		`appendMenuAction("删除账号"`,
		`hour: "2-digit",`,
		`minute: "2-digit",`,
		`event.key === "Tab" && openAccountActionMenu`,
		`const items = [...menu.querySelectorAll("[role='menuitem']")];`,
		`const leavingMenu = event.shiftKey`,
		`event.preventDefault();`,
		`webAction.textContent = status.key === "online" ? "打开 Web" : "查看 Web"`,
		`webAction.className = status.key === "online"`,
		`account-action-primary`,
		`if (/^\+\d+\s+\d+$/.test(raw)) {`,
		`return raw;`,
		"const normalized = `+${digits}`;",
		"return `${countryCode} ${normalized.slice(countryCode.length)}`;",
		`/api/v1/accounts/${encodeURIComponent(managedAccount.id)}`,
		`button button-primary button-compact`,
		`refreshSingleAccount(account)`,
		`refreshSelectedAccounts(accountIDs)`,
		`Promise.allSettled(accountIDs.map`,
		`outcome: Array.isArray(response?.outcomes) ? response.outcomes[0] : null`,
		`deferred: Boolean(outcome?.deferred)`,
		`skipped: Boolean(outcome?.skipped)`,
		`status: allAccounts.find((account) => Number(account.id) === accountID)?.status || "pending"`,
		`? {...item, refresh_deferred: true, status_reason: error.message}`,
		`loadAccounts(true, targets.map((account) => Number(account.id)))`,
		`new Set(accountRefreshWarnings.map((warning) => Number(warning.account_id))).size`,
		`data-accounts-refresh-label`,
		`if (!verifySessions) {`,
		`accountsLoading?.setAttribute("hidden", "");`,
		`automaticVerificationDue`,
		`automaticStatusCheckNeeded`,
		`verifyAccountStatuses(true)`,
		`if (automaticVerificationDue()) {`,
		`window.setInterval(maybeVerifyExpiredAccounts, automaticVerificationInterval)`,
		`document.visibilityState !== "visible"`,
		`accountVerificationInFlight`,
		`telenexus.account-verification-at`,
		`new URLSearchParams(window.location.search).get("relogin")`,
		`accountVerificationTTL = 10 * 60 * 1000`,
		`["online", "error"].includes(status)`,
		`Telegram 暂时不可达，未确认账号在线，请稍后重试`,
		`accountAvatarObserver`,
		`accountAvatarTimeout`,
		`resetAccountAvatarQueue`,
		"`/api/v1/accounts/${encodeURIComponent(account.id)}/avatar`",
		`data-account-offline`,
		`const state = accountStatus(account);`,
		`const available = state.key === "online";`,
		`offlineState?.toggleAttribute("hidden", available);`,
		`if (chatWorkspace && !chatWorkspace.hidden) {`,
		`data-account-search`,
		`data-account-batch-bar`,
		`/api/v1/accounts/refresh`,
		`include_deleted=true`,
		`data-account-show-deleted`,
		`data-open-relogin`,
		`account-relogin-dialog`,
		`openLoginDialog(existing || {phone_number: phoneNumber})`,
		`/restore`,
		`restoreAccount(account, restore)`,
		`const unavailable = candidates.filter(`,
		`if (unavailable.length === 1) {`,
		`.account-row-select input`,
		`/proxy/check`,
		`openProxyDialog(account)`,
		`proxy_url`,
	}
	for _, behavior := range requiredBehavior {
		if !strings.Contains(script, behavior) {
			t.Errorf("app.js missing behavior %q", behavior)
		}
	}

	if regexp.MustCompile(`\balert\(`).MatchString(script) {
		t.Error("app.js must not block navigation with alert dialogs")
	}
	for _, removed := range []string{
		`actionGroup.append(webAction, relogin, refreshAction`,
		`actionGroup.append(webAction, refreshAction, relogin`,
		`relogin.textContent = "重新登录"`,
		`profileAction.textContent = "资料"`,
		`proxyAction.textContent = account.proxy?.enabled`,
		`deleteAction.textContent = "删除"`,
		`tableCell(accountRowFeedback(account.id))`,
		`account-feedback-cell`,
		"feedback.id = `account-feedback-",
		`data-online-count`,
	} {
		if strings.Contains(script, removed) {
			t.Errorf("app.js retains obsolete direct account action %q", removed)
		}
	}
	for _, removed := range []string{"code_url", "fetch-code", "data-fetch-code"} {
		if strings.Contains(script, removed) {
			t.Errorf("app.js must not use code receiving behavior %q", removed)
		}
	}
}

func TestScriptAvoidsUnsafeDOMAPIs(t *testing.T) {
	content, err := os.ReadFile("app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	script := string(content)
	for _, forbidden := range []string{"innerHTML", "eval(", "document.write("} {
		if strings.Contains(script, forbidden) {
			t.Errorf("app.js must not use %q", forbidden)
		}
	}
}

func TestAccountActionMenuStylesStayCompact(t *testing.T) {
	content, err := os.ReadFile("../css/app.css")
	if err != nil {
		t.Fatalf("read app.css: %v", err)
	}
	styles := string(content)
	accountActionsStart := strings.Index(styles, ".account-actions {")
	if accountActionsStart < 0 {
		t.Fatal("app.css does not define account actions")
	}
	accountActionsEnd := strings.Index(styles[accountActionsStart:], ".account-identity-copy {")
	if accountActionsEnd < 0 {
		t.Fatal("app.css does not delimit account action styles")
	}
	accountActionsStyles := styles[accountActionsStart : accountActionsStart+accountActionsEnd]
	for _, expected := range []string{
		".accounts-table th:nth-child(6) {",
		".account-actions {",
		".account-action-more {",
		".account-action-menu {",
		".account-action-menu button.is-danger",
		".account-action-menu.is-above",
		".account-actions-stack {",
		".account-contact {",
		".account-identity-username {",
		".account-status-verified {",
	} {
		if !strings.Contains(styles, expected) {
			t.Errorf("app.css missing compact account action style %q", expected)
		}
	}
	if strings.Contains(accountActionsStyles, `grid-template-columns: repeat(3, minmax(0, 1fr));`) {
		t.Error("account actions must not render all six controls in a three-column grid")
	}
	desktopBreakpoint := strings.Index(styles, "@media (max-width: 767px)")
	mobileRules := ""
	if desktopBreakpoint >= 0 {
		mobileRules = styles[desktopBreakpoint:]
	}
	for _, expected := range []string{
		"@media (min-width: 768px) and (max-width: 1100px)",
		".accounts-table th:nth-child(6) {",
		".accounts-table th:nth-child(5),",
		"display: none;",
		"grid-template-columns: minmax(0, 1fr);",
		".account-toolbar .heading-actions {",
		".account-filter-search {",
		"grid-column: 1 / -1;",
		"@media (min-width: 921px) and (max-width: 1100px)",
		"grid-template-columns: minmax(150px, 1.5fr) repeat(2, minmax(104px, 0.65fr)) auto;",
	} {
		if !strings.Contains(styles, expected) {
			t.Errorf("app.css missing medium account-table style %q", expected)
		}
	}
	mediumStart := strings.Index(styles, "@media (min-width: 768px) and (max-width: 1100px)")
	if mediumStart < 0 {
		t.Fatal("app.css does not define the medium account-table breakpoint")
	}
	mediumRules := styles[mediumStart:]
	if closing := strings.Index(mediumRules, "\n}\n"); closing >= 0 {
		mediumRules = mediumRules[:closing]
	}
	if strings.Contains(mediumRules, "min-width: 1040px;") {
		t.Error("medium account tables must fit the viewport instead of requiring a 1040px scroll")
	}
	for _, obsolete := range []string{"position: sticky;", "right: 0;"} {
		if strings.Contains(mediumRules, obsolete) {
			t.Errorf("medium account tables must not rely on off-screen sticky actions: %q", obsolete)
		}
	}
	if !strings.Contains(mobileRules, ".accounts-table-wrap {") ||
		!strings.Contains(mobileRules, ".accounts-mobile-list {") {
		t.Error("account cards must only replace the desktop table below the 767px breakpoint")
	}
	intermediateBreakpoint := strings.Index(styles, "@media (max-width: 1100px)")
	intermediateRules := ""
	if intermediateBreakpoint >= 0 {
		intermediateRules = styles[intermediateBreakpoint:]
		if closing := strings.Index(intermediateRules, "\n}\n"); closing >= 0 {
			intermediateRules = intermediateRules[:closing]
		}
	}
	if strings.Contains(intermediateRules, ".accounts-table-wrap") {
		t.Error("a 1100px breakpoint must not hide the account table")
	}
}

func TestAccountsTableUsesSixColumns(t *testing.T) {
	content, err := os.ReadFile("../../templates/accounts.html")
	if err != nil {
		t.Fatalf("read accounts.html: %v", err)
	}
	template := string(content)
	tableStart := strings.Index(template, `<table class="accounts-table">`)
	if tableStart < 0 {
		t.Fatal("accounts.html does not define the accounts table")
	}
	table := template[tableStart:]
	headEnd := strings.Index(table, "</thead>")
	if headEnd < 0 {
		t.Fatal("accounts.html does not close the accounts table head")
	}
	tableHead := table[:headEnd]
	headers := regexp.MustCompile(`(?s)<th\b[^>]*>.*?</th>`).FindAllString(tableHead, -1)
	if len(headers) != 6 {
		t.Fatalf("accounts table header count = %d, want 6", len(headers))
	}
	if !strings.Contains(headers[0], "data-account-select-all") {
		t.Fatal("accounts table first column must be the account selection control")
	}
	for index, label := range []string{"身份", "联系方式", "状态", "代理", "操作"} {
		if !strings.Contains(headers[index+1], ">"+label+"<") {
			t.Errorf("accounts table column %d = %q, want %q", index+2, headers[index+1], label)
		}
	}
}

func TestAccountActionsKeepWebPrimaryAndMenuSecondary(t *testing.T) {
	content, err := os.ReadFile("app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	script := string(content)
	actionsStart := strings.Index(script, "const createAccountActions = (account) => {")
	if actionsStart < 0 {
		t.Fatal("app.js does not define createAccountActions")
	}
	actionsEnd := strings.Index(script[actionsStart:], "  const createAccountRowActions = (account) => {")
	if actionsEnd < 0 {
		t.Fatal("app.js does not delimit createAccountActions")
	}
	actions := script[actionsStart : actionsStart+actionsEnd]
	normalStart := strings.Index(actions, `const webAction = document.createElement("a");`)
	if normalStart < 0 {
		t.Fatal("createAccountActions does not define the Web link")
	}
	normalActions := actions[normalStart:]
	for _, expected := range []string{
		`webAction.textContent = status.key === "online" ? "打开 Web" : "查看 Web";`,
		`menu.className = "account-action-menu";`,
		`trigger.append(
      element("span", "", "更多"),`,
		`appendMenuAction("重新登录"`,
		`appendMenuAction("账号资料"`,
		`account.proxy?.enabled ? "代理设置" : "配置代理"`,
		`appendMenuAction("删除账号"`,
	} {
		if !strings.Contains(normalActions, expected) {
			t.Errorf("createAccountActions missing %q", expected)
		}
	}
	menuActionPattern := regexp.MustCompile(`appendMenuAction\(\s*"([^"]+)"`)
	menuActions := menuActionPattern.FindAllStringSubmatch(normalActions, -1)
	menuActionNames := make(map[string]int, len(menuActions))
	for _, match := range menuActions {
		menuActionNames[match[1]]++
	}
	for _, label := range []string{"校验状态", "重新登录", "账号资料", "删除账号"} {
		if menuActionNames[label] == 0 {
			t.Errorf("createAccountActions does not place %q in the more menu", label)
		}
	}
	testScript := `
const assert = require("node:assert/strict");
const document = {createElement(tag) {return {
  tag, dataset: {}, children: [], textContent: "", setAttribute() {}, addEventListener() {},
  append(...items) { this.children.push(...items) },
  get childElementCount() { return this.children.length },
}}};
const element = (tag, cls, label) => Object.assign(document.createElement(tag), {className:cls, textContent:label});
const accountStatus = a => ({key:a.status});
const isDeletedAccount = () => false;
let accountActionMenuSequence = 0, canLoginAccounts = true, canManageAccounts = true;
const verifyingAccountIDs = new Set();
` + actions + `
function buttons(status) {
  const row = createAccountActions({id:12, status});
  return row.children.map(b => b.textContent || b.children[0]?.children[0]?.textContent);
}
assert.deepEqual(buttons("online"), ["打开 Web", "校验状态", "更多"]);
assert.deepEqual(buttons("error"), ["查看 Web", "重新登录", "更多"]);
canLoginAccounts = false;
canManageAccounts = false;
assert.deepEqual(buttons("online"), ["打开 Web", "资料"]);
`
	if out, err := exec.Command("node", "-e", testScript).CombinedOutput(); err != nil {
		t.Fatalf("account action choices: %v\n%s", err, out)
	}
}

func TestAccountMobileCardsKeepActionsAndContactDetails(t *testing.T) {
	content, err := os.ReadFile("app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	script := string(content)
	cardStart := strings.Index(script, "const createAccountMobileCard = (account) => {")
	if cardStart < 0 {
		t.Fatal("app.js does not define createAccountMobileCard")
	}
	cardEnd := strings.Index(script[cardStart:], "  const closeProfileDialog = () => {")
	if cardEnd < 0 {
		t.Fatal("app.js does not delimit createAccountMobileCard")
	}
	card := script[cardStart : cardStart+cardEnd]
	for _, expected := range []string{
		`card.className = "account-mobile-card";`,
		`details.className = "account-mobile-details";`,
		`addDetail("手机号", copyValue(formatPhone(account.phone_number), "手机号", "phone"));`,
		"\n    addDetail(\n      \"用户名\",",
		`addDetail("最近更新", formatAccountDate(account.updated_at));`,
		"\n    addDetail(\n      \"最近校验\",",
		`addDetail("代理", proxyLabelFor(account));`,
		`card.append(header, details, createAccountActionStack(account));`,
	} {
		if !strings.Contains(card, expected) {
			t.Errorf("createAccountMobileCard missing %q", expected)
		}
	}
	stackStart := strings.Index(script, "const createAccountActionStack = (account) => {")
	if stackStart < 0 {
		t.Fatal("app.js does not define createAccountActionStack")
	}
	stackEnd := strings.Index(script[stackStart:], "  const createAccountMobileCard = (account) => {")
	if stackEnd < 0 {
		t.Fatal("app.js does not delimit createAccountActionStack")
	}
	stack := script[stackStart : stackStart+stackEnd]
	if !strings.Contains(stack, "stack.append(createAccountRowActions(account), accountRowFeedback(account.id));") {
		t.Error("mobile account cards must reuse the shared account action stack")
	}
}

func TestNavigationStylesHighlightOnlySelectedLeaf(t *testing.T) {
	content, err := os.ReadFile("../css/app.css")
	if err != nil {
		t.Fatalf("read app.css: %v", err)
	}
	styles := string(content)

	start := strings.Index(styles, ".menu-entry.active {")
	end := strings.Index(styles[start:], ".submenu {")
	if start < 0 || end < 0 {
		t.Fatal("app.css does not delimit navigation selection styles")
	}
	for _, rule := range []string{
		".menu-entry.active {",
		".submenu-item.active {",
	} {
		ruleStart := strings.Index(styles, rule)
		if ruleStart < 0 {
			t.Fatalf("app.css missing selected-navigation rule %q", rule)
		}
		ruleEnd := strings.Index(styles[ruleStart:], "}")
		if ruleEnd < 0 {
			t.Fatalf("app.css has an unterminated selected-navigation rule %q", rule)
		}
		if !strings.Contains(styles[ruleStart:ruleStart+ruleEnd], "background: var(--sidebar-selected);") {
			t.Errorf("%s must show the selected leaf background", rule)
		}
	}
	currentStart := strings.Index(styles, ".menu-group.current > .menu-submenu-title {")
	if currentStart >= 0 {
		currentEnd := strings.Index(styles[currentStart:], "}")
		if currentEnd >= 0 &&
			strings.Contains(styles[currentStart:currentStart+currentEnd], "background:") {
			t.Error("the current menu group must not be painted as a second selected row")
		}
	}
}

func TestAccountHealthMatrixStylesStayResponsive(t *testing.T) {
	content, err := os.ReadFile("../css/app.css")
	if err != nil {
		t.Fatalf("read app.css: %v", err)
	}
	styles := string(content)
	for _, expected := range []string{
		".account-health-summary {",
		"list-style: none;",
		".account-health-card[open] .account-health-summary::after {",
		".account-health-row {",
		"grid-template-columns: minmax(190px, 0.8fr) minmax(0, 2.6fr);",
		".account-health-capabilities {",
		"grid-template-columns: minmax(0, 1.25fr) minmax(0, 1fr);",
		".account-health-capability-grid {",
		".health-dot.is-healthy",
		".health-badge.is-degraded",
		".health-indicator.is-unavailable",
		"grid-template-columns: repeat(2, minmax(0, 1fr));",
	} {
		if !strings.Contains(styles, expected) {
			t.Errorf("app.css missing account health style %q", expected)
		}
	}
	if strings.Contains(styles, "min-width: 1150px;") {
		t.Error("account health matrix must not require horizontal scrolling")
	}
	mobileStart := strings.Index(styles, "@media (max-width: 767px)")
	if mobileStart < 0 {
		t.Fatal("app.css does not define the mobile account breakpoint")
	}
	mobileRules := styles[mobileStart:]
	if !strings.Contains(mobileRules, ".account-health-summary {\n    align-items: flex-start;") ||
		!strings.Contains(mobileRules, ".account-health-summary small {\n    overflow-wrap: anywhere;") ||
		!strings.Contains(mobileRules, ".account-health-row {\n    display: grid;\n    grid-template-columns: minmax(0, 1fr);") ||
		!strings.Contains(mobileRules, ".account-health-capabilities {\n    display: grid;\n    grid-template-columns: minmax(0, 1fr);") ||
		!strings.Contains(mobileRules, "grid-template-columns: repeat(auto-fit, minmax(128px, 1fr));") {
		t.Error("account health summary and matrix must adapt without overflow below 767px")
	}
}

func TestAuditTimelineActionsStayCompact(t *testing.T) {
	content, err := os.ReadFile("../css/app.css")
	if err != nil {
		t.Fatalf("read app.css: %v", err)
	}
	styles := string(content)
	start := strings.Index(styles, ".audit-timeline-actions {")
	if start < 0 {
		t.Fatal("app.css does not define audit timeline actions")
	}
	end := strings.Index(styles[start+1:], ".audit-detail-grid {")
	if end < 0 {
		t.Fatal("app.css does not delimit audit timeline action styles")
	}
	rules := styles[start : start+1+end]
	for _, expected := range []string{
		"flex-wrap: wrap;",
		"align-items: center;",
		".audit-timeline-actions .text-button {",
		"display: inline-flex;",
		"margin: 0;",
	} {
		if !strings.Contains(rules, expected) {
			t.Errorf("audit timeline actions missing compact style %q", expected)
		}
	}
}

func TestReferencedIconsExist(t *testing.T) {
	css, err := os.ReadFile("../css/app.css")
	if err != nil {
		t.Fatalf("read app.css: %v", err)
	}
	pattern := regexp.MustCompile(`url\("/static/img/icons/([a-z0-9-]+\.svg)"\)`)
	matches := pattern.FindAllStringSubmatch(string(css), -1)
	if len(matches) == 0 {
		t.Fatal("app.css does not reference any SVG icons")
	}
	for _, match := range matches {
		iconPath := "../img/icons/" + match[1]
		if _, err := os.Stat(iconPath); err != nil {
			t.Errorf("icon %q is referenced but missing: %v", iconPath, err)
		}
	}
}
