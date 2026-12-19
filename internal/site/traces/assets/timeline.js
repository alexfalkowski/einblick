export function setupSpanSelection(container) {
  const target = container.querySelector(".trace-selection");
  const list = container.querySelector(".trace-span-list");
  if (!target || !list) {
    return;
  }
  const inspector = target.closest(".trace-inspector");
  inspector.setAttribute("data-span-selection", "");

  const sources = inspector.querySelector(".trace-sources");
  const resources = new Map();
  for (const resource of sources.querySelectorAll("[data-service]")) {
    resources.set(resource.id, {
      service: resource.dataset.service,
      environment: resource.dataset.environment,
      fields: resource.querySelector(".resource-fields"),
    });
  }
  const scopes = new Map([...sources.querySelectorAll("[data-trace-scope]")].map(scope => [scope.id, scope]));
  sources.hidden = true;
  const actions = inspector.querySelector(".detail-actions");

  const spans = new Map([...list.querySelectorAll(".trace-span")].map(span => [span.dataset.spanId, span]));
  const children = spanChildren(spans);
  for (const span of spans.values()) {
    span.querySelector("summary [data-span-service]").textContent = resources.get(span.dataset.resourceId).service;
    if (children.has(span)) {
      span.previousElementSibling.hidden = false;
    }
  }

  let selected;
  function select(span) {
    if (span === selected) {
      return;
    }
    if (selected) {
      selected.open = false;
      selected.append(target.firstElementChild);
    }
    selected = span;
    span.open = true;
    const detail = span.querySelector(".trace-span-detail");
    const resource = resources.get(span.dataset.resourceId);
    detail.querySelector("[data-span-service]").textContent = resource.service;
    const environment = detail.querySelector(".result-environment");
    environment.hidden = !resource.environment;
    environment.textContent = resource.environment;

    const fields = detail.querySelector(".trace-source-fields");
    if (fields) {
      fields.replaceChildren();
      if (resource.fields.childElementCount) {
        fields.append(resource.fields);
      }
      const scope = scopes.get(span.dataset.scopeId);
      if (scope) {
        fields.append(scope);
      }
    }
    detail.querySelector(".details-timing").append(actions);
    target.replaceChildren(detail);
  }

  function selectOrToggleSpan(event) {
    const toggle = event.target.closest(".trace-branch-toggle");
    if (toggle) {
      const parent = toggle.nextElementSibling;
      const expanded = toggle.getAttribute("aria-expanded") === "false";
      toggle.setAttribute("aria-expanded", expanded);
      updateSpanBranch(parent, children, expanded);
      if (selected.parentElement.hidden) {
        select(parent);
      }
      return;
    }
    const summary = event.target.closest(".trace-span > summary");
    if (summary) {
      event.preventDefault();
      select(summary.parentElement);
    }
  }

  list.addEventListener("click", selectOrToggleSpan);
  select(list.querySelector(".trace-span"));
}

function spanChildren(spans) {
  const children = new Map();
  for (const span of spans.values()) {
    const parent = spans.get(span.dataset.parentId);
    if (parent && parent !== span) {
      if (!children.has(parent)) {
        children.set(parent, []);
      }
      children.get(parent).push(span);
    }
  }
  return children;
}

function updateSpanBranch(parent, children, expanded) {
  const seen = new Set([parent]);
  const pending = [...children.get(parent)];
  while (pending.length) {
    const span = pending.pop();
    if (seen.has(span)) {
      continue;
    }
    seen.add(span);
    span.parentElement.hidden = !expanded;
    // Descendants of a folded span are already hidden and stay folded on expansion.
    if (span.previousElementSibling.getAttribute("aria-expanded") === "true") {
      for (const child of children.get(span) ?? []) {
        pending.push(child);
      }
    }
  }
}
