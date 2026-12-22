### 2026.12.22.0530

> An org freezes the engine its hooks run, so a new release reaches developers only when the org moves the pin.

- Feat: `.fitnessrc.json` takes `engineVersion`: `latest`, the default, a major such as `v1`, or an exact release.
- Feat: each git hook installs the pinned engine, and `fitness-install --version v1` runs the newest release of that major.
- Docs: `fitness docs config` and `fitness docs hooks` describe the key.
- Test: requirement 0005.1 pins an exact engine, which never asks for the latest, and a major behind a newer one.
