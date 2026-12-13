import {
  formatLocal,
  formatPrice,
  getMe,
  request,
  showMessage,
  toDatetimeLocal,
  toRfc3339Utc,
} from "./api.js";
import { mountNav } from "./nav.js";

const messageEl = document.getElementById("page-message");
const deniedEl = document.getElementById("admin-denied");
const panelEl = document.getElementById("admin-panel");
const listEl = document.getElementById("admin-event-list");
const createForm = document.getElementById("create-form");

function eventPayload(fields) {
  return {
    event_code: fields.event_code.value.trim(),
    name: fields.name.value.trim(),
    venue: fields.venue.value.trim(),
    category: fields.category.value,
    starts_at: toRfc3339Utc(fields.starts_at.value),
    ticket_price: Number(fields.ticket_price.value),
    seats_available: Number(fields.seats_available.value),
  };
}

async function loadEvents() {
  const events = await request("/api/events", { method: "GET" });
  renderEvents(Array.isArray(events) ? events : []);
}

function renderEvents(events) {
  listEl.replaceChildren();
  if (events.length === 0) {
    const empty = document.createElement("p");
    empty.className = "muted";
    empty.textContent = "No upcoming events.";
    listEl.append(empty);
    return;
  }
  for (const event of events) {
    listEl.append(renderEvent(event));
  }
}

function labeledInput(id, labelText, type, value) {
  const field = document.createElement("div");
  field.className = "field";
  const label = document.createElement("label");
  label.setAttribute("for", id);
  label.textContent = labelText;
  const input = document.createElement("input");
  input.id = id;
  input.type = type;
  input.value = value ?? "";
  field.append(label, input);
  return { field, input };
}

function renderEvent(event) {
  const card = document.createElement("article");
  card.className = "card";

  const summary = document.createElement("p");
  summary.className = "event-meta";
  summary.textContent = `${event.event_code} · ${formatLocal(event.starts_at)} · ${formatPrice(event.ticket_price)} · ${event.seats_available} seats`;

  const grid = document.createElement("div");
  grid.className = "admin-grid";

  const code = labeledInput(`edit-code-${event.id}`, "Event code", "text", event.event_code);
  const name = labeledInput(`edit-name-${event.id}`, "Name", "text", event.name);
  const venue = labeledInput(`edit-venue-${event.id}`, "Venue", "text", event.venue);

  const categoryField = document.createElement("div");
  categoryField.className = "field";
  const categoryLabel = document.createElement("label");
  const categoryId = `edit-category-${event.id}`;
  categoryLabel.setAttribute("for", categoryId);
  categoryLabel.textContent = "Category";
  const category = document.createElement("select");
  category.id = categoryId;
  for (const value of ["concert", "conference", "sports", "theatre"]) {
    const option = document.createElement("option");
    option.value = value;
    option.textContent = value;
    if (value === event.category) {
      option.selected = true;
    }
    category.append(option);
  }
  categoryField.append(categoryLabel, category);

  const starts = labeledInput(
    `edit-starts-${event.id}`,
    "Starts at",
    "datetime-local",
    toDatetimeLocal(event.starts_at)
  );
  const price = labeledInput(`edit-price-${event.id}`, "Ticket price", "number", event.ticket_price);
  price.input.min = "0";
  price.input.step = "0.01";
  const seats = labeledInput(
    `edit-seats-${event.id}`,
    "Seats available",
    "number",
    event.seats_available
  );
  seats.input.min = "0";
  seats.input.step = "1";

  grid.append(code.field, name.field, venue.field, categoryField, starts.field, price.field, seats.field);

  const actions = document.createElement("div");
  actions.className = "admin-actions";

  const save = document.createElement("button");
  save.type = "button";
  save.className = "btn btn-primary";
  save.textContent = "Save";
  save.addEventListener("click", async () => {
    try {
      await request(`/api/events/${encodeURIComponent(event.id)}`, {
        method: "PUT",
        body: JSON.stringify(
          eventPayload({
            event_code: code.input,
            name: name.input,
            venue: venue.input,
            category,
            starts_at: starts.input,
            ticket_price: price.input,
            seats_available: seats.input,
          })
        ),
      });
      showMessage(messageEl, "Event saved.", "info");
      await loadEvents();
    } catch (err) {
      showMessage(messageEl, err.message || "Request failed");
    }
  });

  const remove = document.createElement("button");
  remove.type = "button";
  remove.className = "btn btn-danger";
  remove.textContent = "Delete";
  remove.addEventListener("click", async () => {
    try {
      await request(`/api/events/${encodeURIComponent(event.id)}`, { method: "DELETE" });
      showMessage(messageEl, "Event deleted.", "info");
      await loadEvents();
    } catch (err) {
      showMessage(messageEl, err.message || "Request failed");
    }
  });

  actions.append(save, remove);

  const addSeats = document.createElement("div");
  addSeats.className = "add-seats";
  const seatsToAdd = labeledInput(`add-seats-${event.id}`, "Add seats", "number", "1");
  seatsToAdd.input.min = "1";
  seatsToAdd.input.step = "1";
  const addBtn = document.createElement("button");
  addBtn.type = "button";
  addBtn.className = "btn btn-secondary";
  addBtn.textContent = "Add seats";
  addBtn.addEventListener("click", async () => {
    const seatsValue = Number(seatsToAdd.input.value);
    try {
      await request(`/api/events/${encodeURIComponent(event.id)}/add-seats`, {
        method: "POST",
        body: JSON.stringify({ seats: seatsValue }),
      });
      showMessage(messageEl, "Seats added.", "info");
      await loadEvents();
    } catch (err) {
      showMessage(messageEl, err.message || "Request failed");
    }
  });
  addSeats.append(seatsToAdd.field, addBtn);

  card.append(summary, grid, actions, addSeats);
  return card;
}

createForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  try {
    await request("/api/events", {
      method: "POST",
      body: JSON.stringify(
        eventPayload({
          event_code: document.getElementById("create-code"),
          name: document.getElementById("create-name"),
          venue: document.getElementById("create-venue"),
          category: document.getElementById("create-category"),
          starts_at: document.getElementById("create-starts"),
          ticket_price: document.getElementById("create-price"),
          seats_available: document.getElementById("create-seats"),
        })
      ),
    });
    createForm.reset();
    showMessage(messageEl, "Event created.", "info");
    await loadEvents();
  } catch (err) {
    showMessage(messageEl, err.message || "Request failed");
  }
});

await mountNav();
const user = await getMe();
if (!user) {
  window.location.href = "/login.html";
} else if (user.role !== "admin") {
  deniedEl.hidden = false;
} else {
  panelEl.hidden = false;
  try {
    await loadEvents();
  } catch (err) {
    showMessage(messageEl, err.message || "Request failed");
  }
}
