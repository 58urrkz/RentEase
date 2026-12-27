import assert from "node:assert/strict";
import {
  inspectServices,
  observe,
  deliver,
  notify,
} from "../../scripts/monitor.mjs";
const state = { services: {}, queue: [] };
const tick = (x) => observe(state, x, "fixture");
tick({ app: false });
tick({ app: true });
assert.equal(state.queue.length, 0);
tick({ backup: false });
tick({ backup: false });
tick({ backup: false });
assert.equal(state.queue.length, 1);
const id = state.queue[0].id;
const fake = async (url, options) => {
  assert.equal(options.headers["Idempotency-Key"], id);
  assert.equal(options.redirect, "error");
  assert.deepEqual(Object.keys(JSON.parse(options.body)).sort(), [
    "at",
    "id",
    "project",
    "service",
    "status",
  ]);
  return new Response(null, { status: 503 });
};
await assert.rejects(
  deliver(
    state,
    (e) => notify(e, "https://example.invalid", fake),
    () => {},
  ),
  /Delivery failed/,
);
assert.equal(state.queue[0].id, id);
tick({ docker: false });
tick({ docker: false });
assert(state.services.backup.down);
tick({ docker: true, backup: true });
const restored = JSON.parse(JSON.stringify(state));
const sent = [];
await deliver(
  restored,
  async (e) => sent.push(e.service + " " + e.status),
  () => {},
);
assert.deepEqual(sent, [
  "backup firing",
  "docker firing",
  "docker resolved",
  "backup resolved",
]);
assert.equal(restored.queue.length, 0);
const event = { id, service: "app", status: "resolved" };
const retry = { queue: [event] };
let saved = 0;
await deliver(
  retry,
  (e) =>
    notify(
      e,
      "https://example.invalid",
      async () => new Response(null, { status: 204 }),
    ),
  () => saved++,
);
assert.equal(saved, 1);
assert.equal(retry.queue.length, 0);
assert.throws(() => inspectServices("../outside"));
console.log(
  "Monitor debounce, deduplication, failed delivery retry, recovery order and payload passed",
);
