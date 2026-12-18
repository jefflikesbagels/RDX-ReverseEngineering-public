// Command prepare collects the pinned diagnostic and public receiver sources and builds the
// Windows icon and DPI manifest. Run it with go generate from desktop/.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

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
	writeReceiver()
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

// Only ship the reviewed, manifest-listed public starter. Local projects,
// keystores, assets and native libraries never enter the executable.
func writeReceiver() {
	data, err := os.ReadFile("../../PUBLIC-MANIFEST.json")
	must(err)
	var manifest struct {
		Files []struct{ Path, SHA256 string }
	}
	must(json.Unmarshal(data, &manifest))
	var buf bytes.Buffer
	out := zip.NewWriter(&buf)
	count := 0
	for _, entry := range manifest.Files {
		name, ok := strings.CutPrefix(entry.Path, "receiver/")
		if !ok || !(strings.HasSuffix(name, ".java") || strings.HasSuffix(name, ".xml")) {
			continue
		}
		if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") {
			log.Fatal("Invalid receiver source path")
		}
		path := filepath.Join("../..", filepath.FromSlash(entry.Path))
		info, err := os.Lstat(path)
		must(err)
		if !info.Mode().IsRegular() {
			log.Fatal("Unexpected receiver source type")
		}
		source, err := os.ReadFile(path)
		must(err)
		if fmt.Sprintf("%x", sha256.Sum256(source)) != entry.SHA256 {
			source = bytes.ReplaceAll(source, []byte("\r\n"), []byte("\n"))
			if fmt.Sprintf("%x", sha256.Sum256(source)) != entry.SHA256 {
				log.Fatalf("Public receiver source changed: %s. Review and update the public manifest.", name)
			}
		}
		file, err := out.Create(name)
		must(err)
		_, err = file.Write(source)
		must(err)
		count++
	}
	if count == 0 {
		log.Fatal("Missing public receiver source files")
	}
	must(out.Close())
	must(os.WriteFile("bundle/receiver.zip", buf.Bytes(), 0644))
}
