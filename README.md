# VRAM Live

**3.1 beta · Windows 11 x64 · GeForce RTX 3090 Ti 24 GB**

VRAM Live is a Windows tray app that tests an idea. If a GPU repeatedly returns bad data in the same group of memory allocations, can keeping those allocations in use reduce errors in newly allocated memory?

The app writes test patterns to its own CUDA buffers, keeps 1.75 GiB of candidate buffers allocated and checks the remaining testable memory. It repeats discovery after sleep. You can pause it or exit to release the memory.

> [!WARNING]
> This is an experiment based on one faulty card. Windows and the driver can move allocations. VRAM Live cannot disable defective chips or permanently reserve physical addresses. Crashes and silent data corruption are still possible. Back up important data and avoid critical work on an unstable GPU.

## Try the Windows build

[Download VRAM Live 3.1 beta for Windows x64](https://github.com/willnewcombe/vram-live/releases/download/v3.1.0-beta.1/VRAM-Live31-windows-amd64.zip) · [SHA-256 checksums](SHA256SUMS)

The executable is unsigned. The full Go and CUDA source is included in this repository. The app expects exactly one CUDA-visible GPU, an RTX 3090 Ti, and an NVIDIA driver providing CUDA and NVML. The packaged build needs no toolkit, network connection or administrator access.

1. Save your work. Close games, GPU benchmarks, other VRAM tools and previous versions. Leave cooling unobstructed.
2. Extract the ZIP into a permanent folder. Start `VRAM-Live31.exe` and confirm the scan.
3. Right-click the tray icon beside the Windows clock to see progress. Keep GPU applications closed until the blue phase ends. The first scan can temporarily use over 20 GiB. Only the candidate buffers and driver overhead remain between checks.
4. Read the status before starting an independent test. Leave the app running if you want the hold to continue.

| Tray status | What the app observed |
| --- | --- |
| Blue | Waiting for the GPU to become idle or scanning. |
| Amber | The main pattern matched but the second pattern is unconfirmed, or a change is being rechecked. Read the menu for details. |
| Teal | Both held patterns recurred in the last full comparison. The fresh test set passed at the time of the check. |
| Red | No valid hold. Stop external tests and inspect the latest report. |
| Grey | Paused or suspended. |

**Sleep and sign-in.** After a detected wake, the app discards the previous assessment and waits for an idle GPU before rescanning. A deliberate pause persists through sleep. Start at Windows sign-in is optional and disabled by default. Disable it before moving or removing the executable.

## How to interpret a result

One trial on the original card completed a ten-minute OCCT VRAM test at 30% with zero errors while the tray showed amber. Earlier runs at this setting had failed. Memory placement can differ between runs, so this observation cannot establish how much the hold helped or predict another card's behaviour.

For an independent comparison, keep the app open and run the same external VRAM test under the same settings after discovery. Record the tray state, allocation percentage, duration and error count. Stop at the first error, visual corruption, driver reset, temperature warning or red status. Check again after a sleep and wake cycle before drawing conclusions.

The optional **Run 60-minute check on this hold** command repeats comparisons without releasing the current candidates. Run it while present, with games and other tests closed. Pause or sleep cancels it. It never runs automatically.

## How the experiment works

- **Discovery.** Four host passes and 64 GPU sweeps exercise 16 MiB allocations, targeting up to 85% of reported VRAM with 2 GiB of headroom. Discovery looks for at least three strongly failing buffers within a 13-buffer window.
- **Selection.** The app retains 112 buffers from 28 before the first strong match to 83 after it. A weaker pattern sometimes appeared 53 to 56 buffers after that match on the original card. These are positions in the current allocation order. They have no guaranteed mapping to a chip or physical address.
- **Verification.** It tests a fresh set alongside the retained buffers, releases the fresh set and probes the retained buffers alone. Teal requires matching main evidence and at least one common failing 1 MiB region in the second window across both probes. A mismatch in the fresh set invalidates the hold.
- **Monitoring.** The app periodically probes the hold and attempts a 256 MiB fresh sample every five minutes when idle. Monitoring can affect performance. The app stops its own test at 80 °C GPU core or 96 °C memory when the memory sensor is available. It cannot stop other apps.

The selection rules in [gate.go](gate.go) are specific to the original hardware observations. Even another 3090 Ti can fail differently. Refusing to hold when no matching pattern appears is expected.

## Local reports and removal

Choose **Open results folder** to find per-session reports under `%LOCALAPPDATA%\VRAM-Live31\Results`. Start with `Report.html`. The CSV files record observations and comparison results. A report is a snapshot. Check the tray for live status. External test results are separate. Nothing is uploaded automatically.

To uninstall, untick **Start at Windows sign-in**, choose **Exit and release memory** and remove the extracted folder. Delete the local results separately if desired.

## Build and test

The release was built with Go 1.23.6 and no external Go modules. On Windows x64, run this from the repository root with the Go toolchain installed.

```powershell
go build -buildvcs=false -trimpath -ldflags="-H windowsgui -s -w" -o VRAM-Live31.exe .
Get-FileHash -Algorithm SHA256 .\VRAM-Live31.exe
```

To cross-compile and run the simulation suite on Linux, including worker process tests, use the following commands. These tests need no GPU and cannot verify hardware behaviour or real Windows wake events.

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-H windowsgui -s -w" -o VRAM-Live31.exe .
GOOS=windows GOARCH=amd64 go vet ./...
go vet -tags simulation ./...
VRAM_INTEGRATION=1 go test -count=1 -tags simulation ./...
```

The build embeds [gpu/mem.cubin](gpu/mem.cubin). To regenerate it from [gpu/mem.cu](gpu/mem.cu), run `python gpu/build.py` with Python 3 and the CUDA 12.8 NVRTC library available. The script also accepts the full NVRTC library path as its first argument. The kernel targets `sm_86`. Different toolchain versions can produce different checksums.

## Related work

[VRAM Guard](https://github.com/Holozing1/vram-guard) and [GPU VRAM Quarantine](https://github.com/JoshBolding/gpu-vram-quarantine) explore related approaches. The Windows binary includes the Go runtime. Its notice is in [GO-LICENSE.txt](GO-LICENSE.txt).
