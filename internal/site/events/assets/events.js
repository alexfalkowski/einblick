import { setupActivity } from "../../activity/assets/activity.js";
import { setupResultDrawer } from "../../assets/drawer/drawer.js";
import {
  applyQueryResults,
  bindQueryHistory,
  bindTimeoutSearch,
  isSuccessfulQuery,
  setupQueryFeedback,
} from "../../assets/query/query.js";
import { bindQueryRefresh } from "../../assets/query/refresh.js";
import { setupTimeFilters } from "../../assets/query/time-filters.js";
import { localizeResultTimes } from "../../assets/time.js";

export function setupEvents(htmx) {
  const form = document.querySelector("#event-filters");
  if (!form) return;

  let results = document.querySelector("#results");
  let details;
  const timeFilters = setupTimeFilters(form);
  const bindDetails = () => {
    localizeResultTimes(results);
    details = setupResultDrawer(results, ".event-row", ".event-disclosure");
  };
  bindDetails();
  const panel = document.querySelector("#activity-panel");
  const showActivity = setupActivity(panel, new URL(form.action).pathname, () => results.dataset.activityUrl);
  if (!htmx) return;

  const feedback = setupQueryFeedback(form);
  const refresh = document.querySelector("#refresh-interval");
  const rememberTimeout = bindTimeoutSearch(form, refresh);
  const progress = document.querySelector("#query-progress");
  const requests = new WeakSet();
  let active;

  function refreshPaused() {
    const focused = document.activeElement;
    return details?.open || results.contains(focused) || panel.contains(focused) || timeFilters.isEditingCustom();
  }

  refresh.closest(".refresh-control").hidden = false;
  const autoRefresh = bindQueryRefresh(refresh, (value) => htmx.parseInterval(value), () => {
    if (!active && !refreshPaused()) {
      htmx.ajax("PUT", results.dataset.queryUrl, { source: refresh });
    }
  }, () => {
    if (active?.automatic) active.ctx.request.abort("superseded");
  }, rememberTimeout);

  function showFailure(ctx, message) {
    autoRefresh.failed(ctx, active.automatic);
    if (active.automatic) return;
    rememberTimeout(message === undefined ? ctx : undefined);
    feedback.show(ctx, message);
  }

  feedback.retry.addEventListener("click", () => {
    const { method, action, body } = feedback.failed.request;
    htmx.ajax(method, action, { source: feedback.retry, values: Object.fromEntries(body ?? []) });
  });

  bindQueryHistory(() => active?.automatic);
  document.addEventListener("htmx:before:request", ({ detail: { ctx } }) => {
    const { sourceElement } = ctx;
    const automatic = sourceElement === refresh;
    const paging = results.contains(sourceElement) && sourceElement.matches(".next");
    if (sourceElement !== form && sourceElement !== feedback.retry && !paging && !automatic) return;

    active = {
      ctx,
      automatic,
      paging: new URL(ctx.request.action, location.href).searchParams.has("page_token"),
      pickerVersion: timeFilters.version(),
      restoreFocus: paging && document.activeElement === sourceElement,
    };
    requests.add(ctx);
    ctx.target = results;
    if (!automatic) {
      progress.textContent = progress.dataset.message;
      feedback.clear();
    }
  });
  document.addEventListener("htmx:after:request", (event) => {
    const { ctx } = event.detail;
    if (!requests.has(ctx)) return;
    if (active?.ctx !== ctx || ctx.request.signal.aborted) {
      event.preventDefault();
      return;
    }
    if (isSuccessfulQuery(ctx, "events-results")) {
      if (active.automatic ? refreshPaused() : details?.open) {
        event.preventDefault();
        if (!active.automatic) showFailure(ctx, feedback.cancelledMessage);
      }
      return;
    }

    event.preventDefault();
    showFailure(ctx, active.automatic ? undefined : feedback.responseMessage(ctx, "events-results"));
  });
  document.addEventListener("htmx:error", ({ detail: { ctx } }) => {
    if (active?.ctx !== ctx) return;

    const { aborted, reason } = ctx.request.signal;
    if (reason === "timeout") showFailure(ctx);
    else if (!aborted) showFailure(ctx, feedback.requestMessage);
  });
  document.addEventListener("htmx:before:swap", ({ detail: { ctx } }) => {
    if (active?.ctx === ctx && active.automatic) {
      active.scroll = { page: window.scrollY, table: results.querySelector(".table-card")?.scrollLeft };
    }
  });
  document.addEventListener("htmx:after:swap", ({ detail: { ctx } }) => {
    if (active?.ctx !== ctx) return;

    results = document.querySelector("#results");
    bindDetails();
    rememberTimeout();
    autoRefresh.succeeded();
    feedback.clear();
    const pickerChanged = active.pickerVersion !== timeFilters.version();
    const preservePicker = timeFilters.isCustomOpen() && (pickerChanged || (active.paging && timeFilters.isEditingCustom()));
    applyQueryResults(results, timeFilters, preservePicker);
    const chart = results.querySelector("template[data-event-activity]");
    if (chart) {
      showActivity(chart.content.querySelector(".activity-summary"));
      chart.remove();
    }
    if (active.scroll) {
      const { page, table } = active.scroll;
      const card = results.querySelector(".table-card");
      if (card && table !== undefined) card.scrollLeft = table;
      window.scrollTo({ top: page, behavior: "instant" });
    } else if (active.restoreFocus && document.activeElement === document.body) {
      results.querySelector(".table-card")?.focus({ preventScroll: true });
    }
  });
  document.addEventListener("htmx:finally:request", ({ detail: { ctx } }) => {
    if (active?.ctx === ctx) {
      active = undefined;
      progress.textContent = "";
    }
  });
}
