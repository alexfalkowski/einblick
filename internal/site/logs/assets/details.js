import { setupResultDrawer } from "../../assets/drawer/drawer.js";
import { localizeResultTimes } from "../../assets/time.js";

export function setupLogDetails(results) {
  localizeResultTimes(results);
  return setupResultDrawer(results, ".log-row", ".log-disclosure");
}
