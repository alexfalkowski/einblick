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
  const tooltipDate = (timestamp, displayTimestamp) => {
    const rounded = logDate(displayTimestamp);
    if (precision !== 1000) {
      return rounded;
    }
    const date = logDate(timestamp);
    // Keep second rounding on the original side of a clock change.
    return rounded.getTimezoneOffset() === date.getTimezoneOffset() ? rounded : date;
  };
  const tooltipDates = bars.map(({ dataset }) => ({
    start: tooltipDate(dataset.start, dataset.tooltipStart),
    end: tooltipDate(dataset.end, dataset.tooltipEnd),
  }));
  const sameDay = day.format(tooltipDates[0].start) === day.format(tooltipDates.at(-1).end);
  const tooltipTime = new Intl.DateTimeFormat(summary.lang, {
    ...(sameDay ? {} : calendarFields),
    ...clock,
  });
  const timeZone = browserTimeZone();

  function tooltipBoundary(date) {
    return { time: tooltipTime.format(date), zone: timeZoneAt(timeZone, date) };
  }
  const tooltipBounds = tooltipDates.map(({ start, end }) => ({
    start: tooltipBoundary(start),
    end: tooltipBoundary(end),
  }));
  const detailTime = detailTimeFormatter(summary.lang);
  for (const tick of ticks) {
    tick.textContent = axis.format(logDate(tick.dateTime));
    tick.setAttribute("aria-description", exactLocalTime(detailTime, timeZone, tick.dateTime));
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

  for (const [index, bar] of bars.entries()) {
    const { start, end } = tooltipRange(index, index);
    bar.setAttribute("aria-label", summary.dataset.bucketFormat
      .replace("{start}", start).replace("{end}", end).replace("{count}", bar.dataset.count));
  }

  let first;
  let keyboardAnchor;
  let focusedIndex = 0;
  const barAt = (clientX) => {
    // Pointer capture keeps delivering events outside the plot. Clamp to its end bars.
    const { left, width } = chart.getBoundingClientRect();
    const index = Math.floor((clientX - left) * bars.length / width);
    return Math.max(0, Math.min(index, bars.length - 1));
  };
  const selectThrough = (first, last) => {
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

  function clearSelection() {
    keyboardAnchor = undefined;
    tooltip.hidden = true;
    for (const bar of bars) {
      bar.removeAttribute("data-selected");
      bar.removeAttribute("aria-describedby");
    }
  }

  chart.addEventListener("focusin", (event) => {
    bars[focusedIndex].tabIndex = -1;
    focusedIndex = bars.indexOf(event.target);
    const bar = bars[focusedIndex];
    bar.tabIndex = 0;
    if (keyboardAnchor !== undefined) {
      selectThrough(keyboardAnchor, focusedIndex);
      bar.setAttribute("aria-describedby", tooltip.id);
    } else if (first === undefined) {
      showTooltip(focusedIndex, bar.getAttribute("aria-label"));
    }
  });
  chart.addEventListener("focusout", (event) => {
    event.target.removeAttribute("aria-describedby");
    if (!chart.contains(event.relatedTarget)) {
      clearSelection();
    }
  });
  chart.addEventListener("keydown", (event) => {
    const destination = {
      ArrowLeft: Math.max(0, focusedIndex - 1),
      ArrowRight: Math.min(bars.length - 1, focusedIndex + 1),
      Home: 0,
      End: bars.length - 1,
    }[event.key];
    if (destination === undefined || event.ctrlKey || event.metaKey || event.altKey) {
      return;
    }
    event.preventDefault();
    if (destination === focusedIndex) {
      return;
    }
    if (event.shiftKey) {
      keyboardAnchor ??= focusedIndex;
    } else {
      clearSelection();
    }
    bars[destination].focus();
  });
  chart.addEventListener("click", (event) => {
    // Pointer ranges are applied on release. Native keyboard and assistive
    // technology activation arrive as clicks without a pointer click count.
    if (event.detail === 0) {
      const last = bars.indexOf(event.target.closest(".activity-bar"));
      if (last >= 0) {
        const start = keyboardAnchor ?? last;
        selectRange(bars[Math.min(start, last)].dataset.start, bars[Math.max(start, last)].dataset.end);
      }
    }
  });
  chart.addEventListener("pointerdown", (event) => {
    if (!event.isPrimary || event.button !== 0) {
      return;
    }
    chart.setPointerCapture(event.pointerId);
    first = barAt(event.clientX);
    keyboardAnchor = undefined;
    selectThrough(first, first);
  });
  chart.addEventListener("pointermove", (event) => {
    if (!event.isPrimary) {
      return;
    }
    const last = barAt(event.clientX);
    if (first === undefined) {
      showTooltip(last, bars[last].getAttribute("aria-label"));
    } else {
      selectThrough(first, last);
    }
  });
  chart.addEventListener("pointerleave", () => {
    if (first === undefined && !chart.contains(document.activeElement)) {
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
    clearSelection();
  });
}

function setupActivity(panel, activityView, currentURL, selectRange) {
  const feedback = panel.querySelector("#activity-feedback");
  const status = panel.querySelector("#activity-status");
  const heading = panel.querySelector("#activity-heading");
  const retry = panel.querySelector("#retry-activity");
  const interval = panel.querySelector("#activity-interval");
  const total = panel.querySelector("#log-result-total");
  const content = panel.querySelector("#activity-content");
  const timeoutMS = Number(panel.dataset.requestTimeoutMs);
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
      if (!response.ok || response.headers.get("Einblick-View") !== activityView) {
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
    setupActivitySelection(summary, (startTime, endTime) => {
      selectRange(url, startTime, endTime);
    });
    interval.textContent = summary.dataset.intervalLabel;
    interval.setAttribute("aria-description", summary.dataset.intervalDetail);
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
    const deadline = performance.now() + timeoutMS;
    let timer;
    let timedOut = false;
    function expire() {
      const remaining = Math.ceil(deadline - performance.now());
      if (remaining > 0) {
        // Browser timers accept a signed 32-bit delay.
        timer = setTimeout(expire, Math.min(remaining, 2 ** 31 - 1));
        return;
      }
      timedOut = true;
      controller.abort();
    }

    try {
      expire();
      const chart = await prepare(url, controller.signal);
      if (pending !== controller || suspendedURL) return;

      const error = timedOut ? panel.dataset.timeout : chart.error;
      if (error) {
        showCount(total.dataset.unavailable);
        feedback.hidden = false;
        status.textContent = error;
        retry.hidden = false;
      } else {
        show(chart.summary, url);
      }
    } finally {
      clearTimeout(timer);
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
