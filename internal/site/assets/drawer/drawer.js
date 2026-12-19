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

export function setupResultDrawer(results, rowSelector, disclosureSelector) {
  const panel = results.querySelector(".details-drawer");
  if (!panel?.showModal) {
    return;
  }

  const content = panel.querySelector(".details-drawer-content");
  const closeButton = panel.querySelector(".close-details-drawer");
  let selection;

  const close = () => {
    if (!selection) {
      return;
    }

    const { disclosure, inlineCell, inspector } = selection;
    selection = undefined;
    disclosure.open = false;
    // Restore the inspector to its row before returning focus to the disclosure.
    inlineCell.append(inspector);
    panel.close();
    disclosure.querySelector("summary").focus({ preventScroll: true });
  };

  results.querySelector(".table-card").addEventListener("click", (event) => {
    const row = event.target.closest(rowSelector);
    if (!row || event.defaultPrevented || event.button !== 0) {
      return;
    }

    event.preventDefault();
    if (document.getSelection()?.isCollapsed === false) {
      return;
    }

    const disclosure = row.querySelector(disclosureSelector);
    const inlineCell = row.nextElementSibling.cells[0];
    const inspector = inlineCell.querySelector(".inspector");
    selection = { disclosure, inlineCell, inspector };
    disclosure.open = true;
    content.append(inspector);
    showDetailsDrawer(panel, results);
    content.scrollTop = 0;
  });

  closeButton.addEventListener("click", close);
  panel.addEventListener("click", (event) => {
    if (event.target === panel && document.getSelection()?.isCollapsed !== false) {
      close();
    }
  });
  panel.addEventListener("cancel", (event) => {
    event.preventDefault();
    close();
  });
  results.dataset.drawer = "";
  return panel;
}
