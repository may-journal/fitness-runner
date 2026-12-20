### 2026.12.20.2300

> A bundled run judges a PR, Plan or epic body only when one is given, as each check does alone.

- Fix: a body check runs alone, with nothing on its stdin, while file checks stay in the bundle.
- Fix: pr-structure, plan-structure, epic-structure and pr-closes-issue no longer fail a run that gives no body.
- Fix: `fitness-bundle run` hands its checks an empty stdin once it has read the request.
- Fix: this repo's own `cspell.json` accepts the agent name an older changelog entry holds, which the shared words list dropped.
- Test: requirement tests pinning one check alone, behind a silent proxy too, record the release index without its bundle.
