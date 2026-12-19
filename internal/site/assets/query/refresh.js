import { queryFailureReason } from "./query.js";

export function bindQueryRefresh(control, { htmx, refresh, invalidate, rememberTimeout }) {
  const storageKey = "einblick.refreshInterval";
  const timeout = document.querySelector("#query-timeout");
  const failure = document.querySelector("#query-refresh-failed");
  let timer;
  let retryAt = 0;

  function restartTimer() {
    clearInterval(timer);
    const interval = htmx.parseInterval(control.value);
    if (interval) {
      timer = setInterval(() => {
        if (performance.now() >= retryAt) {
          refresh();
        }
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
    if (!Array.from(control.options).some((option) => option.value === saved)) {
      return;
    }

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
    if (persisted) {
      restoreInterval();
    }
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

function queryRefreshRetryAt(response) {
  if (![408, 429, 503, 504].includes(response?.status)) {
    return 0;
  }

  const value = response.headers.get("Retry-After")?.trim() ?? "";
  if (/^\d+$/.test(value)) {
    return performance.now() + Number(value) * 1000;
  }
  if (!/^(?:Mon|Tue|Wed|Thu|Fri|Sat|Sun)/i.test(value)) {
    return 0;
  }

  const date = Date.parse(value);
  return Number.isNaN(date) ? 0 : performance.now() + Math.max(0, date - Date.now());
}
