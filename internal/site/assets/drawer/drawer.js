export function showDetailsDrawer(panel, container) {
  const column = container.querySelector("[data-details-column]");
  panel.showModal();
  if (!column) {
    panel.style.removeProperty("--details-column-start");
    return;
  }

  function align() {
    panel.style.setProperty("--details-column-start", `${column.getBoundingClientRect().left}px`);
  }

  // Measure after the modal has locked the page's scrolling.
  align();
  window.addEventListener("resize", align);
  panel.addEventListener("close", () => window.removeEventListener("resize", align), { once: true });
}
