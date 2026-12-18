// Hackura Desktop. Build with the production Wails bindings (see README).
package main

//go:generate go run ./cmd/prepare

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/app"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed assets
var frontend embed.FS

//go:embed brand/icon.png
var icon []byte

//go:embed bundle/headunit-diagnostics-0.1.0.apk
var diagnostic []byte

func main() {
	if err := launch(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func launch() error {
	testWindow := len(os.Args) == 2 && os.Args[1] == "--ui-test"
	if len(os.Args) > 1 && !testWindow {
		switch os.Args[1] {
		case "--version":
			fmt.Println(app.Version)
			return nil
		case "--self-test":
			return selfTest()
		default:
			return fmt.Errorf("use Hackura Desktop without arguments, or use the separate hackura CLI")
		}
	}
	// Never prompt or use the network for command-line checks.
	if ready, err := prepareRuntime(!testWindow); !ready || err != nil {
		return err
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	session, err := newInstaller(filepath.Join(root, "Hackura", "Workspace"))
	if err != nil {
		return err
	}
	defer session.cleanup()
	ui, err := fs.Sub(frontend, "assets")
	if err != nil {
		return err
	}
	opts := &options.App{
		Title: "Hackura Installer", Width: 1100, Height: 752, MinWidth: 830, MinHeight: 580,
		BackgroundColour: options.NewRGB(247, 249, 249),
		AssetServer:      &assetserver.Options{Assets: ui},
		OnStartup:        func(ctx context.Context) { session.ctx = ctx },
		OnBeforeClose:    session.beforeClose,
		Bind:             []interface{}{session},
		Linux:            &linux.Options{Icon: icon, ProgramName: "hackura-desktop", WebviewGpuPolicy: linux.WebviewGpuPolicyNever},
		Windows:          &windows.Options{Theme: windows.Light, DLLSearchPaths: windows.DLLSearchSystem32},
	}
	var ready = make(chan struct{}, 1)
	if testWindow {
		opts.OnDomReady = func(ctx context.Context) {
			wr.EventsOnce(ctx, "diagnostic-test-passed", func(...any) {
				ready <- struct{}{}
				wr.Quit(ctx)
			})
			// Validate production bindings through the real no-vehicle button.
			wr.WindowExecJS(ctx, `(()=>{
     const step=setInterval(()=>{
       const b=document.querySelector('button[data-action="try"]');
       if(!b)return;
       clearInterval(step);
       b.click();
       const dialog=setInterval(()=>{
         if(document.querySelector('dialog[open] #dialogTitle')?.textContent==='Diagnostics verified'){
           clearInterval(dialog);
           window.runtime.EventsEmit('diagnostic-test-passed');
         }
       },100);
     },100);
   })()`)
		}
		timer := time.AfterFunc(35*time.Second, func() {
			fmt.Fprintln(os.Stderr, "Desktop did not verify the diagnostic in time")
			os.Exit(1)
		})
		defer timer.Stop()
	}
	if err := wails.Run(opts); err != nil {
		return err
	}
	if testWindow && len(ready) == 0 {
		return fmt.Errorf("desktop closed before diagnostic verification")
	}
	return nil
}

// Exercise the same packaged files and verification path as the welcome screen.
// No display, device, network, signing identity or writable install path required.
func selfTest() error {
	for _, name := range []string{"index.html", "app.js", "style.css", "road.svg"} {
		data, err := frontend.ReadFile("assets/" + name)
		if err != nil || len(data) == 0 {
			return fmt.Errorf("missing desktop asset %s", name)
		}
	}
	d, err := os.MkdirTemp("", "hackura-test-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(d)
	s, err := newInstaller(d)
	if err != nil {
		return err
	}
	defer s.cleanup()
	if p := s.Settings().Project; !p.Source || p.Ready {
		return fmt.Errorf("public receiver starter check failed")
	}
	result := s.Run(app.Request{Action: "verify", Target: "diagnostic"})
	if result.Error != "" || result.Result.APK == nil {
		return fmt.Errorf("desktop verification failed: %s", result.Error)
	}
	fmt.Println("Hackura", app.Version, "desktop assets and public diagnostic verified")
	return nil
}
