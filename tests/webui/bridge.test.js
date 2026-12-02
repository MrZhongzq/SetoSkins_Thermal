const test = require("node:test");
const assert = require("node:assert/strict");
const path = require("node:path");
const { isAllowedRequest } = require(path.resolve(__dirname, "bridge.js"));

const req = (headers) => ({ headers });

test("bridge accepts same-origin requests from 127.0.0.1", () => {
  assert.equal(isAllowedRequest(req({ host: "127.0.0.1:8765", origin: "http://127.0.0.1:8765" }), 8765), true);
});

test("bridge rejects cross-origin pages", () => {
  assert.equal(isAllowedRequest(req({ host: "127.0.0.1:8765", origin: "https://evil.example" }), 8765), false);
  assert.equal(isAllowedRequest(req({ host: "127.0.0.1:8765", origin: "null" }), 8765), false);
});

test("bridge rejects requests without origin", () => {
  assert.equal(isAllowedRequest(req({ host: "127.0.0.1:8765" }), 8765), false);
});

test("bridge rejects foreign Host (DNS rebinding)", () => {
  assert.equal(isAllowedRequest(req({ host: "evil.example:8765", origin: "http://evil.example:8765" }), 8765), false);
});
