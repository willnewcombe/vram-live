package worker

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var sys = filepath.Join(os.Getenv("SystemRoot"), "System32")
var cuda = syscall.NewLazyDLL(filepath.Join(sys, "nvcuda.dll"))
var nv = syscall.NewLazyDLL(filepath.Join(sys, "nvml.dll"))
var utilisation = nv.NewProc("nvmlDeviceGetUtilizationRates")
var alloc = cuda.NewProc("cuMemAlloc_v2")
var wr = cuda.NewProc("cuMemcpyHtoD_v2")
var rd = cuda.NewProc("cuMemcpyDtoH_v2")
var release = cuda.NewProc("cuMemFree_v2")
var sensor = nv.NewProc("nvmlDeviceGetTemperature")

type board struct {
	dev                    int32
	module, kernel, output uintptr
	arg                    struct {
		data, result       uintptr
		seed, mode, verify uint32
	}
	handle       uintptr
	id           string
	major, minor int32
}

func check(name string, r uintptr) {
	if r != 0 {
		panic(fmt.Sprintf("%s returned %d. Scan incomplete.", name, r))
	}
}
func openGPU() *board {
	runtime.LockOSThread()
	for _, dll := range []*syscall.LazyDLL{cuda, nv} {
		if err := dll.Load(); err != nil {
			panic(err)
		}
	}
	r, _, _ := cuda.NewProc("cuInit").Call(0)
	check("cuInit", r)
	var count int32
	r, _, _ = cuda.NewProc("cuDeviceGetCount").Call(uintptr(unsafe.Pointer(&count)))
	check("CUDA enumeration", r)
	if count != 1 {
		panic("Expected a single CUDA GPU. No test started.")
	}
	b := new(board)
	r, _, _ = cuda.NewProc("cuDeviceGet").Call(uintptr(unsafe.Pointer(&b.dev)), 0)
	check("cuDeviceGet", r)
	var name [256]byte
	r, _, _ = cuda.NewProc("cuDeviceGetName").Call(uintptr(unsafe.Pointer(&name[0])), 256, uintptr(b.dev))
	check("cuDeviceGetName", r)
	b.id = strings.TrimRight(string(name[:]), "\x00")
	// CU_DEVICE_ATTRIBUTE_COMPUTE_CAPABILITY_MAJOR and _MINOR.
	attr := cuda.NewProc("cuDeviceGetAttribute")
	r, _, _ = attr.Call(uintptr(unsafe.Pointer(&b.major)), 75, uintptr(b.dev))
	check("CUDA architecture major", r)
	r, _, _ = attr.Call(uintptr(unsafe.Pointer(&b.minor)), 76, uintptr(b.dev))
	check("CUDA architecture minor", r)
	r, _, _ = nv.NewProc("nvmlInit_v2").Call()
	check("NVML init", r)
	var pci [64]byte
	r, _, _ = cuda.NewProc("cuDeviceGetPCIBusId").Call(uintptr(unsafe.Pointer(&pci[0])), 64, uintptr(b.dev))
	check("PCI ID", r)
	r, _, _ = nv.NewProc("nvmlDeviceGetHandleByPciBusId_v2").Call(uintptr(unsafe.Pointer(&pci[0])), uintptr(unsafe.Pointer(&b.handle)))
	check("NVML device", r)
	var ctx uintptr
	r, _, _ = cuda.NewProc("cuDevicePrimaryCtxRetain").Call(uintptr(unsafe.Pointer(&ctx)), uintptr(b.dev))
	check("CUDA context", r)
	r, _, _ = cuda.NewProc("cuCtxSetCurrent").Call(ctx)
	check("cuCtxSetCurrent", r)
	b.temp()
	return b
}
func (b *board) profile() (Stats, error) {
	_, total := b.mem()
	return deviceStats(b.id, int(b.major), int(b.minor), total)
}

func (b *board) close() {
	if b.output != 0 {
		release.Call(b.output)
	}
	if b.module != 0 {
		cuda.NewProc("cuModuleUnload").Call(b.module)
	}

	cuda.NewProc("cuDevicePrimaryCtxRelease_v2").Call(uintptr(b.dev))
	nv.NewProc("nvmlShutdown").Call()
}
func (b *board) temp() int {
	var t uint32
	r, _, _ := sensor.Call(b.handle, 0, uintptr(unsafe.Pointer(&t)))
	check("GPU core sensor", r)
	if t < 1 || t > 130 {
		panic(fmt.Sprintf("Invalid GPU core sensor reading (%d). Thermal status unknown.", t))
	}
	return int(t)
}
func (b *board) mem() (uint64, uint64) {
	var f, t uint64
	r, _, _ := cuda.NewProc("cuMemGetInfo_v2").Call(uintptr(unsafe.Pointer(&f)), uintptr(unsafe.Pointer(&t)))
	check("cuMemGetInfo", r)
	return f, t
}
func (b *board) get() uintptr {
	var p uintptr
	r, _, _ := alloc.Call(uintptr(unsafe.Pointer(&p)), size)
	if r == 2 {
		return 0
	}
	check("CUDA allocation", r)
	return p
}
func (b *board) free(p uintptr) { r, _, _ := release.Call(p); check("CUDA free", r) }
func (b *board) write(p uintptr, a []uint32) {
	r, _, _ := wr.Call(p, uintptr(unsafe.Pointer(&a[0])), uintptr(len(a)*4))
	runtime.KeepAlive(a)
	check("CUDA write", r)
}
func (b *board) read(p uintptr, a []uint32) {
	r, _, _ := rd.Call(uintptr(unsafe.Pointer(&a[0])), p, uintptr(len(a)*4))
	runtime.KeepAlive(a)
	check("CUDA read", r)
}

//go:embed gpu/mem.cubin
var cubin []byte
var launch = cuda.NewProc("cuLaunchKernel")
var syncGPU = cuda.NewProc("cuCtxSynchronize")

func (b *board) initTest() {
	r, _, _ := cuda.NewProc("cuModuleLoadData").Call(uintptr(unsafe.Pointer(&b.module)), uintptr(unsafe.Pointer(&cubin[0])))
	check("load sm_86 kernel", r)
	name := []byte("sweep\x00")
	r, _, _ = cuda.NewProc("cuModuleGetFunction").Call(uintptr(unsafe.Pointer(&b.kernel)), b.module, uintptr(unsafe.Pointer(&name[0])))
	check("load sweep", r)
	r, _, _ = alloc.Call(uintptr(unsafe.Pointer(&b.output)), maxBlocks*stride*4)
	check("allocate status buffer", r)
}
func (b *board) dispatch(p uintptr, slot int, seed, mode, verify uint32) {
	if slot < 0 || slot >= maxBlocks || p == 0 || b.output == 0 {
		panic("invalid dispatch")
	}
	a := &b.arg
	a.data = p
	a.result = b.output + uintptr(slot*stride*4)
	a.seed = seed
	a.mode = mode
	a.verify = verify
	args := [5]unsafe.Pointer{unsafe.Pointer(&a.data), unsafe.Pointer(&a.result), unsafe.Pointer(&a.seed), unsafe.Pointer(&a.mode), unsafe.Pointer(&a.verify)}
	r, _, _ := launch.Call(b.kernel, 2048, 1, 1, 256, 1, 1, 0, 0, uintptr(unsafe.Pointer(&args[0])), 0)
	runtime.KeepAlive(args)
	runtime.KeepAlive(b)
	check("CUDA sweep", r)
}
func (b *board) sync()            { r, _, _ := syncGPU.Call(); check("CUDA synchronization", r) }
func (b *board) results() uintptr { return b.output }

func (b *board) load() int {
	var pct [2]uint32
	rc, _, _ := utilisation.Call(b.handle, uintptr(unsafe.Pointer(&pct[0])))
	check("GPU activity sensor", rc)
	if pct[0] > 100 {
		fail("Invalid GPU activity sensor")
	}
	return int(pct[0])
}
