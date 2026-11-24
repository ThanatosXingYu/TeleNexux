(() => {
  const scopes = new Map();
  const message = "当前页面有未保存的修改，确定离开吗？";

  const isControl = (node) => (
    node && typeof node.matches === "function" &&
    (node.matches("input, select, textarea") || node.isContentEditable)
  );

  const controlValue = (control) => {
    if (control.matches("input[type='checkbox'], input[type='radio']")) {
      return control.checked ? "1" : "0";
    }
    return control.value ?? "";
  };

  const controlsFor = (scope) => [...scope.querySelectorAll("[data-dirty-control]")]
    .filter(isControl);

  const snapshot = (scope) => new Map(
    controlsFor(scope).map((control, index) => [
      control.dataset.dirtyKey || `${index}:${control.name || control.id || control.type}`,
      controlValue(control),
    ]),
  );

  const currentValues = (state) => new Map(
    state.controls.map((control, index) => [
      control.dataset.dirtyKey || `${index}:${control.name || control.id || control.type}`,
      controlValue(control),
    ]),
  );

  const changed = (state) => {
    const values = currentValues(state);
    if (values.size !== state.baseline.size) {
      return true;
    }
    for (const [key, value] of values) {
      if (state.baseline.get(key) !== value) {
        return true;
      }
    }
    return false;
  };

  const anyDirty = () => [...scopes.values()].some((state) => state.active && changed(state));

  const register = (scope) => {
    if (!scope || typeof scope.querySelectorAll !== "function") {
      throw new TypeError("dirty scope must be an element");
    }
    let state = scopes.get(scope);
    if (!state) {
      state = {
        scope,
        active: true,
        controls: [],
        baseline: new Map(),
        onChange: null,
      };
      scopes.set(scope, state);
    }
    state.controls = controlsFor(scope);
    state.baseline = snapshot(scope);
    state.active = true;
    if (!state.onChange) {
      state.onChange = () => {
        scope.dispatchEvent(new CustomEvent("dirtychange", {
          detail: {dirty: changed(state)},
        }));
      };
      scope.addEventListener("input", state.onChange);
      scope.addEventListener("change", state.onChange);
    }
    return {
      scope,
      markClean: () => {
        state.controls = controlsFor(scope);
        state.baseline = snapshot(scope);
        state.onChange();
      },
      discard: () => {
        state.controls.forEach((control, index) => {
          const key = control.dataset.dirtyKey || `${index}:${control.name || control.id || control.type}`;
          const value = state.baseline.get(key);
          if (value === undefined) {
            return;
          }
          if (control.matches("input[type='checkbox'], input[type='radio']")) {
            control.checked = value === "1";
          } else {
            control.value = value;
          }
        });
        state.active = false;
        state.onChange();
      },
      setActive: (active) => {
        if (!active && changed(state) && state.active) {
          return false;
        }
        state.active = Boolean(active);
        if (state.active) {
          state.controls = controlsFor(scope);
          state.baseline = snapshot(scope);
        }
        state.onChange();
        return true;
      },
      deactivate: () => {
        state.active = false;
        state.onChange();
      },
      hasDirty: () => state.active && changed(state),
      confirmLeave: () => !state.active || !changed(state) || window.confirm(message),
    };
  };

  const unregister = (scope) => {
    const state = scopes.get(scope);
    if (!state) {
      return;
    }
    if (state.onChange) {
      scope.removeEventListener("input", state.onChange);
      scope.removeEventListener("change", state.onChange);
    }
    scopes.delete(scope);
  };

  const confirmLeave = () => !anyDirty() || window.confirm(message);
  let beforeUnloadBypass = false;
  const allowNextUnload = () => {
    beforeUnloadBypass = true;
    const reset = () => {
      beforeUnloadBypass = false;
    };
    if (window.setTimeout) {
      // Keep the bypass through the approved navigation without leaving it sticky.
      window.setTimeout(reset, 1000);
    } else {
      reset();
    }
  };

  window.addEventListener("beforeunload", (event) => {
    if (beforeUnloadBypass || !anyDirty()) {
      return;
    }
    event.preventDefault();
    event.returnValue = "";
  });

  document.addEventListener("click", (event) => {
    const link = event.target.closest("a[href]");
    if (!link || event.defaultPrevented || event.button !== 0 ||
      event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
      return;
    }
    const href = link.getAttribute("href") || "";
    if (!href || href.startsWith("#") || link.target === "_blank" ||
      link.hasAttribute("download")) {
      return;
    }
    if (!confirmLeave()) {
      event.preventDefault();
      event.stopImmediatePropagation();
    }
  }, true);

  window.TeleNexusDirty = Object.freeze({
    register,
    unregister,
    hasDirty: anyDirty,
    confirmLeave,
    allowNextUnload,
  });
})();
