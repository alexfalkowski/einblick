import { setupInstancePicker } from "../../../assets/scripts/instances.js";
import {
  bindTimeoutSearch,
  isSuccessfulQuery,
  setupQueryFeedback,
  updatePartialRange,
} from "../../../assets/scripts/query.js";
import { bindQueryRefresh } from "../../../assets/scripts/refresh.js";
import { setupActivity } from "./activity.js";
import { setupLogDetails } from "./details.js";
import { setupMessageFilter, setupTimeFilters } from "./filters.js";
import { updateQueryNavigation } from "./time.js";
import { setupTraceDrawer } from "../../../traces/assets/scripts/details.js";

const searchFeedbackDelay = 300;

export function setupLogSearch(form) {
  const progress = document.querySelector("#query-progress");
  const feedback = setupQueryFeedback(form);
  const { retry } = feedback;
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
  const activityPanel = document.querySelector("#log-activity");
  const showActivity = setupActivity(activityPanel, new URL(form.action).pathname, () => results.dataset.activityUrl);
  let activeRequest;
  let latestSearch;
  let progressTimer;
  let refreshVersion = 0;
  const requests = new WeakMap();

  // Pause timed swaps while someone is interacting with the chart, results, or picker.
  function refreshPaused() {
    const focused = document.activeElement;
    return traceDrawer.open || details?.open || results.contains(focused) || activityPanel.contains(focused) ||
      timeFilters.isEditingCustom() || instancePicker.isOpen();
  }

  function showFailure(request, message) {
    const { context: ctx } = request;
    autoRefresh.failed(ctx, request.automatic);
    if (request.automatic) return;
    rememberTimeout(message === undefined ? ctx : undefined);
    progress.textContent = "";
    feedback.show(ctx, message);
  }

  function configureRequest({ detail: { ctx } }) {
    const { sourceElement } = ctx;
    const logRetry = ctx.logRetry ?? requests.get(ctx.timeoutRetry);
    const automatic = sourceElement === refreshInterval;
    const paging = logRetry?.paging ?? sourceElement.matches(".next");
    const instanceSelection = sourceElement.matches("[data-instance-options]");
    if (sourceElement !== form && !instanceSelection && !automatic && !paging && !logRetry) {
      return;
    }

    const refreshing = automatic || logRetry?.refreshing;
    const request = {
      context: ctx,
      automatic,
      paging,
      refreshing,
      instanceSelection: logRetry?.instanceSelection ?? instanceSelection,
      refreshVersion,
      pickerVersion: logRetry?.pickerVersion ?? timeFilters.version(),
    };
    requests.set(ctx, request);
    if (!automatic) {
      latestSearch = request;
      activeRequest?.context.request.abort("superseded");
      feedback.clear();
      progressTimer ??= setTimeout(() => {
        progress.textContent = progress.dataset.message;
      }, searchFeedbackDelay);
    }
  }

  function beforeRequest({ detail: { ctx } }) {
    const request = requests.get(ctx);
    if (!request) {
      return;
    }
    activeRequest = request;
    // A queued submission can start after the original target was replaced.
    ctx.target = results;
    request.restorePageFocus = request.paging && document.activeElement === ctx.sourceElement;
  }

  function isSuperseded(request) {
    if (request.automatic) {
      // Changing the refresh interval invalidates any timed result still in flight.
      return Boolean(latestSearch) || request.refreshVersion !== refreshVersion;
    }
    return latestSearch !== request || traceDrawer.open;
  }

  function afterRequest(event) {
    const { ctx } = event.detail;
    const request = requests.get(ctx);
    if (!request) {
      return;
    }
    if (isSuperseded(request)) {
      event.preventDefault();
      return;
    }

    if (isSuccessfulQuery(ctx, "logs-results")) {
      if (request.automatic && refreshPaused()) event.preventDefault();
      return;
    }

    event.preventDefault();
    showFailure(request, request.automatic ? undefined : feedback.responseMessage(ctx, "logs-results"));
  }

  function requestError({ detail: { ctx } }) {
    const request = requests.get(ctx);
    if (!request || isSuperseded(request)) {
      return;
    }
    const { reason } = ctx.request.signal;
    showFailure(request, reason === "timeout" ? undefined : feedback.requestMessage);
  }

  function finishRequest({ detail: { ctx } }) {
    const request = requests.get(ctx);
    if (!request || activeRequest !== request) {
      return;
    }
    activeRequest = undefined;
    if (latestSearch === request) {
      latestSearch = undefined;
      clearTimeout(progressTimer);
      progressTimer = undefined;
      progress.textContent = "";
    }
  }

  function beforeResultsSwap({ detail: { ctx } }) {
    const request = requests.get(ctx);
    if (request?.automatic) {
      request.scrollPosition = {
        pageY: window.scrollY,
        tableX: results.querySelector(".table-card")?.scrollLeft ?? 0,
      };
    }
  }

  function afterResultsSwap({ detail: { ctx } }) {
    const request = requests.get(ctx);
    if (!request) {
      return;
    }
    autoRefresh.succeeded();
    // Preserve picker edits made while the request was in flight.
    const preserveAppliedPicker = request.refreshing || request.paging || request.instanceSelection;
    const pickerChanged = request.pickerVersion !== timeFilters.version();
    const preservePicker = timeFilters.isCustomOpen() && (pickerChanged || (preserveAppliedPicker && timeFilters.isEditingCustom()));
    instancePicker.close();
    results = document.querySelector("#results");
    details = setupLogDetails(results);
    updateQueryNavigation(results);
    rememberTimeout();
    feedback.clear();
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
  if (!htmx) return;

  refreshInterval.closest(".refresh-control").hidden = false;
  const autoRefresh = bindQueryRefresh(refreshInterval, () => {
    if (!activeRequest && !latestSearch && !refreshPaused()) {
      htmx.ajax("PUT", results.dataset.queryUrl, { source: refreshInterval });
    }
  }, () => {
    refreshVersion += 1;
    if (activeRequest?.automatic) {
      activeRequest.context.request.abort("superseded");
    }
  }, rememberTimeout);
  retry.addEventListener("click", () => {
    const failedQuery = feedback.failed;
    const { method, action, body } = failedQuery.request;
    const logRetry = requests.get(failedQuery);
    htmx.ajax(method, action, { source: retry, values: Object.fromEntries(body ?? []), logRetry });
  });

  document.addEventListener("htmx:config:request", configureRequest);
  document.addEventListener("htmx:before:request", beforeRequest);
  document.addEventListener("htmx:finally:request", finishRequest);
  document.addEventListener("htmx:before:history:update", (event) => {
    const { history: update } = event.detail;
    if (activeRequest?.refreshing || update.path === location.pathname + location.search) {
      event.preventDefault();
    }
  });
  document.addEventListener("htmx:after:request", afterRequest);
  document.addEventListener("htmx:error", requestError);
  document.addEventListener("htmx:before:swap", beforeResultsSwap);
  document.addEventListener("htmx:after:swap", afterResultsSwap);
}
