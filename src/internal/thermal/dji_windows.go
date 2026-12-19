//go:build windows

// Package thermal wraps the DJI Thermal SDK (libdirp.dll) via syscall,
// reproducing the behavior of thermal_parser.thermal.Thermal.parse_dirp2.
package thermal

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// dirpMeasurementParams mirrors struct dirp_measurement_params_t (x86_64).
// Field order MUST match the Python ctypes Structure exactly.
type dirpMeasurementParams struct {
	Distance   float32
	Humidity   float32
	Emissivity float32
	Reflection float32
}

type dirpResolution struct {
	Width  uint32
	Height uint32
}

type dirpRJPEGVersion struct {
	Rjpeg  uint32
	Header uint32
	Curve  uint32
}

const (
	dirpSuccess int = 0
	realIRW     int = 640
	realIRH     int = 512
)

var (
	dllDirp       *syscall.DLL
	procSetVerbose *syscall.Proc
	procCreate    *syscall.Proc
	procDestroy   *syscall.Proc
	procGetVersion *syscall.Proc
	procGetRes    *syscall.Proc
	procMeasureEx *syscall.Proc
)

// Load initializes the DJI SDK DLL. dllPath is the absolute path to
// libdirp.dll (its dependencies libv_dirp.dll / libv_iirp.dll must sit
// in the same directory).
func Load(dllPath string) error {
	abs, err := filepath.Abs(dllPath)
	if err != nil {
		return err
	}
	dllDirp, err = syscall.LoadDLL(abs)
	if err != nil {
		return fmt.Errorf("load libdirp.dll: %w", err)
	}
	if procSetVerbose, err = dllDirp.FindProc("dirp_set_verbose_level"); err != nil {
		return err
	}
	if procCreate, err = dllDirp.FindProc("dirp_create_from_rjpeg"); err != nil {
		return err
	}
	if procDestroy, err = dllDirp.FindProc("dirp_destroy"); err != nil {
		return err
	}
	if procGetVersion, err = dllDirp.FindProc("dirp_get_rjpeg_version"); err != nil {
		return err
	}
	if procGetRes, err = dllDirp.FindProc("dirp_get_rjpeg_resolution"); err != nil {
		return err
	}
	if procMeasureEx, err = dllDirp.FindProc("dirp_measure_ex"); err != nil {
		return err
	}
	// Silence SDK logs.
	_, _, _ = procSetVerbose.Call(uintptr(0))
	return nil
}

// ParseDJI reads a DJI R-JPEG file and returns the temperature matrix
// (row-major, Height x Width) in degrees Celsius, float32.
// It reproduces parse_dirp2 with m2ea_mode=true (uses the R-JPEG's
// embedded measurement parameters, no exiftool needed).
func ParseDJI(raw []byte) ([]float32, int, int, error) {
	if dllDirp == nil {
		return nil, 0, 0, errors.New("thermal.Load not called")
	}
	if len(raw) == 0 {
		return nil, 0, 0, errors.New("empty input")
	}

	var handle uintptr
	// Pin raw's backing array and handle so the GC cannot move them while
	// the synchronous DLL call is in flight.
	var pinner runtime.Pinner
	defer pinner.Unpin()
	pinner.Pin(&raw[0])
	pinner.Pin(&handle)

	ret, _, err := procCreate.Call(
		uintptr(unsafe.Pointer(&raw[0])),
		uintptr(int32(len(raw))),
		uintptr(unsafe.Pointer(&handle)),
	)
	if ret != uintptr(dirpSuccess) {
		return nil, 0, 0, fmt.Errorf("dirp_create_from_rjpeg failed: ret=%d (%v)", int32(ret), err)
	}
	destroyed := false
	defer func() {
		if !destroyed && handle != 0 {
			_, _, _ = procDestroy.Call(handle)
		}
	}()

	var ver dirpRJPEGVersion
	if ret, _, _ := procGetVersion.Call(handle, uintptr(unsafe.Pointer(&ver))); int(ret) != dirpSuccess {
		return nil, 0, 0, fmt.Errorf("dirp_get_rjpeg_version failed: ret=%d", int32(ret))
	}

	var res dirpResolution
	if ret, _, _ := procGetRes.Call(handle, uintptr(unsafe.Pointer(&res))); int(ret) != dirpSuccess {
		return nil, 0, 0, fmt.Errorf("dirp_get_rjpeg_resolution failed: ret=%d", int32(ret))
	}
	w, h := int(res.Width), int(res.Height)
	if w == 0 || h == 0 {
		w, h = realIRW, realIRH
	}

	total := w * h
	buf := make([]float32, total)
	if ret, _, _ := procMeasureEx.Call(
		handle,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(int32(total*4)),
	); int(ret) != dirpSuccess {
		return nil, 0, 0, fmt.Errorf("dirp_measure_ex failed: ret=%d", int32(ret))
	}

	destroyed = true
	_, _, _ = procDestroy.Call(handle)
	return buf, h, w, nil
}
