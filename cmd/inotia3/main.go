// Inotia 3: Children of Carnia – port do Go (Ebitengine).
//
//	inotia3 [-debug] [-console] [-verbose] [cesta/k/inotia3.apk]
package main

import (
	"flag"
	"log"

	"inotia3/app"
)

func main() {
	debug := flag.Bool("debug", false, "debug mode: switch maps in game (PageUp/PageDown); the data viewer is always on F12")
	console := flag.Bool("console", false, "Windows: open a console window for log messages")
	verbose := flag.Bool("verbose", false, "also write log messages to inotia3.log in the settings folder")
	flag.Parse()
	if err := app.Run(flag.Arg(0), *debug, *console, *verbose); err != nil {
		log.Fatal(err)
	}
}
