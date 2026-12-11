import { browserTimeZone, logDate } from "./time.js";

function localPickerValue(date) {
  // Serialize local clock fields in the datetime-local input's format.
  const local = new Date(0);
  local.setUTCFullYear(date.getFullYear(), date.getMonth(), date.getDate());
  local.setUTCHours(date.getHours(), date.getMinutes(), date.getSeconds());
  return local.toISOString().slice(0, 19);
}

function utcPickerValue(value) {
  const seconds = value.length === 16 ? `${value}:00` : value;
  // Date chooses the earlier instant at a repeated hour. The round trip detects skipped times.
  const date = new Date(seconds);
  return Number.isFinite(date.getTime()) && localPickerValue(date) === seconds ? date.toISOString().slice(0, 19) : "";
}

export function setupTimeFilters(form) {
  const timePresets = form.querySelectorAll(".time-presets button[name=window]");
  const currentRange = form.querySelector("#current-range");
  const customButton = form.querySelector("#custom-range");
  const customDates = form.querySelector("#custom-dates");
  const startPicker = form.querySelector("#start-utc");
  const endPicker = form.querySelector("#end-utc");
  const startTimeField = form.querySelector("#start-time");
  const endTimeField = form.querySelector("#end-time");
  const searchWindow = form.querySelector("#search-window");
  const searchButtons = form.querySelectorAll("[data-search-submit]");
  const zoneLabel = form.querySelector("#picker-time-zone");
  const pickerBounds = [
    { picker: startPicker, applied: startTimeField },
    { picker: endPicker, applied: endTimeField },
  ];
  const timeZone = browserTimeZone();
  zoneLabel.textContent = timeZone.label;
  let pickerVersion = 0;
  let retentionStart;

  function renderPickers(start) {
    retentionStart = start;
    const cutoff = logDate(retentionStart);
    const oldest = localPickerValue(cutoff);
    for (const bound of pickerBounds) {
      const { picker, applied } = bound;
      bound.exact = applied.value;
      const date = logDate(bound.exact);
      const value = date < cutoff ? oldest : localPickerValue(date);
      // A retained instant in a repeated hour can display before the cutoff's local time.
      picker.min = value < oldest ? value : oldest;
      picker.value = value;
      bound.renderedValue = picker.value;
      picker.setCustomValidity("");
    }
  }

  renderPickers(document.querySelector("#results").dataset.retentionStart);
  for (const bound of pickerBounds) {
    const label = bound.picker.getAttribute("aria-label");
    bound.picker.setAttribute("aria-label", label.replace("UTC", timeZone.id));
    bound.picker.addEventListener("input", () => {
      const { picker, renderedValue } = bound;
      let message = "";
      if (picker.value && picker.value !== renderedValue) {
        const utc = utcPickerValue(picker.value);
        if (!utc) {
          message = zoneLabel.dataset.invalidTime;
        } else if (utc < retentionStart.slice(0, -1)) {
          message = zoneLabel.dataset.expiredRange;
        }
      }
      picker.setCustomValidity(message);
    });
  }
  form.addEventListener("formdata", ({ formData }) => {
    for (const { picker, exact, renderedValue } of pickerBounds) {
      if (formData.has(picker.name)) {
        // Untouched fields keep the UTC bounds used to render them, including fractional seconds.
        const utc = picker.value === renderedValue ? exact.slice(0, -1) : utcPickerValue(picker.value);
        formData.set(picker.name, utc);
      }
    }
  });

  function setCustomPickerOpen(open, { window: selectedWindow, recentWindow } = {}) {
    customButton.setAttribute("aria-expanded", open);
    customButton.setAttribute("aria-pressed", open);
    customDates.hidden = !open;
    zoneLabel.hidden = !open;
    for (const input of [startPicker, endPicker]) {
      input.disabled = !open;
    }
    currentRange.hidden = open || Boolean(selectedWindow);
    for (const button of searchButtons) {
      button.value = open ? "" : recentWindow;
    }
    for (const preset of timePresets) {
      preset.setAttribute("aria-pressed", !open && preset.value === selectedWindow);
    }
  }

  function apply(bounds, { preservePicker } = {}) {
    const { startTime, endTime, recentWindow, retentionStart } = bounds;
    const keepExactBounds = bounds.keepExactBounds === "true";
    startTimeField.value = startTime;
    endTimeField.value = endTime;

    if (!preservePicker) {
      renderPickers(retentionStart);
    }
    searchWindow.value = recentWindow;
    setCustomPickerOpen(preservePicker || keepExactBounds, bounds);
  }

  customDates.addEventListener("input", () => {
    pickerVersion += 1;
  });
  customButton.addEventListener("click", () => {
    pickerVersion += 1;
    setCustomPickerOpen(true);
    startPicker.focus();
  });

  return {
    apply,
    isCustomOpen: () => !customDates.hidden,
    isEditingCustom: () => !customDates.hidden && (
      Boolean(searchWindow.value) || customDates.contains(document.activeElement) ||
      pickerBounds.some(({ picker, renderedValue }) => picker.value !== renderedValue)
    ),
    version: () => pickerVersion,
  };
}

export function setupMessageFilter(form) {
  const input = form.querySelector("#text");
  const clear = form.querySelector("#clear-message");
  const updateClearButton = () => {
    clear.hidden = !input.value;
  };

  input.addEventListener("input", updateClearButton);
  form.addEventListener("submit", (event) => {
    if (event.submitter?.name === "clear_message") {
      input.value = "";
      input.focus();
      updateClearButton();
    }
  });
}
