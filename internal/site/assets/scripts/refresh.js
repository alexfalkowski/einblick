function bindQueryRefresh(control, refresh, invalidate) {
  let timer;
  control.addEventListener("change", () => {
    invalidate();
    clearInterval(timer);
    const interval = window.htmx.parseInterval(control.value);
    if (interval) timer = setInterval(refresh, interval);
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
