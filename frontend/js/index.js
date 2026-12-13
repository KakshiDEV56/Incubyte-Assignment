import { formatLocal, formatPrice, request, showMessage } from "./api.js";
import { mountNav } from "./nav.js";
import { canBook, parseTicketCount } from "./rules.js";

const messageEl = document.getElementById("page-message");
const listEl = document.getElementById("event-list");
const form = document.getElementById("filter-form");
const clearBtn = document.getElementById("filter-clear");

function filterParams() {
  const data = new FormData(form);
  const params = new URLSearchParams();
  for (const key of ["name", "venue", "category", "from", "to", "min_price", "max_price"]) {
    const value = String(data.get(key) || "").trim();
    if (value !== "") {
      params.set(key, value);
    }
  }
  return params;
}

function hasFilters(params) {
  return Array.from(params.keys()).length > 0;
}

async function loadEvents() {
  const params = filterParams();
  const path = hasFilters(params)
    ? `/api/events/search?${params.toString()}`
    : "/api/events";
  const events = await request(path, { method: "GET" });
  renderEvents(Array.isArray(events) ? events : []);
}

function renderEvents(events) {
  listEl.replaceChildren();
  if (events.length === 0) {
    const empty = document.createElement("p");
    empty.className = "muted";
    empty.textContent = "No events match these filters.";
    listEl.append(empty);
    return;
  }

  const now = new Date();
  for (const event of events) {
    listEl.append(renderEvent(event, now));
  }
}

function renderEvent(event, now) {
  const card = document.createElement("article");
  card.className = "card";

  const title = document.createElement("p");
  title.className = "event-title";
  title.textContent = event.name;

  const meta = document.createElement("p");
  meta.className = "event-meta";
  meta.textContent = `${event.event_code} · ${event.venue} · ${event.category}`;

  const when = document.createElement("p");
  when.className = "event-meta";
  when.textContent = formatLocal(event.starts_at);

  const details = document.createElement("p");
  details.textContent = `${formatPrice(event.ticket_price)} · ${event.seats_available} seats`;

  const controls = document.createElement("div");
  controls.className = "book-controls";

  const field = document.createElement("div");
  field.className = "field";
  const label = document.createElement("label");
  const inputId = `tickets-${event.id}`;
  label.setAttribute("for", inputId);
  label.textContent = "Tickets";
  const input = document.createElement("input");
  input.id = inputId;
  input.type = "number";
  input.min = "1";
  input.step = "1";
  input.value = "1";
  field.append(label, input);

  const bookable = canBook(event, now);
  const button = document.createElement("button");
  button.type = "button";
  button.className = "btn btn-primary";
  button.textContent = "Book";
  button.disabled = !bookable;
  input.disabled = !bookable;

  button.addEventListener("click", async () => {
    const parsed = parseTicketCount(input.value);
    if (!parsed.ok) {
      showMessage(messageEl, parsed.error);
      return;
    }
    button.disabled = true;
    try {
      await request(`/api/events/${encodeURIComponent(event.id)}/book`, {
        method: "POST",
        body: JSON.stringify({ tickets: parsed.tickets }),
      });
      showMessage(messageEl, "Booking confirmed.", "info");
      await loadEvents();
    } catch (err) {
      showMessage(messageEl, err.message || "Request failed");
      button.disabled = !canBook(event, new Date());
    }
  });

  controls.append(field, button);
  card.append(title, meta, when, details, controls);
  return card;
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  showMessage(messageEl, "");
  try {
    await loadEvents();
  } catch (err) {
    showMessage(messageEl, err.message || "Request failed");
  }
});

clearBtn.addEventListener("click", async () => {
  form.reset();
  showMessage(messageEl, "");
  try {
    await loadEvents();
  } catch (err) {
    showMessage(messageEl, err.message || "Request failed");
  }
});

await mountNav();
try {
  await loadEvents();
} catch (err) {
  showMessage(messageEl, err.message || "Request failed");
}
