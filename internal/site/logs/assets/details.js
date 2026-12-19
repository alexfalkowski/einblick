import { setupResultDrawer } from "../../assets/drawer/drawer.js";
import { localizeResultTimes } from "../../assets/time.js";
import { setupResultTooltips } from "../../assets/tooltip/tooltip.js";

export function setupLogDetails(results) {
  localizeResultTimes(results);
  setupResultTooltips(results);
  return setupResultDrawer(results, ".log-row", ".log-disclosure");
}
