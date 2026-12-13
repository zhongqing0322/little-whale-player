// Command whaleshot copies a window of a running process to a PNG, for
// checking what 小鲸鱼播放器 shows: the screen's pixels where its window is,
// after bringing it to the front.
//
// go run ./cmd/whaleshot <pid> <out.png>
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strconv"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

type rect struct{ Left, Top, Right, Bottom int32 }

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "用法: whaleshot <pid> <out.png>")
		os.Exit(2)
	}
	pid := 0
	if os.Args[1] != "screen" {
		var err error
		pid, err = strconv.Atoi(os.Args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, "进程号无效:", err)
			os.Exit(2)
		}
	}
	user32, err := windows.LoadLibrary("user32.dll")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	gdi32, err := windows.LoadLibrary("gdi32.dll")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var enumWindows func(cb uintptr, lparam uintptr) int32
	var getWindowThreadProcessId func(hwnd uintptr, out *uint32) uint32
	var isWindowVisible func(hwnd uintptr) int32
	var showWindow func(hwnd uintptr, cmd int32) int32
	var setForeground func(hwnd uintptr) int32
	var getWindowRect func(hwnd uintptr, r *rect) int32
	var getSystemMetrics func(index int32) int32
	var getDC func(hwnd uintptr) uintptr
	var releaseDC func(hwnd, hdc uintptr) int32
	var createCompatibleDC func(hdc uintptr) uintptr
	var createCompatibleBitmap func(hdc uintptr, w, h int32) uintptr
	var selectObject func(hdc, obj uintptr) uintptr
	var bitblt func(dst uintptr, x, y, w, h int32, src uintptr, sx, sy int32, rop uint32) int32
	var getDIBits func(hdc, bmp uintptr, start, lines uint32, bits unsafe.Pointer, bi *bitmapInfoHeader, usage uint32) int32
	var deleteObject func(obj uintptr) int32
	var deleteDC func(hdc uintptr) int32

	purego.RegisterLibFunc(&enumWindows, uintptr(user32), "EnumWindows")
	purego.RegisterLibFunc(&getWindowThreadProcessId, uintptr(user32), "GetWindowThreadProcessId")
	purego.RegisterLibFunc(&isWindowVisible, uintptr(user32), "IsWindowVisible")
	purego.RegisterLibFunc(&showWindow, uintptr(user32), "ShowWindow")
	purego.RegisterLibFunc(&setForeground, uintptr(user32), "SetForegroundWindow")
	purego.RegisterLibFunc(&getWindowRect, uintptr(user32), "GetWindowRect")
	purego.RegisterLibFunc(&getSystemMetrics, uintptr(user32), "GetSystemMetrics")
	purego.RegisterLibFunc(&getDC, uintptr(user32), "GetDC")
	purego.RegisterLibFunc(&releaseDC, uintptr(user32), "ReleaseDC")
	purego.RegisterLibFunc(&createCompatibleDC, uintptr(gdi32), "CreateCompatibleDC")
	purego.RegisterLibFunc(&createCompatibleBitmap, uintptr(gdi32), "CreateCompatibleBitmap")
	purego.RegisterLibFunc(&selectObject, uintptr(gdi32), "SelectObject")
	purego.RegisterLibFunc(&bitblt, uintptr(gdi32), "BitBlt")
	purego.RegisterLibFunc(&getDIBits, uintptr(gdi32), "GetDIBits")
	purego.RegisterLibFunc(&deleteObject, uintptr(gdi32), "DeleteObject")
	purego.RegisterLibFunc(&deleteDC, uintptr(gdi32), "DeleteDC")

	var found uintptr
	var best int32
	_ = isWindowVisible
	cb := purego.NewCallback(func(hwnd, _ uintptr) uintptr {
		var owner uint32
		getWindowThreadProcessId(hwnd, &owner)
		if int(owner) == pid {
			var r rect
			if getWindowRect(hwnd, &r) != 0 && r.Right-r.Left > 300 && r.Bottom-r.Top > 200 {
				if found == 0 || (r.Right-r.Left)*(r.Bottom-r.Top) > best {
					found, best = hwnd, (r.Right-r.Left)*(r.Bottom-r.Top)
				}
			}
		}
		return 1
	})
	if os.Args[1] == "screen" {
		// 整个虚拟屏幕，用来判断窗口是否被放到屏幕外。
		r := rect{Left: getSystemMetrics(76), Top: getSystemMetrics(77)}
		r.Right, r.Bottom = r.Left+getSystemMetrics(78), r.Top+getSystemMetrics(79)
		save(r, os.Args[2], getDC, releaseDC, createCompatibleDC, createCompatibleBitmap, selectObject, bitblt, getDIBits, deleteObject, deleteDC)
		return
	}
	enumWindows(cb, 0)
	if found == 0 {
		fmt.Fprintln(os.Stderr, "没有找到可见的窗口")
		os.Exit(1)
	}
	showWindow(found, 9) // SW_RESTORE
	showWindow(found, 5) // SW_SHOW
	setForeground(found)
	time.Sleep(900 * time.Millisecond)
	var r rect
	if getWindowRect(found, &r) == 0 {
		fmt.Fprintln(os.Stderr, "窗口大小无法读取")
		os.Exit(1)
	}
	save(r, os.Args[2], getDC, releaseDC, createCompatibleDC, createCompatibleBitmap, selectObject, bitblt, getDIBits, deleteObject, deleteDC)
}

func save(r rect, out string, getDC func(uintptr) uintptr, releaseDC func(uintptr, uintptr) int32, createCompatibleDC func(uintptr) uintptr, createCompatibleBitmap func(uintptr, int32, int32) uintptr, selectObject func(uintptr, uintptr) uintptr, bitblt func(uintptr, int32, int32, int32, int32, uintptr, int32, int32, uint32) int32, getDIBits func(uintptr, uintptr, uint32, uint32, unsafe.Pointer, *bitmapInfoHeader, uint32) int32, deleteObject func(uintptr) int32, deleteDC func(uintptr) int32) {
	w, h := r.Right-r.Left, r.Bottom-r.Top
	screen := getDC(0)
	defer releaseDC(0, screen)
	mem := createCompatibleDC(screen)
	defer deleteDC(mem)
	bmp := createCompatibleBitmap(screen, w, h)
	defer deleteObject(bmp)
	selectObject(mem, bmp)
	const srcCopy = 0x00CC0020
	if bitblt(mem, 0, 0, w, h, screen, r.Left, r.Top, srcCopy) == 0 {
		fmt.Fprintln(os.Stderr, "复制屏幕失败")
		os.Exit(1)
	}
	header := bitmapInfoHeader{Size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), Width: w, Height: -h, Planes: 1, BitCount: 32, Compression: 0}
	buf := make([]byte, int(w)*int(h)*4)
	if getDIBits(mem, bmp, 0, uint32(h), unsafe.Pointer(&buf[0]), &header, 0) == 0 {
		fmt.Fprintln(os.Stderr, "读取像素失败")
		os.Exit(1)
	}
	img := image.NewNRGBA(image.Rect(0, 0, int(w), int(h)))
	for y := 0; y < int(h); y++ {
		for x := 0; x < int(w); x++ {
			i := (y*int(w) + x) * 4
			img.SetNRGBA(x, y, color.NRGBA{R: buf[i+2], G: buf[i+1], B: buf[i], A: 255})
		}
	}
	f, err := os.Create(out)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("%dx%d -> %s\n", w, h, out)
}
