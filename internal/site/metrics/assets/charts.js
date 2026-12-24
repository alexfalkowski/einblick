import {
  browserTimeZone,
  calendarFields,
  clockFields,
  detailTimeFormatter,
  exactLocalTime,
  parseTimestamp,
  timeZoneAt,
} from "../../assets/time.js";
import { setupDeployments } from "./deployments.js";

function metricsPlotData(element, language, scaleMaximum, displayFactor) {
  const links = Array.from(element.querySelectorAll(".metrics-bucket"));
  const buckets = links.map(({ dataset }) => ({ start: dataset.start, end: dataset.end }));
  const values = Array.from(links[0].children, (_, i) => links.map((link) => {
    const value = link.children[i].dataset.value;
    return value === "" ? null : Number(value);
  }));
  const axis = metricTimeAxis(buckets, language);
  const { scaled, exponent, scale } = scaleMetricValues(values, scaleMaximum, displayFactor);
  const positions = axis.useTime ? axis.times : buckets.map((_, i) => i);
  return { links, ...axis, scaled, exponent, scale, data: [positions, ...scaled] };
}

function metricTimeAxis(buckets, language) {
  // Keep sub-millisecond fractions on the same time axis as deployments.
  // A nearby UTC midnight preserves tick alignment without adding fractions to Unix seconds.
  const origin = parseTimestamp(buckets[0].start).setUTCHours(0, 0, 0, 0);
  function secondsSinceOrigin(timestamp) {
    const millis = parseTimestamp(timestamp).getTime() - origin;
    const fraction = timestamp.match(/\.\d{3}(\d+)Z$/)?.[1] ?? "";
    return (millis * 1e6 + Number(fraction.padEnd(6, "0"))) / 1e9;
  }
  const starts = buckets.map((bucket) => secondsSinceOrigin(bucket.start));
  const start = starts[0];
  const end = secondsSinceOrigin(buckets.at(-1).end);
  const times = starts.map((first, i) => {
    const last = starts[i + 1] ?? end;
    return first + (last - first) / 2;
  });
  const useTime = end > start && times.every((value, i) => i === 0 || value > times[i - 1]);
  // A clipped bucket's midpoint can be closest while the pointer is still in its neighbor.
  const boundaries = useTime ? starts : starts.map((_, i) => i - 0.5);
  function bucketIndex(x) {
    return Math.max(0, boundaries.findLastIndex((boundary) => boundary <= x));
  }

  const largeRange = end - start >= 24 * 60 * 60;
  const dates = new Intl.DateTimeFormat(language, largeRange ? calendarFields : {
    ...clockFields, ...(end - start < 60 && { second: "2-digit" }),
  });
  return { times, origin, start, end, useTime, dates, bucketIndex };
}

function scaleMetricValues(values, scaleMaximum, displayFactor) {
  // Keep uPlot's tick calculation near one even when the readings are very small or large.
  let magnitude = scaleMaximum;
  for (const series of values) {
    for (const value of series) {
      magnitude = Math.max(magnitude, Math.abs(value ?? 0));
    }
  }
  // Split the power so neither divisor loses precision as a subnormal or underflows to zero.
  const exponent = Math.floor(Math.log10(magnitude || 1));
  const half = Math.floor(exponent / 2);
  const first = 10 ** half;
  const second = 10 ** (exponent - half);
  const scale = (value) => value / first / second * displayFactor;
  const scaled = values.map((series) => series.map((value) => value === null ? null : scale(value)));
  return { scaled, exponent, scale };
}

function metricValueAxis(language, muted, grid, scaleExponent, display) {
  const font = "10px system-ui";
  const gap = 5;
  const minimumWidth = 39;
  const compact = new Intl.NumberFormat(language, { notation: "compact", maximumSignificantDigits: 4 });
  const minimum = Number(display.displayMinimum);
  const maximum = Number(display.displayMaximum);
  let width = minimumWidth;

  function label(tick) {
    if (tick === 0) {
      return compact.format(0);
    }
    // Reconstruct the display value without rounding the normalized tick.
    const [mantissa, order] = tick.toExponential().split("e");
    const exponent = Number(order) + scaleExponent();
    const value = Number(`${mantissa}e${exponent}`);
    if (value >= maximum) {
      return display.upperDisplayBound;
    }
    if (value <= -maximum) {
      return display.lowerDisplayBound;
    }
    if (Math.abs(value) < minimum) {
      return tick > 0 ? `<${compact.format(minimum)}` : `>${compact.format(-minimum)}`;
    }
    return compact.format(value);
  }

  return {
    size: () => width, gap, space: 28, font, stroke: muted,
    grid: { stroke: grid, width: 1 }, ticks: { show: false },
    values: ({ ctx }, ticks) => {
      ctx.save();
      ctx.font = font;
      const measure = (text) => Math.ceil(ctx.measureText(text).width) + gap;
      const labels = ticks.map(label);
      width = Math.max(minimumWidth, ...labels.map(measure));
      ctx.restore();
      return labels.map((text, index) => text === labels[index - 1] ? "" : text);
    },
  };
}

function renderMetricsPlot(element, language, instanceColors, uPlot) {
  const surface = element.querySelector(".metrics-canvas");
  const card = element.closest(".metrics-chart");
  const scaleMaximum = Number(card.dataset.yMax) || 0;
  const displayFactor = Number(card.dataset.displayFactor);
  let readings = metricsPlotData(element, language, scaleMaximum, displayFactor);
  const { useTime } = readings;
  const seriesCount = readings.scaled.length;
  const style = getComputedStyle(element);
  const muted = style.getPropertyValue("--muted").trim();
  const grid = style.getPropertyValue("--color-base-300").trim();
  const axisHeight = Number.parseFloat(style.getPropertyValue("--metrics-axis-height"));
  const colors = instanceColors ?? [1, 2, 3].map((i) => style.getPropertyValue(`--series-${i}`).trim());
  const comparingSeries = Boolean(instanceColors) && seriesCount > 1;
  const primarySeries = Number(card.dataset.primary);
  const dashedSeries = Number(style.getPropertyValue("--metrics-dashed-series"));
  const ceiling = card.hasAttribute("data-percentage") ? 100 : Infinity;
  let focusedInstance = null;
  let selectedRange = false;

  const chart = new uPlot({
    width: surface.clientWidth,
    height: surface.clientHeight,
    focus: { alpha: 0.24 },
    legend: { show: false },
    cursor: {
      sync: { key: "metrics" },
      drag: { x: true, y: false, setScale: false },
      dataIdx: (_plot, _series, _closest, x) => readings.bucketIndex(x),
    },
    scales: {
      x: {
        time: useTime,
        range: () => useTime ? [readings.start, readings.end] : [-0.5, readings.links.length - 0.5],
      },
      y: {
        range: (_, min, max) => {
          const bottom = Math.min(0, min || 0);
          const maximum = readings.scale(scaleMaximum);
          // A lowered SQL pool limit can leave more connections borrowed than the new maximum.
          if (card.dataset.chart === "metrics.pool_utilization") {
            return [bottom, Math.max(maximum, max || 0)];
          }
          const top = Math.min(readings.scale(ceiling), Math.max(0, max || 0) * 1.12);
          return [bottom, maximum || (bottom === top ? 1 : top)];
        },
      },
    },
    axes: [
      {
        size: axisHeight, space: 50, font: "10px system-ui", stroke: muted,
        grid: { show: false }, ticks: { show: false },
        values: (_, ticks) => ticks.map((tick) => {
          const seconds = useTime ? tick : readings.times[Math.round(tick)];
          return Number.isFinite(seconds) ? readings.dates.format(readings.origin + seconds * 1000) : "";
        }),
      },
      metricValueAxis(language, muted, grid, () => readings.exponent, card.dataset),
    ],
    series: [{}, ...readings.scaled.map((_, i) => {
      const primary = !comparingSeries && i === primarySeries;
      const color = colors[i];
      const shade = `color-mix(in srgb, ${color} 8%, transparent)`;
      return {
        stroke: color,
        width: primary ? 2 : 1.25,
        dash: !primary && !comparingSeries && i === dashedSeries ? [4, 3] : undefined,
        fill: () => primary || focusedInstance === i + 1 ? shade : null,
        points: {
          show: true, size: 4, width: 0, fill: color,
          filter: () => {
            const series = readings.scaled[i];
            return series.flatMap((value, index) => {
              const isolated = value != null && series[index - 1] == null && series[index + 1] == null;
              return isolated ? [index] : [];
            });
          },
        },
      };
    })],
    hooks: {
      draw: [(plot) => {
        const left = plot.over.offsetLeft;
        const right = plot.width - left - plot.over.offsetWidth;
        card.style.setProperty("--metrics-plot-top", `${plot.over.offsetTop}px`);
        card.style.setProperty("--metrics-plot-left", `${left}px`);
        card.style.setProperty("--metrics-plot-right", `${right}px`);
      }],
      setCursor: [(plot) => {
        const link = readings.links[plot.cursor.idxs[0]];
        if (!link || !plot.over.matches(":hover")) {
          return;
        }
        let series;
        if (comparingSeries) {
          series = focusedInstance === null ? closestMetricSeries(plot, readings.scaled) : focusedInstance - 1;
        }
        showMetricsBucket(element, link, series);
      }],
      setSelect: [(plot) => {
        // uPlot also sends selections to synced charts, with no mouse event.
        if (plot.cursor.event?.type !== "mouseup" || plot.select.width < 6) {
          return;
        }
        const first = readings.links[readings.bucketIndex(plot.posToVal(plot.select.left, "x"))];
        const last = readings.links[readings.bucketIndex(plot.posToVal(plot.select.left + plot.select.width, "x"))];
        if (!first || !last) {
          return;
        }
        selectedRange = true;
        const range = new URL(element.closest(".metrics-results").dataset.queryUrl, location.href);
        range.searchParams.delete("window");
        range.searchParams.set("start_time", first.dataset.start);
        range.searchParams.set("end_time", last.dataset.end);
        const protocol = element.closest(".metrics-panel").dataset.protocol;
        if (protocol) {
          range.searchParams.set("protocol", protocol);
        }
        location.assign(range);
      }],
    },
  }, readings.data, surface);
  surface.classList.add("plot-ready");
  surface.classList.toggle("plot-time-axis", useTime);

  const percentiles = card.querySelector(".metrics-percentiles");
  function applyPercentiles() {
    for (const [index, button] of percentiles.querySelectorAll("button").entries()) {
      const show = button.getAttribute("aria-pressed") === "true";
      if (chart.series[index + 1].show !== show) {
        chart.setSeries(index + 1, { show });
      }
    }
  }

  function togglePercentile({ target }) {
    const button = target.closest("button");
    if (!button) {
      return;
    }
    button.setAttribute("aria-pressed", button.getAttribute("aria-pressed") !== "true");
    if (!percentiles.querySelector('[aria-pressed="true"]')) {
      for (const percentile of percentiles.children) {
        percentile.setAttribute("aria-pressed", "true");
      }
    }
    chart.batch(applyPercentiles);
  }

  if (percentiles) {
    chart.batch(applyPercentiles);
    percentiles.addEventListener("click", togglePercentile);
  }

  chart.over.addEventListener("pointerdown", () => {
    selectedRange = false;
  });
  chart.over.addEventListener("click", () => {
    const link = readings.links[chart.cursor.idxs[0]];
    if (!selectedRange && link) {
      link.click();
    }
  });
  const resize = new ResizeObserver(() => {
    const { clientWidth: width, clientHeight: height } = surface;
    if (width > 0 && height > 0 && (width !== chart.width || height !== chart.height)) {
      chart.setSize({ width, height });
    }
  });
  resize.observe(surface);
  return {
    comparingSeries,
    update() {
      const next = metricsPlotData(element, language, scaleMaximum, displayFactor);
      if (next.useTime !== useTime || next.scaled.length !== seriesCount) {
        return false;
      }
      readings = next;
      chart.batch(() => {
        chart.setData(readings.data);
        // Refresh the labels and bucket alignment even when the normalized range stays the same.
        chart.redraw(false, true);
      });
      return true;
    },
    focus(index) {
      focusedInstance = index;
      chart.setSeries(index, { focus: true });
    },
    destroy() {
      percentiles?.removeEventListener("click", togglePercentile);
      resize.disconnect();
      chart.destroy();
      surface.classList.remove("plot-ready", "plot-time-axis");
    },
  };
}

function closestMetricSeries(plot, values) {
  const { idxs: [idx], top } = plot.cursor;
  let closest;
  let distance = Infinity;
  for (const [i, series] of values.entries()) {
    const value = series[idx];
    if (value == null) {
      continue;
    }
    const delta = Math.abs(plot.valToPos(value, "y") - top);
    if (delta < distance) {
      closest = i;
      distance = delta;
    }
  }
  return closest;
}

function showMetricsBucket(element, link, selectedSeries) {
  const card = element.closest(".metrics-chart");
  const output = element.querySelector(".metrics-bucket-popup");
  if (!link) {
    output.hidden = true;
    return;
  }

  const { noSamples, readingLabel, readingSuffix } = card.dataset;
  const panel = card.closest(".metrics-series-panel");
  const labels = panel?.querySelectorAll(".metrics-series-label");
  const template = card.closest(".metrics-results").querySelector("[data-metric-value]");
  const points = link.dataset.coverage === "metrics.no_samples" ? [] : Array.from(link.children);
  const values = points.flatMap((point, i) => {
    const value = point.dataset.display;
    if ((!panel && !value) || (selectedSeries !== undefined && selectedSeries !== i)) {
      return [];
    }
    const item = template.content.firstElementChild.cloneNode(true);
    const label = item.querySelector(".tooltip-label");
    label.textContent = panel ? labels[i].textContent.trim() : point.dataset.label ?? readingLabel;
    item.querySelector(".metrics-number").textContent = value || point.dataset.note || noSamples;
    item.querySelector(".metrics-reading-unit").textContent = value ? readingSuffix : "";
    if (panel) {
      item.style.setProperty("--instance-index", i);
    } else {
      item.style.setProperty("--reading-color", `var(--series-${i + 1})`);
    }
    return [item];
  });
  const inspected = (panel && points[selectedSeries]) || link;
  const partial = inspected.dataset.coverage === "metrics.partial";
  if (partial || !values.length) {
    const note = document.createElement("span");
    note.className = "tooltip-label";
    if (partial) {
      note.classList.add("metrics-partial");
    }
    note.textContent = partial ? inspected.dataset.note : link.dataset.note || noSamples;
    values.push(note);
  }
  output.querySelector(".metrics-values").replaceChildren(...values);
  output.querySelector("time").textContent = link.dataset.previewTime;
  output.hidden = false;
  const bucket = link.getBoundingClientRect();
  const plot = element.getBoundingClientRect();
  const before = bucket.left - plot.left;
  const after = plot.right - bucket.right;
  const left = before > after ? before - output.offsetWidth : bucket.right - plot.left;
  output.style.left = `${Math.max(0, Math.min(left, plot.width - output.offsetWidth))}px`;
}

function metricClockInterval(start, end, clock, zone, fullInterval) {
  const first = parseTimestamp(start);
  const last = parseTimestamp(end);
  if (first.toDateString() !== last.toDateString() || first.getTimezoneOffset() !== last.getTimezoneOffset()) {
    return fullInterval;
  }
  // The UTC bucket bounds carry the original fraction beyond JavaScript's millisecond precision.
  const startClock = clock.format(first) + start.slice(19, -1);
  const endClock = clock.format(last) + end.slice(19, -1);
  return `${startClock} – ${endClock} ${timeZoneAt(zone, last)}`;
}

export function setupMetricsCharts(workspace, uPlot) {
  const timeFormat = detailTimeFormatter(document.documentElement.lang);
  const shortTime = new Intl.DateTimeFormat(document.documentElement.lang, { ...calendarFields, ...clockFields });
  const clock = new Intl.DateTimeFormat(document.documentElement.lang, clockFields);
  const secondsClock = new Intl.DateTimeFormat(document.documentElement.lang, { ...clockFields, second: "2-digit" });
  const zone = browserTimeZone();
  const plots = new Map();
  const updateDeployments = setupDeployments(workspace);
  let results;

  function mountPlot(element) {
    if (plots.has(element)) {
      return;
    }
    const panel = element.closest(".metrics-series-panel");
    const colors = panel && Array.from(panel.querySelectorAll(".metrics-series-swatch"), (swatch) => {
      return getComputedStyle(swatch).backgroundColor;
    });
    plots.set(element, renderMetricsPlot(element, results.lang, colors?.length ? colors : undefined, uPlot));
  }

  function drawPlots(recreate = false) {
    if (typeof uPlot !== "function") {
      return;
    }
    const elements = new Set(results.querySelectorAll(".metrics-plot"));
    // Morphing keeps existing canvas nodes mounted while their bucket controls are updated.
    for (const [element, plot] of plots) {
      if (!recreate && elements.has(element) && plot.update()) {
        continue;
      }
      plot.destroy();
      plots.delete(element);
    }
    for (const element of elements) {
      mountPlot(element);
    }
  }

  function highlightInstance(entry) {
    const panel = entry?.closest(".metrics-series-panel");
    const index = entry ? Number(entry.dataset.instanceIndex) + 1 : null;
    for (const [element, plot] of plots) {
      if (plot.comparingSeries) {
        plot.focus(element.closest(".metrics-series-panel") === panel ? index : null);
      }
    }
  }

  function update(nextResults) {
    results = nextResults;
    for (const time of results.querySelectorAll(".metrics-axis time")) {
      const date = parseTimestamp(time.dateTime);
      time.setAttribute("aria-description", exactLocalTime(timeFormat, zone, time.dateTime));
      time.tabIndex = 0;
      time.textContent = shortTime.format(date);
    }
    const span = parseTimestamp(results.dataset.endTime) - parseTimestamp(results.dataset.startTime);
    const previewTime = span >= 86400000 ? shortTime : clock;
    // Charts share their axis. Gaps need a more precise preview than whole-minute readings.
    const intervals = new Map();
    for (const link of results.querySelectorAll(".metrics-bucket")) {
      const { start, end } = link.dataset;
      const readings = link.getAttribute("aria-label").split(" · ").slice(1);
      const wholeMinutes = start.endsWith(":00Z") && end.endsWith(":00Z");
      const precise = link.dataset.coverage === "metrics.no_samples" || !wholeMinutes;
      const key = `${start}/${end}/${precise}`;
      if (!intervals.has(key)) {
        const interval = `${exactLocalTime(timeFormat, zone, start)} – ${exactLocalTime(timeFormat, zone, end)}`;
        let preview;
        if (precise) {
          preview = span >= 86400000 ? interval : metricClockInterval(start, end, secondsClock, zone, interval);
        } else {
          const first = parseTimestamp(start);
          const last = parseTimestamp(end);
          preview = first.getTimezoneOffset() === last.getTimezoneOffset()
            ? `${previewTime.formatRange(first, last)} · ${zone.label}`
            : interval;
        }
        intervals.set(key, { interval, preview });
      }
      const { interval, preview } = intervals.get(key);
      link.dataset.previewTime = preview;
      link.setAttribute("aria-label", [interval, ...readings].join(" · "));
      link.removeAttribute("title");
    }
    drawPlots();
    updateDeployments(results);
  }

  function focusReading({ target }) {
    if (target.matches(".metrics-bucket")) {
      showMetricsBucket(target.closest(".metrics-plot"), target);
    }
    if (target.matches("[data-instance-index]")) {
      highlightInstance(target);
    }
  }

  function blurReading({ target, relatedTarget }) {
    const plot = target.closest(".metrics-plot");
    if (plot && !plot.querySelector(".metrics-buckets").contains(relatedTarget) &&
        !plot.querySelector(".u-over:hover, .metrics-buckets:hover")) {
      showMetricsBucket(plot);
    }
    if (target.matches("[data-instance-index]")) {
      highlightInstance(workspace.querySelector("[data-instance-index]:hover"));
    }
  }

  function pointAtReading({ target }) {
    const bucket = target.closest(".metrics-bucket");
    if (bucket) {
      showMetricsBucket(bucket.closest(".metrics-plot"), bucket);
    }
    const entry = target.closest("[data-instance-index]");
    if (entry) {
      highlightInstance(entry);
    }
  }

  function leaveReading({ target, relatedTarget }) {
    const area = target.closest(".u-over, .metrics-buckets");
    if (area && !area.contains(relatedTarget)) {
      const plot = area.closest(".metrics-plot");
      if (!plot.querySelector(".metrics-bucket-popup").hidden) {
        showMetricsBucket(plot, plot.querySelector(".metrics-bucket:focus"));
      }
    }
    if (!target.closest("[data-instance-index]")) {
      return;
    }
    const entry = relatedTarget?.closest?.("[data-instance-index]") ?? workspace.querySelector("[data-instance-index]:focus");
    highlightInstance(entry);
  }

  function navigateBuckets(event) {
    if (event.key === "Escape") {
      for (const output of results.querySelectorAll(".metrics-bucket-popup:not([hidden])")) {
        showMetricsBucket(output.closest(".metrics-plot"));
      }
      return;
    }
    const link = event.target.closest(".metrics-bucket");
    if (!link) {
      return;
    }
    const next = {
      ArrowLeft: link.previousElementSibling,
      ArrowRight: link.nextElementSibling,
      Home: link.parentElement.firstElementChild,
      End: link.parentElement.lastElementChild,
    }[event.key];
    if (!next) {
      return;
    }
    event.preventDefault();
    link.tabIndex = -1;
    next.tabIndex = 0;
    next.focus();
  }

  workspace.addEventListener("focusin", focusReading);
  workspace.addEventListener("focusout", blurReading);
  workspace.addEventListener("pointerover", pointAtReading);
  workspace.addEventListener("pointerout", leaveReading);
  document.addEventListener("keydown", navigateBuckets);
  matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => drawPlots(true));
  return { update };
}
