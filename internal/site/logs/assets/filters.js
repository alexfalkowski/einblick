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
