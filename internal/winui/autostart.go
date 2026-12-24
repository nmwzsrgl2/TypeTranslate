package winui

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
const runValueName = "TypeTranslate"

// applyAutoStart enables or disables launch at sign-in for the current user
// (HKCU\Software\Microsoft\Windows\CurrentVersion\Run), pointing at this exe.
func applyAutoStart(enable bool) error {
	if !enable {
		return deleteRunValue()
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("无法获取程序路径：%w", err)
	}
	return setRunValue(`"` + exe + `"`)
}

func openRunKey(access uint32) (syscall.Handle, error) {
	subkey, err := syscall.UTF16PtrFromString(runKeyPath)
	if err != nil {
		return 0, err
	}
	var h syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, subkey, 0, access, &h); err != nil {
		return 0, err
	}
	return h, nil
}

func setRunValue(value string) error {
	h, err := openRunKey(syscall.KEY_SET_VALUE | syscall.KEY_CREATE_SUB_KEY)
	if err != nil {
		return fmt.Errorf("打开开机启动注册表项失败：%v", err)
	}
	defer syscall.RegCloseKey(h)

	name, _ := syscall.UTF16PtrFromString(runValueName)
	u16, err := syscall.UTF16FromString(value)
	if err != nil {
		return err
	}
	r, _, _ := pRegSetValueExW.Call(
		uintptr(h),
		uintptr(unsafe.Pointer(name)),
		0,
		uintptr(syscall.REG_SZ),
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)*2),
	)
	runtime.KeepAlive(name)
	runtime.KeepAlive(u16)
	if r != 0 {
		return fmt.Errorf("写入开机启动项失败（错误码 %d）", r)
	}
	return nil
}

func deleteRunValue() error {
	h, err := openRunKey(syscall.KEY_SET_VALUE)
	if err != nil {
		// Key missing means nothing to delete.
		return nil
	}
	defer syscall.RegCloseKey(h)
	name, _ := syscall.UTF16PtrFromString(runValueName)
	r, _, _ := pRegDeleteValueW.Call(uintptr(h), uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	if r != 0 && r != 2 { // 2 = ERROR_FILE_NOT_FOUND
		return fmt.Errorf("移除开机启动项失败（错误码 %d）", r)
	}
	return nil
}

// isAutoStartRegistered checks the registry value (used by diagnostics/tests).
func isAutoStartRegistered() bool {
	h, err := openRunKey(syscall.KEY_QUERY_VALUE)
	if err != nil {
		return false
	}
	defer syscall.RegCloseKey(h)
	name, _ := syscall.UTF16PtrFromString(runValueName)
	err = syscall.RegQueryValueEx(h, name, nil, nil, nil, nil)
	return err == nil
}
