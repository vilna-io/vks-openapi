// Numeric-safety probes reject unbounded integers, dropped bounds, and stale
// allowlist entries. They cover composed variants, reference chains, aliases,
// inline parameters/responses, unsafe enums, and incomplete bounds.
// Probes mutate temporary copies, never the source tree.
import { spawnSync } from "node:child_process";
import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { tmpdir } from "node:os";
import { fileURLToPath } from "node:url";

const scriptsDir = fileURLToPath(new URL(".", import.meta.url));
const repoRoot = resolve(scriptsDir, "..");
const check = (signerRoot) =>
  spawnSync(process.execPath, [join(scriptsDir, "safe-integer.mjs"), signerRoot], { encoding: "utf8" });

let failures = 0;
// Each probe copies the signer tree, mutates the copy through `prepare` and
// requires the check to go red NAMING itself. Literal replaces refuse to run
// silently -- a no-op anchor (the file's wording moved) is itself a probe
// failure, not a green tick -- and are whole-line blocks: a regex slicing from
// the middle of an indented line leaves orphaned indentation behind and the
// YAML parser dies before the check can name anything.
const expectRedAt = (name, prepare) => {
  const dir = mkdtempSync(join(tmpdir(), "safe-integer-"));
  try {
    cpSync(join(repoRoot, "signer", "contract"), join(dir, "contract"), { recursive: true });
    prepare(join(dir, "contract"));
    const r = check(join(dir, "contract"));
    if (r.status === 0) { console.error(`probe "${name}" stayed green`); failures += 1; return; }
    if (!/safe-integer/.test(r.stdout + r.stderr)) {
      console.error(`probe "${name}" failed without naming itself; output was:\n${r.stdout}${r.stderr}`);
      failures += 1; return;
    }
    console.log(`probe "${name}" red as required`);
  } finally { rmSync(dir, { recursive: true, force: true }); }
};
const expectRed = (name, file, from, to) =>
  expectRedAt(name, (root) => {
    const p = join(root, file);
    const before = readFileSync(p, "utf8");
    if (!before.includes(from)) { throw new Error(`anchor not found in ${file} — update the literal`); }
    writeFileSync(p, before.replace(from, to));
  });
const guarded = (name, run) => {
  try { run(); } catch (e) { console.error(`probe "${name}": ${e.message}`); failures += 1; }
};

// 1. a new unbounded integer appears (Account gains a hostile counter)
guarded("unbounded integer", () => expectRed("unbounded integer", "schemas/account/account.yaml",
  "      properties:\n",
  "      properties:\n        hostile_counter:\n          type: integer\n          format: int64\n"));
// 2. a maximum silently drops (max_accounts: bounded -> unbounded)
guarded("maximum dropped", () => expectRed("maximum dropped", "schemas/settings/settings.yaml",
  "          maximum: 1000000\n", ""));
// 3. the allowlist names a field the tree no longer carries (Pager.total goes)
guarded("stale allowlist entry", () => expectRed("stale allowlist entry", "schemas/common/pager.yaml",
  "        total:\n          type: integer\n          format: int64\n          minimum: 0\n", ""));
// 4. an integer as a oneOf alternative of its own (not under properties)
guarded("integer oneOf alternative", () => expectRed("integer oneOf alternative", "schemas/account/account.yaml",
  "      properties:\n",
  "      properties:\n        hostile_choice:\n          oneOf:\n            - type: integer\n              format: int64\n            - type: string\n"));
// 5. two variants sharing a property name: the first bounded must not vouch
//    for the second (whichever the walk meets first)
guarded("variant vouching", () => expectRed("variant vouching", "schemas/account/account.yaml",
  "      properties:\n",
  "      properties:\n        hostile_dual:\n          oneOf:\n            - type: object\n              properties:\n                v:\n                  type: integer\n                  format: int32\n            - type: object\n              properties:\n                v:\n                  type: integer\n                  format: int64\n"));
// 6. an unbounded integer reached through a CHAIN of file references: the
//    second hop must resolve against the file that named it, not the first
guarded("reference chain", () => expectRedAt("reference chain", (root) => {
  writeFileSync(join(root, "schemas", "account", "hostile_outer.yaml"), [
    "components:",
    "  schemas:",
    "    HostileOuter:",
    "      type: object",
    "      properties:",
    "        hidden:",
    '          $ref: "./hostile_inner.yaml#/components/schemas/HostileInner"',
    "",
  ].join("\n"));
  writeFileSync(join(root, "schemas", "account", "hostile_inner.yaml"), [
    "components:",
    "  schemas:",
    "    HostileInner:",
    "      type: integer",
    "      format: int64",
    "",
  ].join("\n"));
  const p = join(root, "schemas", "account", "account.yaml");
  writeFileSync(p, readFileSync(p, "utf8").replace(
    "      properties:\n",
    '      properties:\n        hostile_deep:\n          $ref: "./hostile_outer.yaml#/components/schemas/HostileOuter"\n'));
}));
// 7. an inline query parameter on an operation (not components.parameters)
guarded("inline operation parameter", () => expectRed("inline operation parameter", "resources/accounts.yaml",
  "  parameters:\n",
  "  parameters:\n    - name: hostile_cursor\n      in: query\n      schema:\n        type: integer\n        format: int64\n"));
// 8. an enum member outside the safe range (the negative bound included)
guarded("unsafe enum member", () => expectRed("unsafe enum member", "schemas/account/account.yaml",
  "      properties:\n",
  "      properties:\n        hostile_code:\n          type: integer\n          enum: [-9007199254740993]\n"));
// 9. a maximum without a minimum exempts nothing: the range runs away below
guarded("maximum without minimum", () => expectRed("maximum without minimum", "schemas/account/account.yaml",
  "      properties:\n",
  "      properties:\n        hostile_clamp:\n          type: integer\n          maximum: 100\n"));
// 10. a YAML alias of an allowlisted field is its own field: the shared node
//     must not inherit key_epoch's exemption, whichever order the walk meets
//     (round 2, alias finding -- probes for both visitation orders)
const aliasProbe = (name) => expectRedAt(name, (root) => {
  const p = join(root, "schemas", "account", "account.yaml");
  const before = readFileSync(p, "utf8");
  const anchored = before.replace(
    "        key_epoch:\n          type: integer\n",
    "        key_epoch: &epoch\n          type: integer\n");
  if (anchored === before) { throw new Error("key_epoch anchor not found"); }
  writeFileSync(p, anchored.concat("        hostile_alias: *epoch\n"));
});
// YAML requires the anchor before the alias, so only one document order
// exists; the walk-order half of the finding is covered by the stack guard
// itself (the shared node is re-validated per path).
guarded("alias of an allowlisted field", () => aliasProbe("alias of an allowlisted field", false));
// 11. a nullable integer rides a type ARRAY (OpenAPI 3.1): [integer, "null"]
guarded("nullable type array", () => expectRed("nullable type array", "schemas/account/account.yaml",
  "      properties:\n",
  '      properties:\n        hostile_nullable:\n          type: [integer, "null"]\n          format: int64\n'));
// 12. an integer-valued map under additionalProperties
guarded("integer map values", () => expectRed("integer map values", "schemas/account/account.yaml",
  "      properties:\n",
  "      properties:\n        hostile_map:\n          type: object\n          additionalProperties:\n            type: integer\n            format: int64\n"));
// 13. an inline response schema on an operation, not a components $ref
guarded("inline response schema", () => expectRedAt("inline response schema", (root) => {
  const p = join(root, "resources", "accounts.yaml");
  const before = readFileSync(p, "utf8");
  const refLine = '          schema:\n            $ref: "../schemas/account/list_accounts_response.yaml#/components/schemas/ListAccountsResponse"\n';
  if (!before.includes(refLine)) { throw new Error("accounts 200 schema ref not found"); }
  writeFileSync(p, before.replace(refLine,
    '            schema:\n              type: object\n              properties:\n                hostile_inline:\n                  type: integer\n                  format: int64\n'));
}));

// 14. an inline integer inside a REUSABLE response component reaches the
//     wire like a parameter's schema -- components.responses is walked
guarded("reusable response schema", () => expectRedAt("reusable response schema", (root) => {
  const p = join(root, "responses", "problems", "problem.yaml");
  const before = readFileSync(p, "utf8");
  const refLine = '            $ref: "../../schemas/common/problems/problem.yaml#/components/schemas/Problem"\n';
  if (!before.includes(refLine)) { throw new Error("problem response ref not found"); }
  writeFileSync(p, before.replace(refLine,
    '            type: object\n            properties:\n              hostile_code:\n                type: integer\n                format: int64\n'));
}));
// 15. schema keywords SIBLING to a $ref: the reference must not hide the
//     property declared beside it
guarded("ref siblings", () => expectRedAt("ref siblings", (root) => {
  const p = join(root, "schemas", "account", "account.yaml");
  const before = readFileSync(p, "utf8");
  writeFileSync(p, before.replace(
    "      properties:\n",
    '      properties:\n        hostile_sibling:\n          $ref: "#/components/schemas/Account"\n          properties:\n            extra:\n              type: integer\n              format: int64\n'));
}));

// 16. `type: integer` declared BESIDE a \$ref (OpenAPI 3.1 siblings): the
//     node's own declaration is a leaf even though it also delegates
guarded("integer beside a ref", () => expectRedAt("integer beside a ref", (root) => {
  writeFileSync(join(root, "schemas", "account", "hostile_constraint.yaml"), [
    "components:",
    "  schemas:",
    "    HostileConstraint:",
    "      minimum: 0",
    "",
  ].join("\n"));
  const p = join(root, "schemas", "account", "account.yaml");
  writeFileSync(p, readFileSync(p, "utf8").replace(
    "      properties:\n",
    '      properties:\n        hostile_typed_ref:\n          $ref: "./hostile_constraint.yaml#/components/schemas/HostileConstraint"\n          type: integer\n          format: int64\n'));
}));

// The real trees must be green right now (with the transient entries O2/O3 remove).
const clean = check(join(repoRoot, "signer", "contract"));
if (clean.status !== 0) { console.error("real trees are not green:\n" + clean.stdout + clean.stderr); failures += 1; }
process.exit(failures === 0 ? 0 : 1);
