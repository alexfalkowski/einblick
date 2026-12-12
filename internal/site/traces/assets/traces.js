import { setupActivity } from "../../activity/assets/activity.js";
import { setupInstancePicker } from "../../assets/query/instances.js";
import {
  bindQueryHistory,
  bindTimeoutSearch,
  isSuccessfulQuery,
  setupQueryFeedback,
  updatePartialRange,
  updateQueryNavigation,
} from "../../assets/query/query.js";
import { bindQueryRefresh } from "../../assets/query/refresh.js";
import { setupTimeFilters } from "../../assets/query/time-filters.js";
import { setupTraceDrawer, showTraceTimes } from "./details.js";
import { setupSpanSelection } from "./timeline.js";

export function setupTraces(htmx) {
  // The drawer is also rendered on Logs for links from a log entry.
  setupTraceDrawer(htmx);

  const form = document.querySelector("#trace-filters");
  if (!form) return;

  let results = document.querySelector("#results");
  const timeFilters = setupTimeFilters(form);
  const instancePicker = setupInstancePicker(form, () => results, timeFilters, htmx);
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
      panel.contains(focused) || timeFilters.isEditingCustom() || instancePicker.isOpen();
  }

  showTraceTimes(results);
  setupSpanSelection(results);
  displayActivity();

  if (!htmx) return;

  const rememberTimeout = bindTimeoutSearch(form, refresh);
  const autoRefresh = bindQueryRefresh(refresh, (value) => htmx.parseInterval(value), () => {
    if (!active && !refreshPaused()) {
      htmx.ajax("PUT", results.dataset.queryUrl, { source: refresh, swap: "outerHTML settle:0" });
    }
  }, () => {
    refreshVersion += 1;
    if (active?.automatic) {
      active.context.request.abort("superseded");
    }
  }, rememberTimeout);

  function showFailure(request, message) {
    const { context: ctx, automatic } = request;
    autoRefresh.failed(ctx, automatic);
    if (automatic) return;
    rememberTimeout(message === undefined ? ctx : undefined);
    feedback.show(ctx, message);
  }

  function beforeRequest({ detail: { ctx } }) {
    const { sourceElement } = ctx;
    const automatic = sourceElement === refresh;
    const paging = sourceElement?.matches("#results a.next");
    const instanceSelection = sourceElement?.matches("[data-instance-options]");
    if (sourceElement !== form && sourceElement !== retry && !automatic && !paging && !instanceSelection) return;

    const previous = ctx.timeoutRetry ?? (sourceElement === retry ? feedback.failed : undefined);
    const retried = requests.get(previous);
    const request = {
      context: ctx,
      automatic,
      refreshVersion,
      instanceSelection: retried?.instanceSelection ?? instanceSelection,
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
    if (!request) return;
    if (request !== active || (request.automatic ? request.refreshVersion !== refreshVersion : drawer.open)) {
      event.preventDefault();
      return;
    }

    if (isSuccessfulQuery(ctx, "traces-results")) {
      if (request.automatic && refreshPaused()) event.preventDefault();
      return;
    }
    event.preventDefault();
    showFailure(request, request.automatic ? undefined : feedback.responseMessage(ctx, "traces-results"));
  }

  function requestError({ detail: { ctx } }) {
    if (ctx !== active?.context) return;
    const { aborted, reason } = ctx.request.signal;
    if (aborted && reason !== "timeout") return;
    showFailure(active, reason === "timeout" ? undefined : feedback.requestMessage);
  }

  function beforeResultsSwap({ detail: { ctx } }) {
    if (ctx === active?.context && active.automatic) {
      active.scroll = { page: window.scrollY, table: results.querySelector(".table-card")?.scrollLeft };
    }
  }

  function afterResultsSwap({ detail: { ctx } }) {
    if (ctx !== active?.context) return;
    const { pickerVersion, paging, instanceSelection, scroll } = active;
    rememberTimeout();
    autoRefresh.succeeded();
    feedback.clear();
    const pickerChanged = pickerVersion !== timeFilters.version();
    const preservePicker = timeFilters.isCustomOpen() && (paging || instanceSelection || pickerChanged);
    instancePicker.close();
    results = document.querySelector("#results");
    timeFilters.apply(results.dataset, { preservePicker });
    displayActivity();
    updateQueryNavigation(results);
    updatePartialRange(results);
    showTraceTimes(results);
    setupSpanSelection(results);

    if (scroll) {
      const table = results.querySelector(".table-card");
      if (table && scroll.table !== undefined) table.scrollLeft = scroll.table;
      window.scrollTo({ top: scroll.page, behavior: "instant" });
    } else if (ctx.sourceElement !== form && document.activeElement === document.body) {
      results.querySelector(".trace-inspector, .table-card")?.focus({ preventScroll: true });
    }
  }

  retry.addEventListener("click", () => {
    const { method, action, body } = feedback.failed.request;
    htmx.ajax(method, action, { source: retry, target: results, swap: "outerHTML", values: Object.fromEntries(body ?? []) });
  });
  document.addEventListener("htmx:before:request", beforeRequest);
  document.addEventListener("htmx:after:request", afterRequest);
  document.addEventListener("htmx:error", requestError);
  bindQueryHistory(() => active?.automatic);
  document.addEventListener("htmx:before:swap", beforeResultsSwap);
  document.addEventListener("htmx:after:swap", afterResultsSwap);
  document.addEventListener("htmx:finally:request", ({ detail: { ctx } }) => {
    if (ctx === active?.context) {
      active = undefined;
      progress.textContent = "";
    }
  });
}
