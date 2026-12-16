### 2026.12.16.1700

> A check download that GitHub answers with a 5xx is tried again before the run gives up on it.

- Fix: the check release index read goes through `checkkit.Retry`, trying again after what `checkkit.Transient` names.
- Fix: check and bundle downloads and checksum reads go through the same retry.
- Fix: a 4xx fails at once; a timeout or an unanswered index read is not tried again, so hooks stay quick.
- Test: 0002.8 serves a check whose first download answers 504, then 404.
