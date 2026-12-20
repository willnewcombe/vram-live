# VRAM Live

**A Windows 11 tray app for investigating VRAM errors on the NVIDIA GeForce RTX 3090 Ti.**

[**Download 3.2 beta for Windows x64 (ZIP)**](https://github.com/willnewcombe/vram-live/releases/download/v3.2.0-beta.1/VRAM-Live32-windows-amd64.zip) · [Release notes](https://github.com/willnewcombe/vram-live/releases/tag/v3.2.0-beta.1) · [Troubleshooting](docs/troubleshooting.md) · [Report a problem](https://github.com/willnewcombe/vram-live/issues/new/choose)

![Illustrative VRAM Live dashboard. Two patterns matched in 128 held buffers totalling 2 GiB.](docs/overview.svg)

## Can I stop games from using faulty VRAM?

I built VRAM Live after games started crashing and OCCT found memory errors on a 3090 Ti. I wanted to know whether keeping the suspect memory busy would leave fewer errors in the memory other apps could use.

VRAM Live writes test patterns, reads them back and looks for a repeatable group of errors. If it finds a match, it keeps **2 GiB** of buffers allocated, called a **hold**, then tests fresh allocations for errors. You can watch the results in the dashboard and open a local report.

> [!WARNING]
> **Windows and the driver can move GPU memory.** A hold cannot disable a bad chip, repair VRAM or guarantee that a game avoids a fault. Even a clean test can be followed by crashes or silent data corruption. Back up important files, avoid critical work on a faulty card and stop the game or test if you see glitches, a driver reset or a red warning.

## Will it work on my PC?

| You need | Why |
| --- | --- |
| Windows 11 x64 | The app runs in the Windows system tray. |
| One NVIDIA GeForce RTX 3090 Ti, 24 GB | The scanner expects exactly one CUDA-visible GPU. Its matching rules come from one card. Even another 3090 Ti may fail differently. |
| NVIDIA driver with CUDA and NVML | The app uses the driver to test memory and monitor the GPU. No CUDA Toolkit, administrator access or account is needed. |

**Using a different GPU?** Skip this build. It checks for the 3090 Ti before scanning. [Tell us which model you have](https://github.com/willnewcombe/vram-live/issues/new?template=feature_request.md) without sharing serial numbers or logs.

## First run

1. **Save your work and close GPU apps**, including games, OCCT and benchmarks. Leave cooling clear and stay nearby. [Upgrading from 3.1?](docs/troubleshooting.md#how-do-i-upgrade-from-31)
2. Download **[VRAM-Live32-windows-amd64.zip](https://github.com/willnewcombe/vram-live/releases/download/v3.2.0-beta.1/VRAM-Live32-windows-amd64.zip)**. Right-click it and choose **Extract All**. The automatic GitHub source archives are for developers.
3. Open **VRAM-Live32.exe**. This beta is unsigned. Windows may warn you. [Check the download](#check-the-download) before running it if unsure.
4. **The normal scan starts automatically** when the GPU is idle. It can use over 20 GiB temporarily. Wait for both rounds of 68 sweeps to finish. The separate 60-minute check is optional.
5. Read **Overview**. Click **X** to leave the app in the tray. Left-click its icon to reopen it or right-click for shortcuts.

## What does the colour mean?

| Status | What to do |
| --- | --- |
| **Blue** · Waiting or scanning | Keep GPU apps closed. [Stuck waiting?](docs/troubleshooting.md#why-is-it-stuck-on-waiting-for-an-idle-gpu) |
| **Teal** · Both patterns matched | The fresh sample passed that comparison. Game stability is still unknown. |
| **Amber** · Uncertain or changed | Read the exact message. Stop GPU work if new errors appeared or the main pattern changed. [What happens next?](docs/troubleshooting.md#what-does-an-amber-hold-mean) |
| **Red** · No valid hold | Stop GPU work. Choose **View report** to find out why. |
| **Grey** · Paused or suspended | A detected wake triggers a fresh scan when idle. If you paused manually, choose **Resume scan**. |

**Want your memory back?** Choose **Pause & release** or **Controls → Exit & release memory**. Choosing **Rescan when idle** releases the current hold straight away. To uninstall, turn off **Start at Windows sign-in** if enabled, exit and delete the extracted folder. [Local reports](docs/troubleshooting.md#where-are-my-logs-and-what-should-i-share) stay on your PC until you remove them.

## Check the download

<details>
<summary>Compare the ZIP's SHA-256 in PowerShell</summary>

Open PowerShell in the folder containing the ZIP and run this command.

```powershell
Get-FileHash -Algorithm SHA256 .\VRAM-Live32-windows-amd64.zip
```

For 3.2 beta, the result should match the first line in [SHA256SUMS](SHA256SUMS), ignoring capitalisation. If it differs, do not run the file. A matching hash checks the file contents. The build has no publisher signature.

</details>

## Help make this useful

A clear bug report, a confusing sentence or a different result on your card can all help. [Open an issue](https://github.com/willnewcombe/vram-live/issues/new/choose) with the status text and what you were doing. **Keep results ZIPs, logs and personal details private.** No need to reproduce a crash.

- [Troubleshooting](docs/troubleshooting.md) covers OCCT errors, DirectX glitches, sleep and upgrades.
- [How it works](docs/how-it-works.md) explains the memory map, matching rules and limits.
- [Contributing](CONTRIBUTING.md) includes build commands, tests and privacy guidance.
- [Changes](CHANGELOG.md) · [Plain-text project index](llms.txt) · [Machine-readable release details](vram-live.json)

## Licence

VRAM Live is [MIT licensed](LICENSE). Keep the copyright and licence notice with copies of the software. The included Go runtime has its [own notice](GO-LICENSE.txt).
