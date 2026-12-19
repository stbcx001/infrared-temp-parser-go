//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

// Win32 constants
const (
	WS_OVERLAPPEDWINDOW = 0x00CF0000
	WS_VISIBLE          = 0x10000000
	WS_CHILD            = 0x40000000
	WS_BORDER           = 0x00800000
	WS_EX_CLIENTEDGE    = 0x00000200
	WS_EX_STATICEDGE    = 0x00020000
	SS_CENTER           = 0x00000200
	SS_CENTERIMAGE      = 0x00000200
	BS_PUSHBUTTON       = 0x00000000
	BS_DEFPUSHBUTTON    = 0x00000001
	WM_DESTROY          = 0x0002
	WM_CLOSE            = 0x0010
	WM_COMMAND          = 0x0111
	WM_DROPFILES        = 0x0233
	WM_CREATE           = 0x0001
	WM_SIZE             = 0x0005
	WM_SETFONT          = 0x0030
	WM_CTLCOLORSTATIC   = 0x0138
	IDC_ARROW           = 32512
	SW_SHOWDEFAULT      = 10
	TRANSPARENT         = 1
)

const (
	idBtnChoose = 1001
	idBtnStart  = 1002
	idLabelHint = 1003
	idLabelFile = 1004
	idDropZone  = 1005
	idDropHint  = 1006
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	pGetModule      = kernel32.NewProc("GetModuleHandleW")
	pRegisterClassEx = user32.NewProc("RegisterClassExW")
	pCreateWindowEx = user32.NewProc("CreateWindowExW")
	pDefWindowProc  = user32.NewProc("DefWindowProcW")
	pGetMessage     = user32.NewProc("GetMessageW")
	pTranslateMsg   = user32.NewProc("TranslateMessage")
	pDispatchMsg     = user32.NewProc("DispatchMessageW")
	pPostQuitMsg    = user32.NewProc("PostQuitMessage")
	pShowWindow     = user32.NewProc("ShowWindow")
	pUpdateWindow   = user32.NewProc("UpdateWindow")
	pSetWindowText  = user32.NewProc("SetWindowTextW")
	pGetDlgItem      = user32.NewProc("GetDlgItem")
	pSendMessage    = user32.NewProc("SendMessageW")
	pLoadCursor     = user32.NewProc("LoadCursorW")
	pDragAccept     = shell32.NewProc("DragAcceptFiles")
	pDragQuery      = shell32.NewProc("DragQueryFileW")
	pDragFinish     = shell32.NewProc("DragFinish")

	pCreateFont     = gdi32.NewProc("CreateFontW")
	pSolidBrush     = gdi32.NewProc("CreateSolidBrush")
	pSetBkMode      = gdi32.NewProc("SetBkMode")
	pSetTextColor   = gdi32.NewProc("SetTextColor")
	pSelectObject   = gdi32.NewProc("SelectObject")
	pDeleteObject   = gdi32.NewProc("DeleteObject")
)

type wndclassex struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }
type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

var selectedFile string
var hFont uintptr
var hDropBrush uintptr // light #eeeeee brush for drop zone
var hLabelBrush uintptr

func utf16Ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func runGUI() {
	hInst, _, _ := pGetModule.Call(0)
	className := utf16Ptr("InfraredTempGUIClass")

	// Create a clean sans-serif font (~11pt 微软雅黑)
	hFont, _, _ = pCreateFont.Call(
		uintptr(-MulDiv(11, 96, 72)), // height ~11pt at 96dpi
		0, 0, 0,
		uintptr(400), // FW_NORMAL
		0, 0, 0,
		uintptr(1),   // DEFAULT_CHARSET
		0, 0, 0, 0,
		uintptr(0x00), // DEFAULT_QUALITY
		uintptr(0x00 | 0x02), // DEFAULT_PITCH | FF_SWISS
		uintptr(unsafe.Pointer(utf16Ptr("Microsoft YaHei"))),
	)
	// #eeeeee drop zone brush
	hDropBrush, _, _ = pSolidBrush.Call(0x00EEEEEE)
	hLabelBrush, _, _ = pSolidBrush.Call(0x00F0F0F0) // window bg

	wc := wndclassex{
		cbSize:        uint32(unsafe.Sizeof(wndclassex{})),
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hInst,
		hCursor:       uintptr(loadCursor(0, IDC_ARROW)),
		hbrBackground: uintptr(1), // COLOR_BTNFACE
		lpszClassName: className,
	}
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := pCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16Ptr("泽鸣科技热成像图片解析工具"))),
		uintptr(WS_OVERLAPPEDWINDOW|WS_VISIBLE),
		0, 0, 540, 410,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return
	}
	// Center window on screen
	sw, _, _ := user32.NewProc("GetSystemMetrics").Call(0) // SM_CXSCREEN
	sh, _, _ := user32.NewProc("GetSystemMetrics").Call(1) // SM_CYSCREEN
	var wr rect
	user32.NewProc("GetWindowRect").Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	ww := wr.Right - wr.Left
	wh := wr.Bottom - wr.Top
	user32.NewProc("SetWindowPos").Call(
		hwnd, 0,
		uintptr((int32(sw)-ww)/2), uintptr((int32(sh)-wh)/2),
		0, 0, 0x0001, // SWP_NOSIZE
	)
	pDragAccept.Call(hwnd, 1)
	pShowWindow.Call(hwnd, SW_SHOWDEFAULT)
	pUpdateWindow.Call(hwnd)

	var m msg
	for {
		ret, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if ret == 0 {
			break
		}
		pTranslateMsg.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMsg.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func MulDiv(a, b, c int32) int32 { return a * b / c }

func loadCursor(hInstance uintptr, id int) uintptr {
	h, _, _ := pLoadCursor.Call(hInstance, uintptr(id))
	return h
}

func wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case WM_CREATE:
		createChildControls(hwnd)
		return 0
	case WM_SIZE:
		layoutChildren(hwnd)
		return 0
	case WM_COMMAND:
		switch uint16(wParam) {
		case idBtnChoose:
			onChooseFile(hwnd)
		case idBtnStart:
			onStartParse(hwnd)
		}
		return 0
	case WM_DROPFILES:
		onDropFiles(hwnd, wParam)
		return 0
	case WM_CTLCOLORSTATIC:
		hdc := wParam
		hwndChild := lParam
		dropHwnd, _, _ := pGetDlgItem.Call(hwnd, idDropZone)
		hintHwnd, _, _ := pGetDlgItem.Call(hwnd, idDropHint)
		fileHwnd, _, _ := pGetDlgItem.Call(hwnd, idLabelFile)
		if hwndChild == dropHwnd || hwndChild == hintHwnd {
			pSetBkMode.Call(hdc, TRANSPARENT)
			pSetTextColor.Call(hdc, 0x00999999)
			return hDropBrush
		}
		if hwndChild == fileHwnd {
			pSetBkMode.Call(hdc, TRANSPARENT)
			pSetTextColor.Call(hdc, 0x00404040)
			return hLabelBrush
		}
		pSetBkMode.Call(hdc, TRANSPARENT)
		pSetTextColor.Call(hdc, 0x00303030)
		return hLabelBrush
	case WM_DESTROY:
		pPostQuitMsg.Call(0)
		return 0
	case WM_CLOSE:
		user32.NewProc("DestroyWindow").Call(hwnd)
		return 0
	}
	ret, _, _ := pDefWindowProc.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func createChildControls(hwnd uintptr) {
	hInst, _, _ := pGetModule.Call(0)

	// Hint label
	mkStatic(hwnd, hInst, "拖拽图片放入框内 或 按钮选择文件点启动解析", idLabelHint, SS_CENTER)
	// Drop zone: client edge gives a sunken groove like tk GROOVE
	dropHwnd, _, _ := pCreateWindowEx.Call(
		uintptr(WS_EX_CLIENTEDGE),
		uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
		0,
		uintptr(WS_CHILD|WS_VISIBLE),
		0, 0, 100, 100, hwnd, uintptr(idDropZone), hInst, 0,
	)
	_ = dropHwnd
	// Centered hint text overlaid on the drop zone
	mkStatic(hwnd, hInst, "拖拽放置区域", idDropHint, SS_CENTER)
	// File label
	mkStatic(hwnd, hInst, "未选择文件", idLabelFile, SS_CENTER)
	// Buttons
	mkButton(hwnd, hInst, "选择图片", idBtnChoose, BS_PUSHBUTTON)
	mkButton(hwnd, hInst, "启动解析", idBtnStart, BS_DEFPUSHBUTTON)
}

func mkStatic(parent, hInst uintptr, text string, id int, extraStyle uint32) uintptr {
	h, _, _ := pCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
		uintptr(unsafe.Pointer(utf16Ptr(text))),
		uintptr(WS_CHILD|WS_VISIBLE|extraStyle),
		0, 0, 10, 10, parent, uintptr(id), hInst, 0,
	)
	if h != 0 {
		pSendMessage.Call(h, WM_SETFONT, hFont, 1)
	}
	return h
}

func mkButton(parent, hInst uintptr, text string, id int, style uint32) uintptr {
	h, _, _ := pCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
		uintptr(unsafe.Pointer(utf16Ptr(text))),
		uintptr(WS_CHILD|WS_VISIBLE|style),
		0, 0, 10, 10, parent, uintptr(id), hInst, 0,
	)
	if h != 0 {
		pSendMessage.Call(h, WM_SETFONT, hFont, 1)
	}
	return h
}

func layoutChildren(hwnd uintptr) {
	var rc rect
	user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left

	margin := int32(20)
	hintH := int32(36)
	hintY := int32(14)

	btnW := int32(110)
	btnH := int32(32)
	btnY := int32(0)

	// Reserve bottom area: file label + buttons
	labelH := int32(24)
	btnAreaH := btnH + 20 + labelH + 16

	dropY := hintY + hintH + 10
	dropH := rc.Bottom - dropY - btnAreaH

	// Buttons centered at bottom
	btnRowY := rc.Bottom - btnH - 16
	btnX1 := (cw - btnW*2 - 10) / 2
	btnX2 := btnX1 + btnW + 10

	labelY := btnRowY - labelH - 6

	moveWindow(hwnd, idLabelHint, margin, hintY, cw-margin*2, hintH)
	moveWindow(hwnd, idDropZone, margin, dropY, cw-margin*2, dropH)
	// Center the hint text inside the drop zone
	moveWindow(hwnd, idDropHint, margin, dropY+dropH/2-10, cw-margin*2, 20)
	moveWindow(hwnd, idLabelFile, margin, labelY, cw-margin*2, labelH)
	moveWindow(hwnd, idBtnChoose, btnX1, btnRowY, btnW, btnH)
	moveWindow(hwnd, idBtnStart, btnX2, btnRowY, btnW, btnH)
	_ = btnY
}

func moveWindow(parent uintptr, id int, x, y, w, h int32) {
	hwnd, _, _ := pGetDlgItem.Call(parent, uintptr(id))
	if hwnd == 0 {
		return
	}
	user32.NewProc("MoveWindow").Call(hwnd, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
}

func onChooseFile(hwnd uintptr) {
	p, err := openFileDialog()
	if err != nil || p == "" {
		return
	}
	selectedFile = p
	setLabel(hwnd, idLabelFile, "已选："+filepath.Base(p))
}

func onDropFiles(hwnd uintptr, hDrop uintptr) {
	var buf [1024]uint16
	n, _, _ := pDragQuery.Call(hDrop, 0xFFFFFFFF, uintptr(unsafe.Pointer(&buf[0])), 1024)
	if n == 0 {
		return
	}
	pDragQuery.Call(hDrop, 0, uintptr(unsafe.Pointer(&buf[0])), 1024)
	path := syscall.UTF16ToString(buf[:])
	pDragFinish.Call(hDrop)
	selectedFile = path
	setLabel(hwnd, idLabelFile, "已选："+filepath.Base(path))
}

func setLabel(hwnd uintptr, id int, text string) {
	c, _, _ := pGetDlgItem.Call(hwnd, uintptr(id))
	if c != 0 {
		pSetWindowText.Call(c, uintptr(unsafe.Pointer(utf16Ptr(text))))
	}
}

func onStartParse(hwnd uintptr) {
	if selectedFile == "" {
		modalDialog("提示", "请先选择或拖入一张热成像图片")
		return
	}
	if st, err := os.Stat(selectedFile); err != nil || st.IsDir() {
		modalDialog("路径错误", "文件不存在：\n"+selectedFile)
		return
	}
	if err := runParseAndOpen(selectedFile); err != nil {
		modalDialog("解析失败", fmt.Sprintf("文件：%s\n错误：%v", filepath.Base(selectedFile), err))
		return
	}
}
