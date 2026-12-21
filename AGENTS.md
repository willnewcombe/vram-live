# Working on VRAM Live

- Read [the README](README.md) and [how it works](docs/how-it-works.md). Check [release metadata](release/vram-live.json) for the current beta and supported hardware.
- Use the [repository map](CONTRIBUTING.md#repository-map) to find the relevant package and its tests. For code changes, follow the [simulation, vet and Windows build steps](CONTRIBUTING.md#change-the-code) from the repository root. The build target is `./cmd/vram-live`. Build without launching the executable. Launching it automatically starts a high-memory test when idle.
- Keep all personal files, raw results, paths and serial numbers out of commits, reports and issues. Use synthetic test data.
- Keep Scan only, the original RTX 3090 Ti 24 GB hold and the optional Learn & hold mode distinct. A completed one-round test must never imply ongoing protection. Keep sign-in registration exclusive to the original 3090 Ti mode. Only restart learning after wake if a learned hold was active. Discard the old evidence. Never learn from verification errors or persist addresses.
- Keep device, temperature and fresh-memory failure checks intact. A hold describes observed allocations. Never present it as a repair or guarantee of physical placement.
- Update user-facing guidance when status wording changes. For a release, review `release/SHA256SUMS`, `release/vram-live.json`, `release/START-HERE.txt`, the README, changelog, download page and build commands together. Run `python scripts/check_release.py`. Use the corresponding tagged source and toolchain to reproduce a published binary.
- Report simulation results separately from tests run on native Windows or a real GPU.
