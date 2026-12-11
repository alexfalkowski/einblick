import { setupLogSearch } from "../../logs/assets/scripts/search.js";
import { setupLogTooltips } from "../../logs/assets/scripts/tooltip.js";
import { setupMetrics } from "../../metrics/assets/metrics.js";
import { setupTraceSearch } from "../../traces/assets/scripts/search.js";

for (const [selector, setup] of [
  ["#log-filters", setupLogSearch],
  ["#metrics-filters", setupMetrics],
  ["#trace-filters", setupTraceSearch],
]) {
  const form = document.querySelector(selector);
  if (form) {
    setupLogTooltips();
    setup(form);
  }
}
