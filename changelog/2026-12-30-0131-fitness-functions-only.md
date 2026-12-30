### 2026.12.30.0131

> Fitness functions stand on their own names, and the runner tracks no decisions.

- Feat: a check gets no special treatment for an `[ADR issue]` link or an `adr-NNNN` name. A `req-NNNN` check still does.
- Feat: `fitness adr-migrate` deletes a retired check folder that holds only its README, since the runner no longer skips one.
- Refactor: this repo's own checks name no decision in their code, messages or READMEs.
- Fix: three of them fail when they read nothing, as they did before.
