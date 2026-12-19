export function setupTooltips() {
  const selector = "[aria-description], [data-tooltip][aria-describedby]";
  const tooltip = document.createElement("span");
  tooltip.className = "site-tooltip anchored-tooltip";
  tooltip.setAttribute("popover", "manual");
  tooltip.setAttribute("aria-hidden", "true");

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
    tooltip.textContent = trigger.getAttribute("aria-description") ??
      document.getElementById(trigger.getAttribute("aria-describedby")).textContent;
    // Keep the tooltip with its trigger when results are replaced or moved into the dialog.
    trigger.append(tooltip);
    tooltip.showPopover?.();
    position(trigger);
  }

  function showForEvent(event) {
    show(event.target.closest(selector));
  }

  function hide(event) {
    const trigger = tooltip.parentElement;
    if (!trigger?.contains(event.target) || trigger.contains(event.relatedTarget)) {
      return;
    }
    const focused = event.type === "pointerout" ? document.activeElement?.closest(selector) : null;
    if (trigger === focused) {
      return;
    }
    tooltip.remove();
    if (focused && !event.relatedTarget?.closest?.(selector)) {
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
