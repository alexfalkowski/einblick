export function setupSession() {
  const token = document.querySelector('meta[name="csrf-token"]')?.content;
  if (!token) {
    return;
  }

  // The trace drawer stops its request event before it bubbles to the page.
  document.addEventListener("htmx:config:request", ({ detail: { ctx: { request } } }) => {
    if (request.method.toUpperCase() === "PUT" && new URL(request.action, document.baseURI).origin === location.origin) {
      request.headers["X-CSRF-Token"] = token;
    }
  }, { capture: true });

  // Let htmx follow the redirect before a view can cancel an empty response.
  document.addEventListener("htmx:after:request", (event) => {
    if (event.detail.ctx.response.headers.get("HX-Redirect") === "/sign-in") {
      event.stopPropagation();
    }
  }, { capture: true });

  const form = document.querySelector("#sign-in, #sign-out");
  if (!form) {
    return;
  }

  const button = form.querySelector("button");
  const alert = form.querySelector('[role="alert"]');
  button.disabled = false;
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    button.disabled = true;
    alert.hidden = true;
    let message = form.dataset.failure;
    try {
      const response = await fetch(form.action, {
        method: "POST",
        mode: "same-origin",
        redirect: "manual",
        headers: { "X-CSRF-Token": token },
        body: new URLSearchParams(new FormData(form)),
      });
      // Navigate once. Following the redirect in fetch would run the Logs query twice.
      if (response.type === "opaqueredirect") {
        location.replace(form.id === "sign-in" ? "/logs" : "/sign-in");
        return;
      }
      if (response.status === 401) {
        if (form.id === "sign-out") {
          location.replace("/sign-in");
          return;
        }
        message = form.dataset.invalid;
        form.elements.password.value = "";
        form.elements.password.focus();
      }
    } catch {
      // Keep the current page when the server cannot confirm the session change.
    }
    alert.textContent = message;
    alert.hidden = false;
    button.disabled = false;
  });
}
