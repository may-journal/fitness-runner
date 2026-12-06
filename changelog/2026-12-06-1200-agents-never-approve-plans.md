### 2026.12.06.1200

> Agents can't approve their own Plans: the pre-push gate counts only a person's approval who is not the one pushing.

- Fix: the pre-push gate never counts a Plan approval by a bot, by user type `Bot` or a `[bot]` login.
- Fix: it never counts one by the account pushing, the gh login or git's identity, even when `planApprovers` lists it.
- Feat: a refused push says agents can't approve their own Plans and the owner must approve.
- Chore: this repo's `planApprovers` lists only the owner.
- Test: 0005.4 proves a bot's or the pusher's approval is refused, and the owner's or another listed person's passes.
