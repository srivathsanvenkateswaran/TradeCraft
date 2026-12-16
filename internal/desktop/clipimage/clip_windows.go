package clipimage

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"syscall"
	"unsafe"
)

// Available is always so on Windows.
func Available() (ok bool, hint string) { return true, "" }

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procOpenClipboard     = user32.NewProc("OpenClipboard")
	procCloseClipboard    = user32.NewProc("CloseClipboard")
	procEmptyClipboard    = user32.NewProc("EmptyClipboard")
	procSetClipboardData  = user32.NewProc("SetClipboardData")
	procRegisterClipboard = user32.NewProc("RegisterClipboardFormatW")
	procGlobalAlloc       = kernel32.NewProc("GlobalAlloc")
	procGlobalLock        = kernel32.NewProc("GlobalLock")
	procGlobalUnlock      = kernel32.NewProc("GlobalUnlock")
	procGlobalFree        = kernel32.NewProc("GlobalFree")
	procMoveMemory        = kernel32.NewProc("RtlMoveMemory")
)

const (
	cfDIB        = 8
	gmemMoveable = 0x0002
)

// Copy puts the image on the clipboard twice: as "PNG", which programs that know it read without loss, and as
// a device-independent bitmap of 32 bits, which every program reads.
func Copy(data []byte) error {
	if !isPNG(data) {
		return errNoPNG
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	if r, _, err := procOpenClipboard.Call(0); r == 0 {
		return errors.New("OpenClipboard: " + err.Error())
	}
	defer procCloseClipboard.Call()
	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		return errors.New("EmptyClipboard: " + err.Error())
	}
	if err := setData(cfDIB, dib(img)); err != nil {
		return err
	}
	name, err := syscall.UTF16PtrFromString("PNG")
	if err != nil {
		return err
	}
	if format, _, _ := procRegisterClipboard.Call(uintptr(unsafe.Pointer(name))); format != 0 {
		return setData(format, data)
	}
	return nil
}

// setData gives the clipboard a copy of data in a format. The clipboard owns the memory once it has it.
func setData(format uintptr, data []byte) error {
	h, _, err := procGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
	if h == 0 {
		return errors.New("GlobalAlloc: " + err.Error())
	}
	p, _, err := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return errors.New("GlobalLock: " + err.Error())
	}
	if len(data) > 0 {
		procMoveMemory.Call(p, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	}
	procGlobalUnlock.Call(h)
	if r, _, err := procSetClipboardData.Call(format, h); r == 0 {
		procGlobalFree.Call(h)
		return errors.New("SetClipboardData: " + err.Error())
	}
	return nil
}

// dib is img as a BITMAPINFOHEADER and its pixels: 32 bits, blue first, the rows from the bottom up.
func dib(img image.Image) []byte {
	b := img.Bounds()
	rgba := image.NewNRGBA(image.Rectangle{Max: b.Size()})
	draw.Draw(rgba, rgba.Rect, img, b.Min, draw.Src)
	w, h := b.Dx(), b.Dy()
	out := make([]byte, 40+4*w*h)
	le32 := func(at int, v uint32) {
		out[at], out[at+1], out[at+2], out[at+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
	}
	le32(0, 40)              // biSize
	le32(4, uint32(w))       // biWidth
	le32(8, uint32(h))       // biHeight: positive is bottom-up
	out[12], out[14] = 1, 32 // biPlanes, biBitCount
	le32(20, uint32(4*w*h))  // biSizeImage
	for y := 0; y < h; y++ {
		row := rgba.Pix[(h-1-y)*rgba.Stride:]
		at := 40 + 4*w*y
		for x := 0; x < w; x++ {
			out[at+4*x], out[at+4*x+1], out[at+4*x+2], out[at+4*x+3] = row[4*x+2], row[4*x+1], row[4*x], row[4*x+3]
		}
	}
	return out
}
