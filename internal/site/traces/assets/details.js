import { showDetailsDrawer } from "../../assets/drawer/drawer.js";
import { queryFailureReason } from "../../assets/query/query.js";
import {
  browserTimeZone,
  detailTimeFormatter,
  exactLocalTime,
  localizeResultTimes,
} from "../../assets/time.js";
import { setupSpanSelection } from "./timeline.js";

export function showTraceTimes(container) {
  localizeResultTimes(container);
  const formatter = detailTimeFormatter(document.documentElement.lang);
  const zone = browserTimeZone();
  for (const time of container.querySelectorAll("[data-trace-time]")) {
    time.textContent = exactLocalTime(formatter, zone, time.dateTime);
  }
}

async function fetchTraceInspector(url, signal, messages) {
  const response = await fetch(url, { method: "PUT", signal, headers: { Accept: "text/html" } });
  const fragment = new DOMParser().parseFromString(await response.text(), "text/html");
  const inspector = response.ok && response.headers.get("Einblick-View") === "traces-results"
    ? fragment.querySelector(".trace-inspector")
    : null;
  if (inspector) {
    return { inspector };
  }
  const reason = queryFailureReason(response);
  if (reason === "timeout") return { timedOut: true };
  const message = fragment.querySelector("#results .query-alert p")?.textContent;
  return { error: messages[reason] || message || messages.request };
}

export function setupTraceDrawer(htmx) {
  const drawer = document.querySelector(".trace-drawer");
  if (!drawer?.showModal) {
    return;
  }

  const workspace = drawer.closest(".workspace");
  const content = drawer.querySelector(".trace-drawer-results");
  const loading = drawer.querySelector(".trace-drawer-loading");
  const failure = drawer.querySelector(".trace-drawer-error");
  const timeout = failure.querySelector(".trace-drawer-timeout");
  const alert = failure.querySelector(".query-alert");
  let opener;
  let pending;
  let lookupURL;
  let originURL;
  const messages = drawer.dataset;
  const initial = workspace.querySelector("[data-initial-trace]");
  let openedFromLink = Boolean(initial);

  function showInspector(inspector) {
    const restoreFocus = content.contains(document.activeElement) || failure.contains(document.activeElement);
    content.replaceChildren(inspector);
    showTraceTimes(content);
    setupSpanSelection(content);
    drawer.querySelector(".details-drawer-content").scrollTop = 0;
    if (restoreFocus) {
      inspector.focus({ preventScroll: true });
    }
  }

  function open(url, source) {
    opener = source;
    opener.closest(".trace-row")?.setAttribute("data-open", "");
    showDetailsDrawer(drawer, workspace);
    lookup(url);
  }

  async function lookup(url) {
    pending?.abort();
    const request = new AbortController();
    pending = request;
    lookupURL = url;
    loading.hidden = false;
    failure.hidden = true;
    try {
      const page = await fetchTraceInspector(url, request.signal, messages);
      if (pending !== request) {
        return;
      }

      if (page.timedOut || page.error) {
        showError(page);
        return;
      }

      if (!drawer.open) {
        return;
      }
      showInspector(page.inspector);
      if (!history.state?.traceOrigin) {
        originURL = location.href;
        history.pushState({ traceOrigin: originURL }, "", page.inspector.dataset.traceUrl);
      }
    } catch {
      if (pending === request && !request.signal.aborted) {
        showError({ error: messages.request });
      }
    } finally {
      if (pending === request) {
        pending = undefined;
        loading.hidden = true;
      }
    }
  }

  function showError({ error, timedOut = false }) {
    timeout.hidden = !timedOut;
    alert.hidden = timedOut;
    alert.querySelector("p").textContent = error ?? "";
    failure.hidden = false;
  }

  failure.querySelector("button").addEventListener("click", () => lookup(lookupURL));
  drawer.querySelector(".close-details-drawer").addEventListener("click", () => drawer.close());
  drawer.addEventListener("close", () => {
    pending?.abort();
    pending = undefined;
    opener?.closest(".trace-row")?.removeAttribute("data-open");
    opener?.focus({ preventScroll: true });
    content.replaceChildren();
    if (history.state?.traceOrigin) {
      history.back();
    } else if (openedFromLink) {
      const results = workspace.querySelector("#results");
      history.replaceState(history.state, "", results.dataset.queryUrl);
      openedFromLink = false;
    }
  });

  window.addEventListener("popstate", () => {
    if (history.state?.traceOrigin) {
      if (!openedFromLink && opener?.isConnected) {
        originURL = history.state.traceOrigin;
        open(location.href, opener);
      } else {
        location.reload();
      }
    } else if (location.href === originURL) {
      // The original search is still on screen, including its scroll and focus.
      const restoredURL = originURL;
      originURL = undefined;
      drawer.close();
      if (htmx && history.state?.htmx) {
        document.addEventListener("htmx:before:history:restore", (event) => {
          if (location.href === restoredURL) {
            event.preventDefault();
          }
        }, { once: true });
      }
    } else if (openedFromLink) {
      // Reloading the drawer may have replaced the originating Logs document.
      location.reload();
    }
  });

  workspace.classList.add("trace-drawer-enabled");
  workspace.addEventListener("click", (event) => {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
      return;
    }
    if (event.target === drawer) {
      drawer.close();
      return;
    }
    if (document.getSelection()?.isCollapsed === false) {
      return;
    }

    const row = event.target.closest(".trace-row");
    const link = event.target.closest(".open-trace") ?? row?.querySelector(".open-trace");
    if (!link) {
      return;
    }
    event.preventDefault();
    open(link.href, link);
  });

  const form = workspace.querySelector("#trace-filters");
  form?.addEventListener("submit", (event) => {
    const input = form.elements.trace_id;
    const traceID = input.value.trim();
    if (!traceID) {
      return;
    }
    event.preventDefault();
    event.stopImmediatePropagation();
    const results = workspace.querySelector("#results");
    const url = new URL(results.dataset.lookupUrl, location.href);
    url.searchParams.set("trace_id", traceID);
    open(url, input);
  }, { capture: true });

  if (initial) {
    opener = workspace.querySelector("#results .table-card") ?? workspace.querySelector("#trace-id");
    showDetailsDrawer(drawer, workspace);
    const inspector = initial.querySelector(".trace-inspector");
    history.replaceState(history.state, "", inspector.dataset.traceUrl);
    showInspector(inspector);
    initial.remove();
  }
}
