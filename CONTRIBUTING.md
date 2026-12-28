# Contributing to VRAM Live

Spotted a confusing warning, a missing step or a bug? A few sentences in **Issues** can help, even if you never write code.

## Share what you saw

Check the [getting started guide](README.md), [status guide](docs/status-guide.md) and [troubleshooting tips](docs/troubleshooting.md). If someone has reported the same problem, add your observations there. Otherwise, choose **New issue** and pick **Report a bug** or **Suggest an improvement**.

Describe what you did, what you expected and what appeared on screen. Include the status text if you remember it. A short example is enough.

> I chose Pause & release, put the PC to sleep and woke it up. I expected it to stay paused. The dashboard said “Waiting for an idle GPU” instead. I saw this once.

Include the app version, Windows version, GPU model and NVIDIA driver version if you know them. A single observation helps. **Do not repeat a crash or stress test to file a report.**

**View report → Game journal & compatibility** can prepare a short summary to review and copy. Posting to GitHub is public. Keep journal backups, raw logs, CSV files, reports, crash dumps and results ZIPs private. They can contain timestamps or diagnostic messages with personal file paths. Summarise the relevant detail in your own words. Remove names and paths from any text or cropped screenshot you share.

## Repository map

Start at [the Windows entry point](cmd/vram-live/main_windows.go). The same executable runs the dashboard and launches a separate worker to test memory. Tests live beside the code they cover.

| If you want to change | Start here |
| --- | --- |
| Dashboard, status or notifications | `cmd/vram-live/` · [Panel](cmd/vram-live/panel.go), [guide](cmd/vram-live/guide.go), [tray](cmd/vram-live/tray_windows.go), [supervisor](cmd/vram-live/supervisor.go) |
| GPU checks and monitoring | `internal/worker/` · [Scan](internal/worker/engine.go), [hold selection](internal/worker/gate.go), [monitoring](internal/worker/worker.go), [CUDA kernel](internal/worker/gpu/mem.cu) |
| Scan only | [Diagnostic dashboard](cmd/vram-live/diagnostic_panel.go), [diagnostic report](internal/worker/report_diagnostic.go) |
| Automatic fault-pattern learning | [Automatic transitions](cmd/vram-live/automatic.go), [selection and verification](internal/worker/learn.go), [session](internal/worker/learning_session.go), [tray](cmd/vram-live/learning.go), [report](internal/worker/report_learning.go) |
| Session reports | [HTML](internal/worker/report.go), [history](internal/worker/report_history.go), [discovery](internal/worker/report_insights.go), [comparisons](internal/worker/session_comparison.go), [styles](internal/worker/report.css) |
| Game journal | [Local file and report link](internal/worker/journal.go), [page](internal/worker/journal.html), [session storage and summaries](internal/worker/journal.js) |
| Windows behaviour | [Idle and fullscreen checks](internal/desktop/activity_windows.go), [startup rules](internal/startup/startup.go), [sign-in settings](internal/startup/preferences_windows.go) |
| App updates | [GitHub metadata and download checks](internal/updater/feed.go), [installation and recovery](internal/updater/install.go), [restart](cmd/vram-live/restart.go), [Updates tab](cmd/vram-live/updates_panel.go) |
| Setup and support | `docs/` · [Download page](docs/index.html), [status guide](docs/status-guide.md), [troubleshooting](docs/troubleshooting.md) |
| Windows releases | `scripts/` · [Package](scripts/package_release.py), [validate](scripts/check_release.py) · `release/` · [metadata](release/stable.json), [quick start](release/START-HERE.txt), [checksums](release/SHA256SUMS) |

## Change the code

VRAM Live targets Windows 11 x64 with one CUDA-visible desktop GeForce RTX 30 or 40 series GPU, 8 to 24 GB of VRAM and compute capability 8.6 or 8.9. Most eligible cards start **Learn & hold** automatically and offer **Scan only** for the current launch. Only the RTX 3090 Ti 24 GB uses the original hold by default. On that model learning remains optional. Its matching rules come from one card. Even another 3090 Ti can fail differently. Read [how the checks work](docs/how-it-works.md) before changing them.

To reproduce a published executable, use the source and toolchain for its exact tag. The layout below was introduced after [v3.5.0-beta.1](https://github.com/willnewcombe/vram-live/tree/v3.5.0-beta.1). A build from the current branch will have a different hash. To verify that release, follow its [original build instructions](https://github.com/willnewcombe/vram-live/blob/v3.5.0-beta.1/CONTRIBUTING.md) and [checksums](https://github.com/willnewcombe/vram-live/blob/v3.5.0-beta.1/SHA256SUMS).

Run these commands from the repository root with Go 1.23.6. On Windows x64, build in PowerShell. Opening the Windows executable starts a large scan when idle. It can also register at sign-in on the 3090 Ti. Read the [first run instructions](README.md#first-run) before launching it.

```powershell
go build -buildvcs=false -trimpath -ldflags="-H windowsgui -s -w" -o VRAM-Live.exe ./cmd/vram-live
```

On Linux, run the simulator tests and build the Windows executable without a GPU.

```sh
export CGO_ENABLED=0
export GOFLAGS=-buildvcs=false
GOOS=windows GOARCH=amd64 go vet ./...
go vet -tags simulation ./...
VRAM_INTEGRATION=1 go test -count=1 -tags simulation ./...
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-H windowsgui -s -w" -o VRAM-Live.exe ./cmd/vram-live
```

Simulation cannot verify native Windows sign-in behaviour, physical memory placement, notifications, foreground focus or real sleep and wake events. Report native Windows checks separately. Use synthetic readings for temperature and fault tests. Never try to overheat a GPU to reproduce a warning.

For compatibility changes, test each mode separately. Cover unsupported hardware, laptop models, multiple CUDA devices, memory limits and the distinction between a 3090 and a 3090 Ti. In Scan only, verify that errors, clean results and stopped tests are distinct, that memory is released, and that no hold, startup registration or automatic wake scan occurs. Record native hardware observations separately from simulation results.

For the original 3090 Ti mode, preserve all existing 2 GiB selections. Only the discovery width fallback can grow to 160 buffers. Include a conventional selection, a shifted selection, all 32 larger widths, a lone outlier, a range too wide to hold and a fresh allocation error. Keep the independent 2 GiB learning cap. Verify that an unexpected margin error keeps the session unverified even after a clean check. Keep dashboard, tray, report and guide wording consistent.

For learning changes, test repeated single-bit errors, disjoint groups, missing margins, weak regions, changing bit masks, errors on fresh allocations and a lost hold after sleep. Verify that learning never updates sign-in and that a new session starts without old addresses. On general cards, cover automatic learning from a single discovery, blue completion without a hold, Scan only opt-out, switching back and relaunch. On the RTX 3090 Ti, check the default route and manual learning separately. [Reservation tests](internal/worker/learn_size_test.go) cover both caps, overlapping margins, compact map validation and the original 3090 Ti learning size.

For report changes, compare complete local discoveries only. Check incomplete scans, one-region alignment and several scans on the same date. Keep old results and journal entries out of selection. Test the journal offline with synthetic entries and private labels. Cover browser storage failure, backup and restore, rate calculations and a summary that excludes labels. Check that session ZIPs contain no journal entries.

For startup changes, test a first launch, a normal upgrade, a saved Off choice, a stale path, a temporary folder and conflicting entries. Include an upgrade where an older entry name already points to a newer executable. Keep earlier filenames in the recognised list in [startup.go](internal/startup/startup.go) and test inherited startup names. Use synthetic paths and keep unrelated startup items intact. Check that an unsupported GPU cannot trigger automatic registration.

For [updates](docs/how-it-works.md#how-updates-work), keep network access opt-in and separate from GPU tests and sign-in. Use simulated HTTP responses and isolated temporary folders to test newer and older versions, unexpected redirects, mismatched metadata, damaged archives, cancellation, interrupted downloads and rollback.

Test **Update and restart** with both manual and automatic downloads. Verify that a queued update leaves a hold alone, a restart releases it and a normal exit still installs without reopening. Check that the app restarts only on request, in the same location, using the default scan when idle. Use a disposable Windows installation for native replacement, restart and recovery checks. Never run a test against your working install.

For [heat pauses](docs/how-it-works.md#heat-warnings-and-recovery), simulate both hold modes. Check that a pause preserves the allocations, shows amber and suspends probes while sensor checks continue. Exercise the cooldown boundary, a second rise, a failed recheck, a previous fault warning and a hard stop. Verify that scans, initial verification and extended checks retain their own limits.

For [scan progress](docs/troubleshooting.md#how-long-until-i-can-play), cover waiting, both rounds, the final held check and early stops. Keep timing estimates local to the Windows user, GPU model, reported capacity and mode. Use a temporary directory to test the five-scan history and malformed caches. History comparisons are display-only. Never feed them into selection. Only a completed scan can reach 100%. Test [wake behaviour](docs/troubleshooting.md#does-the-hold-survive-sleep-or-closing-the-window) after dismissal, opt-out, a manual pause, duplicate wake events, a locked desktop and fullscreen activity. The dashboard may open once per automatic wake rescan without taking focus.

For changes to recovery or notifications, cover the partial match, degraded evidence, heat warning, release, cooldown and second stop. Verify that pause cancels the pending scan and that automatic alerts never open or activate a window. Keep desktop checks local and avoid recording window titles, keystrokes or process names.

## Open a pull request

Keep the change focused. For a bug fix, a small test with synthetic inputs helps prevent a repeat. See [the replay tests](internal/worker/replay_test.go) for examples. Describe what changed, which checks you ran and anything you could not verify. For a wording fix, just point out where readers got stuck.

## Prepare a Windows release

Starting with 3.12, publish numbered releases using `release/stable.json` and `prerelease: false`. The Windows app and the website use the numbered release. Versions 3.8 through 3.11 require the older tag format, a prerelease flag and a matching tagged manifest. For the one-time transition only, publish the same 3.12 files at `v3.12.0-beta.2` for these older clients, then publish `v3.12.0` as the latest regular release. Keep `release/vram-live.json` pinned to this compatibility download for later releases. Users who still have older clients will move to 3.12 before they can update again.

1. Set `CurrentTag` in [feed.go](internal/updater/feed.go) and the tag in `release/stable.json` to the same newer release version. Use the format `v3.12.0`. Set the release’s `published` field to `false` during preparation. Keep the ZIP name versioned and the executable name fixed at `VRAM-Live.exe`. Review the app, guides and changelog together.
2. Build the Windows executable in the project root. Run `python scripts/package_release.py` with Python 3. The script writes a ZIP and `SHA256SUMS.txt` to `dist` and checks the contents without launching the app. The ZIP contains only the executable, quick start, both licence notices and internal checksums. ZIP compression can vary across toolchains.
3. Review the ZIP and executable hashes in `dist/SHA256SUMS.txt`. Copy both hashes to `release/SHA256SUMS` and `release/stable.json`. Keep the embedded resource hashes in `release/SHA256SUMS`. Use the same package for publication.
4. Run `python scripts/check_release.py` to check the Windows links, guide and checksums. When ready to publish the approved release, set `release.published` to `true` and pass the proposed tag as an argument to compare the build with the recorded executable hash. Keep `docs/index.html`, its structured download data and the absolute URLs in `docs/llms.txt` in sync with the README. Export the social preview with `inkscape docs/overview.svg --export-width=1200 --export-filename=docs/preview.png`.
5. After checks pass, tag the approved commit on `main`. Publish the regular GitHub release with the exact ZIP and `dist/SHA256SUMS.txt` attached under their original names. Release metadata on `main` and at the tag must agree. Both the metadata and the files are under the same GitHub account. Hashes check consistency without providing an independent signature.
6. Download the published assets, verify both hashes, review the tagged build check and follow the setup instructions. From an earlier updater-enabled version, test **Updates → Check now** on Windows. If the assets or metadata have yet to propagate, the updater should reject the incomplete release. Publish a newer version to correct a bad release.
