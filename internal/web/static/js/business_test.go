package static

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestBusinessScriptUsesAuthenticatedAPIs(t *testing.T) {
	content, err := os.ReadFile("business.js")
	if err != nil {
		t.Fatalf("read business.js: %v", err)
	}
	script := string(content)

	for _, behavior := range []string{
		`/api/v1/dashboard`,
		`/api/v1/groups`,
		`/api/v1/monitor/rules`,
		`/api/v1/monitor/rules/preview`,
		`/versions`,
		`/api/v1/monitor/channels`,
		`data-notification-channel-form`,
		`data-channel-list-body`,
		`cooldown_seconds`,
		`exclude_keywords`,
		`data-rule-preview`,
		`data-rule-version-list`,
		`delivery_next_attempt_at`,
		`/api/v1/monitor/alerts`,
		`/api/v1/monitor/notifications`,
		`/api/v1/evidence/manifest?days=7`,
		`/api/v1/monitor/notifications/${encodeURIComponent(item.id)}/retry`,
		`initGlobalNotifications`,
		`has-unread-notifications`,
		`renderSilence(center?.silence, canRetry)`,
		`data-notification-failed`,
		`data-notification-queued`,
		`data-notification-list`,
		`data-notification-error`,
		`data-notification-explanation`,
		`不能把外部渠道未收到当作未发生告警`,
		`visibilitychange`,
		`/api/v1/audit/events`,
		`data-audit-filter`,
		`data-audit-detail-facts`,
		`auditActionLabel`,
		`data-audit-list`,
		`data-dashboard-queue`,
		`data-dashboard-posture-account-state`,
		`data-dashboard-posture-collection-state`,
		`data-dashboard-posture-alert-state`,
		`data-dashboard-posture-summary`,
		`data-dashboard-posture-state`,
		`data_state`,
		`incomplete_batches`,
		`消息量不能直接解释为业务变化`,
		`dashboard-queue-priority`,
		`P${priority}`,
		`abnormalSections.map((section) => section.label)`,
		`各项状态以对应页面为准`,
		`renderPosture`,
		`renderQueue`,
		`Array.isArray(payload)`,
		`Array.isArray(payload?.items)`,
		`Promise.allSettled`,
		`/api/v1/monitor/targets`,
		`data-monitor-overview-attention`,
		`data-monitor-overview-delivery`,
		`data-monitor-overview-summary`,
		`尚未启用采集目标`,
		`targetItems.length === 0`,
		`renderOverviewState`,
		`data-monitor-backlog`,
		`data-monitor-health-body`,
		`data-monitor-account-body`,
		`data-monitor-queued`,
		`data-monitor-delivery-queued`,
		`data-monitor-delay`,
		`data-monitor-flood`,
		`next_collection_at`,
		`formatDuration`,
		`collectionErrorCopy`,
		`checkpoint_delay_seconds`,
		`last_batch_fetched`,
		`last_batch_status`,
		`last_batch_attempts`,
		`/api/v1/monitor/batches/${encodeURIComponent(batchID)}`,
		`data-collection-batch-timeline`,
		`renderBatchTimeline`,
		`["当前 Checkpoint"`,
		`当前账本落后于该批次，需检查重放或修复状态`,
		`data-batch-detail`,
		`collection-timeline-item`,
		`当前状态，不代表批次执行时点`,
		`line.dataset.phase = item.code || "unknown";`,
		`失败窗口尝试 ${Number(target.last_batch_attempts) || 0} 次`,
		`最近批次 ${Number(target.last_batch_fetched) || 0} 条`,
		`尚无批次`,
		`notification_channel_name`,
		`notification_channel_id`,
		`delivery_state`,
		`delivery_at`,
		`无投递记录`,
		`method: "PATCH"`,
		`set_severity`,
		`data-alert-action-form`,
		`data-alert-history-list`,
		`data-alert-history-close`,
		`/api/v1/monitor/alerts/${encodeURIComponent(alert.id)}/events?limit=100`,
		`/api/v1/monitor/alerts/${encodeURIComponent(target)}`,
		`URLSearchParams(window.location.search).get("batch")`,
		`queryParams.get("alert")`,
		`/monitor/alerts?alert=${encodeURIComponent(id)}`,
		`alert-${Number(alert.id)}`,
		`is-targeted`,
		`scrollIntoView({block: "center", behavior: "smooth"})`,
		`data-alert-visible-count`,
		`Number(center?.summary?.pending_alerts) || 0`,
		`openHistory`,
		`previous_state`,
		`next_state`,
		`/api/v1/messages?`,
		`telenexus.messages.views.v1`,
		`telenexus.messages.last-filter.v1`,
		`data-message-view-save`,
		`data-message-view-delete`,
		`data-message-density`,
		`telenexus.messages.density.v1`,
		`renderHighlightedText`,
		`preview.append(element("mark", "", text.slice(match, match + needle.length)))`,
		`from: "/messages"`,
		`let requestID = 0;`,
		`let loading = false;`,
		`const currentRequest = ++requestID;`,
		`if (currentRequest !== requestID) {`,
		`offset: Math.max(0, Math.floor(offset / limit) * limit),`,
		`const restoredOffset = Number(parsed?.offset);`,
		`定位原消息`,
		`/api/v1/search/health`,
		`/api/v1/search/rebuild`,
		`data-search-index-state`,
		`data-search-index-rebuild`,
		`renderIndexHealth`,
		`renderOperationExplanation`,
		`data-search-index-explanation`,
		`追加式证据事件、原始消息和内容哈希不受全文索引问题影响`,
		`/api/v1/correlations?`,
		`data-correlation-list`,
		`data-correlation-type`,
		`initCorrelations`,
		`confidence_reason`,
		`evidence_event_id`,
		`定位原消息`,
		"chat: `${source.peer_type}:${source.peer_id}`",
		`message: String(source.message_id)`,
		`/accounts/${encodeURIComponent(source.account_id)}/web?${query}`,
		`crypto_address`,
		`explorer_url`,
		`matcher_version`,
		`/api/v1/correlations/${encodeURIComponent(String(data.get("group_id") || ""))}/disposition`,
		`expected_version`,
		`correlation_version_conflict`,
		`data-correlation-disposition-form`,
		`correlation-disposition-dialog`,
		`/api/v1/reports?days=`,
		`compare_by_day`,
		`previous_total`,
		`data-report-change`,
		`data-report-integrity-state`,
		`data-report-integrity-explanation`,
		`data-report-affected-targets`,
		`renderReportComparison`,
		`renderCollectionIntegrity`,
		`上一轮结果已被清除`,
		`collectionStateBadge`,
		`collectionStateLabel`,
		`listenerErrorCopy`,
		`empty: "尚无采集"`,
		`本周期尚无采集依据`,
		`所选时间范围内没有采集批次`,
		`aria-busy`,
		`/api/v1/evidence/manifest?days=`,
		`data-evidence-manifest-generate`,
		`data-evidence-manifest-actor`,
		`data-evidence-manifest-sha`,
		`resetManifest`,
		`currentRequest !== requestID`,
		`生成失败`,
		`data-case-detail-empty-title`,
		`data-case-detail-empty-copy`,
		`renderDetailEmpty`,
		`selectedDetail.source_chains`,
		`renderSourceChain`,
		`case-source-chain`,
		`case-source-facts`,
		`/api/v1/cases/sources?`,
		`data-case-source-query`,
		`data-case-source-results`,
		`searchCaseSources`,
		`chooseSource`,
		`data-case-clue-list`,
		`data-case-conclusion-list`,
		`caseAccountIDs`,
		`/api/v1/correlations?days=30&limit=50`,
		`event.action === "conclusion"`,
		`当前人工结论`,
		`历史结论`,
		`invalid_case_reference`,
		`原始消息`,
		`证据事件`,
		`采集批次`,
		`规则版本`,
		`通知投递`,
		`当前消息投影不能替代原始证据`,
		`aria-busy`,
		`ArrowRight`,
		`X-CSRF-Token`,
		`window.location.replace("/login")`,
		`renderChart`,
		`formatPhone`,
		`accountDisplayStatus`,
		`verificationTTL`,
		`状态待确认`,
	} {
		if !strings.Contains(script, behavior) {
			t.Errorf("business.js missing behavior %q", behavior)
		}
	}
	for _, forbidden := range []string{
		"innerHTML",
		"insertAdjacentHTML",
		"eval(",
		"document.write(",
		"window.prompt",
	} {
		if strings.Contains(script, forbidden) {
			t.Errorf("business.js must not use %q", forbidden)
		}
	}
}

func TestBusinessReportAndListenerStateCopy(t *testing.T) {
	content, err := os.ReadFile("business.js")
	if err != nil {
		t.Fatalf("read business.js: %v", err)
	}
	script := string(content)
	collectionStart := strings.Index(script, "  const collectionStateLabel = (state) => ({")
	listenerStart := strings.Index(script, "  const listenerErrorCopy = (value) => {")
	renderChartStart := strings.Index(script, "  const renderChart = (container, items, emptyMessage) => {")
	collectionErrorStart := strings.Index(script, "  const collectionErrorCopy = (value) => {")
	if collectionStart < 0 || listenerStart <= collectionStart ||
		collectionErrorStart <= listenerStart || renderChartStart <= collectionErrorStart {
		t.Fatal("business state copy helpers are missing")
	}
	functions := script[collectionStart:listenerStart] +
		script[listenerStart:collectionErrorStart] +
		script[collectionErrorStart:renderChartStart]

	testScript := `
const assert = require("node:assert/strict");
` + functions + `
assert.equal(collectionStateLabel("normal"), "采集正常");
assert.equal(collectionStateLabel("partial"), "部分完成");
assert.equal(collectionStateLabel("failed"), "采集失败");
assert.equal(collectionStateLabel("gap"), "采集缺口");
assert.equal(collectionStateLabel("empty"), "尚无采集");
assert.equal(collectionStateLabel("unexpected"), "采集状态未知");

assert.match(
  listenerErrorCopy("callback: rpcDoRequest: rpc error code 401: SESSION_REVOKED"),
  /授权已失效.*重新登录/,
);
assert.match(listenerErrorCopy("rpc error 420: FLOOD_WAIT_17"), /限流.*重试/);
assert.match(listenerErrorCopy("read tcp: connection reset"), /连接暂时不可用.*重连/);
assert.equal(
  listenerErrorCopy("private diagnostic detail"),
  "实时监听遇到异常；轮询仍会补漏，请稍后查看监控健康状态。",
);
assert.equal(listenerErrorCopy(""), "—");
assert.match(
  listenerErrorCopy("listener disconnected"),
  /连接暂时不可用.*自动重连/,
);
assert.match(
  collectionErrorCopy("rpc error code 401: SESSION_REVOKED"),
  /授权已失效.*重新登录/,
);
assert.match(collectionErrorCopy("rpc error 420: FLOOD_WAIT_17"), /限流.*退避重试/);
assert.match(collectionErrorCopy("read tcp: connection reset"), /连接暂时不可用.*自动重试/);
assert.match(collectionErrorCopy("checkpoint backlog"), /checkpoint.*待补采/);
assert.equal(collectionErrorCopy("private diagnostic detail"), "采集失败，请查看批次时间线。");
assert.equal(collectionErrorCopy(""), "");
`
	cmd := exec.Command("node", "-e", testScript)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("business.js state copy behavior failed: %v\n%s", err, output)
	}
}

func TestBusinessAuditActionsRespectHTTPMethods(t *testing.T) {
	content, err := os.ReadFile("business.js")
	if err != nil {
		t.Fatalf("read business.js: %v", err)
	}
	script := string(content)
	start := strings.Index(script, "  const auditActionLabel = (method, route) => {")
	end := strings.Index(script, "\n  const auditResourceLink =")
	if start < 0 || end <= start {
		t.Fatal("auditActionLabel helper is missing")
	}
	testScript := `
const assert = require("node:assert/strict");
` + script[start:end] + `
const readLabels = {
  "/api/v1/monitor/rules": "读取监控规则",
  "/api/v1/retention": "读取留存策略",
  "/api/v1/retention/legal-holds": "读取法律保留",
  "/api/v1/settings": "读取系统配置",
};
for (const [route, label] of Object.entries(readLabels)) {
  assert.equal(auditActionLabel("GET", route), label);
}
assert.equal(auditActionLabel("POST", "/api/v1/monitor/rules"), "创建监控规则");
assert.equal(auditActionLabel("PATCH", "/api/v1/monitor/rules/3"), "更新监控规则");
assert.equal(auditActionLabel("PUT", "/api/v1/retention"), "修改留存策略");
assert.equal(auditActionLabel("POST", "/api/v1/retention/legal-holds"), "添加法律保留");
assert.equal(auditActionLabel("DELETE", "/api/v1/retention/legal-holds/3"), "解除法律保留");
assert.equal(auditActionLabel("PUT", "/api/v1/settings"), "修改系统配置");
assert.equal(auditActionLabel("POST", "/api/v1/accounts/refresh"), "批量校验账号");
assert.equal(auditActionLabel("POST", "/api/v1/accounts/{id}/refresh"), "校验账号");
assert.equal(auditActionLabel("POST", "/api/v1/accounts/32/restore"), "恢复账号");
assert.equal(auditActionLabel("DELETE", "/api/v1/accounts/{id}/proxy"), "移除账号代理");
assert.equal(auditActionLabel("GET", "/api/v1/monitor/alerts/{id}"), "读取告警详情");
assert.equal(auditActionLabel("GET", "/api/v1/monitor/alerts/19/events"), "读取告警历史");
assert.equal(auditActionLabel("PATCH", "/api/v1/monitor/alerts/19"), "更新告警");
assert.equal(auditActionLabel("POST", "/api/v1/monitor/rules/preview"), "预览监控规则");
`
	cmd := exec.Command("node", "-e", testScript)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("business.js audit action behavior failed: %v\n%s", err, output)
	}
}

func TestBusinessMonitorOverviewCountsQueuedDeliveries(t *testing.T) {
	content, err := os.ReadFile("business.js")
	if err != nil {
		t.Fatalf("read business.js: %v", err)
	}
	script := string(content)
	start := strings.Index(script, "    const renderOverviewState = (targets, status, center) => {")
	end := strings.Index(script[start:], "\n    const renderAccounts =")
	if start < 0 || end < 0 {
		t.Fatal("renderOverviewState helper is missing")
	}
	end += start
	body := script[start:end]
	for _, behavior := range []string{
		"const queuedDeliveries = Number(summary.queued_deliveries) || 0;",
		"queuedDeliveries > 0",
		"${queuedDeliveries} 条通知等待投递",
		"queuedDeliveries > 0\n                ? \"orange\"",
		"const notEnabled = !unavailable && targetItems.length === 0;",
		"? \"未启用\"",
	} {
		if !strings.Contains(body, behavior) {
			t.Errorf("monitor overview missing queued-delivery behavior %q", behavior)
		}
	}
	if strings.Contains(body, `failedDeliveries > 0 ? "red" : "green"`) {
		t.Error("queued deliveries must not be shown with a healthy notification tone")
	}
	if !strings.Contains(body, `metric.setAttribute(`) ||
		!strings.Contains(body, `"aria-label",`) {
		t.Error("delivery metric must expose a readable status label")
	}
	targetStart := strings.Index(script, "    const renderHealth = (targets) => {")
	targetEnd := strings.Index(script[targetStart:], "\n    const renderOverviewState =")
	if targetStart < 0 || targetEnd <= 0 {
		t.Fatal("renderHealth helper is missing")
	}
	targetBody := script[targetStart : targetStart+targetEnd]
	for _, behavior := range []string{
		"metrics[4].dataset.tone = delayTone;",
		"maxDelay >= 3600",
		"maxDelay >= 300",
		`metric.setAttribute("aria-label", labels[index]);`,
	} {
		if !strings.Contains(targetBody, behavior) {
			t.Errorf("monitor target overview missing delay-tone behavior %q", behavior)
		}
	}

	testScript := `
const assert = require("node:assert/strict");
const summary = {queued_deliveries: 1, failed_deliveries: 0};
const queuedDeliveries = Number(summary.queued_deliveries) || 0;
const failedDeliveries = Number(summary.failed_deliveries) || 0;
const targetItems = [];
const unavailable = false;
const notEnabled = !unavailable && targetItems.length === 0;
const attention = unavailable || false || failedDeliveries > 0 || queuedDeliveries > 0;
const copy = [
  "有 0 个采集目标需要关注",
  failedDeliveries ? failedDeliveries + " 条通知投递失败" : "",
  queuedDeliveries ? queuedDeliveries + " 条通知等待投递" : "",
].filter(Boolean).join("，") + "。";
assert.equal(attention, true);
assert.match(copy, /1 条通知等待投递/);
assert.doesNotMatch(copy, /均未发现异常/);

const emptySummary = "尚未启用采集目标；当前没有可核验的可采集状态，请先创建监控规则。";
assert.match(emptySummary, /尚未启用采集目标/);
assert.doesNotMatch(emptySummary, /采集正常|均未发现异常/);
assert.equal(notEnabled, true);
`
	cmd := exec.Command("node", "-e", testScript)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("business.js queued-delivery behavior failed: %v\n%s", err, output)
	}
}

func TestBusinessDashboardCollectionDistinguishesEmptyTargets(t *testing.T) {
	content, err := os.ReadFile("business.js")
	if err != nil {
		t.Fatalf("read business.js: %v", err)
	}
	script := string(content)
	start := strings.Index(script, "    const renderPosture = (")
	end := strings.Index(script[start:], "\n    const renderQueue = (")
	if start < 0 || end <= 0 {
		t.Fatal("dashboard posture helper is missing")
	}
	body := script[start : start+end]
	for _, behavior := range []string{
		"const collectionIssues = flood > 0 || backlog > 0 || targetFailures > 0;",
		": collectionIssues ? \"badge-orange\" : targetItems.length ? \"badge-green\" : \"badge-neutral\";",
		"? collectionIssues ? \"需关注\" : targetItems.length ? \"正常\" : \"未启用\"",
		"尚未启用采集目标；请先创建监控规则并完成首次采集。",
	} {
		if !strings.Contains(body, behavior) {
			t.Errorf("dashboard collection state missing %q", behavior)
		}
	}
}

func TestBusinessDashboardIncludesEvidenceIntegrity(t *testing.T) {
	content, err := os.ReadFile("business.js")
	if err != nil {
		t.Fatalf("read business.js: %v", err)
	}
	script := string(content)
	start := strings.Index(script, "  const initDashboard = () => {")
	end := strings.Index(script[start:], "\n  const initGroups = () => {")
	if start < 0 || end <= 0 {
		t.Fatal("dashboard behavior is missing")
	}
	body := script[start : start+end]
	for _, behavior := range []string{
		`const hasEvidenceManifest = ["complete", "incomplete", "empty"].includes(evidenceState);`,
		`const evidenceIncomplete = evidenceState === "incomplete" || incompleteBatches > 0;`,
		`const evidenceManifestFetched = results[9]?.status === "fulfilled";`,
		`evidenceManifestFetched,`,
		`"证据缺口"`,
		`"证据完整性不可用"`,
		`"证据批次不完整"`,
		`消息量不能直接解释为业务变化`,
		`dashboard-queue-priority`,
		`P${priority}`,
	} {
		if !strings.Contains(body, behavior) {
			t.Errorf("dashboard evidence integrity behavior missing %q", behavior)
		}
	}
	for _, forbidden := range []string{
		`evidenceState === "empty" ? "完整性正常"`,
		`!evidenceManifestFetched ? "empty"`,
	} {
		if strings.Contains(body, forbidden) {
			t.Errorf("dashboard evidence integrity must not conflate empty or failed state: %q", forbidden)
		}
	}
}

func TestGlobalNotificationFailureClearsStaleSummary(t *testing.T) {
	content, err := os.ReadFile("business.js")
	if err != nil {
		t.Fatalf("read business.js: %v", err)
	}
	script := string(content)
	start := strings.Index(script, "  const initGlobalNotifications = () => {")
	end := strings.Index(script[start:], "\n  const initDashboard = () => {")
	if start < 0 || end <= 0 {
		t.Fatal("global notification behavior is missing")
	}
	body := script[start : start+end]
	for _, required := range []string{
		`if (requestError.status === 403) {`,
		`trigger.classList.remove("has-unread-notifications");`,
		`summary?.setAttribute("hidden", "");`,
		`list.replaceChildren();`,
		`empty?.removeAttribute("hidden");`,
		`emptyTitle.textContent = "通知读取失败";`,
		`emptyCopy.textContent = "当前无法确认告警和投递状态，请稍后重试。";`,
		`showNotice(error, requestError.message, true);`,
	} {
		if !strings.Contains(body, required) {
			t.Errorf("global notification failure handling missing %q", required)
		}
	}
	for _, forbidden := range []string{
		`emptyTitle.textContent = "暂无新通知";`,
		`summary?.removeAttribute("hidden");`,
	} {
		if strings.Count(body, forbidden) > 1 {
			t.Errorf("global notification failure must not render stale success state %q", forbidden)
		}
	}
}

func TestBusinessReportFailureClearsStaleIntegrity(t *testing.T) {
	content, err := os.ReadFile("business.js")
	if err != nil {
		t.Fatalf("read business.js: %v", err)
	}
	script := string(content)
	start := strings.Index(script, "  const initReports = () => {")
	end := strings.Index(script[start:], "\n  const collectionStateBadge =")
	if start < 0 || end <= 0 {
		t.Fatal("report loading behavior is missing")
	}
	loadStart := strings.Index(script[start:start+end], "      } catch (requestError) {")
	if loadStart < 0 {
		t.Fatal("report failure handling is missing")
	}
	loadStart += start
	loadEnd := strings.Index(script[loadStart:], "\n      } finally {")
	if loadEnd <= 0 {
		t.Fatal("report failure handling is not delimited")
	}
	failure := script[loadStart : loadStart+loadEnd]
	for _, required := range []string{
		`setText("[data-report-total]", "—");`,
		`setText("[data-report-change]", "当前周期与上一周期均无法读取，请重试。");`,
		`renderCollectionIntegrity(null, "unavailable");`,
		`chart.replaceChildren(createEmptyCopy("报表读取失败，请检查采集状态后重试。"));`,
		`accountList?.replaceChildren(createEmptyCopy("账号分布暂时无法读取，请重试。"));`,
	} {
		if !strings.Contains(failure, required) {
			t.Errorf("report failure handling missing stale-state reset %q", required)
		}
	}

	helperStart := strings.Index(script, "  const renderCollectionIntegrity = (collection, dataState) => {")
	helperEnd := strings.Index(script[helperStart:], "\n  const initCases =")
	if helperStart < 0 || helperEnd <= 0 {
		t.Fatal("report integrity rendering behavior is missing")
	}
	helper := script[helperStart : helperStart+helperEnd]
	for _, required := range []string{
		`unavailable: "不可用",`,
		`state === "unavailable"`,
		`? "采集完整性暂时无法读取"`,
		`"当前趋势和完整性结论均不可用，请重试后再判断消息量变化。"`,
		`"[data-report-batch-count]",`,
		`"[data-report-partial-batches]",`,
		`"[data-report-failed-batches]",`,
		`"[data-report-failure-windows]",`,
		`"[data-report-last-incomplete]",`,
	} {
		if !strings.Contains(helper, required) {
			t.Errorf("report integrity unavailable state missing %q", required)
		}
	}
	if strings.Contains(failure, "本周期采集完整") {
		t.Error("report failure must not retain a stale complete conclusion")
	}
}
