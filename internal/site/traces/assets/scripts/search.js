function setupTraceSearch(form) {
  let results = document.querySelector("#results");
  const timeFilters = setupTimeFilters(form);
  const instancePicker = setupInstancePicker(form, () => results, timeFilters);
  const progress = document.querySelector("#query-progress");
  const timeout = document.querySelector("#query-timeout");
  const failure = document.querySelector("#query-failure");
  const failureMessage = failure.querySelector("p");
  const retry = failure.querySelector("button");
  const refresh = document.querySelector("#refresh-interval");
  const workspace = form.closest(".workspace");
  const drawer = workspace.querySelector(".trace-drawer");
  const panel = document.querySelector("#log-activity");
  const showActivity = setupActivity(panel, new URL(form.action).pathname, () => results.dataset.activityUrl);
  let active;
  let failed;
  let refreshAfter = 0;
  let refreshVersion = 0;

  function displayActivity() {
    const activityURL = results.dataset.activityUrl;
    refresh.closest(".refresh-control").hidden = !activityURL || !window.htmx;
    if (!activityURL) {
      panel.hidden = true;
      return;
    }
    const chart = results.querySelector("template[data-trace-activity]");
    if (chart) {
      showActivity(chart.content.querySelector(".activity-summary"));
      chart.remove();
    }
  }

  function refreshPaused() {
    const focused = document.activeElement;
    return !results.dataset.activityUrl || drawer.open || results.contains(focused) ||
      panel.contains(focused) || timeFilters.isEditingCustom() || instancePicker.isOpen();
  }

  function showFailure(ctx, message, retryAt = Infinity) {
    rememberTimeout();
    failed = ctx;
    refreshAfter = retryAt;
    timeout.hidden = true;
    if (failureMessage.textContent !== message) failureMessage.textContent = message;
    failure.hidden = false;
  }

  function showTimeout(ctx, retryAt = Infinity) {
    rememberTimeout(ctx);
    failed = ctx;
    refreshAfter = retryAt;
    failure.hidden = true;
    timeout.hidden = false;
  }

  function isTraceRequest({ sourceElement }) {
    return sourceElement === form || sourceElement === retry || sourceElement === refresh ||
      sourceElement?.matches("#results a.next, [data-instance-options]");
  }

  showTraceTimes(results);
  setupSpanSelection(results);
  const openTrace = setupTraceDrawer(workspace);
  if (openTrace) {
    form.addEventListener("submit", (event) => {
      const traceID = form.elements.trace_id;
      if (!traceID.value.trim()) {
        return;
      }
      event.preventDefault();
      event.stopImmediatePropagation();
      const url = new URL(results.dataset.lookupUrl, location.href);
      url.searchParams.set("trace_id", traceID.value.trim());
      openTrace(url, traceID);
    }, { capture: true });
  }
  displayActivity();

  if (!window.htmx) return;

  const rememberTimeout = bindTimeoutSearch(form, refresh);
  bindQueryRefresh(refresh, () => {
    if (!active && performance.now() >= refreshAfter && !refreshPaused()) {
      htmx.ajax("PUT", results.dataset.queryUrl, { source: refresh, swap: "outerHTML settle:0" });
    }
  }, () => {
    refreshVersion += 1;
    if (active?.traceAutomatic) {
      active.request.abort("superseded");
    }
  });
  retry.addEventListener("click", () => {
    const { method, action, body } = failed.request;
    htmx.ajax(method, action, { source: retry, target: results, swap: "outerHTML", values: Object.fromEntries(body ?? []) });
  });
  document.addEventListener("htmx:before:request", ({ detail: { ctx } }) => {
    if (isTraceRequest(ctx)) {
      active = ctx;
      ctx.target = results;
      ctx.traceAutomatic = ctx.sourceElement === refresh;
      ctx.traceRefreshVersion = refreshVersion;
      const retried = ctx.timeoutRetry ?? (ctx.sourceElement === retry ? failed : undefined);
      ctx.traceInstanceSelection = retried?.traceInstanceSelection ?? ctx.sourceElement.matches("[data-instance-options]");
      ctx.tracePaging = retried?.tracePaging ?? ctx.sourceElement.matches("#results a.next");
      ctx.tracePickerVersion = retried?.tracePickerVersion ?? timeFilters.version();
      if (!ctx.traceAutomatic) {
        timeout.hidden = true;
        failure.hidden = true;
        progress.textContent = progress.dataset.message;
      }
    }
  });
  document.addEventListener("htmx:after:request", (event) => {
    const { ctx } = event.detail;
    if (!isTraceRequest(ctx)) {
      return;
    }
    if (ctx !== active || drawer.open ||
        (ctx.traceAutomatic && (ctx.traceRefreshVersion !== refreshVersion || refreshPaused()))) {
      event.preventDefault();
      return;
    }

    const { response, text } = ctx;
    const fragment = isQueryFragment(response, "traces-results") && text.trim();
    if (fragment && response.status < 400) {
      return;
    }
    event.preventDefault();
    const retryAt = ctx.traceAutomatic ? queryRefreshRetryAt(response) : Infinity;
    if (queryFailureReason(response) === "timeout") {
      showTimeout(ctx, retryAt);
    } else {
      showFailure(ctx, queryFailureMessage(response, text, "traces-results", failure), retryAt);
    }
  });
  document.addEventListener("htmx:error", ({ detail: { ctx } }) => {
    if (ctx !== active) {
      return;
    }
    const { aborted, reason } = ctx.request.signal;
    if (reason === "timeout") {
      showTimeout(ctx);
    } else if (!aborted) {
      showFailure(ctx, failure.dataset.request);
    }
  });
  document.addEventListener("htmx:before:history:update", (event) => {
    const path = event.detail.history.path;
    if (active?.traceAutomatic || path === location.pathname + location.search) {
      event.preventDefault();
    }
  });
  document.addEventListener("htmx:before:swap", ({ detail: { ctx } }) => {
    if (ctx === active && ctx.traceAutomatic) {
      ctx.traceScroll = { page: window.scrollY, table: results.querySelector(".table-card")?.scrollLeft };
    }
  });
  document.addEventListener("htmx:after:swap", ({ detail: { ctx } }) => {
    if (ctx === active) {
      rememberTimeout();
      failed = undefined;
      refreshAfter = 0;
      if (document.activeElement === retry) {
        form.querySelector("button[data-search-submit]").focus({ preventScroll: true });
      }
      timeout.hidden = true;
      failure.hidden = true;
      const pickerChanged = ctx.tracePickerVersion !== timeFilters.version();
      const preservePicker = timeFilters.isCustomOpen() && (ctx.tracePaging || ctx.traceInstanceSelection || pickerChanged);
      instancePicker.close();
      results = document.querySelector("#results");
      timeFilters.apply(results.dataset, { preservePicker });
      displayActivity();
      updateQueryNavigation(results);
      updatePartialRange(results);
      showTraceTimes(results);
      setupSpanSelection(results);
      if (ctx.traceScroll) {
        const table = results.querySelector(".table-card");
        if (table && ctx.traceScroll.table !== undefined) {
          table.scrollLeft = ctx.traceScroll.table;
        }
        window.scrollTo({ top: ctx.traceScroll.page, behavior: "instant" });
      } else if (ctx.sourceElement !== form && document.activeElement === document.body) {
        results.querySelector(".trace-inspector, .table-card")?.focus({ preventScroll: true });
      }
    }
  });
  document.addEventListener("htmx:finally:request", ({ detail: { ctx } }) => {
    if (ctx === active) {
      active = undefined;
      progress.textContent = "";
    }
  });
}

const traceForm = document.querySelector("#trace-filters");
if (traceForm) {
  setupLogTooltips();
  setupTraceSearch(traceForm);
}
