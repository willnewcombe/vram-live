# VRAM Live

**Games crashing? Seeing flickering textures or coloured squares? Check your graphics card’s memory.**

VRAM Live is a free **NVIDIA VRAM test for Windows 11**. It writes known patterns to your GPU’s video memory, reads them back and shows where the data changed. You get a local report with the amount tested and any errors found.

[**Download VRAM Live 3.6 beta for Windows x64 (ZIP)**](https://github.com/willnewcombe/vram-live/releases/download/v3.6.0-beta.1/VRAM-Live36-windows-amd64.zip) · [Illustrated setup](https://willnewcombe.github.io/vram-live/) · [Is my GPU supported?](#will-it-work-on-my-pc) · [Read my result](docs/status-guide.md)

I built this after games kept crashing on my RTX 3090 Ti and OCCT found VRAM errors. I wanted to know whether keeping the suspect memory busy could help. **On that model only**, VRAM Live can keep 2 GiB allocated around a repeatable fault pattern and check whether errors still show up in fresh memory.

> [!WARNING]
> Save your work before testing. An unstable PC can crash during a scan. Windows and the driver can move GPU memory, so the experimental hold cannot repair a damaged chip or guarantee a game will avoid it. Back up important files and avoid critical work on a faulty GPU.

## Will it work on my PC?

Press **Ctrl + Shift + Esc** and open **Performance → GPU** in Task Manager. Look for the model at the top and the capacity under **Dedicated GPU memory**. The app picks the mode automatically.

| Desktop NVIDIA GeForce GPU | What you get |
| --- | --- |
| **RTX 30 or 40 series, 8 to 24 GB** excluding the model below | **Scan only.** One round of 68 checks, then a local report. All test memory is released. No automatic startup or wake scans. |
| **RTX 3090 Ti, 24 GB** | **Experimental hold.** If the first round finds a specific fault pattern, the app holds 2 GiB, runs a second round and keeps checking in the tray. The pattern comes from one card and may differ on yours. |

You need Windows 11 x64, one GPU visible to CUDA, compute capability 8.6 or 8.9 and an NVIDIA driver with CUDA and NVML. No CUDA Toolkit, administrator access or GitHub account needed. This beta excludes laptops, other generations and multi-CUDA-GPU setups. The new models have simulation coverage only. [Request support for another card](https://github.com/willnewcombe/vram-live/issues/new?template=feature_request.md).

![Example RTX 3090 Ti dashboard showing both patterns matched and 2 GiB held across 128 buffers.](docs/overview.svg)

## First run

1. **Save your work and close games, OCCT and other GPU apps.** Keep cooling clear and stay nearby. [Upgrading?](docs/troubleshooting.md#how-do-i-upgrade) Exit the old tray app first. Leave its sign-in switch alone.
2. [**Download the Windows ZIP**](https://github.com/willnewcombe/vram-live/releases/download/v3.6.0-beta.1/VRAM-Live36-windows-amd64.zip). On the [release page](https://github.com/willnewcombe/vram-live/releases/tag/v3.6.0-beta.1), choose **VRAM-Live36-windows-amd64.zip** under **Assets**. The source code downloads are for developers.
3. [Check the download](#check-the-download). Right-click the ZIP, choose **Extract All** and pick a folder you plan to keep. Open **VRAM-Live36.exe** there. This beta is unsigned. Windows may warn you.
4. **Wait for the scan.** It starts when GPU activity settles and can use up to 85% of VRAM. Keep games closed. Press **F1** for help with the current status. **X** hides the dashboard. Click its icon beside the Windows clock to reopen it.
5. Choose **View report**. In **Scan only**, that’s the end of the test. On the **3090 Ti**, check the live status before trying a game. The extra 60-minute test is optional.

## Can I play now?

**Scan only** checks the sample once. **No errors observed** means that sample matched. **Errors detected** means some data came back wrong. **Scan stopped** means the test was incomplete. [Read the result](docs/status-guide.md#scan-only) before running another GPU workload.

**RTX 3090 Ti experimental hold** users should only consider trying a game at **teal**. Keep VRAM Live running. Stop at the first glitch, driver reset or amber or red warning, even if a previous check looked good.

| What you see | What to do |
| --- | --- |
| **Blue** · Waiting or scanning | Keep games closed. [Help with waiting](docs/troubleshooting.md#why-is-it-stuck-on-waiting-for-an-idle-gpu) |
| **Teal** · Partial match | Try cautiously. The main pattern repeated. The second region is reserved but unconfirmed. |
| **Teal** · Both patterns matched | Try cautiously. Both patterns repeated in a full check. |
| **Amber** · Heat, changed errors or a shifted hold | Stop GPU work. Read **Overview**. Even if 2 GiB is held, the result may be unverified. |
| **Red** · No valid hold or hold released | Stop GPU work. Check **View report** and the last heat stop in **Controls**. |
| **Grey** · Paused or suspended | Choose **Resume scan** after a manual pause. A detected wake normally starts a new scan when idle. |

[**Read the status guide**](docs/status-guide.md) for the exact messages, what changed and what to do next. Automatic alerts leave your game in focus. Windows can hide them, so check the dashboard after long sessions.

**3090 Ti startup** defaults to On after the first GPU and sensor checks. Switch it off under **Controls → Start at Windows sign-in**. An Off choice saved in 3.4 or later carries across upgrades. Right-click the tray icon and choose **Notify when ready** for one silent alert if this scan reaches teal.

**Want your memory back?** Choose **Pause & release** or **Controls → Exit & release memory**. **Rescan when idle** releases the current hold immediately. Sleep ends a hold too.

## Could bad VRAM be causing my game crashes?

Graphics artifacts, DirectX device errors such as `0x887A0005` or `0x887A0006`, and driver resets can have several causes. This test checks one possibility. If the same buffer fails on multiple sweeps, the error count can grow without an equal number of distinct faults. [Troubleshoot game crashes and OCCT errors](docs/troubleshooting.md#how-do-i-test-vram-for-gpu-artifacts-or-crashing-games).

## Check the download

<details>
<summary>Verify the Windows ZIP in PowerShell</summary>

Open PowerShell in the folder containing the ZIP and run this command.

```powershell
Get-FileHash -Algorithm SHA256 .\VRAM-Live36-windows-amd64.zip
```

Compare the result with the ZIP line in the [3.6 checksums](https://github.com/willnewcombe/vram-live/blob/v3.6.0-beta.1/release/SHA256SUMS), ignoring capitalisation. If it differs, do not run the file. A matching hash checks file contents. The app has no publisher signature.

</details>

## Share a result or get help

Tried the beta? [Share a GPU compatibility result](https://github.com/willnewcombe/vram-live/issues/new?template=card_report.md) to help track which cards people have used. Just the card model, software versions and the result are useful.

[Report a problem](https://github.com/willnewcombe/vram-live/issues/new/choose) with the status text, app version and what you were doing. A plain description is enough. **Keep reports, ZIPs, logs and personal details private.** No need to reproduce a crash.

- [Troubleshooting](docs/troubleshooting.md) covers DirectX crashes, heat, OCCT, upgrades, sleep and reports.
- [How it works](docs/how-it-works.md) explains the CUDA memory test, the 2 GiB hold and its limits.
- [Contributing](CONTRIBUTING.md) includes a [map of the code](CONTRIBUTING.md#repository-map), build commands and tests.
- [What's new](CHANGELOG.md) · [All releases](https://github.com/willnewcombe/vram-live/releases) · [Plain-text guide](llms.txt) · [Release metadata](release/vram-live.json)

## Licence

VRAM Live is [MIT licensed](LICENSE). Keep the copyright and licence notice with copies of the software. The included Go runtime has its [own notice](release/GO-LICENSE.txt).
