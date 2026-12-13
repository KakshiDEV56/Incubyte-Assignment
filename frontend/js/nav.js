import { getMe, request } from "./api.js";

function makeLink(href, text) {
  const a = document.createElement("a");
  a.href = href;
  a.textContent = text;
  return a;
}

export async function mountNav() {
  const nav = document.getElementById("nav-links");
  if (!nav) {
    return null;
  }

  let user = null;
  try {
    user = await getMe();
  } catch {
    user = null;
  }

  nav.replaceChildren();

  if (!user) {
    nav.append(makeLink("login.html", "Log in"), makeLink("register.html", "Register"));
    return null;
  }

  const name = document.createElement("span");
  name.className = "nav-name";
  name.textContent = user.name;
  nav.append(name, makeLink("bookings.html", "My bookings"));

  if (user.role === "admin") {
    nav.append(makeLink("admin.html", "Admin"));
  }

  const logout = document.createElement("button");
  logout.type = "button";
  logout.className = "btn btn-secondary";
  logout.textContent = "Log out";
  logout.addEventListener("click", async () => {
    try {
      await request("/api/auth/logout", { method: "POST" });
    } finally {
      window.location.href = "/login.html";
    }
  });
  nav.append(logout);

  return user;
}
