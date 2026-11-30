package term

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"gode/internal/diag"
	"gode/internal/product"
	"golang.org/x/sys/windows"
)

const pseudoConsoleGlyphWidthGraphemes = 0x08
const conPTYDLL = "conpty.dll"

type conPTYBackend struct {
	create, resize, close *windows.Proc
}

var bundledConPTY = sync.OnceValue(func() *conPTYBackend {
	root := "conpty/" + runtime.GOARCH
	version, err := conPTYAssets.ReadFile(root + "/version.txt")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		log.Warn("无法读取内嵌 ConPTY 版本，使用系统 ConPTY", "err", err)
		return nil
	}
	defer diag.SpanSlow("term", "准备内嵌 ConPTY", 80*time.Millisecond)()
	path, err := installBundledConPTY(root)
	if err != nil {
		log.Warn("无法释放内嵌 ConPTY，使用系统 ConPTY", "err", err)
		return nil
	}
	module, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		log.Warn("无法加载内嵌 ConPTY，使用系统 ConPTY", "err", err)
		return nil
	}
	library := windows.DLL{Name: path, Handle: module}
	create, createErr := library.FindProc("ConptyCreatePseudoConsole")
	resize, resizeErr := library.FindProc("ConptyResizePseudoConsole")
	closeProc, closeErr := library.FindProc("ConptyClosePseudoConsole")
	if err := errors.Join(createErr, resizeErr, closeErr); err != nil {
		_ = windows.FreeLibrary(module)
		log.Warn("内嵌 ConPTY 接口不完整，使用系统 ConPTY", "err", err)
		return nil
	}
	log.Info("已加载内嵌 ConPTY", "version", string(version), "arch", runtime.GOARCH)
	return &conPTYBackend{create: create, resize: resize, close: closeProc}
})

func installBundledConPTY(root string) (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(cache) {
		return "", errors.New("用户缓存目录不是绝对路径")
	}
	names := [...]string{"LICENSE.txt", "OpenConsole.exe", conPTYDLL}
	var assets [len(names)][]byte
	digest := sha256.New()
	for index, name := range names {
		data, err := conPTYAssets.ReadFile(root + "/" + name)
		if err != nil {
			return "", err
		}
		assets[index] = data
		hash := sha256.Sum256(data)
		digest.Write(hash[:])
	}
	dir := filepath.Join(cache, product.Name, "conpty", fmt.Sprintf("%s-%x", runtime.GOARCH, digest.Sum(nil)[:12]))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	for index, name := range names {
		if err := installConPTYFile(filepath.Join(dir, name), assets[index]); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, conPTYDLL), nil
}

func installConPTYFile(path string, data []byte) error {
	matches := func() bool {
		current, err := os.ReadFile(path)
		return err == nil && bytes.Equal(current, data)
	}
	if matches() {
		return nil
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".conpty-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, writeErr := temp.Write(data)
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		return err
	}
	if err := os.Rename(temp.Name(), path); err != nil && !matches() {
		return err
	}
	return nil
}

func (backend *conPTYBackend) open(size windows.Coord, input, output windows.Handle) (windows.Handle, error) {
	var console windows.Handle
	if backend == nil {
		if err := createConsole.Find(); err != nil {
			return 0, fmt.Errorf("内置终端需要 Windows 10 1809 或更高版本: %w", err)
		}
		if err := windows.CreatePseudoConsole(size, input, output, 0, &console); err != nil {
			return 0, err
		}
	} else {
		result, _, _ := backend.create.Call(packedConsoleSize(size), uintptr(input), uintptr(output), pseudoConsoleGlyphWidthGraphemes, uintptr(unsafe.Pointer(&console)))
		if err := conPTYResult(result); err != nil {
			return 0, err
		}
	}
	return console, nil
}

func (backend *conPTYBackend) resizeTo(console windows.Handle, size windows.Coord) error {
	if backend == nil {
		return windows.ResizePseudoConsole(console, size)
	}
	result, _, _ := backend.resize.Call(uintptr(console), packedConsoleSize(size))
	return conPTYResult(result)
}

func (backend *conPTYBackend) closeHandle(console windows.Handle) {
	if console == 0 {
		return
	}
	if backend == nil {
		windows.ClosePseudoConsole(console)
	} else {
		backend.close.Call(uintptr(console))
	}
}

func packedConsoleSize(size windows.Coord) uintptr {
	return uintptr(uint16(size.Y))<<16 | uintptr(uint16(size.X))
}

func conPTYResult(result uintptr) error {
	if result != 0 {
		return fmt.Errorf("HRESULT 0x%08X", uint32(result))
	}
	return nil
}
