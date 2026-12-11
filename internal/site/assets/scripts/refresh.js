function updatePartialRange(results) {
  document.querySelector("#partial-range").hidden = !results.hasAttribute("data-partial-range");
}

function bindQueryRefresh(control, refresh, invalidate, rememberTimeout) {
  const storageKey = "einblick.refreshInterval";
  const timeout = document.querySelector("#query-timeout");
  const failure = document.querySelector("#query-refresh-failed");
  let timer;
  let retryAt = 0;

  function restartTimer() {
    clearInterval(timer);
    const interval = window.htmx.parseInterval(control.value);
    if (interval) {
      timer = setInterval(() => {
        if (performance.now() >= retryAt) refresh();
      }, interval);
    }
  }

  function restoreInterval() {
    let saved;
    try {
      saved = window.sessionStorage.getItem(storageKey);
    } catch {
      return;
    }
    if (!Array.from(control.options).some((option) => option.value === saved)) return;

    if (control.value !== saved) {
      control.value = saved;
      invalidate();
    }
    restartTimer();
  }

  control.addEventListener("change", () => {
    invalidate();
    restartTimer();
    try {
      window.sessionStorage.setItem(storageKey, control.value);
    } catch {
      // The current page can still refresh when session storage is unavailable.
    }
  });

  restoreInterval();
  window.addEventListener("pageshow", ({ persisted }) => {
    if (persisted) restoreInterval();
  });

  return {
    failed(ctx, automatic) {
      retryAt = automatic ? queryRefreshRetryAt(ctx.response) : Infinity;
      if (!automatic) {
        failure.hidden = true;
        return;
      }
      const timedOut = ctx.request.signal.reason === "timeout" ||
        (ctx.response && queryFailureReason(ctx.response) === "timeout");
      rememberTimeout(timedOut ? ctx : undefined);
      timeout.hidden = !timedOut;
      failure.hidden = Boolean(timedOut);
    },
    succeeded() {
      retryAt = 0;
      failure.hidden = true;
    },
  };
}

function bindTimeoutSearch(form, refresh) {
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
    for (const button of searchButtons) button.formNoValidate = Boolean(timedOut && !timedOut.request.validate);
  }

  form.addEventListener("input", () => remember());
  form.addEventListener("change", () => remember());
  form.addEventListener("click", () => {
    if (timedOut && timedOut.submittedFilters !== filters()) remember();
  });
  document.addEventListener("htmx:config:request", ({ detail: { ctx } }) => {
    // A timed refresh uses the applied URL even while the operator edits the form.
    if (ctx.sourceElement === refresh && !matchesRefresh(ctx.request.action)) return;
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

function queryFailureReason({ status, headers }) {
  if (status === 504 || (status === 503 && headers.get("Einblick-Query-Error") === "timeout")) return "timeout";
  if (status === 499) return "cancelled";
}

function isQueryFragment(response, view) {
  return response.headers.get("Einblick-View") === view &&
    response.headers.get("Content-Type")?.startsWith("text/html");
}

function queryFailureMessage(response, text, view, feedback) {
  const reason = queryFailureReason(response);
  const alert = !reason && isQueryFragment(response, view)
    ? new DOMParser().parseFromString(text, "text/html").querySelector("[role=alert] p, p[role=alert]")
    : undefined;
  return alert?.textContent || feedback.dataset[reason ?? "request"];
}

function showQueryFailure(feedback, message, response) {
  const notFound = response?.status === 404 && isQueryFragment(response, "not-found");
  const output = feedback.querySelector("#query-failure-message");
  const label = notFound ? feedback.dataset.notFound : message;
  if (output.textContent !== label) output.textContent = label;
  feedback.querySelector("#retry-query").hidden = notFound;
  feedback.querySelector("#open-logs").hidden = !notFound;
  feedback.hidden = false;
}

function queryRefreshRetryAt(response) {
  if (![408, 429, 503, 504].includes(response?.status)) return 0;

  const value = response.headers.get("Retry-After")?.trim() ?? "";
  if (/^\d+$/.test(value)) return performance.now() + Number(value) * 1000;
  if (!/^(?:Mon|Tue|Wed|Thu|Fri|Sat|Sun)/i.test(value)) return 0;

  const date = Date.parse(value);
  return Number.isNaN(date) ? 0 : performance.now() + Math.max(0, date - Date.now());
}
