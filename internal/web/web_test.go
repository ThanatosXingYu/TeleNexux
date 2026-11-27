package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDashboardRendersSharedLayout(t *testing.T) {
	handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	body := recorder.Body.String()
	for _, expected := range []string{
		"<title>工作台 · TeleNexus</title>",
		"<h1>调查态势与待处理事项</h1>",
		`class="menu-entry active" href="/"`,
		`data-page-tabs data-current-path="/"`,
		`class="page-tab is-affix active" data-tab-path="/"`,
		"TeleNexus · Telegram 多账号管理平台",
		`data-dashboard-posture-summary`,
		`data-dashboard-queue`,
		`data-dashboard-refresh`,
		`class="stats card dashboard-stats"`,
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("dashboard body missing %q", expected)
		}
	}
}

func TestSearchItemsIncludeGroupContextAndPermissions(t *testing.T) {
	items := searchItems(navigation("/accounts"))
	labels := make(map[string]string, len(items))
	for _, item := range items {
		labels[item.Path] = item.Label
	}
	if labels["/accounts/groups"] != "账号管理 · 账号分组" {
		t.Fatalf("account group search item = %q", labels["/accounts/groups"])
	}
	if labels["/system/audit"] != "系统管理 · 操作审计" {
		t.Fatalf("audit search item = %q", labels["/system/audit"])
	}
	viewerNavigation := navigation("/", Session{
		Actor: "reader",
		Role:  "viewer",
		Permissions: []string{
			"case:read", "account:read", "monitor:read", "message:read",
			"report:read", "settings:read", "health:read",
		},
	})
	for _, item := range searchItems(viewerNavigation) {
		if item.Path == "/system/audit" {
			t.Fatal("viewer search items exposed a route without audit permission")
		}
	}
}

func TestSystemPagesUseSystemManagementContext(t *testing.T) {
	handler := newTestHandler(t)
	for _, test := range []struct {
		path string
		want string
	}{
		{path: "/system", want: `系统管理</a>`},
		{path: "/system/health", want: `系统管理</a>`},
	} {
		request := httptest.NewRequest(http.MethodGet, test.path, nil)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", test.path, recorder.Code)
		}
		if body := recorder.Body.String(); !strings.Contains(body, test.want) ||
			strings.Contains(body, `系统配置</a>`) {
			t.Fatalf("%s did not use the system management breadcrumb", test.path)
		}
	}
}

func TestEveryNavigationPageRenders(t *testing.T) {
	handler := newTestHandler(t)
	for _, page := range pages {
		t.Run(page.Path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, page.Path, nil)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", recorder.Code)
			}
			body := recorder.Body.String()
			if !strings.Contains(body, `aria-current="page"`) {
				t.Error("active page did not expose aria-current")
			}
			if !strings.Contains(body, `aria-expanded="true"`) {
				t.Error("active menu group was not expanded")
			}
			if strings.Contains(body, "当前版本已完成管理台布局") {
				t.Error("navigation page must not render the generic placeholder")
			}
		})
	}
}

func TestBusinessPagesExposeRealDataControls(t *testing.T) {
	handler := newTestHandler(t)
	tests := map[string][]string{
		"/accounts/groups": {"data-groups-grid", "data-group-form"},
		"/accounts": {
			"data-account-health-card",
			"data-account-health-list",
			"data-account-collectable-count",
			"data-account-degraded-count",
			"data-account-uncollectable-count",
			"account-health-legend",
		},
		"/monitor": {
			"data-monitor-rules-body",
			"data-monitor-health-body",
			"data-monitor-overview-state",
			"data-monitor-overview-attention",
			"data-monitor-overview-flood",
			"data-monitor-overview-backlog",
			"data-monitor-overview-delivery",
			"data-monitor-overview-delay",
			"data-monitor-account-body",
			"data-monitor-listener-body",
			"data-collection-batch-timeline",
			"data-collection-batch-close",
			`<th>操作</th>`,
			"data-monitor-run",
			"data-monitor-queued",
			"data-monitor-delivery-queued",
			"data-monitor-delivery-failed",
		},
		"/monitor/tasks": {
			"data-tasks-body",
			"data-monitor-rule-form",
			"data-monitor-channel",
			"data-notification-channel-form",
			"data-channel-create",
			"data-channel-list-body",
			"data-channel-list-error",
			`name="cooldown_seconds"`,
		},
		"/monitor/alerts": {
			"data-alerts-list",
			"data-alert-state",
			"data-alert-action-form",
			"data-alert-history-list",
			"data-alert-history-close",
		},
		"/messages": {
			"data-message-filter",
			"data-messages-body",
			"data-message-view-select",
			"data-message-view-save",
			"data-message-view-delete",
			"data-search-index-state",
			"data-search-index-rebuild",
			"data-search-index-explanation",
			"data-explanation-trust",
		},
		"/correlations": {
			"data-correlation-list",
			"data-correlation-days",
			"data-correlation-type",
			"data-correlation-refresh",
			`value="crypto_address"`,
			`data-correlation-disposition-form`,
		},
		"/cases": {
			"data-case-list",
			"data-case-tab=\"overview\"",
			`aria-controls="case-panel-overview"`,
			"data-case-tab=\"clues\"",
			"data-case-tab=\"conclusions\"",
			"data-case-clue-list",
			"data-case-conclusion-list",
			"data-case-clues-refresh",
			`role="tabpanel"`,
			"data-case-detail-empty-title",
			"data-case-create-form",
			"data-case-source-query",
			"data-case-source-results",
			"data-case-source-clear",
		},
		"/reports": {
			"data-report-chart",
			"data-report-table-body",
			"data-report-change",
			"data-report-integrity-state",
			"data-report-integrity-explanation",
			"data-report-batch-count",
			"data-report-partial-batches",
			"data-report-failed-batches",
			"data-report-failure-windows",
			"data-report-affected-targets",
			"每日消息量周期对比",
			"data-evidence-manifest-generate",
			"data-evidence-manifest-sha",
		},
		"/system/audit": {
			"data-audit-filter",
			"data-audit-list",
			"data-audit-detail-facts",
			"data-audit-pagination",
			"data-audit-permission",
		},
	}
	for path, expected := range tests {
		t.Run(path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", recorder.Code)
			}
			body := recorder.Body.String()
			for _, marker := range expected {
				if !strings.Contains(body, marker) {
					t.Errorf("%s missing %q", path, marker)
				}
			}
			if !strings.Contains(body, "business.js") {
				t.Errorf("%s does not load business interactions", path)
			}
		})
	}
}

func TestLoginRendersWithoutAdminShell(t *testing.T) {
	handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/login", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	body := recorder.Body.String()
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if !strings.Contains(body, `data-login-heading`) {
		t.Error("login page missing form title")
	}
	if strings.Contains(body, `class="sidebar"`) {
		t.Error("login page should not include the dashboard sidebar")
	}
	if strings.Contains(body, `minlength="8"`) ||
		strings.Contains(body, "至少 8 位") ||
		strings.Contains(body, `maxlength="128"`) ||
		strings.Contains(body, "最多 128 个字符") {
		t.Error("login page must allow local passwords without a format limit")
	}
	if strings.Contains(body, `minlength="12"`) || strings.Contains(body, "至少 12 位") {
		t.Error("login page still exposes the old 12-character password minimum")
	}
}

func TestUnknownPageReturns404(t *testing.T) {
	handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/missing", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
}

func TestStaticAssetsAreServed(t *testing.T) {
	handler := newTestHandler(t)
	tests := []string{"/static/css/app.css", "/static/js/app.js", "/static/img/logo.svg"}

	for _, path := range tests {
		t.Run(path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", recorder.Code)
			}
			if recorder.Header().Get("Content-Security-Policy") == "" {
				t.Error("security headers were not set")
			}
			if recorder.Header().Get("Cache-Control") != "no-cache" {
				t.Error("static assets must revalidate so updated UI code is visible")
			}
		})
	}
}

func TestNavigationUsesExpandableGroups(t *testing.T) {
	handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/accounts/groups", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	body := recorder.Body.String()
	if strings.Contains(body, `class="menu-label"`) {
		t.Error("sidebar should not use flat section labels")
	}
	if !strings.Contains(body, `data-submenu-toggle data-menu-tip="账号管理"`) {
		t.Error("account navigation must be an expandable submenu")
	}
	if !strings.Contains(body, `class="submenu is-open" id="submenu-accounts"`) {
		t.Error("current account submenu must be open")
	}
	if !strings.Contains(body, `class="submenu-item active" href="/accounts/groups"`) {
		t.Error("current child page must be highlighted")
	}
}

func TestDashboardUsesVectorIcons(t *testing.T) {
	handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	body := recorder.Body.String()
	for _, letterIcon := range []string{">账</span>", ">监</span>", ">消</span>", ">警</span>", ">务</span>", ">诊</span>"} {
		if strings.Contains(body, letterIcon) {
			t.Errorf("dashboard still uses letter tile %q", letterIcon)
		}
	}
	if !strings.Contains(body, `class="icon icon-users"`) {
		t.Error("dashboard should use the shared vector icon set")
	}
}

func TestAccountsPageRendersTelegramLoginFlow(t *testing.T) {
	handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/accounts", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	body := recorder.Body.String()
	for _, expected := range []string{
		"登录 Telegram 账号",
		`data-auth-step="phone"`,
		`data-auth-step="qr"`,
		`data-login-mode="qr"`,
		`data-login-mode="phone"`,
		`data-login-mode="username"`,
		`data-auth-step="code"`,
		`data-auth-step="password"`,
		`data-accounts-body`,
		`data-account-search`,
		`data-account-status-filter`,
		`data-account-batch-bar`,
		`name="country_code"`,
		`data-login-title`,
		`id="account-profile-dialog"`,
		`data-account-edit-form`,
		`id="account-delete-dialog"`,
		`data-qr-countdown`,
		`data-login-view-chat`,
		`data-login-view-web`,
		`class="menu-group is-open current"`,
		`class="submenu-item active" href="/accounts"`,
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("accounts page missing %q", expected)
		}
	}
	if strings.Contains(body, "账号列表尚未接入") {
		t.Error("accounts page must not render the generic placeholder")
	}
	if strings.Contains(body, "TELEGRAM ACCOUNT OPERATIONS") {
		t.Error("accounts page must not repeat the page title in the content header")
	}
	if strings.Contains(body, "<h2>已接入账号</h2>") {
		t.Error("accounts page must not repeat a content title above the account list")
	}
	for _, removed := range []string{`name="code_url"`, `data-fetch-code`, "接码链接读取"} {
		if strings.Contains(body, removed) {
			t.Errorf("accounts page still renders code receiving control %q", removed)
		}
	}
}

func TestSystemPageRendersEditableSettings(t *testing.T) {
	handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/system", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	body := recorder.Body.String()
	for _, expected := range []string{
		`data-settings-form`,
		`<div class="settings-form" data-settings-form data-dirty-scope>`,
		`type="button" data-settings-save`,
		`name="app_env"`,
		`name="log_level"`,
		`name="telegram_api_id"`,
		`name="telegram_api_hash"`,
		`name="http_addr"`,
		`data-settings-actions >`,
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("system page missing %q", expected)
		}
	}
	if strings.Contains(body, "系统设置尚未接入") {
		t.Error("system page must not render the generic placeholder")
	}
	if strings.Contains(body, "<form class=\"settings-form\" data-settings-form>") {
		t.Error("settings form must not nest the local user creation form")
	}
	for _, removedField := range []string{`name="code_url"`, `name="code_source"`, `name="fetch_code"`} {
		if strings.Contains(body, removedField) {
			t.Errorf("system page still renders code receiving field %q", removedField)
		}
	}
}

func TestSystemHealthOpensServiceStatus(t *testing.T) {
	handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/system/health", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	body := recorder.Body.String()
	for _, expected := range []string{
		`data-settings-tab="status">服务状态</button>`,
		`data-health-checks`,
		`class="submenu-item active" href="/system/health"`,
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("health settings page missing %q", expected)
		}
	}
	if !strings.Contains(body, `data-settings-panel="status" >`) {
		t.Error("service status panel must be visible by default on /system/health")
	}
}

func TestSystemWorkspacesRenderOnlyTheirOwnControls(t *testing.T) {
	handler := newTestHandler(t)
	for _, test := range []struct {
		path       string
		show, omit []string
	}{
		{"/system", []string{"data-settings-save"}, []string{"data-access-roles", "data-health-checks", "data-settings-panel=\"page\""}},
		{"/system/display", []string{"data-page-setting=\"footer\"", "data-settings-panel=\"page\"", "data-settings-panel=\"display\""}, []string{"data-settings-save", "data-auth-users-body", "name=\"http_addr\""}},
		{"/system/access", []string{"data-access-roles", "data-auth-users-body", "data-access-audit-body"}, []string{"data-settings-save", "data-health-checks", "name=\"http_addr\""}},
		{"/system/health", []string{"data-health-checks"}, []string{"data-settings-save", "data-auth-users-body", "name=\"http_addr\""}},
	} {
		t.Run(test.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, test.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d", rec.Code)
			}
			body := rec.Body.String()
			for _, marker := range test.show {
				if !strings.Contains(body, marker) {
					t.Errorf("missing %s", marker)
				}
			}
			for _, marker := range test.omit {
				if strings.Contains(body, marker) {
					t.Errorf("unexpected %s", marker)
				}
			}
		})
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/system?tab=display", nil))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/system/display?tab=display" {
		t.Errorf("legacy tab destination %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

func TestNestedRoutesKeepTheirParentMenuExpanded(t *testing.T) {
	groups := navigation("/system/health")
	for _, group := range groups {
		if group.Path != "" {
			continue
		}
		wantOpen := group.ID == "system"
		if group.Open != wantOpen {
			t.Errorf("group %q Open = %t, want %t", group.ID, group.Open, wantOpen)
		}
		wantCurrent := wantOpen
		if group.Current != wantCurrent {
			t.Errorf("group %q Current = %t, want %t", group.ID, group.Current, wantCurrent)
		}
	}
}

func TestOnlyCurrentNavigationGroupIsMarkedCurrent(t *testing.T) {
	handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/accounts", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	body := recorder.Body.String()
	if count := strings.Count(body, `class="menu-group is-open current" data-menu-group=`); count != 1 {
		t.Fatalf("current navigation group count = %d, want 1", count)
	}
	if !strings.Contains(body, `class="menu-group is-open current" data-menu-group="accounts"`) {
		t.Fatal("accounts navigation group must be current")
	}
	if !strings.Contains(body, `class="menu-group" data-menu-group="monitor"`) {
		t.Fatal("other navigation groups must be collapsed and lack current styling")
	}
}

func TestAuditNavigationAndPageRequireAuditPermission(t *testing.T) {
	renderer, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	session := Session{
		Actor:       "viewer",
		Role:        "viewer",
		Permissions: []string{"account:read", "dashboard:read"},
	}
	handler := renderer.Handler(session)
	request := httptest.NewRequest(http.MethodGet, "/system", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("system page status = %d, want 200", recorder.Code)
	}
	if strings.Contains(recorder.Body.String(), `href="/system/audit"`) {
		t.Fatal("audit navigation must be hidden from users without audit:read")
	}

	renderer, err = New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	handler = renderer.Handler(Session{
		Actor:       "auditor",
		Role:        "administrator",
		Permissions: []string{"audit:read"},
	})
	request = httptest.NewRequest(http.MethodGet, "/system/audit", nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("audit page status = %d, want 200", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `class="submenu-item active" href="/system/audit"`) {
		t.Fatal("audit page did not select the audit submenu")
	}
}

func TestAccountsTableKeepsAccountColumnShape(t *testing.T) {
	t.Parallel()

	handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/accounts", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	body := recorder.Body.String()
	for _, expected := range []string{
		`<th class="account-select-column">`,
		`<th>身份</th>`,
		`<th>联系方式</th>`,
		`<th>状态</th>`,
		`<th>代理</th>`,
		`<th>操作</th>`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("accounts table is missing %q", expected)
		}
	}
	accountTable := body
	if start := strings.Index(body, `<table class="accounts-table`); start >= 0 {
		accountTable = body[start:]
		if end := strings.Index(accountTable, "</table>"); end >= 0 {
			accountTable = accountTable[:end]
		}
	}
	if strings.Contains(accountTable, `<th>最近校验</th>`) {
		t.Fatal("accounts table must keep verification time in the status column")
	}
	if strings.Contains(accountTable, `<th>用户名</th>`) {
		t.Fatal("accounts table must merge username into identity and contact columns")
	}
	if strings.Contains(body, `class="accounts-table" data`) {
		t.Fatal("accounts table layout must not depend on runtime data attributes")
	}
}

func TestAccountDetailRendersChatViewer(t *testing.T) {
	handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/accounts/42", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, `data-account-id="42"`) {
		t.Error("account detail missing the account ID")
	}
	for _, expected := range []string{"data-chat-list", "data-message-list", "data-load-older"} {
		if !strings.Contains(body, expected) {
			t.Errorf("account detail missing chat viewer element %q", expected)
		}
	}
}

func TestAccountWorkspaceRendersStandaloneChatViewer(t *testing.T) {
	handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/accounts/42/web", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	body := recorder.Body.String()
	for _, expected := range []string{
		`class="telegram-client"`,
		`data-account-id="42"`,
		`data-telegram-client`,
		`data-chat-list`,
		`data-message-list`,
		`data-profile-panel`,
		`data-app-context-menu`,
		`搜索会话或用户名`,
		`data-app-context-action="select"`,
		`data-forward-search`,
		`仅为我删除`,
		`name="scope" value="me"`,
		`class="tg-rail-folders"`,
		`class="tg-composer"`,
		`/static/css/telegram_client.css`,
		`/static/js/telegram_client.js`,
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("account workspace missing %q", expected)
		}
	}
	for _, unexpected := range []string{`class="sidebar"`, `class="topbar"`, `class="tg-folders"`, `data-page-tabs`} {
		if strings.Contains(body, unexpected) {
			t.Errorf("account workspace must not include administration shell %q", unexpected)
		}
	}
}

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	renderer, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return renderer.Handler()
}
