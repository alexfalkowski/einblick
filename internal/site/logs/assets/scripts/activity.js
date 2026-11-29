function setupActivitySelection(summary, selectRange) {
  const chart = summary.querySelector(".activity-bars");
  const bars = [...chart.querySelectorAll(".activity-bar")];
  const tooltip = chart.parentElement.querySelector(".activity-tooltip");
  const ticks = [...summary.querySelectorAll(".activity-axis time")];
  const lastTick = ticks.at(-1);
  const precision = Number(summary.dataset.tooltipPrecision);
  const clock = { ...clockFields };
  if (precision === 1000) {
    clock.second = "2-digit";
  }
  const axis = new Intl.DateTimeFormat(summary.lang, { ...calendarFields, ...clock });
  const day = new Intl.DateTimeFormat(summary.lang, { dateStyle: "short" });
  const round = (date) => {
    const rounded = new Date(Math.round(date.getTime() / precision) * precision);
    // Keep the original side of a clock change when rounding would cross it.
    return rounded.getTimezoneOffset() === date.getTimezoneOffset() ? rounded : date;
  };
  const sameDay = day.format(round(logDate(ticks[0].dateTime))) === day.format(round(logDate(lastTick.dateTime)));
  const tooltipTime = new Intl.DateTimeFormat(summary.lang, {
    ...(sameDay ? {} : calendarFields),
    ...clock,
  });
  const timeZone = browserTimeZone();

  function tooltipBoundary(timestamp) {
    const date = round(logDate(timestamp));
    return { time: tooltipTime.format(date), zone: timeZoneAt(timeZone, date) };
  }
  const tooltipBounds = bars.map(({ dataset }) => ({
    start: tooltipBoundary(dataset.start),
    end: tooltipBoundary(dataset.end),
  }));
  const detailTime = detailTimeFormatter(summary.lang);
  for (const tick of ticks) {
    tick.textContent = axis.format(logDate(tick.dateTime));
    tick.dataset.tooltip = exactLocalTime(detailTime, timeZone, tick.dateTime);
    tick.setAttribute("aria-label", tick.dataset.tooltip);
  }
  lastTick.textContent += ` ${timeZone.label}`;

  function tooltipRange(first, last) {
    const { start } = tooltipBounds[first];
    const { end } = tooltipBounds[last];
    return {
      start: start.zone === end.zone ? start.time : `${start.time} ${start.zone}`,
      end: `${end.time} ${end.zone}`,
    };
  }

  let first;
  const barAt = (clientX) => {
    // Pointer capture keeps delivering events outside the plot. Clamp to its end bars.
    const { left, width } = chart.getBoundingClientRect();
    const index = Math.floor((clientX - left) * bars.length / width);
    return Math.max(0, Math.min(index, bars.length - 1));
  };
  const selectThrough = (last) => {
    const start = Math.min(first, last);
    const end = Math.max(first, last);
    bars.forEach((bar, index) => bar.toggleAttribute("data-selected", index >= start && index <= end));
    const range = tooltipRange(start, end);
    showTooltip(last, `${tooltip.dataset.search} ${range.start} – ${range.end}`);
  };

  function showTooltip(index, text) {
    if (tooltip.textContent !== text) {
      tooltip.textContent = text;
    }
    tooltip.hidden = false;
    const width = chart.clientWidth;
    const center = width * (index + 0.5) / bars.length;
    const halfTooltip = tooltip.offsetWidth / 2;
    tooltip.style.left = Math.max(halfTooltip, Math.min(center, width - halfTooltip)) + "px";
  }

  chart.addEventListener("pointerdown", (event) => {
    if (!event.isPrimary || event.button !== 0) {
      return;
    }
    chart.setPointerCapture(event.pointerId);
    first = barAt(event.clientX);
    selectThrough(first);
  });
  chart.addEventListener("pointermove", (event) => {
    if (!event.isPrimary) {
      return;
    }
    const last = barAt(event.clientX);
    if (first === undefined) {
      const { start, end } = tooltipRange(last, last);
      const label = summary.dataset.bucketFormat
        .replace("{start}", start)
        .replace("{end}", end)
        .replace("{count}", bars[last].dataset.count);
      showTooltip(last, label);
    } else {
      selectThrough(last);
    }
  });
  chart.addEventListener("pointerleave", () => {
    if (first === undefined) {
      tooltip.hidden = true;
    }
  });
  chart.addEventListener("pointerup", (event) => {
    if (!event.isPrimary || first === undefined) {
      return;
    }
    const last = barAt(event.clientX);
    const startTime = bars[Math.min(first, last)].dataset.start;
    const endTime = bars[Math.max(first, last)].dataset.end;
    first = undefined;
    selectRange(startTime, endTime);
  });
  chart.addEventListener("lostpointercapture", () => {
    first = undefined;
    tooltip.hidden = true;
    bars.forEach((bar) => bar.removeAttribute("data-selected"));
  });

  const end = logDate(lastTick.dateTime);
  const through = new Intl.DateTimeFormat(summary.lang, { ...calendarFields, ...clockFields, second: "2-digit" });
  return summary.dataset.throughFormat.replace("{end}", `${through.format(end)} ${timeZoneAt(timeZone, end)}`);
}

function setupLogActivity(panel, currentURL, selectRange) {
  const feedback = panel.querySelector("#activity-feedback");
  const status = panel.querySelector("#activity-status");
  const heading = panel.querySelector("#activity-heading");
  const retry = panel.querySelector("#retry-activity");
  const interval = panel.querySelector("#activity-interval");
  const total = panel.querySelector("#log-result-total");
  const through = panel.querySelector("#activity-through");
  const content = panel.querySelector("#activity-content");
  let requestedURL;
  let suspendedURL;
  let pending;

  function showCount(label) {
    if (total.textContent !== label) {
      total.textContent = label;
    }
    total.hidden = false;
  }

  async function prepare(url, signal) {
    try {
      const response = await fetch(url, { signal });
      if (!response.ok || response.headers.get("Einblick-View") !== "logs-activity") {
        return { error: panel.dataset[response.status === 504 ? "timeout" : "unavailable"] };
      }
      const template = document.createElement("template");
      template.innerHTML = await response.text();
      const summary = template.content.querySelector(".activity-summary");
      if (!summary) {
        return { error: panel.dataset.unavailable };
      }
      return { summary };
    } catch {
      return { error: panel.dataset.unavailable };
    }
  }

  function show(summary, url) {
    feedback.hidden = true;
    status.textContent = "";
    panel.hidden = false;
    through.textContent = setupActivitySelection(summary, (startTime, endTime) => {
      selectRange(url, startTime, endTime);
    });
    interval.textContent = summary.dataset.intervalLabel;
    interval.title = summary.dataset.intervalLabel;
    showCount(summary.dataset.totalLabel);
    content.replaceChildren(summary);
  }

  function showSearch(summary) {
    pending?.abort();
    pending = undefined;
    suspendedURL = undefined;
    content.removeAttribute("aria-busy");
    show(summary, currentURL());
  }

  async function load(url = currentURL()) {
    pending?.abort();
    suspendedURL = undefined;
    const controller = new AbortController();
    pending = controller;
    requestedURL = url;
    feedback.hidden = true;
    status.textContent = "";
    panel.hidden = false;
    content.setAttribute("aria-busy", "true");
    showCount(total.dataset.updating);
    try {
      const chart = await prepare(url, controller.signal);
      if (!controller.signal.aborted) {
        if (chart.error) {
          showCount(total.dataset.unavailable);
          feedback.hidden = false;
          status.textContent = chart.error;
          retry.hidden = false;
        } else {
          show(chart.summary, url);
        }
      }
    } finally {
      if (pending === controller) {
        pending = undefined;
        content.removeAttribute("aria-busy");
      }
    }
  }

  function suspend() {
    if (pending) {
      suspendedURL = requestedURL;
      pending.abort();
    }
  }

  function resume() {
    if (suspendedURL) {
      load(suspendedURL);
    }
  }

  retry.addEventListener("click", () => {
    if (document.activeElement === retry) {
      heading.focus({ preventScroll: true });
    }
    load();
  });

  return { load, showSearch, suspend, resume, isLoading: () => Boolean(pending) };
}
