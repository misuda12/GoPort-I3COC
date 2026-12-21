//go:build !windows

package app

// Mimo Windows má program konzoli, když je spuštěný z terminálu.
func attachConsole() {}
