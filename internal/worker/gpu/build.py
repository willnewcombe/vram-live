"""Optional rebuild of embedded Ampere kernel. Requires NVIDIA CUDA 12.8 NVRTC."""
import ctypes as ct
import sys,os
from pathlib import Path
os.chdir(Path(__file__).resolve().parent)
lib=ct.CDLL(sys.argv[1] if len(sys.argv)>1 else ('nvrtc64_120_0.dll' if os.name=='nt' else 'libnvrtc.so.12'))
prog=ct.c_void_p()
def check(code):
    if code: raise RuntimeError('NVRTC returned '+str(code))
check(lib.nvrtcCreateProgram(ct.byref(prog),Path('mem.cu').read_bytes(),b'mem.cu',0,None,None))
opts=(ct.c_char_p*2)(b'-arch=sm_86',b'-std=c++14')
rc=lib.nvrtcCompileProgram(prog,len(opts),opts)
n=ct.c_size_t()
check(lib.nvrtcGetProgramLogSize(prog,ct.byref(n)))
buf=ct.create_string_buffer(n.value)
check(lib.nvrtcGetProgramLog(prog,buf))
print(buf.value.decode())
check(rc)
check(lib.nvrtcGetCUBINSize(prog,ct.byref(n)))
buf=ct.create_string_buffer(n.value)
check(lib.nvrtcGetCUBIN(prog,buf))
Path('mem.cubin').write_bytes(buf.raw)
check(lib.nvrtcDestroyProgram(ct.byref(prog)))
