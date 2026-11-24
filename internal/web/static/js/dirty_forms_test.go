package static

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestDirtyFormsTrackValuesAndOneShotUnloadBypass(t *testing.T) {
	content, err := os.ReadFile("dirty_forms.js")
	if err != nil {
		t.Fatalf("read dirty_forms.js: %v", err)
	}

	testScript := `
const assert = require("node:assert/strict");

class FakeControl {
  constructor(name, value = "") {
    this.name = name;
    this.type = "text";
    this.value = value;
    this.checked = false;
    this.isContentEditable = false;
    this.dataset = {};
  }
  matches(selector) {
    if (selector === "input, select, textarea") {
      return true;
    }
    if (selector === "input[type='checkbox'], input[type='radio']") {
      return this.type === "checkbox" || this.type === "radio";
    }
    return false;
  }
}

class FakeScope {
  constructor(...controls) {
    this.controls = controls;
    this.listeners = new Map();
  }
  querySelectorAll() {
    return this.controls;
  }
  addEventListener(type, listener) {
    this.listeners.set(type, listener);
  }
  removeEventListener(type) {
    this.listeners.delete(type);
  }
  dispatchEvent(event) {
    event.target = this;
  }
}

const unloadListeners = [];
const timers = [];
global.window = {
  confirm: () => true,
  setTimeout: (callback) => {
    timers.push(callback);
  },
  addEventListener(type, listener) {
    if (type === "beforeunload") {
      unloadListeners.push(listener);
    }
  },
};
global.document = {
  addEventListener() {},
};
global.CustomEvent = class {
  constructor(type, options) {
    this.type = type;
    this.detail = options?.detail;
  }
};
` + string(content) + `

const control = new FakeControl("username", "initial");
const scope = new FakeScope(control);
const dirty = window.TeleNexusDirty.register(scope);

assert.equal(dirty.hasDirty(), false, "registered values start clean");
control.value = "changed";
assert.equal(dirty.hasDirty(), true, "changed values become dirty");
control.value = "initial";
assert.equal(dirty.hasDirty(), false, "returning to the baseline clears dirty state");
control.value = "saved";
dirty.markClean();
assert.equal(dirty.hasDirty(), false, "markClean establishes a new baseline");
control.value = "discarded";
dirty.discard();
assert.equal(control.value, "saved", "discard restores the last clean value");
assert.equal(dirty.hasDirty(), false, "discard deactivates the scope");

dirty.setActive(true);
control.value = "new dirty";
window.TeleNexusDirty.allowNextUnload();
let firstUnload = {defaultPrevented: false, returnValue: undefined};
unloadListeners[0](firstUnload);
assert.equal(firstUnload.defaultPrevented, false, "the explicit navigation may leave once");
assert.equal(timers.length, 1, "the unload bypass must expire after navigation");
timers[0]();
let nextUnload = {
  defaultPrevented: false,
  returnValue: undefined,
  preventDefault() {
    this.defaultPrevented = true;
  },
};
unloadListeners[0](nextUnload);
assert.equal(nextUnload.defaultPrevented, true, "later unloads must prompt again");
`
	cmd := exec.Command("node", "-e", testScript)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("dirty_forms.js behavior failed: %v\n%s", err, output)
	}
}

func TestDirtyFormsDoNotPersistFormValues(t *testing.T) {
	content, err := os.ReadFile("dirty_forms.js")
	if err != nil {
		t.Fatalf("read dirty_forms.js: %v", err)
	}
	script := string(content)
	for _, forbidden := range []string{
		"localStorage",
		"sessionStorage",
		"console.",
		"indexedDB",
		"document.cookie",
	} {
		if strings.Contains(script, forbidden) {
			t.Errorf("dirty form tracking must not persist or log values with %q", forbidden)
		}
	}
}
