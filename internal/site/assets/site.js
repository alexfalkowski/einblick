import { setupEvents } from "../events/assets/events.js";
import { setupLogs } from "../logs/assets/logs.js";
import { setupMetrics } from "../metrics/assets/metrics.js";
import { setupTraces } from "../traces/assets/traces.js";
import { setupTooltips } from "./tooltip/tooltip.js";

const htmx = window.htmx;
const uPlot = window.uPlot;

setupTooltips();
setupLogs(htmx);
setupEvents(htmx);
setupTraces(htmx);
setupMetrics(htmx, uPlot);
