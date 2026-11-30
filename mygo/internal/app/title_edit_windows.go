package app

import (
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

const (
	wmTitleKeyDown = 0x0100
	wmTitleKeyUp   = 0x0101
	vkTitleCtrl    = 0x11
	vkTitleDelete  = 0x2e
)

var (
	titleUser32           = windows.NewLazySystemDLL("user32.dll")
	titleGetFocus         = titleUser32.NewProc("GetFocus")
	titleIsChild          = titleUser32.NewProc("IsChild")
	titleGetKeyboardState = titleUser32.NewProc("GetKeyboardState")
	titleSetKeyboardState = titleUser32.NewProc("SetKeyboardState")
	titleMapVirtualKey    = titleUser32.NewProc("MapVirtualKeyW")
	titleSendMessage      = titleUser32.NewProc("SendMessageW")
)

var titleEditKeys = map[mygo.MenuRole]uintptr{
	mygo.RoleUndo: 'Z', mygo.RoleRedo: 'Y', mygo.RoleCut: 'X', mygo.RoleCopy: 'C',
	mygo.RolePaste: 'V', mygo.RoleDelete: vkTitleDelete, mygo.RoleSelectAll: 'A',
}

func runTitleEdit(win *mygo.Window, role mygo.MenuRole) {
	key := titleEditKeys[role]
	if key == 0 || !win.IsFocused() {
		return
	}
	window := win.NativeHandle()
	target, _, _ := titleGetFocus.Call()
	if window == 0 || target == 0 {
		return
	}
	if target != window {
		if child, _, _ := titleIsChild.Call(window, target); child == 0 {
			return
		}
	}
	var saved [256]byte
	if ok, _, err := titleGetKeyboardState.Call(uintptr(unsafe.Pointer(&saved[0]))); ok == 0 {
		nwLog.Warn("无法读取窗口键盘状态", "err", err)
		return
	}
	modified := saved
	for _, modifier := range [...]byte{0x10, vkTitleCtrl, 0x12, 0x5b, 0x5c, 0xa0, 0xa1, 0xa2, 0xa3, 0xa4, 0xa5} {
		modified[modifier] &^= 0x80
	}
	if role != mygo.RoleDelete {
		modified[vkTitleCtrl] |= 0x80
	}
	if ok, _, err := titleSetKeyboardState.Call(uintptr(unsafe.Pointer(&modified[0]))); ok == 0 {
		nwLog.Warn("无法执行窗口编辑菜单命令", "err", err)
		return
	}
	defer func() {
		if ok, _, err := titleSetKeyboardState.Call(uintptr(unsafe.Pointer(&saved[0]))); ok == 0 {
			nwLog.Warn("无法恢复窗口键盘状态", "err", err)
		}
	}()
	scanCode, _, _ := titleMapVirtualKey.Call(key, 0)
	params := 1 | scanCode<<16
	if role == mygo.RoleDelete {
		params |= 1 << 24
	}
	titleSendMessage.Call(target, wmTitleKeyDown, key, params)
	titleSendMessage.Call(target, wmTitleKeyUp, key, params|3<<30)
}
