//go:build windows && amd64

package worker

import (
	"math"
	"unsafe"
)

// Win64 nvmlFieldValue_t. The last eight bytes are the nvmlValue_t union.
// https://docs.nvidia.com/deploy/nvml-api/latest/api/structnvmlFieldValue__t.html
type nvmlReading struct {
	field, scope       uint32
	timestamp, latency int64
	kind, status       uint32
	raw                uint64
}

const memoryTempField = 82 // NVML_FI_DEV_MEMORY_TEMP
var queryTemperatureField = nv.NewProc("nvmlDeviceGetFieldValues")

// Zero means unavailable. Never substitute the GPU core temperature.
// Check both NVML return codes, as required by the field-value API.
func (b *board) vramTemp() int {
	if b.handle == 0 || queryTemperatureField.Find() != nil {
		return 0
	}
	f := nvmlReading{field: memoryTempField, status: ^uint32(0)}
	if unsafe.Sizeof(f) != 40 || unsafe.Offsetof(f.raw) != 32 {
		return 0
	}
	rc, _, _ := queryTemperatureField.Call(b.handle, 1, uintptr(unsafe.Pointer(&f)))
	if rc != 0 || f.status != 0 || f.field != memoryTempField {
		return 0
	}
	var c uint64
	switch f.kind {
	case 0: // double
		v := math.Float64frombits(f.raw)
		if !(v >= 1 && v <= 150) {
			return 0
		}
		c = uint64(math.Ceil(v))
	case 1, 2, 5: // unsigned int, unsigned long, signed int (all 32 bits on Win64)
		c = uint64(uint32(f.raw))
	case 3, 4: // unsigned and signed long long
		c = f.raw
	case 6: // unsigned short
		c = uint64(uint16(f.raw))
	default:
		return 0
	}
	// Negative signed integers appear as large unsigned values.
	if c < 1 || c > 150 {
		return 0
	}
	return int(c)
}
