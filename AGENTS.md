# Working on VRAM Live

- Start with README.md and docs/how-it-works.md. Check vram-live.json for the current beta and supported hardware.
- For code changes, follow the Linux simulation, vet and Windows cross-build steps in CONTRIBUTING.md. Build without launching the executable. Launching it automatically starts a high-memory test when idle.
- Keep all personal files, raw results, paths and serial numbers out of commits, reports and issues. Use synthetic test data.
- Keep device, temperature and fresh-memory failure checks intact. A hold describes observed allocations. Never present it as a repair or guarantee of physical placement.
- Update user-facing guidance when status wording changes. For a release, check SHA256SUMS, vram-live.json, README.md, CHANGELOG.md, START-HERE.txt, build commands and the release asset names together.
- Report simulation results separately from tests run on native Windows or a real GPU.
