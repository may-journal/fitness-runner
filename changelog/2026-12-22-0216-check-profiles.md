### 2026.12.22.0216

> A check declares its profile, universal or house, and a repo or its org policy picks which profiles run.

- Feat: a check's describe handshake may name its `profile`, and a check that names none is universal.
- Feat: `.fitnessrc.json` and the org policy take a `profiles` list, and a check outside it shows as skipped.
- Feat: `fitness list` and `fitness config` show each check's profile, and a required check outside the profiles, or a misspelled profile, fails the run.
- Feat: a repo may add a profile to the org's, and leaving one out fails the run by name.
- Test: requirements 1397.1 to 1397.3 run a house style check inside and outside the chosen profiles.
