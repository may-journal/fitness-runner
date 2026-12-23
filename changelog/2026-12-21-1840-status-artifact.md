### 2026.12.21.1840

> A PR shows its state on one page that updates in place, not in a trail of comments.

- Feat: `fitness status publish <PR> --body-file <file>` keeps a PR's claim, progress and ready notes on one page.
- Feat: `go/pkg/prartifact` publishes, reads and lists the pages on a PR's Artifacts tab, with images and videos.
- Feat: `prartifact.PublishOrComment` edits one marked comment while GitHub refuses artifacts, then points it at the page.
- Feat: `prartifact.Read` finds a page by name and account, and `prartifact.ListAt` lists the pages as they stood for one commit.
