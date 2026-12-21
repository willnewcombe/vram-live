# CUDA memory test

The Windows program embeds `mem.cubin` at build time. The source in `mem.cu` implements the write and verification passes for one 16 MiB allocation at a time. The result records mismatched words and a bitmap of affected 1 MiB regions within the allocation. These offsets cannot identify a physical memory chip.

## Rebuilding the kernel

From the repository root, make CUDA 12.8 NVRTC available and run this command with Python 3.

```sh
python internal/worker/gpu/build.py
```

If the loader cannot find NVRTC, pass the full path to the NVRTC shared library as the first argument. The script replaces `mem.cubin` with a new build targeting `sm_86`. Rebuild the Go executable afterwards. See the [build guide](../../../CONTRIBUTING.md#change-the-code) for the compiler flags, tests and limitations.
