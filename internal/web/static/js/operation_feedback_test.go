package static

import (
	"os/exec"
	"testing"
)

func TestOperationFeedbackRecovery(t *testing.T) {
	script := `
const assert = require("node:assert/strict");
const fields = {};
const nodes = [];
const details = {
  querySelector(key) { return fields[key] ??= {}; },
  remove() { nodes.splice(nodes.indexOf(this), 1); }
};
global.window = {};
global.document = {
  querySelector(selector) {
    return selector === "[data-operation-feedback-template]"
      ? {content: {firstElementChild: {cloneNode: () => details}}} : null;
  }
};
require("./operation_feedback.js");
const {showNotice} = window.TeleNexusFeedback;
const notice = {
  classList: {toggle() {}}, dataset: {auditError: ""},
  closest: () => null, after: (child) => nodes.push(child),
};
showNotice(notice, "<request failed>", true);
assert.equal(notice.textContent, "<request failed>");
assert.match(fields["[data-explanation-trust]"].textContent, /操作没有发生/);
showNotice(notice, "another error", true);
assert.equal(nodes.length, 1);
showNotice(notice, "已加载");
assert.equal(nodes.length, 0);
assert.equal(notice.hidden, false);
showNotice(notice, "读取失败", true);
assert.equal(nodes.length, 1);
showNotice(notice);
assert.equal(nodes.length, 0);
assert.equal(notice.hidden, true);
`
	if output, err := exec.Command("node", "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("feedback lifecycle: %v\n%s", err, output)
	}
}
