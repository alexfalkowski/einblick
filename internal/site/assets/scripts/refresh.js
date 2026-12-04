function bindQueryRefresh(control, refresh, invalidate) {
  let timer;
  control.addEventListener("change", () => {
    invalidate();
    clearInterval(timer);
    const interval = window.htmx.parseInterval(control.value);
    if (interval) timer = setInterval(refresh, interval);
  });
}
