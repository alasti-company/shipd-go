// Regenerates testdata/nested-flags.json with the TypeScript reference evaluator.
// Export packages/core/src from alasti-company/useshipd.com, then run with Node 23.6+:
//   SHIPD_CORE_SRC=/absolute/path/to/packages/core/src node scripts/generate-nested-flags.mjs
// Expected values come from @shipd/core; the Go tests consume the JSON without Node.
import { register } from "node:module";
import { writeFileSync } from "node:fs";
import { pathToFileURL } from "node:url";

const source = process.env.SHIPD_CORE_SRC;
if (!source) throw new Error("Set SHIPD_CORE_SRC to the @shipd/core src directory");
// The core sources use extensionless relative imports; resolve them to .ts files.
register(
  "data:text/javascript," +
    encodeURIComponent(`export async function resolve(specifier, context, next) {
  if (specifier.startsWith(".") && !/\\.[cm]?[jt]s$/.test(specifier)) specifier += ".ts";
  return next(specifier, context);
}`),
);
const core = pathToFileURL(source.replace(/\/?$/, "/"));
const { evaluateFlagFromSnapshot } = await import(new URL("evaluate.ts", core));
const { buildFlagSnapshot, parseSnapshotStrict } = await import(new URL("snapshot.ts", core));

const usOnly = { kind: "attribute", attribute: "country", operator: "eq", value: "US" };
const beta = { kind: "attribute", attribute: "beta", operator: "eq", value: true };
const bool = (key, fields = {}) => ({
  key,
  type: "boolean",
  enabled: true,
  version: 1,
  rules: [],
  fallthrough: { kind: "boolean", value: true },
  ...fields,
});
const usGate = (key, fields = {}) =>
  bool(key, {
    rules: [{ id: "us", conditions: [usOnly], serve: { kind: "boolean", value: true } }],
    fallthrough: { kind: "boolean", value: false },
    default: false,
    ...fields,
  });
const paymentMethods = (parent, fields = {}) => ({
  key: `${parent}:payment-methods`,
  type: "variant",
  variants: ["new", "old"],
  enabled: true,
  version: 1,
  rules: [{ id: "beta", conditions: [beta], serve: { kind: "variant", value: "new" } }],
  fallthrough: { kind: "variant", value: "old" },
  default: "new",
  parent: { key: parent, matrix: { false: "old", true: "new" } },
  ...fields,
});
const search = (key, fields = {}) => ({
  key,
  type: "variant",
  variants: ["control", "semantic"],
  enabled: true,
  version: 1,
  rules: [{ id: "us", conditions: [usOnly], serve: { kind: "variant", value: "semantic" } }],
  fallthrough: { kind: "variant", value: "control" },
  default: "control",
  ...fields,
});
const limit = (parent, fields = {}) => ({
  key: `${parent}:limit`,
  type: "number",
  enabled: true,
  version: 1,
  rules: [],
  fallthrough: { kind: "number", value: 10 },
  default: 1,
  parent: { key: parent, matrix: { control: 10, semantic: 50 } },
  ...fields,
});

const flags = [
  // The funnel, with a grandchild, a child that is off, and a child without a matrix.
  usGate("checkout"),
  paymentMethods("checkout"),
  bool("checkout:payment-methods:apple-pay", {
    parent: { key: "checkout:payment-methods", matrix: { new: true, old: false } },
    fallthrough: { kind: "boolean", value: false },
    rules: [{ id: "beta", conditions: [beta], serve: { kind: "boolean", value: true } }],
  }),
  bool("checkout:payment-methods:apple-pay:wallet", {
    parent: { key: "checkout:payment-methods:apple-pay" },
  }),
  paymentMethods("checkout", { key: "checkout:payment-methods-off", enabled: false }),
  bool("checkout:express", { parent: { key: "checkout" }, default: false }),
  bool("checkout:express-default-on", { parent: { key: "checkout" }, default: true }),
  // A parent that is off passes nobody, whatever its default.
  usGate("off-checkout", { enabled: false }),
  paymentMethods("off-checkout"),
  usGate("off-checkout-on", { enabled: false, default: true }),
  paymentMethods("off-checkout-on"),
  // Variant, number, and JSON parents pass whenever they are on.
  search("search"),
  limit("search"),
  limit("search", { key: "search:limit-off", enabled: false }),
  bool("search:semantic-only", { parent: { key: "search", matrix: { control: false } } }),
  search("search-off", { enabled: false }),
  limit("search-off"),
  search("search-weighted", {
    rules: [],
    default: "semantic",
    fallthrough: {
      kind: "weighted",
      variations: [
        { weight: 50, serve: { kind: "variant", value: "control" } },
        { weight: 50, serve: { kind: "variant", value: "semantic" } },
      ],
    },
  }),
  limit("search-weighted"),
  {
    key: "page-size",
    type: "number",
    enabled: true,
    version: 1,
    rules: [{ id: "us", conditions: [usOnly], serve: { kind: "number", value: 0 } }],
    fallthrough: { kind: "number", value: 25 },
  },
  bool("page-size:infinite", { parent: { key: "page-size" } }),
  {
    key: "theme",
    type: "json",
    enabled: true,
    version: 1,
    rules: [],
    fallthrough: { kind: "json", value: { dark: false } },
  },
  {
    key: "theme:accent",
    type: "json",
    enabled: true,
    version: 1,
    rules: [{ id: "us", conditions: [usOnly], serve: { kind: "json", value: { color: "red" } } }],
    fallthrough: { kind: "json", value: null },
    default: { color: "blue" },
    parent: { key: "theme" },
  },
  // A boolean parent whose weighted rollout needs a user ID.
  bool("rollout", {
    fallthrough: {
      kind: "weighted",
      variations: [
        { weight: 50, serve: { kind: "boolean", value: true } },
        { weight: 50, serve: { kind: "boolean", value: false } },
      ],
    },
  }),
  bool("rollout:child", { parent: { key: "rollout", matrix: { false: false, true: true } } }),
  // Fail closed: missing parents and cycles.
  bool("gone:child", { parent: { key: "gone", matrix: { false: false, true: true } } }),
  bool("loop-a", { parent: { key: "loop-b", matrix: { true: true } } }),
  bool("loop-b", { parent: { key: "loop-a", matrix: { false: true } } }),
  bool("self", { parent: { key: "self", matrix: { false: true, true: true } } }),
  // Chains longer than the evaluator's dependency depth.
  ...Array.from({ length: 40 }, (_, depth) =>
    bool(`deep${depth}`, depth === 0 ? {} : { parent: { key: `deep${depth - 1}` } }),
  ),
];

const snapshot = JSON.parse(
  JSON.stringify(
    buildFlagSnapshot({
      projectId: "project",
      environmentId: "env",
      environmentKey: "dev",
      version: 7,
      generatedAt: new Date(0).toISOString(),
      flags,
    }),
  ),
);
if (parseSnapshotStrict(snapshot).kind !== "ok") throw new Error("fixture snapshot is malformed");
if (Object.keys(snapshot.flags).length !== flags.length) throw new Error("a fixture flag was dropped");

const contexts = {
  us: { userId: "user-1", attributes: { country: "US" } },
  ca: { userId: "user-1", attributes: { country: "CA" } },
  "us-beta": { userId: "user-2", attributes: { country: "US", beta: true } },
  "ca-beta": { userId: "user-2", attributes: { country: "CA", beta: true } },
  anonymous: { attributes: { country: "US" } },
  ...Object.fromEntries(
    Array.from({ length: 6 }, (_, i) => [`user-${i + 3}`, { userId: `user-${i + 3}` }]),
  ),
};
const cases = [];
for (const key of [...Object.keys(snapshot.flags).sort(), "missing:child"]) {
  for (const [name, context] of Object.entries(contexts)) {
    const { serve, reason, ruleId } = evaluateFlagFromSnapshot(snapshot, key, context);
    cases.push({ name: `${key} ${name}`, key, context, expected: { serve, reason, ruleId } });
  }
}

// Wire validation: whether the strict parser accepts each parent on a variant flag.
const wire = [
  ["matrix", { key: "checkout", matrix: { false: "old", true: "new" } }],
  ["no matrix", { key: "checkout" }],
  ["null matrix", { key: "checkout", matrix: null }],
  ["empty matrix", { key: "checkout", matrix: {} }],
  ["extra fields", { key: "checkout", note: 1 }],
  ["null parent", null],
  ["string parent", "checkout"],
  ["empty key", { key: "" }],
  ["blank key", { key: "  " }],
  ["reserved key", { key: "__proto__" }],
  ["numeric key", { key: 1 }],
  ["array matrix", { key: "checkout", matrix: ["old"] }],
  ["unknown variant", { key: "checkout", matrix: { true: "unknown" } }],
  ["wrong value type", { key: "checkout", matrix: { true: true } }],
  ["reserved matrix key", JSON.parse('{"key":"checkout","matrix":{"__proto__":"old"}}')],
].map(([name, parent]) => {
  const raw = structuredClone(snapshot);
  raw.flags["checkout:payment-methods"].parent = parent;
  return { name, parent, valid: parseSnapshotStrict(raw).kind === "ok" };
});

// One case per line keeps the fixture small and its diffs readable.
const lines = (items) => items.map((item) => "    " + JSON.stringify(item)).join(",\n");
writeFileSync(
  new URL("../testdata/nested-flags.json", import.meta.url),
  `{\n  "snapshot": ${JSON.stringify(snapshot, null, 2).replaceAll("\n", "\n  ")},\n` +
    `  "cases": [\n${lines(cases)}\n  ],\n  "wire": [\n${lines(wire)}\n  ]\n}\n`,
);
console.log(`Wrote ${cases.length} evaluation cases and ${wire.length} wire cases`);
