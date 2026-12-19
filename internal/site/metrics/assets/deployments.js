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

function readDeployments(row, markers, times) {
  const axis = row.parentElement.querySelector(".plot-time-axis") ? "--deployment-time-position" : "--deployment-position";
  return markers.map((marker, index) => ({
    action: marker.dataset.action,
    time: times[index],
    position: parseFloat(marker.style.getPropertyValue(axis)),
  }));
}

function deploymentGroups(deployments, width, sizes) {
  const groups = [];
  for (let index = 0; index < deployments.length;) {
    // Keep simultaneous events together before recentering any badges.
    const first = index;
    const actions = new Map();
    do {
      const { action } = deployments[index];
      const entry = actions.get(action);
      if (entry) {
        entry.count++;
      } else {
        actions.set(action, { index, count: 1 });
      }
      index++;
    } while (index < deployments.length && deployments[index].time === deployments[first].time);

    const end = width * deployments[first].position / 100;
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
      if (!previous || previous.center + previous.width / 2 <= group.center - group.width / 2) {
        break;
      }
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
  if (start.dateTime === end.dateTime) {
    return start.textContent;
  }
  if (start.dateTime.slice(0, 10) !== end.dateTime.slice(0, 10)) {
    return `${start.textContent} –\n${end.textContent}`;
  }
  const [date, clock] = start.textContent.split(" · ");
  return `${date}\n${clock.replace(" UTC", "")} – ${end.textContent.split(" · ").at(-1)}`;
}

function deploymentGroupButton(markers, group, details, list) {
  const { first, last, actions } = group;
  const entries = markers.slice(first, last + 1);
  const button = document.createElement("button");
  button.type = "button";
  button.className = "metrics-deployment-group";
  const summary = details.querySelector("template").content.firstElementChild.cloneNode(true);
  summary.id = `${entries[0].closest("figure").id}-${deploymentDetails(entries[0]).id}`;
  summary.querySelector(".tooltip-heading").prepend(`${entries.length} `);
  summary.querySelector(".metrics-deployment-interval").textContent = deploymentInterval(entries[0], entries.at(-1));
  const row = summary.querySelector(".tooltip-row");
  const order = ["events.deployed", "events.upgraded", "events.rolled_back"];
  const sorted = [...actions].sort(([a], [b]) => order.indexOf(a) - order.indexOf(b));
  for (const [action, { index, count }] of sorted) {
    const marker = markers[index];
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

  function openGroup() {
    if (list.matches(":popover-open")) {
      return;
    }
    // Native dismissal returns focus before the list has finished closing.
    // Restore the shared tooltip only once it is safe to open another popover.
    delete button.dataset.tooltip;
    button.focus({ preventScroll: true });
    list.ontoggle = (event) => {
      if (event.newState !== "closed") {
        return;
      }
      button.dataset.tooltip = "details";
      list.replaceChildren();
      list.ontoggle = null;
    };
    list.replaceChildren(...entries.map((marker) => {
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
  }

  button.addEventListener("click", openGroup);
  return button;
}

function renderDeploymentGroups(markers, groups, details, template) {
  for (const group of groups) {
    const { first, last, center } = group;
    for (let i = first; i <= last; i++) {
      markers[i].hidden = first !== last;
    }
    if (first === last) {
      continue;
    }
    // Separate targets let the browser switch groups in a single activation.
    const list = template.content.firstElementChild.cloneNode(false);
    const button = deploymentGroupButton(markers, group, details, list);
    button.style.left = `${center}px`;
    markers[first].before(button, list);
  }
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
    if (!trigger || trigger.contains(relatedTarget)) {
      return;
    }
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
        if (element.matches(":focus-within")) {
          showDeployment(results);
        }
        element.remove();
      }
      const markers = Array.from(row.querySelectorAll(".metrics-deployment"));
      sizes ??= deploymentWidths(markers[0]);
      times ??= Array.from(details.querySelectorAll("time"), (time) => time.dateTime);
      const deployments = readDeployments(row, markers, times);
      const groups = deploymentGroups(deployments, contentRect.width, sizes);
      renderDeploymentGroups(markers, groups, details, template);
      details.hidden = true;
    }
  });

  return (results) => {
    resize.disconnect();
    showDeployment(results);
    const details = results.querySelector(".metrics-deployment-details");
    if (!details || !("popoverTargetElement" in HTMLButtonElement.prototype)) {
      return;
    }
    results.querySelector(".metrics-deployment-list:popover-open")?.hidePopover();
    for (const row of results.querySelectorAll(".metrics-deployments")) {
      resize.observe(row);
    }
  };
}
