### 2026.12.21.1915

> A reviewer sees a PR's screenshots and videos on the PR, and private app images stay off public hosts.

- Feat: `fitness media publish <PR> <file[=caption]>...` shows images and videos on one screenshots page, which names the commit it was published at.
- Feat: it names each file over GitHub's limit, 10 MB for an image and 100 MB for a video, before any upload.
- Feat: `pr-check` fails a private repo's PR whose body or comments embed an image that anyone can open.
- Feat: `comment-check` fails such an image in a new comment on a private repo's PR, since no comment starts `pr-check`.
