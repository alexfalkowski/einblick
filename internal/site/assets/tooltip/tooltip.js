// Keep native titles until the result table or inspector is enhanced.
export function setupResultTooltips(container) {
  const overflow = new ResizeObserver((entries) => {
    for (const { target } of entries) {
      if (target.scrollWidth > target.clientWidth) {
        target.tabIndex = 0;
      } else {
        target.removeAttribute("tabindex");
      }
    }
  });
  for (const trigger of container.querySelectorAll("[title]")) {
    if (trigger.title === trigger.textContent.trim()) {
      trigger.dataset.tooltip = "overflow";
      if (trigger.tabIndex < 0) {
        overflow.observe(trigger);
      }
    } else {
      trigger.setAttribute("aria-description", trigger.title);
    }
    trigger.removeAttribute("title");
  }
}

export function setupTooltips() {
  const tooltip = document.createElement("span");
  tooltip.className = "site-tooltip anchored-tooltip";
  tooltip.setAttribute("popover", "manual");
  tooltip.setAttribute("aria-hidden", "true");

  function tooltipTrigger(target) {
    const trigger = target?.closest?.("[aria-description], [data-tooltip]");
    if (trigger?.dataset.tooltip === "overflow" && trigger.scrollWidth <= trigger.clientWidth) {
      return null;
    }
    return trigger;
  }

  function position(trigger) {
    const anchor = trigger.getBoundingClientRect();
    const { clientWidth, clientHeight } = document.documentElement;
    if (anchor.bottom <= 0 || anchor.top >= clientHeight || anchor.right <= 0 || anchor.left >= clientWidth) {
      tooltip.remove();
      return;
    }

    const { offsetWidth: width, offsetHeight: height } = tooltip;
    const gap = 6;
    const center = anchor.left + anchor.width / 2;
    const above = anchor.top - height - gap;
    const left = Math.max(gap, Math.min(center - width / 2, clientWidth - width - gap));
    tooltip.style.left = left + "px";
    tooltip.style.top = (above >= gap ? above : anchor.bottom + gap) + "px";
  }

  function show(trigger) {
    if (!trigger || trigger === tooltip.parentElement) {
      return;
    }

    tooltip.remove();
    if (trigger.dataset.tooltip === "details") {
      const details = document.getElementById(trigger.getAttribute("aria-describedby"));
      tooltip.replaceChildren(...details.cloneNode(true).childNodes);
    } else {
      const heading = document.createElement("strong");
      heading.className = "tooltip-heading";
      heading.textContent = trigger.dataset.tooltipHeading ??
        (trigger.matches("time") ? document.body.dataset.timeHeading : null) ??
        trigger.closest("figure")?.getAttribute("aria-label") ?? trigger.textContent.trim();
      const detail = trigger.getAttribute("aria-description") ?? trigger.textContent;
      tooltip.replaceChildren(heading, detail);
    }
    // Keep the tooltip with its trigger when results are replaced or moved into the dialog.
    trigger.append(tooltip);
    tooltip.showPopover?.();
    position(trigger);
  }

  function showForEvent(event) {
    show(tooltipTrigger(event.target));
  }

  function hide(event) {
    const trigger = tooltip.parentElement;
    if (!trigger?.contains(event.target) || trigger.contains(event.relatedTarget)) {
      return;
    }
    const focused = event.type === "pointerout" ? tooltipTrigger(document.activeElement) : null;
    if (trigger === focused) {
      return;
    }
    tooltip.remove();
    if (focused && !tooltipTrigger(event.relatedTarget)) {
      show(focused);
    }
  }

  function reposition() {
    if (tooltip.isConnected) {
      position(tooltip.parentElement);
    }
  }

  document.addEventListener("pointerover", showForEvent);
  document.addEventListener("pointerout", hide);
  document.addEventListener("focusin", showForEvent);
  document.addEventListener("focusout", hide);
  window.addEventListener("scroll", reposition, { capture: true, passive: true });
  window.addEventListener("resize", reposition);
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && tooltip.isConnected) {
      tooltip.remove();
    }
  });
}
