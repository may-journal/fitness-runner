### 2026.12.20.1900

> Fitness downloads its own checks as one bundle and runs them in one process, with nothing to set.

- Feat: once the release index lists a bundle, each install and run downloads it once, verified, not one file per check.
- Feat: `checkVersions` pins the bundle with its `"*"` key, and a pin of one check alone fails, naming the bundle pin.
- Feat: `fitness-check-<name>` links to the bundle, and a major the bundle index lacks installs each check alone.
- Feat: the checks cache in CI saves and restores the bundle under a key naming its version, so a restored bundle downloads nothing.
- Feat: a recorded release index stands for 5 minutes, down from 10, and offline runs still use the last one.
