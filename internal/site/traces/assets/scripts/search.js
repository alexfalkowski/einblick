function setupTraceSearch(form) {
  let results = document.querySelector("#results");
  const timeFilters = setupTimeFilters(form);
  const instancePicker = setupInstancePicker(form, () => results, timeFilters);
  const progress = document.querySelector("#query-progress");
  const failure = document.querySelector("#trace-failure");
  const failureMessage = failure.querySelector("p");
  const retry = failure.querySelector("button");
  const refresh = document.querySelector("#refresh-interval");
  const workspace = form.closest(".workspace");
  const drawer = workspace.querySelector(".trace-drawer");
  const panel = document.querySelector("#log-activity");
  const activity = setupActivity(panel, "traces-activity", () => results.dataset.activityUrl, (source, startTime, endTime) => {
    const url = new URL(source, location.href);
    url.pathname = new URL(form.action).pathname;
    url.searchParams.set("start_time", startTime);
    url.searchParams.set("end_time", endTime);
    location.assign(url);
  });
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
      activity.showSearch(chart.content.querySelector(".activity-summary"));
      chart.remove();
    }
    panel.querySelector("#activity-range").replaceChildren(...results.querySelectorAll(".activity-partial-range"));
  }

  function refreshPaused() {
    const focused = document.activeElement;
    return !results.dataset.activityUrl || drawer.open || results.contains(focused) ||
      panel.contains(focused) || timeFilters.isEditingCustom() || instancePicker.isOpen();
  }

  function showFailure(ctx, message, retryAt = Infinity) {
    failed = ctx;
    refreshAfter = retryAt;
    if (failureMessage.textContent !== message) failureMessage.textContent = message;
    failure.hidden = false;
  }

  function isTraceRequest({ sourceElement }) {
    return sourceElement === form || sourceElement === retry || sourceElement === refresh ||
      sourceElement?.matches("#results a.next, [data-instance-options]");
  }

  const reload = results.dataset.queryUrl;
  if (!workspace.querySelector("[data-initial-trace]") && reload !== location.pathname + location.search) {
    history.replaceState(history.state, "", reload + location.hash);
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
  if (results.dataset.activityUrl) {
    activity.load();
  }

  if (!window.htmx) {
    return;
  }

  bindQueryRefresh(refresh, () => {
    if (!active && performance.now() >= refreshAfter && !activity.isLoading() && !refreshPaused()) {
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
    htmx.ajax(method, action, { source: retry, target: results, swap: "outerHTML", values: Object.fromEntries(body) });
  });
  document.addEventListener("htmx:before:request", ({ detail: { ctx } }) => {
    if (isTraceRequest(ctx)) {
      active = ctx;
      ctx.target = results;
      ctx.traceAutomatic = ctx.sourceElement === refresh;
      ctx.traceRefreshVersion = refreshVersion;
      const retried = ctx.sourceElement === retry ? failed : undefined;
      ctx.traceInstanceSelection = retried?.traceInstanceSelection ?? ctx.sourceElement.matches("[data-instance-options]");
      ctx.tracePaging = retried?.tracePaging ?? ctx.sourceElement.matches("#results a.next");
      ctx.tracePickerVersion = retried?.tracePickerVersion ?? timeFilters.version();
      if (!ctx.tracePaging) {
        activity.suspend();
      }
      if (!ctx.traceAutomatic) {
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
    if (ctx !== active || drawer.open || (ctx.traceAutomatic && (ctx.traceRefreshVersion !== refreshVersion || refreshPaused()))) {
      event.preventDefault();
      return;
    }

    const { response, text } = ctx;
    const fragment = response.headers.get("Einblick-View") === "traces-results" &&
      response.headers.get("Content-Type")?.startsWith("text/html") && text.trim();
    if (fragment && response.status < 400) {
      return;
    }
    event.preventDefault();
    const reason = { 499: "cancelled", 504: "timeout" }[response.status];
    const message = fragment && !reason
      ? new DOMParser().parseFromString(text, "text/html").querySelector(".query-alert p")?.textContent
      : null;
    const retryAt = ctx.traceAutomatic ? queryRefreshRetryAt(response) : Infinity;
    showFailure(ctx, message || failure.dataset[reason ?? "request"], retryAt);
  });
  document.addEventListener("htmx:error", ({ detail: { ctx } }) => {
    if (ctx !== active) {
      return;
    }
    const { aborted, reason } = ctx.request.signal;
    if (reason === "timeout") {
      showFailure(ctx, failure.dataset.timeout);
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
      instancePicker.close();
      results = document.querySelector("#results");
      failed = undefined;
      refreshAfter = 0;
      if (document.activeElement === retry) {
        form.querySelector("button[data-search-submit]").focus({ preventScroll: true });
      }
      failure.hidden = true;
      const pickerChanged = ctx.tracePickerVersion !== timeFilters.version();
      const preservePicker = timeFilters.isCustomOpen() && (ctx.tracePaging || ctx.traceInstanceSelection || pickerChanged);
      timeFilters.apply(results.dataset, { preservePicker });
      displayActivity();
      updateQueryNavigation(results);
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
      activity.resume();
    }
  });
}

const traceForm = document.querySelector("#trace-filters");
if (traceForm) {
  setupLogTooltips();
  setupTraceSearch(traceForm);
}
