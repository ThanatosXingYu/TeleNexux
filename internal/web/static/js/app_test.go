package static

import (
	"os"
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
		`data-tab-close`,
		`data-tabs-close-others`,
		`data-login-view-web`,
		`target = "_blank"`,
		`userTrigger?.addEventListener`,
		`document.querySelector("[data-open-search]")`,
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
		`password.minLength = 8`,
		`password.maxLength = 128`,
		`value.length < password.minLength`,
		`密码需为 8 到 128 个字符`,
		`data-login-view-chat`,
		`loadMessages(items[0])`,
		`data-settings-tab`,
		`data-settings-panel`,
		`data-settings-actions`,
		`readOnlySettingsTabs`,
		`data-page-setting`,
		`footer: true`,
		`shell.dataset.footer`,
		`accountRefreshWarnings`,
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
		`copyValue(formatPhone(account.phone_number), "手机号")`,
		`createAccountRowActions(account)`,
		`account-row-actions`,
		`account-row-updated`,
		`webAction.textContent = status.key === "online" ? "打开 Web" : "查看 Web"`,
		`webAction.className = status.key === "online"`,
		`actionGroup.append(webAction, relogin, refreshAction, profileAction, proxyAction, deleteAction)`,
		`actionGroup.append(webAction, refreshAction, relogin, profileAction, proxyAction, deleteAction)`,
		`if (/^\+\d+\s+\d+$/.test(raw)) {`,
		`return raw;`,
		"const normalized = `+${digits}`;",
		"return `${countryCode} ${normalized.slice(countryCode.length)}`;",
		`/api/v1/accounts/${encodeURIComponent(managedAccount.id)}`,
		`relogin.textContent = "重新登录"`,
		`["error", "stale"].includes(status.key)`,
		`button button-primary button-compact`,
		`refreshSingleAccount(account, refreshAction)`,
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
		`const online = activeAccounts.filter(`,
		`(item) => accountStatus(item).key === "online",`,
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
