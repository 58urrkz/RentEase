import assert from "node:assert/strict";

// Never forward operator credentials to an arbitrary URL from the environment.
const project = process.env.RENT_ACCEPT_PROJECT;
export const isolated = project !== undefined;
export const platformURL = process.env.URL || "http://127.0.0.1:8095";
if (isolated) {
  assert.match(project, /^rentease-accept-[a-f0-9]{24}-platform$/);
  assert.match(platformURL, /^http:\/\/127\.0\.0\.1:\d{4,5}$/);
  const port = Number(new URL(platformURL).port);
  assert(port > 1023 && ![8090, 8092, 8094, 8095].includes(port));
} else {
  assert.equal(platformURL, "http://127.0.0.1:8095");
}
export const platformDB = isolated
  ? project + "-db-1"
  : process.env.RENT_CI_DB === "platform-db"
    ? "platform-db"
    : "rentease-platform-db-1";
