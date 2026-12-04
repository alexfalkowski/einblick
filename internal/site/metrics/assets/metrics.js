function renderMetricsPlot(element, language, instanceColors) {
  if (typeof window.uPlot !== "function") return;

  const surface = element.querySelector(".metrics-canvas");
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
  const numbers = new Intl.NumberFormat(language, { notation: "compact", maximumFractionDigits: 2 });
  const style = getComputedStyle(element);
  const muted = style.getPropertyValue("--muted").trim();
  const grid = style.getPropertyValue("--color-base-300").trim();
  const colors = instanceColors ?? [1, 2, 3].map((i) => style.getPropertyValue(`--series-${i}`).trim());
  const comparingInstances = Boolean(instanceColors) && values.length > 1;
  const primarySeries = values.length === 1 ? 0 : Number(style.getPropertyValue("--metrics-primary-series"));
  const dashedSeries = Number(style.getPropertyValue("--metrics-dashed-series"));
  let focusedInstance = null;
  let selectedRange = false;

  element.classList.add("plot-ready");
  const chart = new window.uPlot({
    width: surface.clientWidth,
    height: surface.clientHeight,
    focus: { alpha: 0.24 },
    legend: { show: false },
    cursor: { sync: { key: "metrics" }, drag: { x: true, y: false, setScale: false } },
    scales: {
      x: { time: useTime, range: () => useTime && end > start ? [start, end] : [-0.5, links.length - 0.5] },
      y: { range: (_, min, max) => [Math.min(0, min || 0), max > 0 ? max * 1.12 : 1] },
    },
    axes: [
      {
        size: 23, space: 50, font: "10px system-ui", stroke: muted,
        grid: { show: false }, ticks: { show: false },
        values: (_, ticks) => ticks.map((tick) => {
          const seconds = useTime ? tick : times[Math.round(tick)];
          return Number.isFinite(seconds) ? dates.format(seconds * 1000) : "";
        }),
      },
      {
        size: 39, space: 28, font: "10px system-ui", stroke: muted,
        grid: { stroke: grid, width: 1 }, ticks: { show: false },
        values: (_, ticks) => ticks.map((tick) => numbers.format(tick)),
      },
    ],
    series: [{}, ...values.map((series, i) => {
      const primary = !comparingInstances && i === primarySeries;
      const color = colors[i];
      const shade = `color-mix(in srgb, ${color} 8%, transparent)`;
      return {
        stroke: color,
        width: primary ? 2 : 1.25,
        dash: !primary && !comparingInstances && i === dashedSeries ? [4, 3] : undefined,
        fill: () => primary || focusedInstance === i + 1 ? shade : null,
        points: {
          show: true, size: 4, width: 0, fill: color,
          filter: series.flatMap((value, index) => {
            const isolated = value != null && series[index - 1] == null && series[index + 1] == null;
            return isolated ? [index] : [];
          }),
        },
      };
    })],
    hooks: {
      setCursor: [(plot) => {
        const link = links[plot.cursor.idx];
        if (!link || !element.matches(":hover")) return;
        let series;
        if (comparingInstances) {
          series = focusedInstance === null ? closestRuntimeSeries(plot, values) : focusedInstance - 1;
        }
        showMetricsBucket(element, link, series);
      }],
      setSelect: [(plot) => {
        // uPlot also sends selections to synced charts, with no mouse event.
        if (plot.cursor.event?.type !== "mouseup" || plot.select.width < 6) return;
        const first = links[plot.posToIdx(plot.select.left)];
        const last = links[plot.posToIdx(plot.select.left + plot.select.width)];
        if (!first || !last) return;
        selectedRange = true;
        const range = new URL(element.closest(".metrics-results").dataset.queryUrl, location.href);
        range.searchParams.delete("window");
        range.searchParams.set("start_time", first.dataset.start);
        range.searchParams.set("end_time", last.dataset.end);
        const protocol = element.closest(".metrics-panel").dataset.protocol;
        if (protocol) range.searchParams.set("protocol", protocol);
        location.assign(range);
      }],
    },
  }, [useTime ? times : links.map((_, i) => i), ...values], surface);

  chart.over.addEventListener("pointerdown", () => { selectedRange = false; });
  chart.over.addEventListener("click", () => {
    const link = links[chart.cursor.idx];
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
    runtime: comparingInstances,
    focus(index) {
      focusedInstance = index;
      chart.setSeries(index, { focus: true });
    },
    destroy() {
      resize.disconnect();
      chart.destroy();
    },
  };
}

function closestRuntimeSeries(plot, values) {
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
  const partial = card.querySelector(".metrics-partial");
  card.classList.toggle("is-inspecting", Boolean(link));
  if (!link) {
    partial.hidden = card.querySelector(".metrics-current").dataset.coverage !== "metrics.partial";
    return;
  }

  const { noSamples, readingSuffix } = card.dataset;
  const runtime = card.closest(".metrics-runtime");
  const labels = runtime
    ? runtime.querySelectorAll(".metrics-instance-label")
    : card.querySelectorAll(".metrics-current .metrics-value .metrics-value-label");
  const template = card.closest(".metrics-results").querySelector("[data-metric-value]");
  const values = Array.from(link.children).flatMap((point, i) => {
    const value = point.dataset.value;
    if ((!runtime && !value) || (selectedSeries !== undefined && selectedSeries !== i)) return [];
    const item = template.content.firstElementChild.cloneNode(true);
    const label = item.querySelector(".metrics-value-label");
    label.textContent = labels[i].textContent.trim();
    label.hidden = !label.textContent;
    item.querySelector(".metrics-number").textContent = value || point.dataset.note || noSamples;
    item.querySelector(".metrics-reading-unit").textContent = value ? readingSuffix : "";
    if (runtime) item.style.setProperty("--instance-index", i);
    else item.style.setProperty("--reading-color", `var(--series-${i + 1})`);
    return [item];
  });
  const output = card.querySelector(".metrics-hover");
  const coverage = runtime && selectedSeries !== undefined ? link.children[selectedSeries].dataset.coverage : link.dataset.coverage;
  partial.hidden = coverage !== "metrics.partial";
  const content = values.length ? values : [link.dataset.note || noSamples];
  output.querySelector(".metrics-values").replaceChildren(...content);
  output.querySelector("time").textContent = link.dataset.previewTime;
  if (runtime) {
    const bucket = link.getBoundingClientRect();
    const plot = element.getBoundingClientRect();
    const left = bucket.left - plot.left + bucket.width / 2;
    output.style.left = `${Math.max(0, Math.min(left, plot.width - output.offsetWidth))}px`;
  }
}

function setupMetrics(form) {
  setupLogTooltips();
  const progress = document.querySelector("#query-progress");
  const feedback = document.querySelector("#metrics-feedback");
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
  let plots = [];
  let active;
  let failed;

  function drawPlots(results) {
    for (const plot of plots) plot.destroy();
    const instanceColors = Array.from(results.querySelectorAll(".metrics-runtime-swatch"), (swatch) => {
      return getComputedStyle(swatch).backgroundColor;
    });
    plots = Array.from(results.querySelectorAll(".metrics-plot"), (element) => {
      const colors = element.closest(".metrics-runtime") ? instanceColors : undefined;
      return renderMetricsPlot(element, document.documentElement.lang, colors);
    }).filter(Boolean);
  }

  function highlightInstance(entry) {
    const index = entry ? Number(entry.dataset.instanceIndex) + 1 : null;
    for (const plot of plots) {
      if (plot.runtime) plot.focus(index);
    }
  }

  function showResults(preservePicker = false) {
    timeFilters.apply(results.dataset, { preservePicker });
    updateQueryNavigation(results);
    for (const time of results.querySelectorAll("time[datetime]")) {
      const date = logDate(time.dateTime);
      time.title = exactLocalTime(timeFormat, zone, time.dateTime);
      time.textContent = shortTime.format(date);
    }
    const span = logDate(results.dataset.endTime) - logDate(results.dataset.startTime);
    let previewTime = clock;
    if (span >= 86400000) previewTime = shortTime;
    else if (span < 60000) previewTime = secondsClock;
    for (const link of results.querySelectorAll(".metrics-bucket")) {
      const { start, end } = link.dataset;
      link.dataset.previewTime = previewTime.format(logDate(end));
      if (!link.title) continue;
      const values = link.title.slice(link.title.indexOf(" UTC") + 4);
      link.setAttribute("aria-label", `${exactLocalTime(timeFormat, zone, start)} – ${exactLocalTime(timeFormat, zone, end)}${values}`);
      link.removeAttribute("title");
    }
    drawPlots(results);
  }

  function refreshPaused() {
    return results.contains(document.activeElement) || timeFilters.isEditingCustom();
  }

  function showFailure(ctx, message) {
    failed = ctx;
    feedback.querySelector("p").textContent = message;
    feedback.hidden = false;
  }

  function isMetricsRequest({ sourceElement }) {
    return sourceElement === form || sourceElement === refresh || sourceElement === retry;
  }

  workspace.addEventListener("focusin", ({ target }) => {
    if (target.matches(".metrics-bucket")) showMetricsBucket(target.closest(".metrics-plot"), target);
    if (target.matches("[data-instance-index]")) highlightInstance(target);
  });
  workspace.addEventListener("focusout", ({ target, relatedTarget }) => {
    const card = target.closest(".metrics-chart");
    if (card && !card.contains(relatedTarget) && !card.matches(":hover")) {
      const plot = card.querySelector(".metrics-plot");
      if (plot) showMetricsBucket(plot);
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
    const card = target.closest(".metrics-chart");
    if (card && !card.contains(relatedTarget)) {
      const plot = card.querySelector(".metrics-plot");
      if (plot && !card.querySelector(".metrics-partial:focus")) showMetricsBucket(plot, plot.querySelector(".metrics-bucket:focus"));
    }
    if (!target.closest("[data-instance-index]")) return;
    const entry = relatedTarget?.closest?.("[data-instance-index]") ?? workspace.querySelector("[data-instance-index]:focus");
    highlightInstance(entry);
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      for (const plot of results.querySelectorAll(".metrics-runtime .is-inspecting .metrics-plot")) {
        showMetricsBucket(plot);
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

  matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => drawPlots(results));
  showResults();
  const applied = results.dataset.queryUrl;
  if (applied !== location.pathname + location.search) {
    history.replaceState(history.state, "", applied + location.hash);
  }

  const htmx = window.htmx;
  if (!htmx) return;

  refresh.closest(".refresh-control").hidden = false;
  bindQueryRefresh(refresh, () => {
    if (!active && !failed && !refreshPaused()) {
      htmx.ajax("PUT", results.dataset.queryUrl, { source: refresh, swap: "outerHTML settle:0" });
    }
  }, () => {
    if (active?.metricsAutomatic) active.request.abort("superseded");
  });
  retry.addEventListener("click", () => {
    const { method, action, body } = failed.request;
    htmx.ajax(method, action, { source: retry, target: results, swap: "outerHTML settle:0", values: Object.fromEntries(body ?? []) });
  });

  document.addEventListener("htmx:before:request", ({ detail: { ctx } }) => {
    if (!isMetricsRequest(ctx)) return;
    active = ctx;
    ctx.target = results;
    ctx.metricsAutomatic = ctx.sourceElement === refresh;
    ctx.metricsPickerVersion = ctx.sourceElement === retry ? failed.metricsPickerVersion : timeFilters.version();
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
    showFailure(ctx, message || feedback.dataset[reason ?? "request"]);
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
    if (active?.metricsAutomatic || event.detail.history.path === location.pathname + location.search) {
      event.preventDefault();
    }
  });
  document.addEventListener("htmx:before:swap", ({ detail: { ctx } }) => {
    if (ctx === active && ctx.metricsAutomatic) {
      ctx.metricsScroll = { page: window.scrollY, table: results.querySelector(".table-card")?.scrollLeft };
    }
  });
  document.addEventListener("htmx:after:swap", ({ detail: { ctx } }) => {
    if (ctx !== active) return;
    results = document.querySelector("#results");
    failed = undefined;
    feedback.hidden = true;
    const preservePicker = timeFilters.isCustomOpen() && ctx.metricsPickerVersion !== timeFilters.version();
    showResults(preservePicker);
    if (ctx.metricsScroll) {
      const table = results.querySelector(".table-card");
      if (table && ctx.metricsScroll.table !== undefined) table.scrollLeft = ctx.metricsScroll.table;
      window.scrollTo({ top: ctx.metricsScroll.page, behavior: "instant" });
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
}

const metricsForm = document.querySelector("#metrics-filters");
if (metricsForm) setupMetrics(metricsForm);
