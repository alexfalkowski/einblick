export function displayedService(select, service) {
  return Array.from(select.options).some((option) => option.value === service) ? service : "";
}

export function setupFilterPicker(input, currentResults, timeFilters, htmx) {
  const { form, name } = input;
  const selector = `[data-${name}-options]`;
  const field = input.closest(".picker-field");
  const clear = field.querySelector(".clear-picker");
  const popup = field.querySelector(".picker-suggestions");
  const options = field.querySelector("[role=listbox]");

  input.setAttribute("role", "combobox");
  input.setAttribute("aria-autocomplete", "list");
  input.setAttribute("aria-controls", options.id);
  input.setAttribute("aria-expanded", "false");
  input.autocomplete = "off";

  function matchesAppliedSelection(applied) {
    const service = form.elements.service;
    return service.value === displayedService(service, applied.dataset.service) &&
      form.elements.protocol.value === applied.dataset.protocol &&
      (name !== "operation" || form.elements.instance.value === applied.dataset.instance) &&
      !timeFilters.isEditingCustom();
  }

  function close() {
    popup.hidden = true;
    options.querySelector('[aria-selected="true"]')?.setAttribute("aria-selected", "false");
    input.setAttribute("aria-expanded", "false");
    input.removeAttribute("aria-activedescendant");
  }

  function show() {
    close();
    const applied = currentResults();
    const source = applied.querySelector(selector);
    if (!source || !matchesAppliedSelection(applied)) {
      return;
    }

    const text = input.value === applied.dataset[name] ? "" : input.value.toLowerCase();
    const matches = Array.from(source.querySelectorAll("a"))
      .filter((option) => option.textContent.toLowerCase().includes(text));
    renderSuggestions(matches);
  }

  function renderSuggestions(matches) {
    if (!matches.length) {
      return;
    }

    const suggestions = document.createDocumentFragment();
    for (const [index, option] of matches.entries()) {
      const link = option.cloneNode(true);
      link.id = `${name}-option-${index}`;
      link.setAttribute("role", "option");
      link.setAttribute("aria-selected", "false");
      link.tabIndex = -1;
      suggestions.append(link);
    }
    options.replaceChildren(suggestions);
    popup.hidden = false;
    input.setAttribute("aria-expanded", "true");
  }

  function updateClear() {
    clear.hidden = !input.value;
  }

  function apply(url) {
    close();
    const results = currentResults();
    const source = results.querySelector(selector);
    const targetUrl = url ?? source?.dataset.clearUrl;
    if (!targetUrl) {
      return;
    }
    if (htmx) {
      htmx.ajax("PUT", targetUrl, { source, target: results, swap: form.getAttribute("hx-swap") });
    } else {
      location.assign(targetUrl);
    }
  }

  input.addEventListener("focus", show);
  input.addEventListener("click", () => {
    if (popup.hidden) {
      show();
    }
  });
  input.addEventListener("blur", close);
  input.addEventListener("input", () => {
    updateClear();
    show();
  });
  input.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !popup.hidden) {
      event.preventDefault();
      close();
      return;
    }

    const active = options.querySelector('[aria-selected="true"]');
    if (event.key === "Enter" && !popup.hidden && active) {
      event.preventDefault();
      active.click();
      return;
    }

    if (event.key !== "ArrowDown" && event.key !== "ArrowUp") {
      return;
    }
    if (popup.hidden) {
      show();
    }
    if (popup.hidden) {
      return;
    }

    event.preventDefault();
    const next = event.key === "ArrowDown"
      ? active?.nextElementSibling ?? options.firstElementChild
      : active?.previousElementSibling ?? options.lastElementChild;
    active?.setAttribute("aria-selected", "false");
    next.setAttribute("aria-selected", "true");
    input.setAttribute("aria-activedescendant", next.id);
    next.scrollIntoView({ block: "nearest" });
  });

  options.addEventListener("mousedown", (event) => event.preventDefault());
  options.addEventListener("click", (event) => {
    const option = event.target.closest("[role=option]");
    if (!option || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
      return;
    }
    input.value = option.textContent;
    updateClear();
    event.preventDefault();
    apply(option.href);
  });
  clear.addEventListener("click", () => {
    input.value = "";
    updateClear();
    input.focus({ preventScroll: true });
    apply();
  });
  form.addEventListener("submit", close);
  updateClear();
  return { close, isOpen: () => !popup.hidden };
}
