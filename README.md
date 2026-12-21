# VRAM Live

**Test NVIDIA RTX 3090 Ti video memory on Windows 11 and see whether errors return while suspect buffers stay reserved.**

[**Download VRAM Live 3.5 beta for Windows x64 (ZIP)**](https://github.com/willnewcombe/vram-live/releases/download/v3.5.0-beta.1/VRAM-Live35-windows-amd64.zip) · [Download page](https://willnewcombe.github.io/vram-live/) · [Setup](#first-run) · [Status guide](docs/status-guide.md) · [Troubleshooting](docs/troubleshooting.md)

I built this after games kept crashing and OCCT reported VRAM errors on my 3090 Ti. Could I keep the suspect buffers allocated and see fewer errors in the memory left for other apps?

VRAM Live looks for a repeatable pattern, reserves **2 GiB** of buffers when it finds one, then tests newly allocated memory. Watch the dashboard or check the tray icon beside the clock while you play. Reports stay on your PC.

> [!WARNING]
> **This is an experiment.** Windows and the driver can move GPU memory. VRAM Live cannot disable a bad chip, repair VRAM or guarantee a game will avoid a fault. Crashes, glitches and silent corruption remain possible. Back up important files and avoid critical work on a faulty GPU.

![Example VRAM Live dashboard with both patterns matched and 2 GiB held across 128 buffers.](docs/overview.svg)

## Will it work on my PC?

- **Windows 11 x64** with **one NVIDIA GeForce RTX 3090 Ti, 24 GB** visible to CUDA. The matching rules come from one card. Even another 3090 Ti can fail differently.
- **NVIDIA driver with CUDA and NVML.** No CUDA Toolkit, administrator access or GitHub account required.
- **Different GPU?** Skip this build. [Request another model](https://github.com/willnewcombe/vram-live/issues/new?template=feature_request.md) with its name and VRAM size. Please leave out serial numbers and logs.

## First run

1. **Save your work.** Close games, OCCT and other GPU apps. Keep cooling clear and stay nearby. [Upgrading?](docs/troubleshooting.md#how-do-i-upgrade) Exit the old tray app first. Leave its sign-in switch alone.
2. [**Download the Windows ZIP**](https://github.com/willnewcombe/vram-live/releases/download/v3.5.0-beta.1/VRAM-Live35-windows-amd64.zip). If you use the [release page](https://github.com/willnewcombe/vram-live/releases/tag/v3.5.0-beta.1), choose **VRAM-Live35-windows-amd64.zip** under **Assets**. The “Source code” files and green **Code** button are for developers.
3. [Check the download](#check-the-download). Right-click the ZIP, choose **Extract All** and pick a folder you plan to keep. Open **VRAM-Live35.exe** from there. This beta is unsigned. Windows may warn you.
4. **Wait for the automatic scan.** It can temporarily use over 20 GiB. **Overview** shows two rounds of 68 sweeps. The extra 60-minute check is optional. Right-click the tray icon beside the Windows clock and choose **Notify when ready** for one silent alert if this scan reaches teal.
5. Check the result below. Press **F1** in the dashboard for the **Status guide**. **X** hides the dashboard and keeps the app running. Click its icon to reopen it. Check the hidden icons beside the clock if you can't see it.

**Automatic startup is on by default** after the initial GPU and sensor checks. Switch off **Controls → Start at Windows sign-in** to start manually. An Off choice saved from 3.4 onwards carries across upgrades. Older builds didn't record Off. [Remove the app](docs/troubleshooting.md#how-do-i-uninstall).

## Can I play now?

**Only consider trying a game when the dashboard is teal.** Keep the app running. Stop at the first glitch, driver reset or amber or red warning, even if a previous check looked good.

| What you see | What to do |
| --- | --- |
| **Blue** · Waiting or scanning | Keep games closed. [Help with waiting](docs/troubleshooting.md#why-is-it-stuck-on-waiting-for-an-idle-gpu) |
| **Teal** · Partial match | Try cautiously. The main pattern repeated. The second region is reserved but unconfirmed. |
| **Teal** · Both patterns matched | Try cautiously. Both patterns repeated in a full check. |
| **Amber** · Heat, changed errors or a shifted hold | Stop GPU work. Read **Overview**. Even if 2 GiB is held, the result may be unverified. |
| **Red** · No valid hold or hold released | Stop GPU work. Check **View report** and the last heat stop in **Controls**. |
| **Grey** · Paused or suspended | Choose **Resume scan** after a manual pause. A detected wake normally starts a new scan when idle. |

[**Read the status guide**](docs/status-guide.md) for the exact messages, what changed and what to do next. Automatic alerts leave your game in focus. Windows can hide them, so check the dashboard after long sessions.

**Want your memory back?** Choose **Pause & release** or **Controls → Exit & release memory**. **Rescan when idle** releases the current hold immediately. Sleep ends a hold too.

## Check the download

<details>
<summary>Verify the Windows ZIP in PowerShell</summary>

Open PowerShell in the folder containing the ZIP and run this command.

```powershell
Get-FileHash -Algorithm SHA256 .\VRAM-Live35-windows-amd64.zip
```

Compare the result with the ZIP line in the [3.5 checksums](https://github.com/willnewcombe/vram-live/blob/v3.5.0-beta.1/SHA256SUMS), ignoring capitalisation. If it differs, do not run the file. A matching hash checks file contents. The app has no publisher signature.

</details>

## Share a result or get help

[Report a problem](https://github.com/willnewcombe/vram-live/issues/new/choose) with the status text, app version and what you were doing. A plain description is enough. **Keep reports, ZIPs, logs and personal details private.** No need to reproduce a crash.

- [Troubleshooting](docs/troubleshooting.md) covers DirectX crashes, heat, OCCT, upgrades, sleep and reports.
- [How it works](docs/how-it-works.md) explains the CUDA memory test, the 2 GiB hold and its limits.
- [Contributing](CONTRIBUTING.md) includes build commands, tests and guidance for first-time contributors.
- [What's new](CHANGELOG.md) · [All releases](https://github.com/willnewcombe/vram-live/releases) · [Plain-text guide](llms.txt) · [Release metadata](vram-live.json)

## Licence

VRAM Live is [MIT licensed](LICENSE). Keep the copyright and licence notice with copies of the software. The included Go runtime has its [own notice](GO-LICENSE.txt).
