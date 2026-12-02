// JSON.parse maps JSON numbers onto IEEE-754 doubles, silently rounding an
// integer literal above 2^53-1. The signer contract must remain JS-safe.
// So no contract field may offer an integer a consumer cannot hold exactly:
// every `type: integer` property must be format int32, an enum whose members
// all fit, carry a maximum no greater than MAX_SAFE_INTEGER, or be named in
// the allowlist below with the reason its values cannot reach the bound.
// An allowlist entry whose field is gone is an error, not a note: the list
// must not outlive what it excuses. Runs through `mise run lint:safe-integer`,
// which puts the pinned `yaml` library on NODE_PATH; the contract roots are
// arguments so the red probe can point at a mutated copy.
import { readFileSync, readdirSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const require = createRequire(import.meta.url);
let YAML;
try { YAML = require("yaml"); } catch {
  console.error("safe-integer: the `yaml` library is not reachable — run through `mise run lint:safe-integer`");
  process.exit(1);
}

const MAX_SAFE = 9007199254740991;
const repoRoot = resolve(join(fileURLToPath(import.meta.url), "..", ".."));
const [signerRootArg] = process.argv.slice(2);
const ROOTS = {
  signer: resolve(repoRoot, signerRootArg ?? "signer/contract"),
};

// Grouped rationales; each entry cites one of these.
const WHY = {
  counter: "server-minted monotonic counter; 2^53 increments cannot accrue",
  epoch: "increments once per key rotation",
  threshold: "bounded to at most five participants",
  pager: "page numbers and row counts of this service's own listings",
};

const ALLOWED = {
  signer: {
    "AuditEvent.sequence": WHY.counter,
    "Account.key_epoch": WHY.epoch,
    "Pager.limit": WHY.pager, "Pager.page": WHY.pager, "Pager.total": WHY.pager, "Pager.total_pages": WHY.pager,
    "AccessRule.threshold_k": WHY.threshold,
  },
};

function loadTree(root) {
  const docs = new Map();
  const walk = (dir) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const p = join(dir, entry.name);
      if (entry.isDirectory()) walk(p);
      else if (entry.name.endsWith(".yaml")) docs.set(relative(root, p), YAML.parse(readFileSync(p, "utf8")));
    }
  };
  walk(root);
  return docs;
}

function resolveRef(docs, fromPath, ref) {
  const [file, pointer] = ref.split("#");
  const path = file ? join(dirname(fromPath), file) : fromPath;
  let node = docs.get(path);
  let schemaName;
  const segments = (pointer ?? "").split("/").slice(1)
    .map((seg) => seg.replaceAll("~1", "/").replaceAll("~0", "~"));
  for (const seg of segments) {
    if (!node) return { node: undefined, schemaName };
    node = node[seg];
  }
  // components/schemas/<Name>/...: the canonical key of anything under a named
  // schema is that schema's name -- so one field reached through a dozen
  // response envelopes ($ref chains) is allowlisted once, and an entry cannot
  // rot just because a new envelope started wrapping the same schema.
  if (segments[0] === "components" && segments[1] === "schemas") schemaName = segments[2];
  return { node, schemaName, path };
}

// Collects every integer leaf under a schema node — directly under properties,
// as a oneOf/anyOf alternative or array item of its own, as a map value under
// additionalProperties, anywhere a schema may sit — carrying the property path.
// `filePath` is the file the walk is currently IN (a $ref hands back the
// target's own file, so a chain of references resolves each hop against the
// right directory); crossing a $ref into a named schema re-bases the path on
// that schema's name. Cycle guard is a recursion STACK, not a visited set:
// a node shared by two paths (a YAML anchor aliasing an allowlisted field,
// a $ref reached twice) is validated once per path — removing the node on
// unwind — so one field's exemption can never vouch for its alias.
function collect(docs, filePath, node, base, out, stack) {
  if (!node || typeof node !== "object") return;
  if (stack.has(node)) return;
  stack.add(node);
  const carriesRef = typeof node.$ref === "string";
  if (carriesRef) {
    const { node: target, schemaName, path } = resolveRef(docs, filePath, node.$ref);
    if (!target) {
      out.push({ broken: `${filePath} resolves ${node.$ref} to nothing` });
      stack.delete(node);
      return;
    }
    collect(docs, path, target, schemaName ?? base, out, stack);
  }
  // The integer check and the sibling walk run for plain nodes AND for
  // ref-carriers alike: OpenAPI 3.1 permits schema keywords beside a $ref,
  // so a reference must not hide the properties declared next to it.
  if ((Array.isArray(node.type) ? node.type : [node.type]).includes("integer")) {
    // Ref-carriers included: OpenAPI 3.1 permits `type` beside a $ref, so a
    // node may BOTH delegate to a constraint-only schema and declare itself
    // an integer -- the declaration is a leaf in its own right.
    out.push({ path: base, schema: node });
  }
  if (!carriesRef || Object.keys(node).some((k) => k !== "$ref" && k !== "description")) {
    for (const key of ["allOf", "oneOf", "anyOf"]) {
      if (Array.isArray(node[key])) for (const member of node[key]) collect(docs, filePath, member, base, out, stack);
    }
    if (node.items) collect(docs, filePath, node.items, base, out, stack);
    if (Array.isArray(node.prefixItems)) for (const member of node.prefixItems) collect(docs, filePath, member, base, out, stack);
    for (const schema of Object.values(node.patternProperties ?? {})) collect(docs, filePath, schema, `${base}.*`, out, stack);
    if (node.additionalProperties && typeof node.additionalProperties === "object") {
      collect(docs, filePath, node.additionalProperties, `${base}.*`, out, stack);
    }
    for (const [name, property] of Object.entries(node.properties ?? {})) {
      collect(docs, filePath, property, `${base}.${name}`, out, stack);
    }
  }
  stack.delete(node);
}

// Parameters and inline schemas outside components: a parameter may sit in
// components.parameters or inline on an operation or path item (the resource
// files declare bare operations), and a request body or response may carry
// its schema inline instead of by $ref. Every document is walked for both
// shapes — `components` itself is skipped, its schemas have their own named
// pass — so nothing that can reach the wire steps around the invariant.
function collectDocumentSchemas(doc, docs, filePath, out) {
  const walk = (node, label) => {
    if (!node || typeof node !== "object") return;
    if (Array.isArray(node)) { for (const member of node) walk(member, label); return; }
    if (typeof node.name === "string" && typeof node.in === "string" && node.schema) {
      // A parameter's schema is collected here under the parameter's own key;
      // the generic schema branch below must not double-collect it unnamed.
      collect(docs, filePath, node.schema, `${node.in}.${node.name}`, out, new Set());
      for (const [key, value] of Object.entries(node)) {
        if (key === "schema" || key === "components") continue;
        walk(value, label);
      }
      return;
    }
    const next = typeof node.operationId === "string" ? `op.${node.operationId}` : label;
    if (node.schema) collect(docs, filePath, node.schema, next ?? "inline.schema", out, new Set());
    for (const [key, value] of Object.entries(node)) {
      // components.schemas have their own named pass; components.parameters is
      // this walk's business (the reusable query parameters live there).
      if (key === "schema") continue;
      if (key === "components") {
        // Everything schema-bearing except components.schemas, which has
        // its own named pass: an inline integer inside a reusable response,
        // request body or header reaches the wire exactly like a parameter's.
        for (const category of ["parameters", "responses", "requestBodies", "headers"]) {
          walk(value?.[category] ?? {}, next);
        }
        continue;
      }
      walk(value, next);
    }
  };
  walk(doc, null);
}

// Exemption proves the field's WHOLE declared range is exact in a double:
// int32 by its format, an enum by every member being a safe integer (the
// negative bound included — JS rounds below -2^53+1 too), a bounded field
// by carrying both a minimum and a maximum inside the safe range. A maximum
// alone exempts nothing: without a minimum the range still runs away below.
function exempt(schema) {
  if (schema.format === "int32") return true;
  if (Array.isArray(schema.enum) && schema.enum.length > 0 &&
      schema.enum.every((v) => typeof v === "number" && Number.isSafeInteger(v))) return true;
  if (typeof schema.minimum === "number" && schema.minimum >= -MAX_SAFE &&
      typeof schema.maximum === "number" && schema.maximum <= MAX_SAFE) return true;
  return false;
}

let bad = 0;
for (const [product, root] of Object.entries(ROOTS)) {
  const docs = loadTree(root);
  const leaves = [];
  for (const [filePath, doc] of docs) {
    for (const [name, schema] of Object.entries(doc?.components?.schemas ?? {})) {
      collect(docs, filePath, schema, name, leaves, new Set());
    }
    collectDocumentSchemas(doc, docs, filePath, leaves);
  }
  const seen = new Set();
  const reported = new Set();
  for (const leaf of leaves) {
    if (leaf.broken) {
      console.error(`safe-integer: ${product} ${leaf.broken}`);
      bad += 1;
      continue;
    }
    // Every occurrence is validated on its own: two oneOf alternatives sharing
    // a property name may differ, and whichever the walk met first must not
    // vouch for the other. The seen set serves only the stale-entry check.
    seen.add(leaf.path);
    if (exempt(leaf.schema) || leaf.path in ALLOWED[product]) continue;
    if (!reported.has(leaf.path)) {
      console.error(`safe-integer: ${product} ${leaf.path} is an unbounded integer — make it a decimal string, bound it, or allowlist it with a reason`);
      reported.add(leaf.path);
      bad += 1;
    }
  }
  for (const key of Object.keys(ALLOWED[product])) {
    if (!seen.has(key)) {
      console.error(`safe-integer: ${product} allowlist entry "${key}" matches no integer field — remove it`);
      bad += 1;
    }
  }
}
process.exit(bad === 0 ? 0 : 1);
