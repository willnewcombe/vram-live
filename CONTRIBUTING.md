# Contributing to VRAM Live

Spotted a confusing warning, a missing step or a bug? A few sentences in **Issues** can help, even if you never write code.

## Share what you saw

Check the [getting started guide](README.md) and [troubleshooting tips](docs/troubleshooting.md). If someone has reported the same problem, add your observations there. Otherwise, choose **New issue** and pick **Report a bug** or **Suggest an improvement**.

Describe what you did, what you expected and what appeared on screen. Include the status text if you remember it. A short example is enough.

> I chose Pause & release, put the PC to sleep and woke it up. I expected it to stay paused. The dashboard said “Waiting for an idle GPU” instead. I saw this once.

Include the app version, Windows version, GPU model and NVIDIA driver version if you know them. A single observation helps. **Do not repeat a crash or stress test to file a report.**

Keep raw logs, CSV files, reports, crash dumps and results ZIPs private. They can contain timestamps or diagnostic messages with personal file paths. Summarise the relevant detail in your own words. Remove names and paths from any text or cropped screenshot you share.

## Change the code

VRAM Live targets Windows 11 x64 with a single CUDA-visible RTX 3090 Ti 24 GB. Its matching rules come from one card. Even another 3090 Ti can fail differently. Read [how the checks work](docs/how-it-works.md) before changing them.

Run these commands from the repository root with Go 1.23.6. On Windows x64, build in PowerShell. Launching the executable starts the automatic scan, so read the [first run instructions](README.md) before opening it.

```powershell
go build -buildvcs=false -trimpath -ldflags="-H windowsgui -s -w" -o VRAM-Live32.exe .
```

On Linux, run the simulator tests and build the Windows executable without a GPU.

```sh
export CGO_ENABLED=0
export GOFLAGS=-buildvcs=false
GOOS=windows GOARCH=amd64 go vet ./...
go vet -tags simulation ./...
VRAM_INTEGRATION=1 go test -count=1 -tags simulation ./...
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-H windowsgui -s -w" -o VRAM-Live32.exe .
```

Simulation cannot verify physical memory placement, Windows notifications or real sleep and wake events.

## Open a pull request

Keep the change focused. For a bug fix, a small test with synthetic inputs helps prevent a repeat. See [the replay tests](replay_test.go) for examples. Describe what changed, which checks you ran and anything you could not verify. For a wording fix, just point out where readers got stuck.

## Prepare a Windows release

1. Review the version and asset names in `vram-live.json`, the build commands, the app, the guides and the changelog together.
2. Build the Windows executable in the project root. Run `python package_release.py` with Python 3. The script writes a ZIP and `SHA256SUMS.txt` to `dist` and checks the contents without launching the app. The ZIP contains only the executable, quick start, both licence notices and internal checksums. ZIP compression can vary across toolchains.
3. Compare the new hashes with the expected build. For a new release, update `SHA256SUMS` and `vram-live.json` after review. Keep the embedded resource hashes in `SHA256SUMS`. Confirm the build checks pass and the download links use the intended tag.
4. Attach the ZIP and its external checksum file to the GitHub release. Keep experimental builds marked as pre-releases. Download the published ZIP, check its hash and verify the instructions from the perspective of a new user.
