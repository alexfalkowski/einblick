import { showDetailsDrawer } from "../../assets/drawer/drawer.js";
import { queryFailureReason } from "../../assets/query/query.js";
import {
  browserTimeZone,
  detailTimeFormatter,
  exactLocalTime,
  localizeResultTimes,
} from "../../assets/time.js";
import { setupResultTooltips } from "../../assets/tooltip/tooltip.js";
import { setupSpanSelection } from "./timeline.js";

export function setupTraceDetails(container) {
  setupResultTooltips(container);
  localizeResultTimes(container);
  const formatter = detailTimeFormatter(document.documentElement.lang);
  const zone = browserTimeZone();
  for (const time of container.querySelectorAll("[data-trace-time]")) {
    time.textContent = exactLocalTime(formatter, zone, time.dateTime);
  }
  setupSpanSelection(container);
}

function traceLookupResult({ response: { raw: response }, text }, messages) {
  const reason = queryFailureReason(response);
  if (reason === "timeout") {
    return { timedOut: true };
  }

  const fragment = new DOMParser().parseFromString(text, "text/html");
  const inspector = response.ok && response.headers.get("Einblick-View") === "traces-results"
    ? fragment.querySelector(".trace-inspector")
    : null;
  if (inspector) {
    return { inspector };
  }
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
    setupTraceDetails(content);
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

  function lookup(url) {
    lookupURL = url;
    htmx.ajax("PUT", url, { source: drawer, target: content, swap: "none" });
  }

  function showError({ error, timedOut = false }) {
    timeout.hidden = !timedOut;
    alert.hidden = timedOut;
    alert.querySelector("p").textContent = error ?? "";
    failure.hidden = false;
  }

  drawer.querySelector(".close-details-drawer").addEventListener("click", () => drawer.close());
  drawer.addEventListener("close", () => {
    pending?.request.abort();
    pending = undefined;
    loading.hidden = true;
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
      if (htmx && !openedFromLink && opener?.isConnected) {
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

  workspace.addEventListener("click", (event) => {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
      return;
    }
    if (event.target === drawer) {
      drawer.close();
      return;
    }
    if (!htmx || document.getSelection()?.isCollapsed === false) {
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

  if (initial) {
    opener = workspace.querySelector("#results .table-card") ?? workspace.querySelector("#trace-id");
    showDetailsDrawer(drawer, workspace);
    const inspector = initial.querySelector(".trace-inspector");
    history.replaceState(history.state, "", inspector.dataset.traceUrl);
    showInspector(inspector);
    initial.remove();
  }

  if (!htmx) {
    return;
  }

  workspace.classList.add("trace-drawer-enabled");
  failure.querySelector("button").addEventListener("click", () => lookup(lookupURL));
  drawer.addEventListener("htmx:config:request", (event) => {
    // Keep the page's search retry state independent of the drawer lookup.
    if (event.detail.ctx.sourceElement === drawer) {
      event.stopPropagation();
    }
  });
  drawer.addEventListener("htmx:before:request", ({ detail: { ctx } }) => {
    if (ctx.sourceElement !== drawer) {
      return;
    }
    pending = ctx;
    loading.hidden = false;
    failure.hidden = true;
  });
  drawer.addEventListener("htmx:after:request", (event) => {
    const { ctx } = event.detail;
    if (ctx.sourceElement !== drawer) {
      return;
    }
    // The drawer owns the inspector swap and the trace history entry.
    event.preventDefault();
    if (ctx !== pending || !drawer.open) {
      return;
    }

    const page = traceLookupResult(ctx, messages);
    if (!page.inspector) {
      showError(page);
      return;
    }
    showInspector(page.inspector);
    if (!history.state?.traceOrigin) {
      originURL = location.href;
      history.pushState({ traceOrigin: originURL }, "", page.inspector.dataset.traceUrl);
    }
  });
  drawer.addEventListener("htmx:error", ({ detail: { ctx } }) => {
    if (ctx !== pending || !drawer.open) {
      return;
    }
    const { aborted, reason } = ctx.request.signal;
    if (reason === "timeout") {
      showError({ timedOut: true });
    } else if (!aborted) {
      showError({ error: messages.request });
    }
  });
  drawer.addEventListener("htmx:finally:request", ({ detail: { ctx } }) => {
    if (ctx !== pending) {
      return;
    }
    pending = undefined;
    loading.hidden = true;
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
    open(url.href, input);
  }, { capture: true });
}
