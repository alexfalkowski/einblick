function setupLogSearch(form) {
  const progress = document.querySelector("#query-progress");
  const failure = document.querySelector("#query-failure");
  const failureMessage = failure.querySelector("#query-failure-message");
  const retryButton = failure.querySelector("#retry-query");
  const refreshInterval = document.querySelector("#refresh-interval");
  const timeFilters = setupTimeFilters(form);
  setupMessageFilter(form);
  const workspace = form.closest(".workspace");
  const traceDrawer = workspace.querySelector(".trace-drawer");
  setupTraceDrawer(workspace);

  let results = document.querySelector("#results");
  const instancePicker = setupInstancePicker(form, () => results, timeFilters);
  let details = setupLogDetails(results);
  let queryURL = results.dataset.queryUrl;
  const activityPanel = document.querySelector("#log-activity");
  const activity = setupActivity(activityPanel, "logs-activity", () => results.dataset.activityUrl, openActivityRange);
  const activityRange = document.querySelector("#activity-range");
  let activeRequest;
  let latestSearch;
  let progressTimer;
  let failedQuery;
  let manualQueryFailed = false;
  let refreshVersion = 0;
  const requests = new WeakMap();

  function showPartialRange() {
    activityRange.replaceChildren(...results.querySelectorAll(".activity-partial-range"));
  }

  // Pause timed swaps while someone is interacting with the chart, results, or picker.
  function refreshPaused() {
    const focused = document.activeElement;
    return traceDrawer.open || details?.open || results.contains(focused) || activityPanel.contains(focused) ||
      timeFilters.isEditingCustom() || instancePicker.isOpen();
  }

  function openActivityRange(activityURL, startTime, endTime) {
    const url = new URL(activityURL, location.href);
    url.pathname = new URL(form.action).pathname;
    url.searchParams.set("start_time", startTime);
    url.searchParams.set("end_time", endTime);
    location.assign(url);
  }

  function clearFailure() {
    if (document.activeElement === retryButton) {
      form.querySelector("button[data-search-submit]").focus({ preventScroll: true });
    }
    failedQuery = undefined;
    failure.hidden = true;
    failureMessage.textContent = "";
  }

  function showFailure(message, ctx, request) {
    if (!request.automatic) {
      manualQueryFailed = true;
    }
    const { method, action, body } = ctx.request;
    const { paging, refreshing, pickerVersion, instanceSelection } = request;
    failedQuery = {
      method,
      action,
      values: Object.fromEntries(body),
      paging,
      refreshing,
      pickerVersion,
      instanceSelection,
    };
    progress.textContent = "";
    failure.hidden = false;
    if (failureMessage.textContent !== message) {
      failureMessage.textContent = message;
    }
  }

  function configureRequest(event) {
    const { ctx } = event.detail;
    const { sourceElement, logRetry } = ctx;
    const automatic = sourceElement === refreshInterval;
    const paging = logRetry?.paging ?? sourceElement.matches(".next");
    const instanceSelection = sourceElement.matches("[data-instance-options]");
    if (sourceElement !== form && !instanceSelection && !automatic && !paging && !logRetry) {
      return;
    }

    const refreshing = automatic || logRetry?.refreshing;
    requests.set(ctx, {
      automatic,
      paging,
      refreshing,
      instanceSelection: logRetry?.instanceSelection ?? instanceSelection,
      refreshVersion,
      pickerVersion: logRetry?.pickerVersion ?? timeFilters.version(),
    });
    if (!automatic) {
      latestSearch = ctx;
      activeRequest?.request.abort("superseded");
      if (!paging) {
        // An earlier activity query can hold the shared database slot while Search queues.
        activity.suspend();
      }
      clearFailure();
      progressTimer ??= setTimeout(() => {
        progress.textContent = progress.dataset.message;
      }, searchFeedbackDelay);
    }
  }

  function beforeRequest(event) {
    const { ctx } = event.detail;
    const request = requests.get(ctx);
    if (!request) {
      return;
    }
    activeRequest = ctx;
    // A queued submission can start after the original target was replaced.
    ctx.target = results;
    request.restorePageFocus = request.paging && document.activeElement === ctx.sourceElement;
    if (!request.paging) {
      activity.suspend();
    }
  }

  function isSuperseded(ctx, request) {
    if (traceDrawer.open) {
      return true;
    }
    if (request.automatic) {
      // Changing the refresh interval invalidates any timed result still in flight.
      return Boolean(latestSearch) || request.refreshVersion !== refreshVersion || refreshPaused();
    }
    return latestSearch !== ctx;
  }

  function isLogFragment(response) {
    return response.headers.get("Einblick-View") === "logs-results" &&
      response.headers.get("Content-Type")?.startsWith("text/html");
  }

  function afterRequest(event) {
    const { ctx } = event.detail;
    const request = requests.get(ctx);
    if (!request) {
      return;
    }
    if (isSuperseded(ctx, request)) {
      event.preventDefault();
      return;
    }

    const { response, text } = ctx;
    // Gateways can return HTML error pages. Only swap Einblick's fragment.
    const hasFragment = isLogFragment(response) && text.trim();
    if (hasFragment && response.status < 400) {
      return;
    }

    event.preventDefault();
    const reason = { 499: "cancelled", 504: "timeout" }[response.status];
    const fragment = hasFragment && reason !== "timeout" ? new DOMParser().parseFromString(text, "text/html") : undefined;
    const message = fragment?.querySelector(".query-alert[role=alert] > p")?.textContent;
    showFailure(message || failure.dataset[reason ?? "request"], ctx, request);
  }

  function requestError(event) {
    const { ctx } = event.detail;
    const request = requests.get(ctx);
    if (!request || isSuperseded(ctx, request)) {
      return;
    }
    const reason = ctx.request.signal.reason === "timeout" ? "timeout" : "request";
    showFailure(failure.dataset[reason], ctx, request);
  }

  function finishRequest(event) {
    const { ctx } = event.detail;
    if (activeRequest !== ctx) {
      return;
    }
    activeRequest = undefined;
    if (latestSearch === ctx) {
      latestSearch = undefined;
      clearTimeout(progressTimer);
      progressTimer = undefined;
      progress.textContent = "";
      activity.resume();
    }
  }

  function beforeResultsSwap(event) {
    const request = requests.get(event.detail.ctx);
    if (request?.automatic) {
      request.scrollPosition = {
        pageY: window.scrollY,
        tableX: results.querySelector(".table-card")?.scrollLeft ?? 0,
      };
    }
  }

  function afterResultsSwap(event) {
    const request = requests.get(event.detail.ctx);
    if (!request) {
      return;
    }
    instancePicker.close();
    results = document.querySelector("#results");
    details = setupLogDetails(results);
    updateQueryNavigation(results);
    clearFailure();
    if (!request.automatic) {
      manualQueryFailed = false;
    }

    queryURL = results.dataset.queryUrl;
    // Preserve picker edits made while the request was in flight.
    const preserveAppliedPicker = request.refreshing || request.paging || request.instanceSelection;
    const pickerChanged = request.pickerVersion !== timeFilters.version();
    const preservePicker = timeFilters.isCustomOpen() && (pickerChanged || (preserveAppliedPicker && timeFilters.isEditingCustom()));
    timeFilters.apply(results.dataset, { preservePicker });
    showPartialRange();

    if (!request.paging) {
      const chart = results.querySelector("template[data-log-activity]");
      activity.showSearch(chart.content.querySelector(".activity-summary"));
      chart.remove();
    }
    if (request.restorePageFocus && document.activeElement === document.body) {
      results.querySelector(".table-card")?.focus({ preventScroll: true });
    }
    const { scrollPosition } = request;
    if (scrollPosition) {
      const table = results.querySelector(".table-card");
      if (table) {
        table.scrollLeft = scrollPosition.tableX;
      }
      if (window.scrollY !== scrollPosition.pageY) {
        window.scrollTo({ top: scrollPosition.pageY, behavior: "instant" });
      }
    }
  }

  if (queryURL !== location.pathname + location.search) {
    history.replaceState(history.state, "", queryURL + location.hash);
  }
  showPartialRange();
  activity.load();

  const htmx = window.htmx;
  if (htmx) {
    refreshInterval.closest(".refresh-control").hidden = false;
    bindQueryRefresh(refreshInterval, () => {
      if (!activeRequest && !latestSearch && !manualQueryFailed && !refreshPaused() && !activity.isLoading()) {
        htmx.ajax("PUT", queryURL, { source: refreshInterval });
      }
    }, () => {
      refreshVersion += 1;
      const request = requests.get(activeRequest);
      if (request?.automatic) {
        activeRequest.request.abort("superseded");
      }
    });
    retryButton.addEventListener("click", () => {
      const { method, action, values, ...logRetry } = failedQuery;
      htmx.ajax(method, action, { source: retryButton, values, logRetry });
    });
  }

  document.addEventListener("htmx:config:request", configureRequest);
  document.addEventListener("htmx:before:request", beforeRequest);
  document.addEventListener("htmx:finally:request", finishRequest);
  document.addEventListener("htmx:before:history:update", (event) => {
    const { history: update } = event.detail;
    if (requests.get(activeRequest)?.refreshing || update.path === location.pathname + location.search) {
      event.preventDefault();
    }
  });
  document.addEventListener("htmx:after:request", afterRequest);
  document.addEventListener("htmx:error", requestError);
  document.addEventListener("htmx:before:swap", beforeResultsSwap);
  document.addEventListener("htmx:after:swap", afterResultsSwap);
}

const form = document.querySelector("#log-filters");
if (form) {
  setupLogTooltips();
  setupLogSearch(form);
}
