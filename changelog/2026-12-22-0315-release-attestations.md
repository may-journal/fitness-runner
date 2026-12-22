### 2026.12.22.0315

> Anyone can prove a Fitness bundle or installer came from this repo's release workflow at a tagged commit.

- Feat: a new `attest` job attests every bundle and installer before the release publishes them, and only it may sign.
- Feat: `verify-published` runs `gh attestation verify` on each downloaded file, so an unproven file never gets promoted.
- Feat: the Fitness action verifies an attested release's installer before running it, and both checks accept only a release tag's run.
- Docs: the `fitness-install` README shows the one command that verifies a download.
- Test: requirement 0023 proves the attest job alone signs, and that a refused attestation stops both the release and the action.
