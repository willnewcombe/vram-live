# VRAM Live changes

## [3.2 beta](https://github.com/willnewcombe/vram-live/releases/tag/v3.2.0-beta.1)

- Open directly into the normal scan with a native dashboard. Startup at Windows sign-in stays optional and opens in the tray.
- See memory usage, temperature history, scan progress and a map of all 128 held buffers. The hold grows from 1,792 MiB to 2,048 MiB.
- Distinguish new errors in memory already held from errors in fresh memory. A new region inside a hold now prompts an amber warning and an idle recheck while the main evidence holds. Even a clean recheck leaves the warning in place. A fresh allocation error ends the hold.
- Inspect the local HTML report alongside CSV data. If an open ZIP blocks an update, the next snapshot retries it.
- [Upgrade instructions](docs/troubleshooting.md#how-do-i-upgrade-from-31) explain how to switch off the old copy before starting 3.2.

## [3.1 beta](https://github.com/willnewcombe/vram-live/tree/v3.1.0-beta.1)

Windows tray experiment with two-pattern matching, an optional extended check and a fresh scan after a detected wake.
