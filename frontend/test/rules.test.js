import { test } from "node:test";
import assert from "node:assert/strict";
import { canBook, canCancel, parseTicketCount } from "../js/rules.js";

const now = new Date("2026-06-01T12:00:00.000Z");

test("canBook sold out", () => {
  assert.equal(
    canBook({ seats_available: 0, starts_at: "2026-06-02T12:00:00.000Z" }, now),
    false
  );
});

test("canBook already started", () => {
  assert.equal(
    canBook({ seats_available: 8, starts_at: "2026-06-01T12:00:00.000Z" }, now),
    false
  );
  assert.equal(
    canBook({ seats_available: 8, starts_at: "2026-05-20T12:00:00.000Z" }, now),
    false
  );
});

test("canBook ok", () => {
  assert.equal(
    canBook({ seats_available: 8, starts_at: "2026-06-02T12:00:00.000Z" }, now),
    true
  );
});

test("canCancel confirmed future", () => {
  assert.equal(
    canCancel({ status: "confirmed", starts_at: "2026-06-02T12:00:00.000Z" }, now),
    true
  );
});

test("canCancel cancelled", () => {
  assert.equal(
    canCancel({ status: "cancelled", starts_at: "2026-06-02T12:00:00.000Z" }, now),
    false
  );
});

test("canCancel started", () => {
  assert.equal(
    canCancel({ status: "confirmed", starts_at: "2026-06-01T12:00:00.000Z" }, now),
    false
  );
  assert.equal(
    canCancel({ status: "confirmed", starts_at: "2026-05-20T12:00:00.000Z" }, now),
    false
  );
});

test("parseTicketCount for 2", () => {
  assert.deepEqual(parseTicketCount(2), { ok: true, tickets: 2 });
});

test("parseTicketCount for 0", () => {
  assert.deepEqual(parseTicketCount(0), {
    ok: false,
    error: "tickets must be a whole number of at least 1",
  });
});

test("parseTicketCount for -1", () => {
  assert.deepEqual(parseTicketCount(-1), {
    ok: false,
    error: "tickets must be a whole number of at least 1",
  });
});

test("parseTicketCount for 1.5", () => {
  assert.deepEqual(parseTicketCount(1.5), {
    ok: false,
    error: "tickets must be a whole number of at least 1",
  });
});

test("parseTicketCount for blank", () => {
  assert.deepEqual(parseTicketCount(""), {
    ok: false,
    error: "tickets must be a whole number of at least 1",
  });
});
