// Package web serves the TeleNexus administration interface.
package web

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/ThanatosXingYu/TeleNexux/internal/auth"
)

//go:embed templates/*.html static/*
var assets embed.FS

type pageData struct {
	Title        string
	Section      string
	Description  string
	ActivePath   string
	TabPath      string
	Page         string
	SettingsTab  string
	SettingsTabs []settingsTab
	Breadcrumbs  []breadcrumb
	Navigation   []navGroup
	SearchItems  []navItem
	Account      accountSummary
	AccountID    int64
	Permissions  []string
}

type settingsTab struct {
	Key, Label string
}

func (p pageData) ShowsTab(key string) bool {
	return slices.ContainsFunc(p.SettingsTabs, func(tab settingsTab) bool { return tab.Key == key })
}

func (p pageData) Can(permission string) bool {
	return slices.Contains(p.Permissions, permission)
}

type breadcrumb struct {
	Label string
	Path  string
}

type navGroup struct {
	ID      string
	Label   string
	Icon    string
	Path    string
	Open    bool
	Current bool
	Items   []navItem
}

type navItem struct {
	Label string
	Path  string
}

type pageDefinition struct {
	Path        string
	Group       string
	Title       string
	Page        string
	Description string
}

type accountSummary struct {
	Name     string
	Initials string
	Role     string
}

type Session struct {
	Actor       string
	Role        string
	Permissions []string
}

type Renderer struct {
	templates  *template.Template
	fileServer http.Handler
}

func New() (*Renderer, error) {
	templates, err := template.ParseFS(assets, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse web templates: %w", err)
	}
	staticFS, err := fs.Sub(assets, "static")
	if err != nil {
		return nil, fmt.Errorf("open static assets: %w", err)
	}
	return &Renderer{
		templates:  templates,
		fileServer: http.FileServer(http.FS(staticFS)),
	}, nil
}

func (r *Renderer) Handler(sessions ...Session) http.Handler {
	session := defaultSession()
	if len(sessions) > 0 {
		session = sessions[0]
	}
	return r.handler(session)
}

func (r *Renderer) handler(session Session) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", r.fileServer))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, req *http.Request) {
		r.dashboard(w, req, sessionForRequest(req, session))
	})
	mux.HandleFunc("GET /login", r.login)
	mux.HandleFunc("GET /accounts", func(w http.ResponseWriter, req *http.Request) {
		r.accounts(w, req, sessionForRequest(req, session))
	})
	mux.HandleFunc("GET /accounts/{id}/web", func(w http.ResponseWriter, req *http.Request) {
		r.accountWorkspace(w, req, sessionForRequest(req, session))
	})
	mux.HandleFunc("GET /accounts/{id}", func(w http.ResponseWriter, req *http.Request) {
		r.accountDetail(w, req, sessionForRequest(req, session))
	})
	for _, page := range pages {
		if page.Path == "/accounts" {
			continue
		}
		mux.HandleFunc("GET "+page.Path, func(w http.ResponseWriter, req *http.Request) {
			if page.Page == "system" {
				r.system(page, w, req, sessionForRequest(req, session))
				return
			}
			r.businessPage(page, sessionForRequest(req, session))(w, req)
		})
	}
	return secureHeaders(mux)
}

func (r *Renderer) dashboard(w http.ResponseWriter, req *http.Request, session Session) {
	if req.URL.Path != "/" {
		r.notFound(w, req, session)
		return
	}
	r.render(w, pageData{
		Title:      "工作台",
		Section:    "工作台",
		ActivePath: "/",
		TabPath:    "/",
		Page:       "dashboard",
		Navigation: navigation("/", session),
		Breadcrumbs: []breadcrumb{
			{Label: "工作台"},
		},
		Account: accountForSession(session),
	})
}

func (r *Renderer) login(w http.ResponseWriter, _ *http.Request) {
	data := pageData{
		Title:   "登录",
		Section: "登录",
		Page:    "login",
	}
	if err := r.templates.ExecuteTemplate(w, "login.html", data); err != nil {
		http.Error(w, "render login page", http.StatusInternalServerError)
	}
}

func (r *Renderer) accounts(w http.ResponseWriter, _ *http.Request, session Session) {
	r.render(w, pageData{
		Title:       "账号列表",
		Section:     "账号列表",
		ActivePath:  "/accounts",
		TabPath:     "/accounts",
		Page:        "accounts",
		Navigation:  navigation("/accounts", session),
		Breadcrumbs: []breadcrumb{{Label: "工作台", Path: "/"}, {Label: "账号管理"}, {Label: "账号列表"}},
		Permissions: session.Permissions,
		Account:     accountForSession(session),
	})
}

func (r *Renderer) accountDetail(w http.ResponseWriter, req *http.Request, session Session) {
	accountID, err := strconv.ParseInt(req.PathValue("id"), 10, 64)
	if err != nil || accountID <= 0 {
		r.notFound(w, req, session)
		return
	}
	r.render(w, pageData{
		Title:       "账号详情",
		Section:     "账号详情",
		ActivePath:  "/accounts",
		TabPath:     req.URL.Path,
		Page:        "account-detail",
		Navigation:  navigation("/accounts", session),
		Breadcrumbs: []breadcrumb{{Label: "工作台", Path: "/"}, {Label: "账号管理", Path: "/accounts"}, {Label: "聊天查看"}},
		Account:     accountForSession(session),
		AccountID:   accountID,
	})
}

func (r *Renderer) accountWorkspace(w http.ResponseWriter, req *http.Request, session Session) {
	accountID, err := strconv.ParseInt(req.PathValue("id"), 10, 64)
	if err != nil || accountID <= 0 {
		r.notFound(w, req, session)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := r.templates.ExecuteTemplate(w, "telegram_client.html", struct {
		AccountID int64
	}{AccountID: accountID}); err != nil {
		http.Error(w, "render Telegram client", http.StatusInternalServerError)
	}
}

var systemTabs = map[string][]settingsTab{
	"/system":         {{"basic", "基础配置"}, {"telegram", "Telegram 应用"}, {"runtime", "运行参数"}, {"device", "设备身份"}},
	"/system/display": {{"page", "页面配置"}, {"display", "内容显示"}},
	"/system/access":  {{"access", "角色与权限"}, {"security", "登录与安全"}},
	"/system/health":  {{"status", "服务状态"}},
}

func (r *Renderer) system(page pageDefinition, w http.ResponseWriter, req *http.Request, session Session) {
	tabs := systemTabs[page.Path]
	requested := req.URL.Query().Get("tab")
	if page.Path == "/system" && requested != "" {
		for path, legacyTabs := range systemTabs {
			if path != page.Path && slices.ContainsFunc(legacyTabs, func(t settingsTab) bool { return t.Key == requested }) {
				http.Redirect(w, req, path+"?tab="+requested, http.StatusSeeOther)
				return
			}
		}
	}
	if page.Path == "/system/access" && !hasPermission(session, auth.PermissionUserRead) {
		tabs = tabs[:1]
	}
	active := tabs[0].Key
	for _, tab := range tabs {
		if tab.Key == requested {
			active = requested
		}
	}
	r.render(w, pageData{
		Title:        page.Title,
		Section:      page.Title,
		Description:  page.Description,
		ActivePath:   page.Path,
		TabPath:      page.Path,
		Page:         "system",
		SettingsTab:  active,
		SettingsTabs: tabs,
		Permissions:  session.Permissions,
		Navigation:   navigation(page.Path, session),
		Breadcrumbs:  []breadcrumb{{Label: "工作台", Path: "/"}, {Label: "系统管理", Path: "/system"}, {Label: page.Title}},
		Account:      accountForSession(session),
	})
}

func (r *Renderer) businessPage(page pageDefinition, session Session) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		path := "/" + strings.TrimPrefix(req.URL.Path, "/")
		groupLabel := groupLabelForPath(page.Path)
		breadcrumbs := []breadcrumb{{Label: "工作台", Path: "/"}}
		if groupLabel != "" {
			breadcrumbs = append(breadcrumbs, breadcrumb{Label: groupLabel})
		}
		breadcrumbs = append(breadcrumbs, breadcrumb{Label: page.Title})
		r.render(w, pageData{
			Title:       page.Title,
			Section:     page.Title,
			Description: page.Description,
			ActivePath:  path,
			TabPath:     path,
			Page:        page.Page,
			Navigation:  navigation(path, session),
			Breadcrumbs: breadcrumbs,
			Account:     accountForSession(session),
		})
	}
}

var pages = []pageDefinition{
	{Path: "/accounts", Group: "accounts", Title: "账号列表", Page: "accounts", Description: "管理、验证、监控 Telegram 账号"},
	{Path: "/accounts/groups", Group: "accounts", Title: "账号分组", Page: "account-groups", Description: "按业务场景组织多个 Telegram 账号"},
	{Path: "/monitor", Group: "monitor", Title: "实时监控", Page: "monitor", Description: "订阅群组、关键词和消息告警"},
	{Path: "/monitor/tasks", Group: "monitor", Title: "监控任务", Page: "monitor-tasks", Description: "配置采集范围、频率和通知渠道"},
	{Path: "/monitor/alerts", Group: "monitor", Title: "告警记录", Page: "monitor-alerts", Description: "查看已触发的监控告警"},
	{Path: "/messages", Group: "data", Title: "消息记录", Page: "messages", Description: "检索已采集的 Telegram 消息"},
	{Path: "/correlations", Group: "data", Title: "关联分析", Page: "correlations", Description: "发现跨账号重复链接、域名、发送者和文本线索"},
	{Path: "/reports", Group: "data", Title: "数据报表", Page: "reports", Description: "查看账号活跃度和监控趋势"},
	{Path: "/cases", Group: "cases", Title: "案件调查", Page: "cases", Description: "组织账号、证据、告警和人工判断"},
	{Path: "/system", Group: "system", Title: "运行配置", Page: "system", Description: "配置运行环境、Telegram 凭据与服务参数"},
	{Path: "/system/display", Group: "system", Title: "页面与显示", Page: "system", Description: "管理当前浏览器的显示偏好"},
	{Path: "/system/access", Group: "system", Title: "账号与权限", Page: "system", Description: "查看角色权限与本地用户"},
	{Path: "/system/health", Group: "system", Title: "服务状态", Page: "system", Description: "查看 Go 服务与基础设施状态"},
	{Path: "/system/audit", Group: "system", Title: "操作审计", Page: "system-audit", Description: "审查管理员和操作员的敏感操作"},
}

func navigation(activePath string, session ...Session) []navGroup {
	current := defaultSession()
	if len(session) > 0 {
		current = session[0]
	}
	groups := []navGroup{
		{ID: "workspace", Label: "工作台", Icon: "layout-dashboard", Path: "/"},
		{
			ID:    "accounts",
			Label: "账号管理",
			Icon:  "users",
			Items: []navItem{
				{Label: "账号列表", Path: "/accounts"},
				{Label: "账号分组", Path: "/accounts/groups"},
			},
		},
		{
			ID:    "monitor",
			Label: "监控中心",
			Icon:  "radio-tower",
			Items: []navItem{
				{Label: "实时监控", Path: "/monitor"},
				{Label: "监控任务", Path: "/monitor/tasks"},
				{Label: "告警记录", Path: "/monitor/alerts"},
			},
		},
		{
			ID:    "data",
			Label: "数据中心",
			Icon:  "messages-square",
			Items: []navItem{
				{Label: "消息记录", Path: "/messages"},
				{Label: "关联分析", Path: "/correlations"},
				{Label: "数据报表", Path: "/reports"},
			},
		},
	}
	if hasPermission(current, "case:read") {
		groups = append(groups, navGroup{
			ID:    "cases",
			Label: "调查空间",
			Icon:  "clipboard-list",
			Items: []navItem{
				{Label: "案件调查", Path: "/cases"},
			},
		})
	}
	systemItems := []navItem{
		{Label: "运行配置", Path: "/system"},
		{Label: "页面与显示", Path: "/system/display"},
		{Label: "账号与权限", Path: "/system/access"},
		{Label: "服务状态", Path: "/system/health"},
	}
	if hasPermission(current, "audit:read") {
		systemItems = append(systemItems, navItem{Label: "操作审计", Path: "/system/audit"})
	}
	groups = append(groups, navGroup{
		ID:    "system",
		Label: "系统管理",
		Icon:  "settings",
		Items: systemItems,
	})

	normalizedPath := "/" + strings.Trim(strings.TrimSpace(activePath), "/")
	if normalizedPath == "/" && strings.TrimSpace(activePath) != "/" {
		normalizedPath = activePath
	}
	for i := range groups {
		if groups[i].Path != "" {
			groups[i].Current = groups[i].Path == normalizedPath
			continue
		}
		for _, item := range groups[i].Items {
			if item.Path != normalizedPath {
				continue
			}
			groups[i].Open = true
			groups[i].Current = true
			break
		}
	}
	return groups
}

func groupLabelForPath(path string) string {
	for _, page := range pages {
		if page.Path != path {
			continue
		}
		for _, group := range navigation(path) {
			if group.ID == page.Group {
				return group.Label
			}
		}
	}
	return ""
}

func defaultSession() Session {
	return Session{
		Actor: "admin",
		Role:  "administrator",
		Permissions: []string{
			"audit:read", "dashboard:read", "account:read", "account:write",
			"group:read", "group:write", "chat:read", "chat:operate",
			"monitor:read", "monitor:write", "monitor:operate", "message:read",
			"message:write", "report:read", "retention:read", "retention:write",
			"case:read", "case:write",
			"settings:read", "settings:write", "telegram:auth", "user:read",
			"user:write", "health:read", "session",
		},
	}
}

func hasPermission(session Session, permission string) bool {
	for _, item := range session.Permissions {
		if item == permission {
			return true
		}
	}
	return false
}

func accountForSession(session Session) accountSummary {
	name := strings.TrimSpace(session.Actor)
	if name == "" {
		name = "本地用户"
	}
	role := map[string]string{
		"administrator": "系统管理员",
		"operator":      "操作员",
		"viewer":        "只读查看者",
	}[session.Role]
	if role == "" {
		role = session.Role
	}
	initials := []rune(strings.ToUpper(name))
	if len(initials) > 2 {
		initials = initials[:2]
	}
	return accountSummary{
		Name:     name,
		Initials: string(initials),
		Role:     role,
	}
}

func sessionForRequest(req *http.Request, fallback Session) Session {
	principal, ok := auth.PrincipalFromContext(req.Context())
	if !ok {
		return fallback
	}
	return Session{
		Actor:       principal.Actor,
		Role:        principal.Role,
		Permissions: auth.Permissions(principal.Role),
	}
}

func (r *Renderer) notFound(w http.ResponseWriter, req *http.Request, session Session) {
	w.WriteHeader(http.StatusNotFound)
	r.render(w, pageData{
		Title:       "页面不存在",
		Section:     "页面不存在",
		Description: "你访问的页面尚未创建，或链接已经失效。",
		ActivePath:  req.URL.Path,
		Page:        "notfound",
		Navigation:  navigation(req.URL.Path, session),
		Breadcrumbs: []breadcrumb{
			{Label: "工作台", Path: "/"},
			{Label: "页面不存在"},
		},
		Account: accountForSession(session),
	})
}

func (r *Renderer) render(w http.ResponseWriter, data pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	data.SearchItems = searchItems(data.Navigation)
	if err := r.templates.ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, "render page", http.StatusInternalServerError)
	}
}

func searchItems(groups []navGroup) []navItem {
	items := make([]navItem, 0, len(groups))
	for _, group := range groups {
		if group.Path != "" {
			items = append(items, navItem{Label: group.Label, Path: group.Path})
			continue
		}
		for _, item := range group.Items {
			items = append(items, navItem{
				Label: group.Label + " · " + item.Label,
				Path:  item.Path,
			})
		}
	}
	return items
}

func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:; font-src 'self'; frame-ancestors 'none'")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		if strings.HasPrefix(r.URL.Path, "/static/") {
			w.Header().Set("Cache-Control", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}
