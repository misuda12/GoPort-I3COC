// Inotia 3: Children of Carnia – port do Go (Ebitengine).
//
//	inotia3 [cesta/k/inotia3.apk]
package main

import (
	"flag"
	"log"

	"inotia3/app"
)

func main() {
	flag.Parse()
	if err := app.Run(flag.Arg(0)); err != nil {
		log.Fatal(err)
	}
}
