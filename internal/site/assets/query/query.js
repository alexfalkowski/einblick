import { displayedService } from "./instances.js";

export function applyQueryResults(results, timeFilters, preservePicker = false) {
  timeFilters.apply(results.dataset, { preservePicker });
  updateQueryNavigation(results);
  document.querySelector("#partial-range").hidden = !results.hasAttribute("data-partial-range");
}

export function bindQueryHistory(isRefreshing) {
  document.addEventListener("htmx:before:history:update", (event) => {
    const { path } = event.detail.history;
    if (isRefreshing() || path === location.pathname + location.search) {
      event.preventDefault();
    }
  });
}

export function bindTimeoutSearch(form, refresh) {
  const searchButtons = form.querySelectorAll("[data-search-submit]");
  const queryFields = Array.from(form.querySelectorAll("select[name], .signal-filters input[name]"));
  const filters = () => new URLSearchParams(new FormData(form)).toString();
  let timedOut;

  function matchesRefresh(action) {
    const applied = new URL(action, location.href).searchParams;
    return queryFields.every((field) => {
      const value = applied.get(field.name) ?? "";
      return field.value === (field === form.elements.service ? displayedService(field, value) : value);
    });
  }

  function remember(ctx) {
    timedOut = ctx && ctx.submittedFilters === filters() ? (ctx.timeoutRetry ?? ctx) : undefined;
    // A preset can run even when an unfinished Custom date would block a fresh Search.
    for (const button of searchButtons) {
      button.formNoValidate = Boolean(timedOut && !timedOut.request.validate);
    }
  }

  form.addEventListener("input", () => remember());
  form.addEventListener("change", () => remember());
  form.addEventListener("click", () => {
    if (timedOut && timedOut.submittedFilters !== filters()) {
      remember();
    }
  });
  document.addEventListener("htmx:config:request", ({ detail: { ctx } }) => {
    // A timed refresh uses the applied URL even while the operator edits the form.
    if (ctx.sourceElement === refresh && !matchesRefresh(ctx.request.action)) {
      return;
    }
    ctx.submittedFilters = filters();
    if (timedOut && ctx.sourceElement === form && ctx.request.submitter?.matches("[data-search-submit]") &&
        timedOut.submittedFilters === ctx.submittedFilters) {
      ctx.request.action = timedOut.request.action;
      ctx.request.body = timedOut.request.body;
      ctx.timeoutRetry = timedOut;
    } else if (ctx.sourceElement !== refresh) {
      remember();
    }
  });
  return remember;
}

export function queryFailureReason({ status, headers }) {
  if (status === 504 || (status === 503 && headers.get("Einblick-Query-Error") === "timeout")) {
    return "timeout";
  }
  if (status === 499) {
    return "cancelled";
  }
}

function isQueryFragment(response, view) {
  return response.headers.get("Einblick-View") === view &&
    response.headers.get("Content-Type")?.startsWith("text/html");
}

export function isSuccessfulQuery({ response, text }, view) {
  // Gateways can return HTML error pages. Only swap Einblick's fragment.
  return response.status < 400 && isQueryFragment(response, view) && Boolean(text.trim());
}

export function setupQueryFeedback(form) {
  const timeout = document.querySelector("#query-timeout");
  const banner = document.querySelector("#query-failure");
  const message = banner.querySelector("#query-failure-message");
  const retry = banner.querySelector("#retry-query");
  const openLogs = banner.querySelector("#open-logs");
  let failed;

  function hide() {
    timeout.hidden = true;
    banner.hidden = true;
  }

  return {
    retry,
    get failed() {
      return failed;
    },
    retryRequest(htmx, options = {}) {
      const { method, action, body } = failed.request;
      htmx.ajax(method, action, { source: retry, values: Object.fromEntries(body ?? []), ...options });
    },
    requestMessage: banner.dataset.request,
    cancelledMessage: banner.dataset.cancelled,
    responseMessage({ response, text }, view) {
      const reason = queryFailureReason(response);
      if (reason === "timeout") {
        return;
      }
      const alert = !reason && isQueryFragment(response, view)
        ? new DOMParser().parseFromString(text, "text/html").querySelector("[role=alert] p, p[role=alert]")
        : undefined;
      return alert?.textContent || banner.dataset[reason ?? "request"];
    },
    hide,
    clear() {
      if (document.activeElement === retry) {
        form.querySelector("button[data-search-submit]").focus({ preventScroll: true });
      }
      failed = undefined;
      message.textContent = "";
      hide();
    },
    show(ctx, text) {
      failed = ctx;
      const timedOut = text === undefined;
      timeout.hidden = !timedOut;
      if (timedOut) {
        banner.hidden = true;
        return;
      }

      const notFound = ctx.response?.status === 404 && isQueryFragment(ctx.response, "not-found");
      const label = notFound ? banner.dataset.notFound : text;
      if (message.textContent !== label) {
        message.textContent = label;
      }
      retry.hidden = notFound;
      openLogs.hidden = !notFound;
      banner.hidden = false;
    },
  };
}

function updateQueryNavigation(results) {
  const { metricsUrl, logsUrl, tracesUrl, eventsUrl } = results.dataset;
  document.querySelector('.query-navigation [data-view="metrics"]').href = metricsUrl;
  document.querySelector('.query-navigation [data-view="logs"]').href = logsUrl;
  document.querySelector('.query-navigation [data-view="traces"]').href = tracesUrl;
  document.querySelector('.query-navigation [data-view="events"]').href = eventsUrl;
}
