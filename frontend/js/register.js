import { request, showMessage } from "./api.js";
import { mountNav } from "./nav.js";

const messageEl = document.getElementById("page-message");
const form = document.getElementById("register-form");

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  showMessage(messageEl, "");
  const name = document.getElementById("name").value.trim();
  const email = document.getElementById("email").value.trim();
  const password = document.getElementById("password").value;
  try {
    await request("/api/auth/register", {
      method: "POST",
      body: JSON.stringify({ name, email, password }),
    });
    window.location.href = "login.html";
  } catch (err) {
    showMessage(messageEl, err.message || "Request failed");
  }
});

await mountNav();
