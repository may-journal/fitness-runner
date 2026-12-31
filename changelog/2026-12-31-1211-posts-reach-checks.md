### 2026.12.31.1211

> A shared check can stop a post to GitHub before it goes out.
>
> It reads the title, the text and the target repo.

- Feat: a check that names `checkkit.PostPath` in `Files` runs in the Claude hook before each post. It reads a typed `Post`.
- Feat: titles sent alone, release notes, merge messages, gists and repo descriptions now reach it too.
- Feat: issue-check, pr-check and comment-check give the same check the same post on GitHub.
- Fix: an installed Claude hook loads its checks, so it judges edits, stops and Bash commands again.
- Fix: a commit moves installed Claude hooks to the release it runs, so they no longer stay on an old one.
