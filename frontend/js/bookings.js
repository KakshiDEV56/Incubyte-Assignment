import { formatLocal, formatPrice, getMe, request, showMessage } from "./api.js";
import { mountNav } from "./nav.js";
import { canCancel } from "./rules.js";

const messageEl = document.getElementById("page-message");
const listEl = document.getElementById("booking-list");

async function loadBookings() {
  const bookings = await request("/api/bookings/me", { method: "GET" });
  renderBookings(Array.isArray(bookings) ? bookings : []);
}

function renderBookings(bookings) {
  listEl.replaceChildren();
  if (bookings.length === 0) {
    const empty = document.createElement("p");
    empty.className = "muted";
    empty.textContent = "You have no bookings yet.";
    listEl.append(empty);
    return;
  }

  const now = new Date();
  for (const booking of bookings) {
    listEl.append(renderBooking(booking, now));
  }
}

function renderBooking(booking, now) {
  const card = document.createElement("article");
  card.className = "card";

  const title = document.createElement("p");
  title.className = "event-title";
  title.textContent = booking.event_name;

  const tickets = document.createElement("p");
  tickets.textContent = `${booking.tickets} tickets · ${formatPrice(booking.total_price)}`;

  const status = document.createElement("p");
  status.className = "event-meta";
  status.textContent = booking.status;

  const when = document.createElement("p");
  when.className = "event-meta";
  when.textContent = formatLocal(booking.starts_at);

  card.append(title, tickets, status, when);

  if (canCancel(booking, now)) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "btn btn-danger";
    button.textContent = "Cancel";
    button.addEventListener("click", async () => {
      button.disabled = true;
      try {
        await request(`/api/bookings/${encodeURIComponent(booking.id)}/cancel`, {
          method: "POST",
        });
        showMessage(messageEl, "Booking cancelled.", "info");
        await loadBookings();
      } catch (err) {
        showMessage(messageEl, err.message || "Request failed");
        button.disabled = false;
      }
    });
    card.append(button);
  }

  return card;
}

await mountNav();
const user = await getMe();
if (!user) {
  window.location.href = "/login.html";
} else {
  try {
    await loadBookings();
  } catch (err) {
    showMessage(messageEl, err.message || "Request failed");
  }
}
