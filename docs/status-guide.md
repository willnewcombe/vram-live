# VRAM Live 3.6 status guide

[Setup and download](../README.md#first-run) · [Troubleshooting](troubleshooting.md) · [How the test works](how-it-works.md)

Click the tray icon beside the Windows clock to see **Overview**. Press **F1** for the in-app guide. Press **Esc** there to return. Start with the heading. The ring tracks progress during a scan and the amount reserved during a hold. The report is a snapshot.

- **[Scan only](#scan-only)** on supported desktop RTX 30 and 40 series cards other than the 24 GB RTX 3090 Ti. One test ends with a report.
- **[Experimental hold](#experimental-hold)** on the 24 GB RTX 3090 Ti. A matching pattern can lead to a second round and continued monitoring.

## Scan only

| Heading | What to do |
| --- | --- |
| **Waiting for an idle GPU** | Close games, benchmarks and fullscreen apps. Keep cooling clear. [Still waiting?](troubleshooting.md#why-is-it-stuck-on-waiting-for-an-idle-gpu) |
| **Scanning memory** | Wait for one round of 68 sweeps. Keep other GPU apps closed. **Pause** cancels the scan. |
| **No errors observed** · Blue | This test finished. Open **View report** to see how much memory it checked. A clean sample cannot rule out intermittent faults or explain a game crash. |
| **Errors detected** · Red | The app read a different value from what it wrote. Stop GPU work. Check **View report** for the test result. [What do the counts mean?](troubleshooting.md#what-do-the-error-counts-mean) |
| **Scan stopped** · Red | The scan couldn't complete. Read the reason on **Overview** and check the report if available. A stopped scan gives no all-clear. |
| **Near temperature limit** · Amber | Stop GPU work and let the card cool. The app stops testing at 80 °C core or 96 °C memory when available. |
| **Scan paused** or **Waiting for wake** | After waking, start a fresh scan manually if you need one. |

**There is no teal result in Scan only.** When the test ends it frees its memory. You can exit via **Controls → Exit VRAM Live**. The app does not reserve suspect memory, keep testing during a game, set up startup or automatically retest after wake in this mode.

## Experimental hold

The rest of this guide applies only to the **RTX 3090 Ti 24 GB**.

**Can I play?** Only consider it when **Overview** shows a teal **Partial match** or **Both patterns matched**. Keep VRAM Live running. Stop if you see a glitch, a driver reset or an amber or red warning. Even teal cannot guarantee a stable game.

### Blue · Wait with games closed

| Heading | What's happening | Next step |
| --- | --- | --- |
| **Scan pending** | The app is preparing a scan or waiting for current readings. | Keep games and GPU tests closed. |
| **Waiting for an idle GPU** | It needs enough free memory, low GPU use and no detected fullscreen app. | Close games, OCCT and fullscreen video. [Still waiting?](troubleshooting.md#why-is-it-stuck-on-waiting-for-an-idle-gpu) |
| **Scanning memory** or **Looking for errors** | Round one looks for a repeatable pattern. | Wait for the second round or a stop reason. |
| **Testing fresh memory** | Round two tests newly allocated buffers and checks the ones being held. | Wait for the final result. The sweep counter restarts at 1 for this round. |
| **Checking this hold** | The optional extended check is running. | Leave the GPU free. This hour-long test is optional. Pausing it releases the hold. |

Want to leave the dashboard closed? Right-click the tray icon and select **Notify when ready** during a normal scan. It requests one silent notification if that scan reaches teal. Windows may hide notifications. Reopen **Overview** to check.

### Teal · Try cautiously

| Heading | What's confirmed | What remains uncertain |
| --- | --- | --- |
| **Partial match** | The main pattern repeated. The app reserved the predicted second region too. | The two checks didn't confirm the same error in that second region. |
| **Both patterns matched** | The main pattern repeated and both checks saw an error in the same small region of the second group. | Windows or the driver may move the memory later. |

Both states keep 2 GiB allocated, plus overhead. You can close the dashboard with **X**. Leave the tray app running. **Rescan when idle** immediately gives up this hold. In 3.2 the partial result was amber and called **Second pattern uncertain**. Use the guide for your version.

### Amber · Stop games and other GPU work

| Heading | What it means | Next step |
| --- | --- | --- |
| **Near temperature limit** | The GPU core reached 78 °C or the memory reached 92 °C. | Let the card cool. At 80 °C core or 96 °C memory the app releases the hold. |
| **Main pattern changed** | A check couldn't confirm enough of the original errors. | Leave GPU apps closed while the app checks again. Look for a new status. |
| **New errors inside hold** | The app saw unexpected errors inside its reserved buffers. | Leave VRAM Live running and the GPU idle for a recheck. Review the report. |
| **Shifted hold** | A repeated error beyond the usual range made the app select a different group of 128 buffers. | Open **View report**. Check **Discovery summary** for the range, then **Verification pairs** for repeat counts. This is a diagnostic result. |

**Extra errors keep the session unverified.** Even if a later check finds no errors in fresh memory, a shifted or otherwise unverified hold stays amber while active. A second group that was merely *unconfirmed* is different from an *unexpected* error. That is why a partial match can be teal.

### Red · No active hold

| Heading | Next step |
| --- | --- |
| **Hold released** | Close other GPU apps, exit fullscreen and let the PC sit untouched. After an eligible heat stop, one fresh scan can begin once the card is cool and idle. [Cooldown requirements](troubleshooting.md#what-happens-after-a-heat-stop) |
| **No valid hold** | Read the sentence beneath the heading. Open **View report** if available. Check **Controls** for the last heat stop. |

Common reasons for **No valid hold** include the following.

- **No matching pattern.** The scan couldn't reproduce this particular pattern. A previous OCCT error still matters.
- **Errors outside the planned range.** The selection rules couldn't fit the evidence into a 2 GiB hold with the required margins, or an isolated error didn't qualify for a shift. A chunk number counts allocations within this scan. It cannot identify a damaged chip.
- **Fresh memory error.** Memory allocated separately from the hold returned a wrong value. Stop GPU work and inspect **Fresh memory** in the report.
- **Sensor or device error.** Check the [hardware requirements](../README.md#will-it-work-on-my-pc) and the specific message. A memory sensor that was never available shows **N/A**. Losing a previously available reading stops the check.

Avoid repeatedly rescanning just to get teal. Keep important data backed up and avoid critical work on a faulty card.

### Grey · Monitoring is off

- **Paused** means the memory is released. Choose **Resume scan** when ready. A manual pause survives sleep.
- **Waiting for wake** means the session was suspended. A detected wake starts fresh checks when idle unless you paused manually. Check **Overview** again before playing.

## If the status changed mid-game

Close the game if the app warned or the graphics glitched. Check **Controls → Open results folder**, choose the folder for the time you played and open `Report.html`. A new scan gets its own folder. The session history helps you compare when temperatures rose and errors appeared. Timing alone cannot explain the crash.

Automatic alerts leave your game in focus. Windows may hide them. VRAM Live cannot stop a game for you. [What to share in a public issue](troubleshooting.md#where-are-my-logs-and-what-should-i-share)
