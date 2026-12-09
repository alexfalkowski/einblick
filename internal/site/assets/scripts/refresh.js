function updatePartialRange(results) {
  document.querySelector("#partial-range").hidden = !results.hasAttribute("data-partial-range");
}

function bindQueryRefresh(control, refresh, invalidate) {
  const storageKey = "einblick.refreshInterval";
  let timer;

  function restartTimer() {
    clearInterval(timer);
    const interval = window.htmx.parseInterval(control.value);
    if (interval) timer = setInterval(refresh, interval);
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
}

function queryRefreshRetryAt({ status, headers }) {
  // Retry only an explicit timeout or rate limit response.
  if (status !== 504 && status !== 429) return Infinity;

  const value = headers.get("Retry-After")?.trim() ?? "";
  if (/^\d+$/.test(value)) return performance.now() + Number(value) * 1000;
  if (!/^(?:Mon|Tue|Wed|Thu|Fri|Sat|Sun)/i.test(value)) return 0;

  const date = Date.parse(value);
  return Number.isNaN(date) ? 0 : performance.now() + Math.max(0, date - Date.now());
}
