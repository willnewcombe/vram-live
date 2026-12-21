# Contributing to VRAM Live

Spotted a confusing warning, a missing step or a bug? A few sentences in **Issues** can help, even if you never write code.

## Share what you saw

Check the [getting started guide](README.md), [status guide](docs/status-guide.md) and [troubleshooting tips](docs/troubleshooting.md). If someone has reported the same problem, add your observations there. Otherwise, choose **New issue** and pick **Report a bug** or **Suggest an improvement**.

Describe what you did, what you expected and what appeared on screen. Include the status text if you remember it. A short example is enough.

> I chose Pause & release, put the PC to sleep and woke it up. I expected it to stay paused. The dashboard said “Waiting for an idle GPU” instead. I saw this once.

Include the app version, Windows version, GPU model and NVIDIA driver version if you know them. A single observation helps. **Do not repeat a crash or stress test to file a report.**

Keep raw logs, CSV files, reports, crash dumps and results ZIPs private. They can contain timestamps or diagnostic messages with personal file paths. Summarise the relevant detail in your own words. Remove names and paths from any text or cropped screenshot you share.

## Change the code

VRAM Live targets Windows 11 x64 with a single CUDA-visible RTX 3090 Ti 24 GB. Its matching rules come from one card. Even another 3090 Ti can fail differently. Read [how the checks work](docs/how-it-works.md) before changing them.

Run these commands from the repository root with Go 1.23.6. On Windows x64, build in PowerShell. Opening the Windows executable can register it at sign-in and start a large scan. Read the [first run instructions](README.md#first-run) before launching it.

```powershell
go build -buildvcs=false -trimpath -ldflags="-H windowsgui -s -w" -o VRAM-Live35.exe .
```

On Linux, run the simulator tests and build the Windows executable without a GPU.

```sh
export CGO_ENABLED=0
export GOFLAGS=-buildvcs=false
GOOS=windows GOARCH=amd64 go vet ./...
go vet -tags simulation ./...
VRAM_INTEGRATION=1 go test -count=1 -tags simulation ./...
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-H windowsgui -s -w" -o VRAM-Live35.exe .
```

Simulation cannot verify native Windows sign-in behaviour, physical memory placement, notifications, foreground focus or real sleep and wake events. Report native Windows checks separately. Use synthetic readings for temperature and fault tests. Never try to overheat a GPU to reproduce a warning.

For selection changes, keep the 2 GiB cap. Include a conventional selection, a shifted selection, a lone outlier, a range too wide to hold and a fresh allocation error. Verify that an unexpected margin error keeps the session unverified even after a clean check. Keep dashboard, tray, report and guide wording consistent.

For startup changes, test a first launch, a normal upgrade, a saved Off choice, a stale path, a temporary folder and conflicting entries. Include an upgrade where an older entry name already points to a newer executable. When changing the executable name, keep earlier filenames in the recognised list in `startup.go` and test inherited startup names. Use synthetic paths and keep unrelated startup items intact. Check that an unsupported GPU cannot trigger automatic registration.

For changes to recovery or notifications, cover the partial match, degraded evidence, heat warning, release, cooldown and second stop. Verify that pause cancels the pending scan and that automatic alerts never open or activate a window. Keep desktop checks local and avoid recording window titles, keystrokes or process names.

## Open a pull request

Keep the change focused. For a bug fix, a small test with synthetic inputs helps prevent a repeat. See [the replay tests](replay_test.go) for examples. Describe what changed, which checks you ran and anything you could not verify. For a wording fix, just point out where readers got stuck.

## Prepare a Windows release

1. Review the version and asset names in `vram-live.json`, the build commands, the app, the guides and the changelog together.
2. Build the Windows executable in the project root. Run `python package_release.py` with Python 3. The script writes a ZIP and `SHA256SUMS.txt` to `dist` and checks the contents without launching the app. The ZIP contains only the executable, quick start, both licence notices and internal checksums. ZIP compression can vary across toolchains.
3. Compare the new hashes with the expected build. For a new release, update `SHA256SUMS` and `vram-live.json` after review. Keep the embedded resource hashes in `SHA256SUMS`. Confirm the build checks pass. Point to the public releases index until an asset is available.
4. Run `python check_release.py` to check the Windows links, guide and checksums. Pass the proposed tag as an argument to compare the build with the recorded executable hash. Keep `docs/index.html`, its structured download data and the absolute URLs in `docs/llms.txt` in sync with the README. Export the social preview with `inkscape docs/overview.svg --export-width=1200 --export-filename=docs/preview.png`.
5. Attach the ZIP and its external checksum file to the GitHub release. Keep experimental builds marked as pre-releases. Download the published ZIP, check its hash and verify the instructions from the perspective of a new user.
