package main

import (
	"flag"
	"os"

	"typetranslate/internal/winui"
)

func main() {
	if code, ok := winui.MaybeRunSelfTest(); ok {
		os.Exit(code)
	}
	configPath := flag.String("config", "", "path to config.json (default: %APPDATA%\\TypeTranslate\\config.json)")
	openSettings := flag.Bool("settings", false, "open the settings window on startup")
	openPanel := flag.Bool("panel", false, "open the statistics panel on startup")
	flag.Parse()

	code := winui.Run(winui.Options{
		ConfigPath:   *configPath,
		OpenSettings: *openSettings,
		OpenPanel:    *openPanel,
	})
	os.Exit(code)
}
