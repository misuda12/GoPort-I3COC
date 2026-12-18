//go:build windows

package app

import (
	"os"
	"syscall"
)

var (
	kernel32          = syscall.NewLazyDLL("kernel32.dll")
	procAllocConsole  = kernel32.NewProc("AllocConsole")
	procAttachConsole = kernel32.NewProc("AttachConsole")
)

// attachConsole – hra je přeložená jako okenní aplikace (-H windowsgui): spuštěná z příkazové řádky se
// připojí k její konzoli, aby výpisy byly vidět.
func attachConsole() {
	const attachParentProcess = ^uintptr(0) // ATTACH_PARENT_PROCESS = (DWORD)-1
	if r, _, _ := procAttachConsole.Call(attachParentProcess); r != 0 {
		redirectConsole()
	}
}

// openConsole – vlastní okno konzole (přepínač -console).
func openConsole() {
	if r, _, _ := procAllocConsole.Call(); r != 0 {
		redirectConsole()
	}
}

func redirectConsole() {
	if f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
		os.Stdout, os.Stderr = f, f
	}
}
