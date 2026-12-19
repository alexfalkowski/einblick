import {
  browserTimeZone,
  calendarFields,
  clockFields,
  detailTimeFormatter,
  exactLocalTime,
  parseTimestamp,
  timeZoneAt,
} from "../../assets/time.js";

function setupActivitySelection(summary, selectRange) {
  const chart = summary.querySelector(".activity-bars");
  const bars = [...chart.querySelectorAll(".activity-bar")];
  const tooltip = chart.parentElement.querySelector(".activity-tooltip");
  const heading = tooltip.querySelector(".tooltip-heading");
  const label = tooltip.querySelector(".tooltip-label");
  const count = tooltip.querySelector(".tooltip-row strong");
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
    const rounded = parseTimestamp(displayTimestamp);
    if (precision !== 1000) {
      return rounded;
    }
    const date = parseTimestamp(timestamp);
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
    tick.textContent = axis.format(parseTimestamp(tick.dateTime));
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
    bar.draggable = false;
    bar.tabIndex = index === 0 ? 0 : -1;
    const { start, end } = tooltipRange(index, index);
    bar.setAttribute("aria-label", summary.dataset.bucketFormat
      .replace("{start}", start).replace("{end}", end).replace("{count}", bar.dataset.count));
  }

  chart.setAttribute("role", "toolbar");
  chart.setAttribute("aria-describedby", "activity-bucket-help");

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
    showTooltip(last, start, end);
  };

  function showTooltip(index, from, to) {
    const { start, end } = tooltipRange(from ?? index, to ?? index);
    const selecting = from !== undefined;
    const range = `${start} – ${end}`;
    const action = selecting ? tooltip.dataset.search : tooltip.dataset.countLabel;
    const total = selecting ? "" : bars[index].dataset.count;
    if (heading.textContent !== range) {
      heading.textContent = range;
    }
    if (label.textContent !== action) {
      label.textContent = action;
    }
    if (count.textContent !== total) {
      count.textContent = total;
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
      showTooltip(focusedIndex);
    }
  });
  chart.addEventListener("focusout", (event) => {
    event.target.removeAttribute("aria-describedby");
    if (!chart.contains(event.relatedTarget)) {
      clearSelection();
    }
  });
  chart.addEventListener("keydown", (event) => {
    if (event.key === " " && event.target.matches("a.activity-bar")) {
      event.preventDefault();
      event.target.click();
      return;
    }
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
    if (event.metaKey || event.ctrlKey || event.altKey) {
      return;
    }
    event.preventDefault();
    if (event.detail === 0) {
      const last = bars.indexOf(event.target.closest(".activity-bar"));
      if (last >= 0) {
        const start = keyboardAnchor ?? last;
        selectRange(bars[Math.min(start, last)].dataset.start, bars[Math.max(start, last)].dataset.end);
      }
    }
  });
  chart.addEventListener("pointerdown", (event) => {
    if (!event.isPrimary || event.button !== 0 || event.metaKey || event.ctrlKey || event.altKey) {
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
      showTooltip(last);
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

export function setupActivity(panel, path, currentURL) {
  const interval = panel.querySelector("#activity-interval");
  const total = panel.querySelector("#activity-result-total");
  const content = panel.querySelector("#activity-content");

  function showActivity(summary) {
    const source = currentURL();
    panel.hidden = false;
    setupActivitySelection(summary, (startTime, endTime) => {
      const url = new URL(source, location.href);
      url.pathname = path;
      url.searchParams.set("start_time", startTime);
      url.searchParams.set("end_time", endTime);
      location.assign(url);
    });
    interval.tabIndex = 0;
    interval.setAttribute("aria-description", summary.dataset.intervalDetail);
    interval.textContent = summary.dataset.intervalLabel;
    total.textContent = summary.dataset.totalLabel;
    if (summary.parentElement !== content) {
      content.replaceChildren(summary);
    }
  }

  const chart = content.querySelector(".activity-summary");
  if (chart) {
    showActivity(chart);
  }
  return showActivity;
}
