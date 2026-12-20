# Signer API changelog

## Unreleased

- Add `GET /v1/hub-support` (contract 0.15.0): the release and capabilities the signer announced, the coordination hub's support state for it, and the latest verified support policy. Additive; `state` is an open string.
- Update code generation and development tooling without changing HTTP behavior.
- Verify generated artifacts in isolated trees and use immutable compatibility baselines.
- Clarify nullable transaction views.
