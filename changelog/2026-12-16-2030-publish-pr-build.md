### 2026.12.16.2030

> The tag publishes the files the release PR built and tested, and builds nothing.

- Feat: a release PR's CI keeps its tested files under the tree it built, once smoke and every requirement shard pass.
- Feat: the tag finds them by its tree on this repo's release PR branches only, and fails saying why when none passed.
- Feat: `fitness-ci update-release-branch` merges each push to main into the release PR, so its CI reruns.
- Test: 0016.3 to 0016.5 match the trees, read the lookup, rerun the PR and explain a missing build.
- Docs: requirements 0016.3 to 0016.5, and the release gates in `fitness-release`.
