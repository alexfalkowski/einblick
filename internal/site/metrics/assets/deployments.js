// All charts share the same badge styles. Measure one icon and tabular digit
// before grouping so a mixed badge only occupies the space it needs.
function deploymentWidths(marker) {
  marker.hidden = false;
  const pair = marker.querySelector(".metrics-deployment-count");
  return {
    badge: marker.getBoundingClientRect().width,
    action: pair.getBoundingClientRect().width + parseFloat(getComputedStyle(marker).columnGap),
    digit: pair.lastElementChild.getBoundingClientRect().width,
  };
}

function deploymentGroups(row, markers, times, width, sizes) {
  const axis = row.parentElement.querySelector(".plot-time-axis") ? "--deployment-time-position" : "--deployment-position";
  const groups = [];
  for (let index = 0; index < markers.length;) {
    // Keep simultaneous events together before recentering any badges.
    const first = index;
    const actions = new Map();
    do {
      const marker = markers[index];
      const action = marker.dataset.action;
      const entry = actions.get(action);
      if (entry) entry.count++;
      else actions.set(action, { marker, count: 1 });
      index++;
    } while (index < markers.length && times[index] === times[first]);

    const marker = markers[first];
    const end = width * parseFloat(marker.style.getPropertyValue(axis)) / 100;
    const group = { first, last: index - 1, start: end, center: end, width: sizes.badge, actions };
    // A wider count can overlap the preceding group, so recheck after each merge.
    while (true) {
      if (group.first !== group.last) {
        group.width = sizes.badge + (actions.size - 1) * sizes.action;
        for (const { count } of actions.values()) {
          group.width += (String(count).length - 1) * sizes.digit;
        }
        group.center = Math.max(group.width / 2, Math.min((group.start + end) / 2, width - group.width / 2));
      }
      const previous = groups.at(-1);
      if (!previous || previous.center + previous.width / 2 <= group.center - group.width / 2) break;
      groups.pop();
      group.first = previous.first;
      group.start = previous.start;
      for (const [action, entry] of previous.actions) {
        entry.count += actions.get(action)?.count ?? 0;
        actions.set(action, entry);
      }
    }
    groups.push(group);
  }
  return groups;
}

function deploymentDetails(marker) {
  return document.getElementById(marker.getAttribute("aria-describedby"));
}

function deploymentInterval(first, last) {
  const start = deploymentDetails(first).querySelector("time");
  const end = deploymentDetails(last).querySelector("time");
  if (start.dateTime === end.dateTime) return start.textContent;
  if (start.dateTime.slice(0, 10) !== end.dateTime.slice(0, 10)) return `${start.textContent} –\n${end.textContent}`;
  const [date, clock] = start.textContent.split(" · ");
  return `${date}\n${clock.replace(" UTC", "")} – ${end.textContent.split(" · ").at(-1)}`;
}

function deploymentGroupButton(markers, actions, details, list) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "metrics-deployment-group";
  const summary = details.querySelector("template").content.firstElementChild.cloneNode(true);
  summary.id = `${markers[0].closest("figure").id}-${deploymentDetails(markers[0]).id}`;
  summary.querySelector(".tooltip-heading").prepend(`${markers.length} `);
  summary.querySelector(".metrics-deployment-interval").textContent = deploymentInterval(markers[0], markers.at(-1));
  const row = summary.querySelector(".tooltip-row");
  const order = ["events.deployed", "events.upgraded", "events.rolled_back"];
  const sorted = [...actions].sort(([a], [b]) => order.indexOf(a) - order.indexOf(b));
  for (const [action, { marker, count }] of sorted) {
    const pair = marker.querySelector(".metrics-deployment-count").cloneNode(true);
    pair.dataset.action = action;
    pair.lastElementChild.textContent = String(count);
    button.append(pair);

    const reading = row.cloneNode(true);
    reading.dataset.action = action;
    const label = deploymentDetails(marker).querySelector("strong").textContent;
    reading.querySelector(".site-icon-label").append(pair.firstElementChild.cloneNode(true), label);
    reading.querySelector("strong").textContent = String(count);
    row.before(reading);
  }
  row.remove();
  button.append(summary);
  button.dataset.tooltip = "details";
  button.setAttribute("aria-label", details.dataset.inspect);
  button.setAttribute("aria-describedby", summary.id);

  button.popoverTargetElement = list;
  button.addEventListener("click", () => {
    if (list.matches(":popover-open")) return;
    // Native dismissal returns focus before the list has finished closing.
    // Restore the shared tooltip only once it is safe to open another popover.
    delete button.dataset.tooltip;
    button.focus({ preventScroll: true });
    list.ontoggle = (event) => {
      if (event.newState !== "closed") return;
      button.dataset.tooltip = "details";
      list.replaceChildren();
      list.ontoggle = null;
    };
    list.replaceChildren(...markers.map((marker) => {
      const entry = document.createElement("button");
      entry.type = "button";
      entry.className = "metrics-deployment-entry";
      entry.dataset.action = marker.dataset.action;
      entry.style.cssText = marker.style.cssText;
      entry.append(...deploymentDetails(marker).cloneNode(true).childNodes);
      entry.addEventListener("click", () => {
        list.hidePopover();
        button.focus({ preventScroll: true });
        showDeployment(button.closest(".metrics-results"), marker);
      });
      return entry;
    }));
    list.firstElementChild.autofocus = true;
  });
  return button;
}

function showDeployment(results, marker) {
  for (const axis of ["position", "time-position"]) {
    const position = marker?.style.getPropertyValue(`--deployment-${axis}`);
    results.style.setProperty(`--guide-${axis}`, position || "");
  }
  results.toggleAttribute("data-deployment-guide", Boolean(marker));
}

export function setupDeployments(workspace) {
  const selector = ".metrics-deployment, .metrics-deployment-entry";
  function inspect({ target, relatedTarget, type }) {
    const marker = target.closest(selector);
    const trigger = marker ?? target.closest(".metrics-deployment-group");
    if (!trigger || trigger.contains(relatedTarget)) return;
    const results = trigger.closest(".metrics-results");
    if (type === "pointerout" || type === "focusout") {
      const other = type === "pointerout" ? ":focus" : ":hover";
      showDeployment(results, results.querySelector(`:is(${selector})${other}`));
    } else {
      showDeployment(results, marker);
    }
  }
  for (const event of ["pointerover", "pointerout", "focusin", "focusout"]) {
    workspace.addEventListener(event, inspect);
  }

  const resize = new ResizeObserver((entries) => {
    let sizes;
    let times;
    for (const { target: row, contentRect } of entries) {
      const results = row.closest(".metrics-results");
      const details = results.querySelector(".metrics-deployment-details");
      const template = results.querySelector("[data-deployment-list]");
      row.querySelector(".metrics-deployment-list:popover-open")?.hidePopover();
      for (const element of row.querySelectorAll(".metrics-deployment-group, .metrics-deployment-list")) {
        if (element.matches(":focus-within")) showDeployment(results);
        element.remove();
      }
      const markers = Array.from(row.querySelectorAll(".metrics-deployment"));
      sizes ??= deploymentWidths(markers[0]);
      times ??= Array.from(details.querySelectorAll("time"), (time) => time.dateTime);
      const groups = deploymentGroups(row, markers, times, contentRect.width, sizes);
      for (const { first, last, center, actions } of groups) {
        for (let i = first; i <= last; i++) markers[i].hidden = first !== last;
        if (first === last) continue;
        // Separate targets let the browser switch groups in a single activation.
        const list = template.content.firstElementChild.cloneNode(false);
        const button = deploymentGroupButton(markers.slice(first, last + 1), actions, details, list);
        button.style.left = `${center}px`;
        markers[first].before(button, list);
      }
      details.hidden = true;
    }
  });

  return (results) => {
    resize.disconnect();
    showDeployment(results);
    const details = results.querySelector(".metrics-deployment-details");
    if (!details || !("popoverTargetElement" in HTMLButtonElement.prototype)) return;
    results.querySelector(".metrics-deployment-list:popover-open")?.hidePopover();
    for (const row of results.querySelectorAll(".metrics-deployments")) resize.observe(row);
  };
}
