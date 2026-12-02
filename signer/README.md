# Signer HTTP contract

OpenAPI 3.1 sources for signer management, sessions, approval, and status.

## Sources and generation

- `contract/internal.spec.yaml` → `internal.gen.yaml` → `oas/` via ogen.
- `contract/public.spec.yaml` → `public.gen.yaml` → browser clients in their owning projects.
- Shared resources and schemas live under `contract/`.
- `contract/VERSION` stamps both bundles; `CHANGELOG.md` records contract changes.

From the repository root, run `mise run generate`, then `mise run verify`.
From this directory, `mise run generate`, `mise run verify`, `mise run lint`,
and `mise run test` operate on the signer product. `check` also runs the
compatibility gate; set `BASELINE_REF` to the immutable comparison commit.
Generated verification runs in isolation and does not restore or overwrite
concurrent edits in the contributor checkout.

## Authentication and errors

Session creation is unauthenticated. Other operations require the declared
bearer authentication, including session continuation during activation or
TOTP setup/verification. The session-flow variants describe which action is
permitted next; a bearer token alone does not imply an authenticated flow.
Role, session-state and approval constraints remain operation-specific.

Problem responses use the declared error vocabulary. Request records reject
unknown fields where specified; extensible response records allow future
fields. Preserve required fields, nullable values, decimal-string numeric
representations, and issuance-only credentials when changing schemas.

Pairing, invitation, vault, account, transaction and audit projections are
signer-facing resources. Pairing routes remain part of this contract.
Internal and public bundles are generation surfaces, not different products.

## Compatibility policy

Before 1.0, changed or breaking surfaces require a minor bump, and unchanged
surfaces forbid a bump. At 1.0 and later, breaking changes require a major,
nonbreaking changes a minor, and unchanged surfaces permit patch changes.
`RENUMBERED_FROM` is an explicit unchanged-surface renumbering mechanism,
not a bypass for contract changes. Git and OpenAPI diff errors fail closed.
