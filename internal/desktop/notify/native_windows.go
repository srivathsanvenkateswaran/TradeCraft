package notify

import (
	"fmt"
	"html"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows' toasts through the Windows Runtime, called by COM from this process (native.go): the toast's XML
// is loaded into a Windows.Data.Xml.Dom.XmlDocument, made a ToastNotification, and shown by the
// ToastNotificationManager's notifier for the app's AppUserModelID. No process is started.
//
// git.sr.ht/~jackmordaunt/go-toast/v2 was read for this (stage 5, R11): it calls the same API, but it also
// carries a PowerShell route and writes the registry, so its calls are written out here instead.

var (
	combase                    = windows.NewLazySystemDLL("combase.dll")
	procRoInitialize           = combase.NewProc("RoInitialize")
	procRoUninitialize         = combase.NewProc("RoUninitialize")
	procRoGetActivationFactory = combase.NewProc("RoGetActivationFactory")
	procRoActivateInstance     = combase.NewProc("RoActivateInstance")
	procWindowsCreateString    = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString    = combase.NewProc("WindowsDeleteString")
)

// The interfaces' ids.
var (
	iidToastManagerStatics = windows.GUID{Data1: 0x50ac103f, Data2: 0xd235, Data3: 0x4598, Data4: [8]byte{0xbb, 0xef, 0x98, 0xfe, 0x4d, 0x1a, 0x3a, 0xd4}}
	iidToastFactory        = windows.GUID{Data1: 0x04124b20, Data2: 0x82c6, Data3: 0x4229, Data4: [8]byte{0xb1, 0x09, 0xfd, 0x9e, 0xd4, 0x66, 0x2b, 0x53}}
	iidXmlDocumentIO       = windows.GUID{Data1: 0x6cd0e74e, Data2: 0xee65, Data3: 0x4489, Data4: [8]byte{0x9e, 0xbf, 0xca, 0x43, 0xe8, 0x7b, 0xa6, 0x37}}
	iidXmlDocument         = windows.GUID{Data1: 0xf7f3a506, Data2: 0x1e87, Data3: 0x42d6, Data4: [8]byte{0xbc, 0xfb, 0xb8, 0xc8, 0x09, 0xfa, 0x54, 0x94}}
)

// The methods' places in their vtables: IUnknown's three and IInspectable's three come first.
const (
	vtQueryInterface            = 0
	vtRelease                   = 2
	vtCreateToastNotifierWithId = 7 // IToastNotificationManagerStatics
	vtCreateToastNotification   = 6 // IToastNotificationFactory
	vtLoadXml                   = 6 // IXmlDocumentIO
	vtShow                      = 6 // IToastNotifier
)

// comObject is a COM interface pointer: an object whose first word is its vtable.
type comObject = *comVtbl

type comVtbl struct{ vtbl *[16]uintptr }

func call(o comObject, slot int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.vtbl[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(r) < 0 {
		return windows.Errno(r)
	}
	return nil
}

func release(o comObject) {
	if o != nil {
		call(o, vtRelease)
	}
}

func query(o comObject, iid *windows.GUID) (comObject, error) {
	var out comObject
	err := call(o, vtQueryInterface, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, err
}

// hstring is a Windows Runtime string.
type hstring uintptr

func newHString(s string) (hstring, error) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var h hstring
	r, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&h)))
	if int32(r) < 0 {
		return 0, windows.Errno(r)
	}
	return h, nil
}

func (h hstring) free() { procWindowsDeleteString.Call(uintptr(h)) }

func hresult(r uintptr) error {
	if int32(r) < 0 {
		return windows.Errno(r)
	}
	return nil
}

// factory is the activation factory of the runtime class, as the interface iid.
func factory(class string, iid *windows.GUID) (comObject, error) {
	h, err := newHString(class)
	if err != nil {
		return nil, err
	}
	defer h.free()
	var out comObject
	return out, hresult(firstOf(procRoGetActivationFactory.Call(uintptr(h), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))))
}

func firstOf(r, _ uintptr, _ error) uintptr { return r }

// toastXML is the toast: its title and its text, as the ToastGeneric template has them.
func toastXML(title, body string) string {
	return `<toast><visual><binding template="ToastGeneric"><text>` + html.EscapeString(title) + `</text><text>` +
		html.EscapeString(body) + `</text></binding></visual></toast>`
}

// winToast shows a toast under the AppUserModelID id.
func winToast(id, title, body string) (err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// RO_INIT_MULTITHREADED. S_FALSE and RPC_E_CHANGED_MODE are a thread that has it already.
	r := firstOf(procRoInitialize.Call(1))
	if int32(r) >= 0 {
		defer procRoUninitialize.Call()
	}
	defer func() {
		if err != nil {
			err = fmt.Errorf("notify: a Windows toast: %w", err)
		}
	}()

	// The XML.
	cls, err := newHString("Windows.Data.Xml.Dom.XmlDocument")
	if err != nil {
		return err
	}
	var insp comObject
	err = hresult(firstOf(procRoActivateInstance.Call(uintptr(cls), uintptr(unsafe.Pointer(&insp)))))
	cls.free()
	if err != nil {
		return err
	}
	defer release(insp)
	io, err := query(insp, &iidXmlDocumentIO)
	if err != nil {
		return err
	}
	defer release(io)
	x, err := newHString(toastXML(title, body))
	if err != nil {
		return err
	}
	err = call(io, vtLoadXml, uintptr(x))
	x.free()
	if err != nil {
		return err
	}
	doc, err := query(insp, &iidXmlDocument)
	if err != nil {
		return err
	}
	defer release(doc)

	// The toast.
	tf, err := factory("Windows.UI.Notifications.ToastNotification", &iidToastFactory)
	if err != nil {
		return err
	}
	defer release(tf)
	var toast comObject
	if err := call(tf, vtCreateToastNotification, uintptr(unsafe.Pointer(doc)), uintptr(unsafe.Pointer(&toast))); err != nil {
		return err
	}
	defer release(toast)

	// The notifier, and the toast shown.
	mgr, err := factory("Windows.UI.Notifications.ToastNotificationManager", &iidToastManagerStatics)
	if err != nil {
		return err
	}
	defer release(mgr)
	aumid, err := newHString(id)
	if err != nil {
		return err
	}
	defer aumid.free()
	var notifier comObject
	if err := call(mgr, vtCreateToastNotifierWithId, uintptr(aumid), uintptr(unsafe.Pointer(&notifier))); err != nil {
		return err
	}
	defer release(notifier)
	return call(notifier, vtShow, uintptr(unsafe.Pointer(toast)))
}
