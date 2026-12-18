//go:build !windows

package app

// Mimo Windows má program konzoli, když je spuštěný z terminálu; jinak jsou výpisy v souboru inotia3.log.
func attachConsole() {}
func openConsole()   {}
