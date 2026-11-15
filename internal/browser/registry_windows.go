//go:build windows

package browser

import (
	"encoding/binary"
	"fmt"
	"golang.org/x/sys/windows/registry"
	"os/exec"
	"strings"
	"syscall"
)

type systemRegistry struct{}

func runReg(args ...string) (string, error) {
	c := exec.Command("reg.exe", args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, e := c.CombinedOutput()
	if e != nil {
		return "", fmt.Errorf("registry operation failed: %w", e)
	}
	return string(b), nil
}
func (systemRegistry) ReadDefault(k string) (string, error) {
	parts := strings.SplitN(k, `\`, 2)
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid registry key")
	}
	var hive syscall.Handle
	switch parts[0] {
	case "HKCU":
		hive = syscall.HKEY_CURRENT_USER
	case "HKLM":
		hive = syscall.HKEY_LOCAL_MACHINE
	default:
		return "", fmt.Errorf("unsupported registry hive")
	}
	name, e := syscall.UTF16PtrFromString(parts[1])
	if e != nil {
		return "", e
	}
	var key syscall.Handle
	if e = syscall.RegOpenKeyEx(hive, name, 0, syscall.KEY_READ, &key); e != nil {
		return "", e
	}
	defer syscall.RegCloseKey(key)
	var typ, size uint32
	if e = syscall.RegQueryValueEx(key, nil, nil, &typ, nil, &size); e != nil {
		return "", e
	}
	if typ != syscall.REG_SZ || size == 0 || size > 65536 || size%2 != 0 {
		return "", fmt.Errorf("unsupported registry default value")
	}
	b := make([]byte, size)
	if e = syscall.RegQueryValueEx(key, nil, nil, &typ, &b[0], &size); e != nil {
		return "", e
	}
	chars := make([]uint16, size/2)
	for i := range chars {
		chars[i] = binary.LittleEndian.Uint16(b[i*2:])
	}
	return syscall.UTF16ToString(chars), nil
}
func (systemRegistry) WriteDefault(k, v string) error {
	_, e := runReg("add", k, "/ve", "/t", "REG_SZ", "/d", v, "/f")
	return e
}
func (systemRegistry) DeleteDefault(k string) error {
	path, ok := strings.CutPrefix(k, `HKCU\`)
	if !ok {
		return fmt.Errorf("only HKCU host values may be removed")
	}
	key, e := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE|registry.SET_VALUE)
	if e == registry.ErrNotExist {
		return nil
	}
	if e != nil {
		return e
	}
	if e = key.DeleteValue(""); e != nil && e != registry.ErrNotExist {
		key.Close()
		return e
	}
	info, e := key.Stat()
	key.Close()
	if e != nil {
		return e
	}
	if info.ValueCount == 0 && info.SubKeyCount == 0 {
		return registry.DeleteKey(registry.CURRENT_USER, path)
	}
	return nil
}
