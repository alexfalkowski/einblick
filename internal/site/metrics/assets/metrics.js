function metricsPlotData(element, language) {
  const links = Array.from(element.querySelectorAll(".metrics-bucket"));
  const times = links.map((link) => {
    const start = logDate(link.dataset.start).getTime();
    const end = logDate(link.dataset.end).getTime();
    return (start + (end - start) / 2) / 1000;
  });
  const values = Array.from(links[0].children, (_, i) => links.map((link) => {
    const value = link.children[i].dataset.value;
    return value === "" ? null : Number(value);
  }));
  const start = logDate(links[0].dataset.start).getTime() / 1000;
  const end = logDate(links.at(-1).dataset.end).getTime() / 1000;
  const useTime = end > start && times.every((value, i) => i === 0 || value > times[i - 1]);
  const largeRange = end - start >= 24 * 60 * 60;
  const dates = new Intl.DateTimeFormat(language, largeRange ? calendarFields : {
    ...clockFields, ...(end - start < 60 && { second: "2-digit" }),
  });
  return { links, times, values, start, end, useTime, dates, data: [useTime ? times : links.map((_, i) => i), ...values] };
}

function renderMetricsPlot(element, language, instanceColors) {
  const surface = element.querySelector(".metrics-canvas");
  let readings = metricsPlotData(element, language);
  const { useTime } = readings;
  const seriesCount = readings.values.length;
  const numbers = new Intl.NumberFormat(language, { notation: "compact", maximumFractionDigits: 2 });
  const style = getComputedStyle(element);
  const muted = style.getPropertyValue("--muted").trim();
  const grid = style.getPropertyValue("--color-base-300").trim();
  const axisHeight = Number.parseFloat(style.getPropertyValue("--metrics-axis-height"));
  const colors = instanceColors ?? [1, 2, 3].map((i) => style.getPropertyValue(`--series-${i}`).trim());
  const comparingSeries = Boolean(instanceColors) && seriesCount > 1;
  const card = element.closest(".metrics-chart");
  const primarySeries = Number(card.dataset.primary ?? 0);
  const dashedSeries = Number(style.getPropertyValue("--metrics-dashed-series"));
  const scaleMaximum = Number(card.dataset.yMax);
  const ceiling = card.hasAttribute("data-percentage") ? 100 : Infinity;
  let focusedInstance = null;
  let selectedRange = false;

  const chart = new window.uPlot({
    width: surface.clientWidth,
    height: surface.clientHeight,
    focus: { alpha: 0.24 },
    legend: { show: false },
    cursor: { sync: { key: "metrics" }, drag: { x: true, y: false, setScale: false } },
    scales: {
      x: {
        time: useTime,
        range: () => useTime ? [readings.start, readings.end] : [-0.5, readings.links.length - 0.5],
      },
      y: { range: (_, min, max) => [Math.min(0, min || 0), scaleMaximum || Math.min(ceiling, max > 0 ? max * 1.12 : 1)] },
    },
    axes: [
      {
        size: axisHeight, space: 50, font: "10px system-ui", stroke: muted,
        grid: { show: false }, ticks: { show: false },
        values: (_, ticks) => ticks.map((tick) => {
          const seconds = useTime ? tick : readings.times[Math.round(tick)];
          return Number.isFinite(seconds) ? readings.dates.format(seconds * 1000) : "";
        }),
      },
      {
        size: 39, space: 28, font: "10px system-ui", stroke: muted,
        grid: { stroke: grid, width: 1 }, ticks: { show: false },
        values: (_, ticks) => ticks.map((tick) => numbers.format(tick)),
      },
    ],
    series: [{}, ...readings.values.map((_, i) => {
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
            const series = readings.values[i];
            return series.flatMap((value, index) => {
              const isolated = value != null && series[index - 1] == null && series[index + 1] == null;
              return isolated ? [index] : [];
            });
          },
        },
      };
    })],
    hooks: {
      setCursor: [(plot) => {
        const link = readings.links[plot.cursor.idx];
        if (!link || !plot.over.matches(":hover")) return;
        let series;
        if (comparingSeries) {
          series = focusedInstance === null ? closestMetricSeries(plot, readings.values) : focusedInstance - 1;
        }
        showMetricsBucket(element, link, series);
      }],
      setSelect: [(plot) => {
        // uPlot also sends selections to synced charts, with no mouse event.
        if (plot.cursor.event?.type !== "mouseup" || plot.select.width < 6) return;
        const first = readings.links[plot.posToIdx(plot.select.left)];
        const last = readings.links[plot.posToIdx(plot.select.left + plot.select.width)];
        if (!first || !last) return;
        selectedRange = true;
        const range = new URL(element.closest(".metrics-results").dataset.queryUrl, location.href);
        range.searchParams.delete("window");
        if (!window.htmx) range.searchParams.set("charts", "full");
        range.searchParams.set("start_time", first.dataset.start);
        range.searchParams.set("end_time", last.dataset.end);
        const protocol = element.closest(".metrics-panel").dataset.protocol;
        if (protocol) range.searchParams.set("protocol", protocol);
        location.assign(range);
      }],
    },
  }, readings.data, surface);
  surface.classList.add("plot-ready");

  chart.over.addEventListener("pointerdown", () => { selectedRange = false; });
  chart.over.addEventListener("click", () => {
    const link = readings.links[chart.cursor.idx];
    if (!selectedRange && link) link.click();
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
      const next = metricsPlotData(element, language);
      if (next.useTime !== useTime || next.values.length !== seriesCount) return false;
      readings = next;
      chart.batch(() => chart.setData(readings.data));
      return true;
    },
    focus(index) {
      focusedInstance = index;
      chart.setSeries(index, { focus: true });
    },
    destroy() {
      resize.disconnect();
      chart.destroy();
      surface.classList.remove("plot-ready");
    },
  };
}

function closestMetricSeries(plot, values) {
  const { idx, top } = plot.cursor;
  let closest;
  let distance = Infinity;
  for (const [i, series] of values.entries()) {
    const value = series[idx];
    if (value == null) continue;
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
  const output = element.querySelector(".metrics-hover");
  if (!link) {
    output.hidden = true;
    return;
  }

  const { noSamples, readingSuffix } = card.dataset;
  const panel = card.closest(".metrics-series-panel");
  const labels = panel?.querySelectorAll(".metrics-series-label");
  const template = card.closest(".metrics-results").querySelector("[data-metric-value]");
  const points = link.dataset.coverage === "metrics.no_samples" ? [] : Array.from(link.children);
  const values = points.flatMap((point, i) => {
    const value = point.dataset.value;
    if ((!panel && !value) || (selectedSeries !== undefined && selectedSeries !== i)) return [];
    const item = template.content.firstElementChild.cloneNode(true);
    const label = item.querySelector(".metrics-value-label");
    label.textContent = panel ? labels[i].textContent.trim() : point.dataset.label ?? "";
    label.hidden = !label.textContent;
    item.querySelector(".metrics-number").textContent = value || point.dataset.note || noSamples;
    item.querySelector(".metrics-reading-unit").textContent = value ? readingSuffix : "";
    if (panel) item.style.setProperty("--instance-index", i);
    else item.style.setProperty("--reading-color", `var(--series-${i + 1})`);
    return [item];
  });
  const inspected = (panel && points[selectedSeries]) || link;
  if (inspected.dataset.coverage === "metrics.partial") {
    const badge = document.createElement("span");
    badge.className = "metrics-value-label metrics-partial";
    badge.textContent = inspected.dataset.note;
    values.push(badge);
  } else if (!values.length) {
    values.push(link.dataset.note || noSamples);
  }
  output.querySelector(".metrics-values").replaceChildren(...values);
  output.querySelector("time").textContent = link.dataset.previewTime;
  output.hidden = false;
  const bucket = link.getBoundingClientRect();
  const plot = element.getBoundingClientRect();
  const left = bucket.left - plot.left + bucket.width / 2;
  output.style.left = `${Math.max(0, Math.min(left, plot.width - output.offsetWidth))}px`;
}

function metricGapInterval(start, end, clock, zone, fullInterval) {
  const first = logDate(start);
  const last = logDate(end);
  if (first.toDateString() !== last.toDateString() || first.getTimezoneOffset() !== last.getTimezoneOffset()) {
    return fullInterval;
  }
  // The UTC bucket bounds carry the original fraction beyond JavaScript's millisecond precision.
  const startClock = clock.format(first) + start.slice(19, -1);
  const endClock = clock.format(last) + end.slice(19, -1);
  return `${startClock} – ${endClock} ${timeZoneAt(zone, last)}`;
}

function setupMetrics(form) {
  setupLogTooltips();
  const progress = document.querySelector("#query-progress");
  const feedback = document.querySelector("#metrics-feedback");
  const failureMessage = feedback.querySelector("p");
  const retry = feedback.querySelector("button");
  const refresh = document.querySelector("#refresh-interval");
  const timeFilters = setupTimeFilters(form);
  const timeFormat = detailTimeFormatter(document.documentElement.lang);
  const shortTime = new Intl.DateTimeFormat(document.documentElement.lang, { ...calendarFields, ...clockFields });
  const clock = new Intl.DateTimeFormat(document.documentElement.lang, clockFields);
  const secondsClock = new Intl.DateTimeFormat(document.documentElement.lang, { ...clockFields, second: "2-digit" });
  const zone = browserTimeZone();
  const workspace = form.closest(".workspace");
  let results = document.querySelector("#results");
  const loadCharts = results.querySelector("[data-load-charts]");
  const instancePicker = setupInstancePicker(form, () => results, timeFilters);
  const plots = new Map();
  let active;
  let failed;
  let refreshAfter = 0;

  function mountPlot(element) {
    if (plots.has(element) || element.closest("details.metrics-details:not([open])")) return;
    const panel = element.closest(".metrics-series-panel");
    const colors = panel && Array.from(panel.querySelectorAll(".metrics-series-swatch"), (swatch) => {
      return getComputedStyle(swatch).backgroundColor;
    });
    plots.set(element, renderMetricsPlot(element, results.lang, colors?.length ? colors : undefined));
  }

  function drawPlots(recreate = false) {
    if (typeof window.uPlot !== "function") return;
    const elements = new Set(results.querySelectorAll(".metrics-plot"));
    // Morphing keeps existing canvas nodes mounted while their bucket controls are updated.
    for (const [element, plot] of plots) {
      if (!recreate && elements.has(element) && !element.closest("details.metrics-details:not([open])") && plot.update()) continue;
      plot.destroy();
      plots.delete(element);
    }
    for (const element of elements) mountPlot(element);
  }

  function highlightInstance(entry) {
    const panel = entry?.closest(".metrics-series-panel");
    const index = entry ? Number(entry.dataset.instanceIndex) + 1 : null;
    for (const [element, plot] of plots) {
      if (plot.comparingSeries) plot.focus(element.closest(".metrics-series-panel") === panel ? index : null);
    }
  }

  function showResults(preservePicker = false) {
    timeFilters.apply(results.dataset, { preservePicker });
    updateQueryNavigation(results);
    updatePartialRange(results);
    for (const time of results.querySelectorAll("time[datetime]")) {
      const date = logDate(time.dateTime);
      time.setAttribute("aria-description", exactLocalTime(timeFormat, zone, time.dateTime));
      time.tabIndex = 0;
      time.textContent = shortTime.format(date);
    }
    const span = logDate(results.dataset.endTime) - logDate(results.dataset.startTime);
    let previewTime = clock;
    if (span >= 86400000) previewTime = shortTime;
    else if (span < 60000) previewTime = secondsClock;
    for (const link of results.querySelectorAll(".metrics-bucket")) {
      const { start, end } = link.dataset;
      // An open tab can receive a title-only bucket after a server rollback.
      const label = link.getAttribute("aria-label") ?? link.title;
      const readings = label.split(" · ").slice(1);
      const interval = `${exactLocalTime(timeFormat, zone, start)} – ${exactLocalTime(timeFormat, zone, end)}`;
      if (link.dataset.coverage === "metrics.no_samples") {
        link.dataset.previewTime = span >= 86400000 ? interval : metricGapInterval(start, end, secondsClock, zone, interval);
      } else {
        link.dataset.previewTime = previewTime.format(logDate(end));
      }
      link.setAttribute("aria-label", [interval, ...readings].join(" · "));
      link.removeAttribute("title");
    }
    drawPlots();
  }

  function refreshPaused() {
    return results.contains(document.activeElement) || timeFilters.isEditingCustom() ||
      instancePicker.isOpen();
  }

  function showFailure(ctx, message, retryAt = Infinity) {
    failed = ctx;
    refreshAfter = retryAt;
    if (failureMessage.textContent !== message) failureMessage.textContent = message;
    feedback.hidden = false;
  }

  function isMetricsRequest({ sourceElement }) {
    return sourceElement === form || sourceElement === loadCharts || sourceElement.matches("[data-instance-options]") ||
      sourceElement === refresh || sourceElement === retry;
  }

  workspace.addEventListener("toggle", ({ target }) => {
    if (typeof window.uPlot !== "function" || !target.matches("details.metrics-details")) return;
    for (const element of target.querySelectorAll(".metrics-plot")) {
      if (target.open) {
        mountPlot(element);
      } else {
        plots.get(element)?.destroy();
        plots.delete(element);
      }
    }
  }, true);
  workspace.addEventListener("focusin", ({ target }) => {
    if (target.matches(".metrics-bucket")) showMetricsBucket(target.closest(".metrics-plot"), target);
    if (target.matches("[data-instance-index]")) highlightInstance(target);
  });
  workspace.addEventListener("focusout", ({ target, relatedTarget }) => {
    const plot = target.closest(".metrics-plot");
    if (plot && !plot.querySelector(".metrics-buckets").contains(relatedTarget) &&
        !plot.querySelector(".u-over:hover, .metrics-buckets:hover")) {
      showMetricsBucket(plot);
    }
    if (target.matches("[data-instance-index]")) highlightInstance(workspace.querySelector("[data-instance-index]:hover"));
  });
  workspace.addEventListener("pointerover", ({ target }) => {
    const bucket = target.closest(".metrics-bucket");
    if (bucket) showMetricsBucket(bucket.closest(".metrics-plot"), bucket);
    const entry = target.closest("[data-instance-index]");
    if (entry) highlightInstance(entry);
  });
  workspace.addEventListener("pointerout", ({ target, relatedTarget }) => {
    const area = target.closest(".u-over, .metrics-buckets");
    if (area && !area.contains(relatedTarget)) {
      const plot = area.closest(".metrics-plot");
      if (!plot.querySelector(".metrics-hover").hidden) {
        showMetricsBucket(plot, plot.querySelector(".metrics-bucket:focus"));
      }
    }
    if (!target.closest("[data-instance-index]")) return;
    const entry = relatedTarget?.closest?.("[data-instance-index]") ?? workspace.querySelector("[data-instance-index]:focus");
    highlightInstance(entry);
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      for (const output of results.querySelectorAll(".metrics-hover:not([hidden])")) {
        showMetricsBucket(output.closest(".metrics-plot"));
      }
      return;
    }
    const link = event.target.closest(".metrics-bucket");
    if (!link) return;
    const next = {
      ArrowLeft: link.previousElementSibling,
      ArrowRight: link.nextElementSibling,
      Home: link.parentElement.firstElementChild,
      End: link.parentElement.lastElementChild,
    }[event.key];
    if (!next) return;
    event.preventDefault();
    link.tabIndex = -1;
    next.tabIndex = 0;
    next.focus();
  });

  matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => drawPlots(true));
  showResults();

  const htmx = window.htmx;
  if (!htmx) return;

  const swap = form.getAttribute("hx-swap");
  refresh.closest(".refresh-control").hidden = false;
  bindQueryRefresh(refresh, () => {
    if (!active && performance.now() >= refreshAfter && !refreshPaused()) {
      htmx.ajax("PUT", results.dataset.queryUrl, { source: refresh, swap });
    }
  }, () => {
    if (active?.metricsAutomatic) active.request.abort("superseded");
  });
  retry.addEventListener("click", () => {
    const { method, action, body } = failed.request;
    htmx.ajax(method, action, { source: retry, target: results, swap, values: Object.fromEntries(body ?? []) });
  });

  document.addEventListener("htmx:before:request", ({ detail: { ctx } }) => {
    if (!isMetricsRequest(ctx)) return;
    active = ctx;
    ctx.target = results;
    ctx.metricsAutomatic = ctx.sourceElement === refresh;
    const retried = ctx.sourceElement === retry ? failed : undefined;
    ctx.metricsInstanceSelection = retried?.metricsInstanceSelection ?? ctx.sourceElement.matches("[data-instance-options]");
    ctx.metricsPickerVersion = retried?.metricsPickerVersion ?? timeFilters.version();
    if (!ctx.metricsAutomatic) {
      feedback.hidden = true;
      progress.textContent = progress.dataset.message;
    }
  });
  document.addEventListener("htmx:after:request", (event) => {
    const { ctx } = event.detail;
    if (!isMetricsRequest(ctx)) return;
    if (ctx !== active || ctx.request.signal.aborted || (ctx.metricsAutomatic && refreshPaused())) {
      event.preventDefault();
      return;
    }
    const { response, text } = ctx;
    const isFragment = response.headers.get("Einblick-View") === "metrics-results" &&
      response.headers.get("Content-Type")?.startsWith("text/html");
    if (isFragment && response.status < 400 && text.trim()) return;
    event.preventDefault();
    const reason = { 499: "cancelled", 504: "timeout" }[response.status];
    const message = isFragment && !reason
      ? new DOMParser().parseFromString(text, "text/html").querySelector("p[role=alert]")?.textContent
      : undefined;
    const retryAt = ctx.metricsAutomatic || ctx.sourceElement === loadCharts ? queryRefreshRetryAt(response) : Infinity;
    showFailure(ctx, message || feedback.dataset[reason ?? "request"], retryAt);
  });
  document.addEventListener("htmx:error", ({ detail: { ctx } }) => {
    if (ctx !== active) return;
    const { aborted, reason } = ctx.request.signal;
    if (reason === "timeout") {
      showFailure(ctx, feedback.dataset.timeout);
    } else if (!aborted) {
      showFailure(ctx, feedback.dataset.request);
    }
  });
  document.addEventListener("htmx:before:history:update", (event) => {
    if (active?.sourceElement === loadCharts || active?.metricsAutomatic || event.detail.history.path === location.pathname + location.search) {
      event.preventDefault();
    }
  });
  document.addEventListener("htmx:before:swap", ({ detail: { ctx } }) => {
    if (ctx !== active) return;
    ctx.metricsDetails = new Map(Array.from(results.querySelectorAll(".metrics-details"), (detail) => [detail.id, detail.open]));
    if (ctx.metricsAutomatic) ctx.metricsScroll = window.scrollY;
  });
  document.addEventListener("htmx:after:swap", ({ detail: { ctx } }) => {
    if (ctx !== active) return;
    instancePicker.close();
    results = document.querySelector("#results");
    for (const detail of results.querySelectorAll(".metrics-details")) {
      if (ctx.metricsDetails?.has(detail.id)) detail.open = ctx.metricsDetails.get(detail.id);
    }
    failed = undefined;
    refreshAfter = 0;
    if (document.activeElement === retry) {
      form.querySelector("button[data-search-submit]").focus({ preventScroll: true });
    }
    feedback.hidden = true;
    const pickerChanged = ctx.metricsPickerVersion !== timeFilters.version();
    const preservePicker = timeFilters.isCustomOpen() && (pickerChanged || ctx.metricsInstanceSelection);
    showResults(preservePicker);
    if (ctx.metricsScroll !== undefined) {
      window.scrollTo({ top: ctx.metricsScroll, behavior: "instant" });
    } else if (ctx.sourceElement === retry && document.activeElement === document.body) {
      form.querySelector("button[data-search-submit]").focus({ preventScroll: true });
    }
  });
  document.addEventListener("htmx:finally:request", ({ detail: { ctx } }) => {
    if (ctx === active) {
      active = undefined;
      progress.textContent = "";
    }
  });
  if (loadCharts) {
    loadCharts.hidden = true;
    htmx.ajax("PUT", loadCharts.href, { source: loadCharts, target: results, swap });
  }
}

const metricsForm = document.querySelector("#metrics-filters");
if (metricsForm) setupMetrics(metricsForm);
