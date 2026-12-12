//go:build windows

package bt

import (
	"errors"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modsetupapi = syscall.NewLazyDLL("setupapi.dll")
	modcfgmgr32 = syscall.NewLazyDLL("cfgmgr32.dll")

	procSetupDiGetClassDevsW              = modsetupapi.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnumDeviceInfo             = modsetupapi.NewProc("SetupDiEnumDeviceInfo")
	procSetupDiGetDeviceRegistryPropertyW = modsetupapi.NewProc("SetupDiGetDeviceRegistryPropertyW")
	procSetupDiGetDevicePropertyW         = modsetupapi.NewProc("SetupDiGetDevicePropertyW")
	procSetupDiDestroyDeviceInfoList      = modsetupapi.NewProc("SetupDiDestroyDeviceInfoList")
	procCMGetDevNodeStatus                = modcfgmgr32.NewProc("CM_Get_DevNode_Status")
)

const (
	digcfPresent    = 0x00000002
	digcfAllClasses = 0x00000004

	spdrpFriendlyName = 0x0000000C

	// DEVPROP_TYPE_* values from devpropdef.h.
	devPropTypeByte    = 0x00000003
	devPropTypeInt16   = 0x00000004
	devPropTypeUint16  = 0x00000005
	devPropTypeInt32   = 0x00000006
	devPropTypeUint32  = 0x00000007
	devPropTypeUint64  = 0x00000009
	devPropTypeBoolean = 0x00000011
	devPropTypeString  = 0x00000012
)

var errPropertyUnavailable = errors.New("bt: device property unavailable")

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type devPropKey struct {
	FmtID guid
	PID   uint32
}

type spDevInfoData struct {
	cbSize    uint32
	ClassGUID guid
	DevInst   uint32
	Reserved  uintptr
}

// batteryKey is the Bluetooth battery level, exposed on each child device node.
var batteryKey = devPropKey{
	FmtID: guid{0x104EA319, 0x6EE2, 0x4701, [8]byte{0xBD, 0x47, 0x8D, 0xDB, 0xF4, 0x25, 0xBB, 0xE5}},
	PID:   2,
}

// connectedKey is the "device connected" flag.
var connectedKey = devPropKey{
	FmtID: guid{0x83DA6326, 0x97A6, 0x4088, [8]byte{0x94, 0x53, 0xA1, 0x92, 0x3F, 0x57, 0x3B, 0x29}},
	PID:   15,
}

// enumNodes returns every present BTHENUM device node together with an opaque
// handle set that must be released with releaseNodeSet.
func enumNodes() (nodes []devNode, hDevInfo uintptr, err error) {
	enumerator, err := syscall.UTF16PtrFromString("BTHENUM")
	if err != nil {
		return nil, 0, err
	}

	// DIGCF_ALLCLASSES is required: without it the enumerator name alone makes
	// SetupDiGetClassDevs fail with ERROR_INVALID_PARAMETER (87).
	h, _, callErr := procSetupDiGetClassDevsW.Call(
		0,
		uintptr(unsafe.Pointer(enumerator)),
		0,
		digcfPresent|digcfAllClasses,
	)
	if h == 0 || h == ^uintptr(0) {
		return nil, 0, callErr
	}

	for i := 0; ; i++ {
		did := spDevInfoData{cbSize: uint32(unsafe.Sizeof(spDevInfoData{}))}
		ok, _, _ := procSetupDiEnumDeviceInfo.Call(h, uintptr(i), uintptr(unsafe.Pointer(&did)))
		if ok == 0 {
			break
		}
		nodes = append(nodes, devNode{hDevInfo: h, data: did})
	}

	return nodes, h, nil
}

func releaseNodeSet(hDevInfo uintptr) {
	if hDevInfo != 0 {
		procSetupDiDestroyDeviceInfoList.Call(hDevInfo)
	}
}

type devNode struct {
	hDevInfo uintptr
	data     spDevInfoData
}

func (n devNode) registryProperty(property uint32) (string, error) {
	var regType, required uint32

	procSetupDiGetDeviceRegistryPropertyW.Call(
		n.hDevInfo,
		uintptr(unsafe.Pointer(&n.data)),
		uintptr(property),
		uintptr(unsafe.Pointer(&regType)),
		0, 0,
		uintptr(unsafe.Pointer(&required)),
	)
	if required == 0 {
		return "", errPropertyUnavailable
	}

	buf := make([]byte, required)
	ok, _, callErr := procSetupDiGetDeviceRegistryPropertyW.Call(
		n.hDevInfo,
		uintptr(unsafe.Pointer(&n.data)),
		uintptr(property),
		uintptr(unsafe.Pointer(&regType)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(required),
		uintptr(unsafe.Pointer(&required)),
	)
	if ok == 0 {
		return "", callErr
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&buf[0])), required/2)), nil
}

func (n devNode) friendlyName() string {
	name, err := n.registryProperty(spdrpFriendlyName)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(name)
}

func (n devNode) property(key *devPropKey) (propType uint32, data []byte, err error) {
	var required uint32

	// The sizing call fails with ERROR_INSUFFICIENT_BUFFER but still reports the
	// required size, so only a zero size means the property does not exist.
	procSetupDiGetDevicePropertyW.Call(
		n.hDevInfo,
		uintptr(unsafe.Pointer(&n.data)),
		uintptr(unsafe.Pointer(key)),
		uintptr(unsafe.Pointer(&propType)),
		0, 0,
		uintptr(unsafe.Pointer(&required)),
		0,
	)
	if required == 0 {
		return 0, nil, errPropertyUnavailable
	}

	buf := make([]byte, required)
	ok, _, callErr := procSetupDiGetDevicePropertyW.Call(
		n.hDevInfo,
		uintptr(unsafe.Pointer(&n.data)),
		uintptr(unsafe.Pointer(key)),
		uintptr(unsafe.Pointer(&propType)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(required),
		uintptr(unsafe.Pointer(&required)),
		0,
	)
	if ok == 0 {
		return 0, nil, callErr
	}
	return propType, buf, nil
}

// isOK mirrors `Get-PnpDevice -Status OK`, i.e. a device without a problem code.
func (n devNode) isOK() bool {
	var status, problem uint32
	ret, _, _ := procCMGetDevNodeStatus.Call(
		uintptr(unsafe.Pointer(&status)),
		uintptr(unsafe.Pointer(&problem)),
		uintptr(n.data.DevInst),
		0,
	)
	if ret != 0 { // CR_SUCCESS
		return false
	}
	return problem == 0
}

func (n devNode) battery() *int {
	propType, data, err := n.property(&batteryKey)
	if err != nil {
		return nil
	}
	v, ok := decodeNumber(propType, data)
	if !ok || v < 0 {
		return nil
	}
	if v > 100 {
		v = 100
	}
	return &v
}

func (n devNode) connected() bool {
	propType, data, err := n.property(&connectedKey)
	if err != nil || len(data) == 0 {
		return false
	}
	v, ok := decodeNumber(propType, data)
	return ok && v != 0
}

func decodeNumber(propType uint32, data []byte) (int, bool) {
	switch propType {
	case devPropTypeBoolean:
		if len(data) < 1 {
			return 0, false
		}
		if data[0] == 0 {
			return 0, true
		}
		return 1, true
	case devPropTypeByte:
		if len(data) < 1 {
			return 0, false
		}
		return int(data[0]), true
	case devPropTypeInt16:
		if len(data) < 2 {
			return 0, false
		}
		return int(*(*int16)(unsafe.Pointer(&data[0]))), true
	case devPropTypeUint16:
		if len(data) < 2 {
			return 0, false
		}
		return int(*(*uint16)(unsafe.Pointer(&data[0]))), true
	case devPropTypeInt32, devPropTypeUint32:
		if len(data) < 4 {
			return 0, false
		}
		return int(*(*uint32)(unsafe.Pointer(&data[0]))), true
	case devPropTypeUint64:
		if len(data) < 8 {
			return 0, false
		}
		return int(*(*uint64)(unsafe.Pointer(&data[0]))), true
	case devPropTypeString:
		if len(data) < 2 {
			return 0, false
		}
		s := syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&data[0])), len(data)/2))
		v, err := strconv.Atoi(strings.TrimSpace(s))
		return v, err == nil
	}
	return 0, false
}
