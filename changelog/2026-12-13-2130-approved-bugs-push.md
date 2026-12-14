### 2026.12.13.2130

> A Bug the owner approved can be pushed against, and a refused push says why.

- Fix: the pre-push gate counts an approval on an issue labelled `Plan` or `Bug`; Research stays out.
- Fix: a label matches in any case, so `bug` counts as `Bug`.
- Feat: a refused push names each closed issue's own reason, such as its label or no approver's comment.
- Feat: it also names an approval made only by a bot or the account pushing.
- Test: 0005.4 proves an approved Bug passes and each reason prints its own line.
