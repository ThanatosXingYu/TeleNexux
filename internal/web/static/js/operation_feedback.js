(() => {
  const detailsByNotice = new WeakMap();
  const contexts = {
    accountHealthError: ["账号的授权、代理和采集能力尚未核实。", "需要以最近一次成功校验和采集时间判断账号健康。", "在账号列表刷新状态，再展开健康矩阵。"],
    groupsError: ["账号分组与成员清单待核对。", "当前显示的成员和分组数量可能是上次读取的结果。", "重新打开分组页，核对成员后再提交修改。"],
    tasksError: ["当前无法核实监控规则及启停状态。", "规则列表为空或状态未变，都不足以说明后台停止了采集。", "重新打开监控任务，并在采集健康页查看最近成功批次。"],
    alertsError: ["当前筛选下的告警列表或处理结果待核对。", "列表为空无法证明该时段没有告警。", "刷新列表并核对筛选条件，处理前查看对应告警的历史。"],
    auditError: ["本次筛选范围内的操作记录未能完整显示。", "当前结果无法证明某项操作没有发生。", "核对筛选范围和审计读取权限后，点击“刷新”。"],
    messagesIndexError: ["本次查询的消息范围和命中数量待核对。", "当前列表不足以证明某条消息不存在。", "重新执行查询，并检查索引健康及相应采集批次。"],
  };

  function showNotice(notice, message = "", isError = false) {
    if (!notice) return;
    notice.textContent = message;
    notice.hidden = !message;
    notice.classList.toggle("form-notice-error", isError);
    const previous = detailsByNotice.get(notice);
    if (!message || !isError) {
      previous?.remove();
      detailsByNotice.delete(notice);
      return;
    }
    const template = document.querySelector("[data-operation-feedback-template]");
    if (!template) return;
    const details = previous || template.content.firstElementChild.cloneNode(true);
    const form = notice.closest("form, dialog");
    const origin = form || notice.closest("section");
    const subject = form?.closest("dialog")?.querySelector(".dialog-header h2")?.textContent ||
      origin?.getAttribute("aria-label") || origin?.querySelector(".card-header h2")?.textContent ||
      document.querySelector("[data-page-tabs]")?.dataset.currentTitle || "当前页面";
    const context = Object.keys(contexts).find((key) => Object.hasOwn(notice.dataset, key));
    const copy = context ? {
      impact: contexts[context][0], trust: contexts[context][1], next: contexts[context][2],
    } : form ? {
      impact: `“${subject}”中的本次操作需要核对。`,
      trust: "以重新读取的状态为准。若请求已发出，页面提示无法单独确认是否生效。",
      next: "核对提示和输入。涉及提交或删除时，先检查现有记录，再决定是否重试。",
    } : {
      impact: `“${subject}”中与提示相关的数据或操作受到影响。`,
      trust: "当前显示的数量、空列表或旧状态不足以确认本次结果。",
      next: "根据提示检查筛选条件或访问权限，刷新该区域后再核对。持续失败时查看服务状态。",
    };
    for (const [key, value] of Object.entries(copy)) {
      details.querySelector(`[data-explanation-${key}]`).textContent = value;
    }
    if (!previous) {
      notice.after(details);
      detailsByNotice.set(notice, details);
    }
  }

  function renderOperationExplanation(root, explanation) {
    if (!root) return;
    for (const key of ["happened", "impact", "trust", "next"]) {
      root.querySelector(`[data-explanation-${key}]`).textContent = explanation?.[key] || "";
    }
    root.dataset.tone = explanation?.tone || "warning";
    root.hidden = !explanation;
  }

  window.TeleNexusFeedback = {showNotice, renderOperationExplanation};
})();
