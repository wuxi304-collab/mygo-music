// Command icon copies the supplied app icon to the Windows and fallback
// macOS resources. The Icon Composer documents use the same original SVG.
package main

import (
	"bytes"
	"log"
	"os"
)

func main() {
	data, err := os.ReadFile("internal/app/assets/app-icon.png")
	if err != nil {
		log.Fatal(err)
	}
	for _, output := range []string{"resources/icon.png", "resources/icon-dev.png"} {
		if err := os.WriteFile(output, data, 0o644); err != nil {
			log.Fatal(err)
		}
	}
	original, err := os.ReadFile("internal/app/assets/app-icon.svg")
	if err != nil {
		log.Fatal(err)
	}
	for _, document := range []string{"icon/AppIcon.icon", "icon/AppIcon-dev.icon"} {
		if !bytes.Equal(original, mustRead(document+"/Assets/app-icon.svg")) {
			log.Fatalf("%s does not contain the supplied app icon", document)
		}
	}
}

func mustRead(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	return data
}
