import { request, showMessage } from "./api.js";
import { mountNav } from "./nav.js";

const messageEl = document.getElementById("page-message");
const form = document.getElementById("login-form");

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  showMessage(messageEl, "");
  const email = document.getElementById("email").value.trim();
  const password = document.getElementById("password").value;
  try {
    await request("/api/auth/login", {
      method: "POST",
      body: JSON.stringify({ email, password }),
    });
    window.location.href = "index.html";
  } catch (err) {
    showMessage(messageEl, err.message || "Request failed");
  }
});

await mountNav();
