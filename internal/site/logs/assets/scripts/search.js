function setupLogSearch(form) {
  const progress = document.querySelector("#query-progress");
  const timeout = document.querySelector("#query-timeout");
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
  const rememberTimeout = bindTimeoutSearch(form, refreshInterval);
  let details = setupLogDetails(results);
  let queryURL = results.dataset.queryUrl;
  const activityPanel = document.querySelector("#log-activity");
  const showActivity = setupActivity(activityPanel, new URL(form.action).pathname, () => results.dataset.activityUrl);
  let activeRequest;
  let latestSearch;
  let progressTimer;
  let failedQuery;
  let manualQueryFailed = false;
  let refreshVersion = 0;
  const requests = new WeakMap();

  // Pause timed swaps while someone is interacting with the chart, results, or picker.
  function refreshPaused() {
    const focused = document.activeElement;
    return traceDrawer.open || details?.open || results.contains(focused) || activityPanel.contains(focused) ||
      timeFilters.isEditingCustom() || instancePicker.isOpen();
  }

  function clearFailure() {
    if (document.activeElement === retryButton) {
      form.querySelector("button[data-search-submit]").focus({ preventScroll: true });
    }
    failedQuery = undefined;
    timeout.hidden = true;
    failure.hidden = true;
    failureMessage.textContent = "";
  }

  function showFailure(ctx, request, message) {
    if (!request.automatic) {
      manualQueryFailed = true;
    }
    rememberTimeout(message ? undefined : ctx);
    failedQuery = ctx;
    progress.textContent = "";
    timeout.hidden = Boolean(message);
    failure.hidden = !message;
    if (message && failureMessage.textContent !== message) {
      failureMessage.textContent = message;
    }
  }

  function configureRequest(event) {
    const { ctx } = event.detail;
    const { sourceElement } = ctx;
    const logRetry = ctx.logRetry ?? requests.get(ctx.timeoutRetry);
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
    const hasFragment = isQueryFragment(response, "logs-results") && text.trim();
    if (hasFragment && response.status < 400) {
      return;
    }

    event.preventDefault();
    if (queryFailureReason(response) === "timeout") {
      showFailure(ctx, request);
    } else {
      showFailure(ctx, request, queryFailureMessage(response, text, "logs-results", failure));
    }
  }

  function requestError(event) {
    const { ctx } = event.detail;
    const request = requests.get(ctx);
    if (!request || isSuperseded(ctx, request)) {
      return;
    }
    if (ctx.request.signal.reason === "timeout") {
      showFailure(ctx, request);
    } else {
      showFailure(ctx, request, failure.dataset.request);
    }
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
    if (!request.automatic) manualQueryFailed = false;
    // Preserve picker edits made while the request was in flight.
    const preserveAppliedPicker = request.refreshing || request.paging || request.instanceSelection;
    const pickerChanged = request.pickerVersion !== timeFilters.version();
    const preservePicker = timeFilters.isCustomOpen() && (pickerChanged || (preserveAppliedPicker && timeFilters.isEditingCustom()));
    instancePicker.close();
    results = document.querySelector("#results");
    details = setupLogDetails(results);
    updateQueryNavigation(results);
    rememberTimeout();
    clearFailure();
    queryURL = results.dataset.queryUrl;
    timeFilters.apply(results.dataset, { preservePicker });
    updatePartialRange(results);
    if (!request.paging) {
      const chart = results.querySelector("template[data-log-activity]");
      showActivity(chart.content.querySelector(".activity-summary"));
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

  const htmx = window.htmx;
  if (htmx) {
    refreshInterval.closest(".refresh-control").hidden = false;
    bindQueryRefresh(refreshInterval, () => {
      if (!activeRequest && !latestSearch && !manualQueryFailed && !refreshPaused()) {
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
      const { method, action, body } = failedQuery.request;
      const logRetry = requests.get(failedQuery);
      htmx.ajax(method, action, { source: retryButton, values: Object.fromEntries(body ?? []), logRetry });
    });
  }

  document.addEventListener("htmx:config:request", configureRequest);
  document.addEventListener("htmx:before:request", beforeRequest);
  document.addEventListener("htmx:finally:request", finishRequest);
  document.addEventListener("htmx:before:history:update", (event) => {
    const { history: update } = event.detail;
    const request = requests.get(activeRequest);
    if (request?.refreshing || update.path === location.pathname + location.search) {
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
