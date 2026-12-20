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
import { setupMetricsCharts } from "./charts.js";

export function setupMetrics(htmx, uPlot) {
  const form = document.querySelector("#metrics-filters");
  if (!form) {
    return;
  }

  const progress = document.querySelector("#query-progress");
  const feedback = setupQueryFeedback(form);
  const { retry } = feedback;
  const refresh = document.querySelector("#refresh-interval");
  const timeFilters = setupTimeFilters(form);
  const workspace = form.closest(".workspace");
  let results = document.querySelector("#results");
  const instancePicker = setupFilterPicker(form.elements.instance, () => results, timeFilters, htmx);
  const charts = setupMetricsCharts(workspace, uPlot);
  const requests = new WeakMap();
  let active;

  function showResults(preservePicker = false) {
    applyQueryResults(results, timeFilters, preservePicker);
    charts.update(results);
  }

  function refreshPaused() {
    return results.contains(document.activeElement) || timeFilters.isEditingCustom() ||
      instancePicker.isOpen();
  }

  showResults();

  if (!htmx) {
    return;
  }

  const rememberTimeout = bindTimeoutSearch(form, refresh);
  const swap = form.getAttribute("hx-swap");
  refresh.closest(".refresh-control").hidden = false;
  const autoRefresh = bindQueryRefresh(refresh, {
    htmx,
    rememberTimeout,
    refresh() {
      if (!active && !refreshPaused()) {
        htmx.ajax("PUT", results.dataset.queryUrl, { source: refresh, swap });
      }
    },
    invalidate() {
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
    const instanceSelection = sourceElement.matches("[data-instance-options]");
    if (sourceElement !== form && sourceElement !== retry && !automatic && !instanceSelection) {
      return;
    }

    const previous = ctx.timeoutRetry ?? (sourceElement === retry ? feedback.failed : undefined);
    const retried = requests.get(previous);
    const request = {
      context: ctx,
      automatic,
      instanceSelection: retried?.instanceSelection ?? instanceSelection,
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
    if (request !== active || ctx.request.signal.aborted) {
      event.preventDefault();
      return;
    }
    if (isSuccessfulQuery(ctx, "metrics-results")) {
      if (request.automatic && refreshPaused()) {
        event.preventDefault();
      }
      return;
    }
    event.preventDefault();
    showFailure(request, request.automatic ? undefined : feedback.responseMessage(ctx, "metrics-results"));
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

  function beforeResultsSwap({ detail: { ctx, tasks } }) {
    if (ctx !== active?.context) {
      return;
    }
    for (const section of results.querySelectorAll(".metrics-section:not([open])")) {
      for (const { fragment } of tasks) {
        fragment.getElementById(section.id)?.removeAttribute("open");
      }
    }
    if (active.automatic) {
      active.scrollY = window.scrollY;
    }
  }

  function afterResultsSwap({ detail: { ctx } }) {
    if (ctx !== active?.context) {
      return;
    }
    const { pickerVersion, instanceSelection, scrollY } = active;
    instancePicker.close();
    results = document.querySelector("#results");
    rememberTimeout();
    autoRefresh.succeeded();
    feedback.clear();
    const pickerChanged = pickerVersion !== timeFilters.version();
    const preservePicker = timeFilters.isCustomOpen() && (pickerChanged || instanceSelection);
    showResults(preservePicker);
    if (scrollY !== undefined) {
      window.scrollTo({ top: scrollY, behavior: "instant" });
    } else if (ctx.sourceElement === retry && document.activeElement === document.body) {
      form.querySelector("button[data-search-submit]").focus({ preventScroll: true });
    }
  }

  function finishRequest({ detail: { ctx } }) {
    if (ctx === active?.context) {
      active = undefined;
      progress.textContent = "";
    }
  }

  retry.addEventListener("click", () => feedback.retryRequest(htmx, { target: results, swap }));
  document.addEventListener("htmx:before:request", beforeRequest);
  document.addEventListener("htmx:after:request", afterRequest);
  document.addEventListener("htmx:error", requestError);
  bindQueryHistory(() => active?.automatic);
  document.addEventListener("htmx:before:swap", beforeResultsSwap);
  document.addEventListener("htmx:after:swap", afterResultsSwap);
  document.addEventListener("htmx:finally:request", finishRequest);
}
