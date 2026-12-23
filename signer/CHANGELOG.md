# Signer API changelog

## Unreleased

- Invitations become their own resource (contract 0.16.0). An `Invitation` names one vault version: it has its own `invitation_id` and a `kind`, `vault` for the first version of a vault (its id stays the vault's id) or `replacement` for a later version, with its depth, hash, previous hash, seats and their previous holders, removed participants, warnings, the number of accounts that would lose signing (their ids only when one invitation is returned, not in list items), this signer's decision and the hub's expiry notice. `kind`, `state`, `decision` and the warning `kind` are open strings. `GET /invitations` lists both kinds, newest first by default, filtered by `state`, and sorts by `received_at` or `expires_at`.
- Accepting a later vault version requires the managers' confirmations in an `AcceptInvitationRequest`: the version hash, the new holders, exactly the removed participants and exactly the accounts that would lose signing. Accepting a first version needs no body. An acceptance cannot be taken back.
- Revoking an acceptance is refused with 409 `vault.restored_from_backup` while the vault carries the restored-from-backup mark.
- Rejecting an invitation is refused with `vault.restored_from_backup` while the vault carries the restored-from-backup mark, and with `invitation.not_pending` when this signer already accepted the version: such an acceptance can only be revoked.
- Add `POST /invitations/{invitation_id}/actions/revoke`: revoke an acceptance of a version that cannot become final, after the hub's expiry notice and from `revocable_from` on, with a required confirmation that the other administrators were consulted.
- Add `POST /vaults/{vault_id}/actions/confirm-removal`: the owner records that this signer leaves the vault with the version whose hash they enter.
- `Vault` shows the depth and hash of this signer's current version, its own seat, `membership` (an open string: `member`, `replaced`), whether a replacement is in progress, a version conflict, the restored-from-backup mark, the removal record and the removal offers. `VaultParticipant` gains `seat`. The `VaultState` values are unchanged.
- New problem codes: `invitation.not_found`, `invitation.not_pending`, `invitation.expired`, `invitation.withdrawn`, `invitation.sibling_live`, `invitation.marks_missing`, `invitation.accounts_unconfirmed`, `invitation.revocation_not_allowed`, `vault.restored_from_backup`, `vault.removal_not_allowed`.
- Breaking: the invitation routes return `Invitation` instead of `Vault`, `ListInvitationsResponse` lists `Invitation` items, `invitationSort` no longer offers `state` or `-state` (the invitation state is an open string), and `Vault` and `VaultParticipant` have new required fields.
- Add `GET /v1/hub-support` (contract 0.15.0): the release and capabilities the signer announced, the coordination hub's support state for it, and the latest verified support policy. Additive; `state` is an open string. `state` is `unknown` both before the first answer and for a state the signer does not recognize; `observed_at` tells them apart.
- Update code generation and development tooling without changing HTTP behavior.
- Verify generated artifacts in isolated trees and use immutable compatibility baselines.
- Clarify nullable transaction views.
