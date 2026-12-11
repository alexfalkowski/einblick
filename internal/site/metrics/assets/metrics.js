import { setupInstancePicker } from "../../assets/scripts/instances.js";
import {
  bindTimeoutSearch,
  isSuccessfulQuery,
  setupQueryFeedback,
  updatePartialRange,
} from "../../assets/scripts/query.js";
import { bindQueryRefresh } from "../../assets/scripts/refresh.js";
import { setupTimeFilters } from "../../logs/assets/scripts/filters.js";
import { updateQueryNavigation } from "../../logs/assets/scripts/time.js";
import { setupMetricsCharts } from "./charts.js";

export function setupMetrics(form) {
  const progress = document.querySelector("#query-progress");
  const feedback = setupQueryFeedback(form);
  const { retry } = feedback;
  const refresh = document.querySelector("#refresh-interval");
  const timeFilters = setupTimeFilters(form);
  const workspace = form.closest(".workspace");
  let results = document.querySelector("#results");
  const instancePicker = setupInstancePicker(form, () => results, timeFilters);
  const charts = setupMetricsCharts(workspace);
  const requests = new WeakMap();
  let active;

  function showResults(preservePicker = false) {
    timeFilters.apply(results.dataset, { preservePicker });
    updateQueryNavigation(results);
    updatePartialRange(results);
    charts.update(results);
  }

  function refreshPaused() {
    return results.contains(document.activeElement) || timeFilters.isEditingCustom() ||
      instancePicker.isOpen();
  }

  showResults();

  const htmx = window.htmx;
  if (!htmx) return;

  const rememberTimeout = bindTimeoutSearch(form, refresh);
  const swap = form.getAttribute("hx-swap");
  refresh.closest(".refresh-control").hidden = false;
  const autoRefresh = bindQueryRefresh(refresh, () => {
    if (!active && !refreshPaused()) {
      htmx.ajax("PUT", results.dataset.queryUrl, { source: refresh, swap });
    }
  }, () => {
    if (active?.automatic) active.context.request.abort("superseded");
  }, rememberTimeout);

  function showFailure(request, message) {
    const { context: ctx, automatic } = request;
    autoRefresh.failed(ctx, automatic);
    if (automatic) return;
    rememberTimeout(message === undefined ? ctx : undefined);
    feedback.show(ctx, message);
  }

  retry.addEventListener("click", () => {
    const { method, action, body } = feedback.failed.request;
    htmx.ajax(method, action, { source: retry, target: results, swap, values: Object.fromEntries(body ?? []) });
  });

  document.addEventListener("htmx:before:request", ({ detail: { ctx } }) => {
    const { sourceElement } = ctx;
    const automatic = sourceElement === refresh;
    const instanceSelection = sourceElement.matches("[data-instance-options]");
    if (sourceElement !== form && sourceElement !== retry && !automatic && !instanceSelection) return;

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
  });
  document.addEventListener("htmx:after:request", (event) => {
    const { ctx } = event.detail;
    const request = requests.get(ctx);
    if (!request) return;
    if (request !== active || ctx.request.signal.aborted) {
      event.preventDefault();
      return;
    }
    if (isSuccessfulQuery(ctx, "metrics-results")) {
      if (request.automatic && refreshPaused()) event.preventDefault();
      return;
    }
    event.preventDefault();
    showFailure(request, request.automatic ? undefined : feedback.responseMessage(ctx, "metrics-results"));
  });
  document.addEventListener("htmx:error", ({ detail: { ctx } }) => {
    if (ctx !== active?.context) return;
    const { aborted, reason } = ctx.request.signal;
    if (aborted && reason !== "timeout") return;
    showFailure(active, reason === "timeout" ? undefined : feedback.requestMessage);
  });
  document.addEventListener("htmx:before:history:update", (event) => {
    if (active?.automatic || event.detail.history.path === location.pathname + location.search) {
      event.preventDefault();
    }
  });
  document.addEventListener("htmx:before:swap", ({ detail: { ctx } }) => {
    if (ctx === active?.context && active.automatic) active.scrollY = window.scrollY;
  });
  document.addEventListener("htmx:after:swap", ({ detail: { ctx } }) => {
    if (ctx !== active?.context) return;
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
  });
  document.addEventListener("htmx:finally:request", ({ detail: { ctx } }) => {
    if (ctx === active?.context) {
      active = undefined;
      progress.textContent = "";
    }
  });
}
