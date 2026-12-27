import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { appendFileSync, mkdirSync, readFileSync } from "node:fs";

const require = createRequire(
  new URL("../../frontend/package.json", import.meta.url),
);
const Ajv = require("ajv/dist/2020");
const document = JSON.parse(
  readFileSync(
    new URL("../../docs/openapi-platform.json", import.meta.url),
    "utf8",
  ),
);
const ajv = new Ajv({ validateFormats: false });
const ids = new Set();
const operations = new Map();
const run = process.env.RENT_CONTRACT_RUN;
if (run) assert(/^[A-Za-z0-9_-]+$/.test(run));
const directory = new URL("../../.local/", import.meta.url);
if (run) mkdirSync(directory, { recursive: true });
const coverage = new URL("contract-" + run + ".txt", directory);
const checked = new Set();
const schemaRoot = "https://rentease.invalid/platform";
// Keep the component reference base intact without treating OpenAPI fields as
// validation keywords. Only referenced JSON schemas are compiled.
ajv.addKeyword("components");
ajv.addSchema(
  { components: { schemas: document.components.schemas } },
  schemaRoot,
);
function compile(schema) {
  if (!schema) return;
  return ajv.compile({
    $id: schemaRoot + "/" + ++sequence,
    ...JSON.parse(JSON.stringify(schema), (key, value) =>
      key === "$ref" ? schemaRoot + value : value,
    ),
  });
}
let sequence = 0;
const problem = compile(
  document.components.responses.Error.content["application/json"].schema,
);
for (const [path, methods] of Object.entries(document.paths)) {
  for (const [method, op] of Object.entries(methods)) {
    assert(op.operationId && !ids.has(op.operationId), path);
    ids.add(op.operationId);
    if (!path.startsWith("/api/v2/")) continue;
    assert(
      op.parameters.some(
        (p) =>
          p.in === "header" &&
          p.name === "X-Rent" &&
          p.required &&
          p.schema.enum[0] === "1",
      ),
      path,
    );
    for (const scheme of op.security.flatMap(Object.keys))
      assert(Object.hasOwn(document.components.securitySchemes, scheme), path);
    const output = op.responses[200].content;
    assert.equal(op.responses.default.$ref, "#/components/responses/Error");
    operations.set(method + " " + path, {
      request: compile(op.requestBody?.content["application/json"]?.schema),
      response: compile(output["application/json"]?.schema),
      media: Object.keys(output),
    });
  }
}

// Never print payloads or headers: they may contain credentials or private data.
function verify(validate, data, label) {
  if (!validate(data)) {
    const error = validate.errors[0];
    throw new Error(label + " " + error.instancePath + " " + error.keyword);
  }
}
export function checkExchange(path, data, response, result) {
  const route =
    (data === null ? "get " : "post ") + "/api/v2/" + path.split("?")[0];
  const contentType = response.headers.get("content-type")?.split(";")[0];
  const requestId = response.headers.get("x-request-id");
  assert(requestId, route);
  if (!response.ok) {
    assert.equal(contentType, "application/json", route);
    verify(problem, result, route + " error");
    assert(result.requestId === requestId, route);
    return;
  }
  const op = operations.get(route);
  assert(op && op.media.includes(contentType), route + " response type");
  if (op.request) verify(op.request, data, route + " request");
  if (op.response) verify(op.response, result, route + " response");
  if (run && !checked.has(route)) {
    // Only normalized, documented method + path. Never save query parameters.
    appendFileSync(coverage, route + "\n");
    checked.add(route);
  }
}

if (process.argv.includes("--coverage")) {
  assert(
    run,
    "Set RENT_CONTRACT_RUN to the same unique value for the entire test run",
  );
  const hits = new Set(readFileSync(coverage, "utf8").trim().split(/\r?\n/));
  const missing = [...operations.keys()].filter((route) => !hits.has(route));
  assert.deepEqual(
    missing,
    [],
    "Missing successful API checks: " + missing.join(", "),
  );
  console.log(
    "Checked successful exchanges for all " +
      operations.size +
      " platform API operations.",
  );
}
