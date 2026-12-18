// Command prepare collects only the pinned public diagnostic and builds the
// Windows icon and DPI manifest. Run it with go generate from desktop/.
package main

import (
	"crypto/sha256"
	"fmt"
	"log"
	"os"
	"runtime"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/artifact"
	"github.com/tc-hib/winres"
)

func main() {
	data, err := os.ReadFile("../../downloads/headunit-diagnostics-0.1.0.apk")
	must(err)
	if fmt.Sprintf("%x", sha256.Sum256(data)) != artifact.DiagnosticHash {
		log.Fatal("public diagnostic does not match its pinned SHA-256")
	}
	must(os.MkdirAll("bundle", 0755))
	must(os.WriteFile("bundle/headunit-diagnostics-0.1.0.apk", data, 0644))
	if runtime.GOOS == "windows" || os.Getenv("HACKURA_WINDOWS_RESOURCES") == "1" {
		file, err := os.Open("brand/icon.ico")
		must(err)
		icon, err := winres.LoadICO(file)
		must(err)
		must(file.Close())
		var resources winres.ResourceSet
		must(resources.SetIcon(winres.ID(1), icon))
		resources.SetManifest(winres.AppManifest{Description: "Hackura Installer", Compatibility: winres.Win10AndAbove, DPIAwareness: winres.DPIPerMonitorV2, LongPathAware: true, UseCommonControlsV6: true})
		dest, err := os.Create("resources_windows_amd64.syso")
		must(err)
		must(resources.WriteObject(dest, winres.ArchAMD64))
		must(dest.Close())
	}
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
