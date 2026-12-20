import { setupActivity } from "../../activity/assets/activity.js";
import { setupFilterPicker } from "../../assets/query/picker.js";
import {
  applyQueryResults,
  bindQueryHistory,
  bindTimeoutSearch,
  isSuccessfulQuery,
  setupQueryFeedback,
} from "../../assets/query/query.js";
import { bindQueryRefresh } from "../../assets/query/refresh.js";
import { setupTimeFilters } from "../../assets/query/time-filters.js";
import { setupTraceDetails, setupTraceDrawer } from "./details.js";

export function setupTraces(htmx) {
  // The drawer is also rendered on Logs for links from a log entry.
  setupTraceDrawer(htmx);

  const form = document.querySelector("#trace-filters");
  if (!form) {
    return;
  }

  let results = document.querySelector("#results");
  const timeFilters = setupTimeFilters(form);
  const instancePicker = setupFilterPicker(form.elements.instance, () => results, timeFilters, htmx);
  const operationPicker = setupFilterPicker(form.elements.operation, () => results, timeFilters, htmx);
  const progress = document.querySelector("#query-progress");
  const feedback = setupQueryFeedback(form);
  const { retry } = feedback;
  const refresh = document.querySelector("#refresh-interval");
  const refreshControl = refresh.closest(".refresh-control");
  const workspace = form.closest(".workspace");
  const drawer = workspace.querySelector(".trace-drawer");
  const panel = document.querySelector("#activity-panel");
  const showActivity = setupActivity(panel, new URL(form.action).pathname, () => results.dataset.activityUrl);
  const requests = new WeakMap();
  let active;
  let refreshVersion = 0;

  function displayActivity() {
    const activityURL = results.dataset.activityUrl;
    refreshControl.hidden = !activityURL || !htmx;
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
      panel.contains(focused) || timeFilters.isEditingCustom() || instancePicker.isOpen() || operationPicker.isOpen();
  }

  setupTraceDetails(results);
  displayActivity();

  if (!htmx) {
    return;
  }

  const rememberTimeout = bindTimeoutSearch(form, refresh);
  const autoRefresh = bindQueryRefresh(refresh, {
    htmx,
    rememberTimeout,
    refresh() {
      if (!active && !refreshPaused()) {
        htmx.ajax("PUT", results.dataset.queryUrl, { source: refresh, swap: "outerHTML settle:0" });
      }
    },
    invalidate() {
      refreshVersion += 1;
      if (active?.automatic) {
        active.context.request.abort("superseded");
      }
    },
  });

  function showFailure(request, message) {
    const { context: ctx, automatic } = request;
    autoRefresh.failed(ctx, automatic);
    if (automatic) {
      return;
    }
    rememberTimeout(message === undefined ? ctx : undefined);
    feedback.show(ctx, message);
  }

  function beforeRequest({ detail: { ctx } }) {
    const { sourceElement } = ctx;
    const automatic = sourceElement === refresh;
    const paging = sourceElement?.matches("#results a.next");
    const filterSelection = sourceElement?.matches("[data-instance-options], [data-operation-options]");
    if (sourceElement !== form && sourceElement !== retry && !automatic && !paging && !filterSelection) {
      return;
    }

    const previous = ctx.timeoutRetry ?? (sourceElement === retry ? feedback.failed : undefined);
    const retried = requests.get(previous);
    const request = {
      context: ctx,
      automatic,
      refreshVersion,
      filterSelection: retried?.filterSelection ?? filterSelection,
      paging: retried?.paging ?? paging,
      pickerVersion: retried?.pickerVersion ?? timeFilters.version(),
    };
    requests.set(ctx, request);
    active = request;
    ctx.target = results;
    if (!automatic) {
      feedback.hide();
      progress.textContent = progress.dataset.message;
    }
  }

  function afterRequest(event) {
    const { ctx } = event.detail;
    const request = requests.get(ctx);
    if (!request) {
      return;
    }
    if (request !== active || (request.automatic ? request.refreshVersion !== refreshVersion : drawer.open)) {
      event.preventDefault();
      return;
    }

    if (isSuccessfulQuery(ctx, "traces-results")) {
      if (request.automatic && refreshPaused()) {
        event.preventDefault();
      }
      return;
    }
    event.preventDefault();
    showFailure(request, request.automatic ? undefined : feedback.responseMessage(ctx, "traces-results"));
  }

  function requestError({ detail: { ctx } }) {
    if (ctx !== active?.context) {
      return;
    }
    const { aborted, reason } = ctx.request.signal;
    if (aborted && reason !== "timeout") {
      return;
    }
    showFailure(active, reason === "timeout" ? undefined : feedback.requestMessage);
  }

  function beforeResultsSwap({ detail: { ctx } }) {
    if (ctx === active?.context && active.automatic) {
      active.scroll = { page: window.scrollY, table: results.querySelector(".table-card")?.scrollLeft };
    }
  }

  function afterResultsSwap({ detail: { ctx } }) {
    if (ctx !== active?.context) {
      return;
    }
    const { pickerVersion, paging, filterSelection, scroll } = active;
    rememberTimeout();
    autoRefresh.succeeded();
    feedback.clear();
    const pickerChanged = pickerVersion !== timeFilters.version();
    const preservePicker = timeFilters.isCustomOpen() && (paging || filterSelection || pickerChanged);
    instancePicker.close();
    operationPicker.close();
    results = document.querySelector("#results");
    applyQueryResults(results, timeFilters, preservePicker);
    displayActivity();
    setupTraceDetails(results);

    if (scroll) {
      const table = results.querySelector(".table-card");
      if (table && scroll.table !== undefined) {
        table.scrollLeft = scroll.table;
      }
      window.scrollTo({ top: scroll.page, behavior: "instant" });
    } else if (ctx.sourceElement !== form && document.activeElement === document.body) {
      results.querySelector(".trace-inspector, .table-card")?.focus({ preventScroll: true });
    }
  }

  function finishRequest({ detail: { ctx } }) {
    if (ctx === active?.context) {
      active = undefined;
      progress.textContent = "";
    }
  }

  retry.addEventListener("click", () => feedback.retryRequest(htmx, { target: results, swap: "outerHTML" }));
  document.addEventListener("htmx:before:request", beforeRequest);
  document.addEventListener("htmx:after:request", afterRequest);
  document.addEventListener("htmx:error", requestError);
  bindQueryHistory(() => active?.automatic);
  document.addEventListener("htmx:before:swap", beforeResultsSwap);
  document.addEventListener("htmx:after:swap", afterResultsSwap);
  document.addEventListener("htmx:finally:request", finishRequest);
}
