import { setupResultDrawer } from "../../assets/drawer/drawer.js";
import {
  bindQueryHistory,
  bindTimeoutSearch,
  isSuccessfulQuery,
  setupQueryFeedback,
  updatePartialRange,
  updateQueryNavigation,
} from "../../assets/query/query.js";
import { setupTimeFilters } from "../../assets/query/time-filters.js";
import { localizeResultTimes } from "../../assets/time.js";

export function setupEvents(htmx) {
  const form = document.querySelector("#event-filters");
  if (!form) return;

  let results = document.querySelector("#results");
  const timeFilters = setupTimeFilters(form);
  const bindDetails = () => {
    localizeResultTimes(results);
    setupResultDrawer(results, ".event-row", ".event-disclosure");
  };
  bindDetails();
  if (!htmx) return;

  const feedback = setupQueryFeedback(form);
  const rememberTimeout = bindTimeoutSearch(form);
  const progress = document.querySelector("#query-progress");
  let active;

  function showFailure(ctx, message) {
    rememberTimeout(message === undefined ? ctx : undefined);
    feedback.show(ctx, message);
  }

  feedback.retry.addEventListener("click", () => {
    const { method, action, body } = feedback.failed.request;
    htmx.ajax(method, action, { source: feedback.retry, values: Object.fromEntries(body ?? []) });
  });

  bindQueryHistory(() => false);
  document.addEventListener("htmx:before:request", ({ detail: { ctx } }) => {
    const { sourceElement } = ctx;
    const paging = results.contains(sourceElement) && sourceElement.matches(".next");
    if (sourceElement !== form && sourceElement !== feedback.retry && !paging) return;

    active = {
      ctx,
      paging: new URL(ctx.request.action, location.href).searchParams.has("page_token"),
      pickerVersion: timeFilters.version(),
      restoreFocus: paging && document.activeElement === sourceElement,
    };
    ctx.target = results;
    progress.textContent = progress.dataset.message;
    feedback.clear();
  });
  document.addEventListener("htmx:after:request", (event) => {
    const { ctx } = event.detail;
    if (active?.ctx !== ctx) return;
    if (isSuccessfulQuery(ctx, "events-results")) {
      if (results.querySelector("dialog[open]")) {
        event.preventDefault();
        showFailure(ctx, feedback.cancelledMessage);
      }
      return;
    }

    event.preventDefault();
    showFailure(ctx, feedback.responseMessage(ctx, "events-results"));
  });
  document.addEventListener("htmx:error", ({ detail: { ctx } }) => {
    if (active?.ctx !== ctx) return;

    const { aborted, reason } = ctx.request.signal;
    if (reason === "timeout") showFailure(ctx);
    else if (!aborted) showFailure(ctx, feedback.requestMessage);
  });
  document.addEventListener("htmx:after:swap", ({ detail: { ctx } }) => {
    if (active?.ctx !== ctx) return;

    results = document.querySelector("#results");
    bindDetails();
    updateQueryNavigation(results);
    updatePartialRange(results);
    rememberTimeout();
    const pickerChanged = active.pickerVersion !== timeFilters.version();
    const preservePicker = timeFilters.isCustomOpen() && (pickerChanged || (active.paging && timeFilters.isEditingCustom()));
    timeFilters.apply(results.dataset, { preservePicker });
    if (active.restoreFocus && document.activeElement === document.body) {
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
