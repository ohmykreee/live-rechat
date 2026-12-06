//go:build windows && (amd64 || arm64)

// WFP type definitions and constants in this file are adapted from
// github.com/slackhq/nebula/wfp (MIT) and wireguard-windows (MIT). See NOTICE.
package firewall

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// FWPM layer GUIDs (fwpmu.h).
//
// FWPM_LAYER_ALE_AUTH_RECV_ACCEPT_V4 = e1cd9fe7-f4b5-4273-96c0-592e487b8650
// FWPM_LAYER_ALE_AUTH_RECV_ACCEPT_V6 = a3b42c97-9f04-4672-b87e-cee9c483257f
var (
	fwpmLayerAleAuthRecvAcceptV4 = windows.GUID{
		Data1: 0xe1cd9fe7, Data2: 0xf4b5, Data3: 0x4273,
		Data4: [8]byte{0x96, 0xc0, 0x59, 0x2e, 0x48, 0x7b, 0x86, 0x50},
	}
	fwpmLayerAleAuthRecvAcceptV6 = windows.GUID{
		Data1: 0xa3b42c97, Data2: 0x9f04, Data3: 0x4672,
		Data4: [8]byte{0xb8, 0x7e, 0xce, 0xe9, 0xc4, 0x83, 0x25, 0x7f},
	}
)

// FWPM_CONDITION_IP_PROTOCOL = 3971ef2b-623e-4f9a-8cb1-6e79b806b9a7
var fwpmConditionIPProtocol = windows.GUID{
	Data1: 0x3971ef2b, Data2: 0x623e, Data3: 0x4f9a,
	Data4: [8]byte{0x8c, 0xb1, 0x6e, 0x79, 0xb8, 0x06, 0xb9, 0xa7},
}

// FWPM_CONDITION_IP_LOCAL_PORT = 0c1ba1af-5765-453f-af22-a8f791ac775b
var fwpmConditionIPLocalPort = windows.GUID{
	Data1: 0x0c1ba1af, Data2: 0x5765, Data3: 0x453f,
	Data4: [8]byte{0xaf, 0x22, 0xa8, 0xf7, 0x91, 0xac, 0x77, 0x5b},
}

// IPPROTO_TCP from in.h.
const ipprotoTCP uint8 = 6

// FWP_ACTION_TYPE values (fwptypes.h). PERMIT is terminating.
const fwpActionPermit uint32 = 0x00001002 // 0x2 | FWP_ACTION_FLAG_TERMINATING(0x1000)

// FWP_DATA_TYPE values we use.
const (
	fwpUint8  uint32 = 1
	fwpUint16 uint32 = 2
)

// FWP_MATCH_TYPE values.
const fwpMatchEqual uint32 = 0

// FWPM_SESSION flags.
const fwpmSessionFlagDynamic uint32 = 0x1

// FWPM_FILTER_FLAG_CLEAR_ACTION_RIGHT prevents lower-priority filters in other
// sublayers, notably Windows Defender Firewall's MPSSVC_WF sublayer, which
// shares our 0xFFFF weight, from overriding this PERMIT. Without it, a default
// firewall block at the same sublayer weight can still win arbitration.
const fwpmFilterFlagClearActionRight uint32 = 0x8

// RPC authentication.
// RPC_C_AUTHN_WINNT works on workgroup machines with no domain context.
const rpcCAuthnWinNT uint32 = 10

// fwpByteBlob (FWP_BYTE_BLOB). 16 bytes on 64-bit.
type fwpByteBlob struct {
	size uint32
	_    uint32 // padding
	data *uint8
}

// fwpValue0 / FWP_CONDITION_VALUE0 layout. 16 bytes on 64-bit.
// The union is pointer-sized; types <= 32 bits (UINT8/16/32, INT8/16/32, float)
// live inline in the low bytes of value, while UINT64/INT64/double and aggregate
// types are stored by pointer.
type fwpValue0 struct {
	type_ uint32
	_     uint32 // padding before union to 8-byte alignment
	value uintptr
}

// fwpmDisplayData0 / FWPM_DISPLAY_DATA0. 16 bytes on 64-bit.
type fwpmDisplayData0 struct {
	name        *uint16
	description *uint16
}

// fwpmAction0 / FWPM_ACTION0. 20 bytes; no leading padding because actionType
// is uint32 and GUID's first field is uint32.
type fwpmAction0 struct {
	actionType uint32
	filterType windows.GUID
}

// fwpmFilterCondition0. 40 bytes on 64-bit.
type fwpmFilterCondition0 struct {
	fieldKey       windows.GUID // 16
	matchType      uint32       // 4
	_              uint32       // 4 padding
	conditionValue fwpValue0    // 16
}

// fwpmFilter0. 200 bytes on 64-bit.
type fwpmFilter0 struct {
	filterKey           windows.GUID
	displayData         fwpmDisplayData0
	flags               uint32
	_                   uint32 // padding before *GUID
	providerKey         *windows.GUID
	providerData        fwpByteBlob
	layerKey            windows.GUID
	subLayerKey         windows.GUID
	weight              fwpValue0
	numFilterConditions uint32
	_                   uint32 // padding before pointer
	filterCondition     *fwpmFilterCondition0
	action              fwpmAction0
	_                   [4]byte // layout correction
	providerContextKey  windows.GUID
	reserved            *windows.GUID
	filterID            uint64
	effectiveWeight     fwpValue0
}

// fwpmSublayer0. 72 bytes on 64-bit.
type fwpmSublayer0 struct {
	subLayerKey  windows.GUID
	displayData  fwpmDisplayData0
	flags        uint32
	_            uint32 // padding before *GUID
	providerKey  *windows.GUID
	providerData fwpByteBlob
	weight       uint16
	_            [6]byte // padding to 72 bytes
}

// fwpmSession0. 72 bytes on 64-bit.
type fwpmSession0 struct {
	sessionKey           windows.GUID
	displayData          fwpmDisplayData0
	flags                uint32
	txnWaitTimeoutInMSec uint32
	processId            uint32
	_                    uint32 // padding before *SID
	sid                  *windows.SID
	username             *uint16
	kernelMode           uint8
	_                    [7]byte // tail padding
}

// fwpuclnt.dll bindings. Only the calls we use.
var (
	modFwpuclnt          = windows.NewLazySystemDLL("fwpuclnt.dll")
	procFwpmEngineOpen0  = modFwpuclnt.NewProc("FwpmEngineOpen0")
	procFwpmEngineClose0 = modFwpuclnt.NewProc("FwpmEngineClose0")
	procFwpmSubLayerAdd0 = modFwpuclnt.NewProc("FwpmSubLayerAdd0")
	procFwpmFilterAdd0   = modFwpuclnt.NewProc("FwpmFilterAdd0")
)

// wfpSession holds an engine handle for one dynamic session. When the handle
// closes, Windows deletes the sublayer and filters added through it.
type wfpSession struct {
	engine uintptr
}

// Close releases the engine handle. Safe to call on a nil receiver.
func (s *wfpSession) Close() {
	if s == nil || s.engine == 0 {
		return
	}
	procFwpmEngineClose0.Call(s.engine)
	s.engine = 0
}

// permitTCPPort installs PERMIT filters at the IPv4 and IPv6 ALE receive/accept
// layers for the given local TCP port. Inbound connections to that port bypass
// Windows Defender Firewall for as long as the session stays open.
func permitTCPPort(port uint16) (*wfpSession, error) {
	if err := modFwpuclnt.Load(); err != nil {
		return nil, fmt.Errorf("load fwpuclnt.dll: %w", err)
	}
	session, sublayerKey, err := newWFPSession()
	if err != nil {
		return nil, err
	}
	if err := addTCPPortFilter(session.engine, sublayerKey, fwpmLayerAleAuthRecvAcceptV4, port); err != nil {
		session.Close()
		return nil, fmt.Errorf("add v4 filter: %w", err)
	}
	if err := addTCPPortFilter(session.engine, sublayerKey, fwpmLayerAleAuthRecvAcceptV6, port); err != nil {
		session.Close()
		return nil, fmt.Errorf("add v6 filter: %w", err)
	}
	return session, nil
}

func newWFPSession() (*wfpSession, windows.GUID, error) {
	engine, err := openDynamicEngine()
	if err != nil {
		return nil, windows.GUID{}, err
	}
	sublayerKey, err := registerSublayer(engine)
	if err != nil {
		procFwpmEngineClose0.Call(engine)
		return nil, windows.GUID{}, err
	}
	return &wfpSession{engine: engine}, sublayerKey, nil
}

func openDynamicEngine() (uintptr, error) {
	session := fwpmSession0{flags: fwpmSessionFlagDynamic}
	var engine uintptr
	result, _, _ := procFwpmEngineOpen0.Call(
		0, // serverName == NULL (local)
		uintptr(rpcCAuthnWinNT),
		0, // authIdentity == NULL
		uintptr(unsafe.Pointer(&session)),
		uintptr(unsafe.Pointer(&engine)),
	)
	if result != 0 {
		return 0, fmt.Errorf("FwpmEngineOpen0: 0x%x", result)
	}
	return engine, nil
}

// registerSublayer adds a session-scoped sublayer with a fresh GUID and weight
// 0xFFFF so its filters arbitrate above the firewall's default sublayer. The
// sublayer is dynamic and is removed when the engine handle closes.
func registerSublayer(engine uintptr) (windows.GUID, error) {
	key, err := windows.GenerateGUID()
	if err != nil {
		return windows.GUID{}, fmt.Errorf("GenerateGUID for sublayer: %w", err)
	}
	name, _ := windows.UTF16PtrFromString("live-rechat temporary firewall sublayer")
	description, _ := windows.UTF16PtrFromString("Permits the local web port while live-rechat runs")
	sublayer := fwpmSublayer0{
		subLayerKey: key,
		displayData: fwpmDisplayData0{name: name, description: description},
		weight:      0xFFFF,
	}
	result, _, _ := procFwpmSubLayerAdd0.Call(
		engine,
		uintptr(unsafe.Pointer(&sublayer)),
		0, // sd == NULL
	)
	if result != 0 {
		return windows.GUID{}, fmt.Errorf("FwpmSubLayerAdd0: 0x%x", result)
	}
	return key, nil
}

// addTCPPortFilter installs a PERMIT filter that matches
// (IP_PROTOCOL == TCP) AND (IP_LOCAL_PORT == port).
// FWP_UINT8 and FWP_UINT16 are <= 32 bits, so they live inline in the
// FWP_VALUE0 union.
func addTCPPortFilter(engine uintptr, sublayerKey, layer windows.GUID, port uint16) error {
	name, _ := windows.UTF16PtrFromString("live-rechat temporary web port rule")
	description, _ := windows.UTF16PtrFromString("Permits inbound TCP to the live-rechat web port")

	conditions := [2]fwpmFilterCondition0{
		{
			fieldKey:  fwpmConditionIPProtocol,
			matchType: fwpMatchEqual,
			conditionValue: fwpValue0{
				type_: fwpUint8,
				value: uintptr(ipprotoTCP),
			},
		},
		{
			fieldKey:  fwpmConditionIPLocalPort,
			matchType: fwpMatchEqual,
			conditionValue: fwpValue0{
				type_: fwpUint16,
				value: uintptr(port),
			},
		},
	}

	filter := fwpmFilter0{
		displayData:         fwpmDisplayData0{name: name, description: description},
		flags:               fwpmFilterFlagClearActionRight,
		layerKey:            layer,
		subLayerKey:         sublayerKey,
		weight:              fwpValue0{type_: fwpUint8, value: uintptr(15)},
		numFilterConditions: 2,
		filterCondition:     &conditions[0],
		action:              fwpmAction0{actionType: fwpActionPermit},
	}

	result, _, _ := procFwpmFilterAdd0.Call(
		engine,
		uintptr(unsafe.Pointer(&filter)),
		0, // sd == NULL
		0, // id == NULL
	)
	if result != 0 {
		return fmt.Errorf("FwpmFilterAdd0: 0x%x", result)
	}
	return nil
}
