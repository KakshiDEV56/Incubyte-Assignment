export function canBook(event, now) {
  if (!event) {
    return false;
  }
  if (Number(event.seats_available) === 0) {
    return false;
  }
  const startsAt = new Date(event.starts_at).getTime();
  const current = now instanceof Date ? now.getTime() : new Date(now).getTime();
  return startsAt > current;
}

export function canCancel(booking, now) {
  if (!booking || booking.status !== "confirmed") {
    return false;
  }
  const startsAt = new Date(booking.starts_at).getTime();
  const current = now instanceof Date ? now.getTime() : new Date(now).getTime();
  return startsAt > current;
}

export function parseTicketCount(value) {
  const error = "tickets must be a whole number of at least 1";
  if (value === null || value === undefined) {
    return { ok: false, error };
  }
  if (typeof value === "string" && value.trim() === "") {
    return { ok: false, error };
  }
  const n = typeof value === "number" ? value : Number(String(value).trim());
  if (!Number.isFinite(n) || !Number.isInteger(n) || n < 1) {
    return { ok: false, error };
  }
  return { ok: true, tickets: n };
}
