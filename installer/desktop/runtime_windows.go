package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/toolchain"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

const (
	// Match Wails v2.17.3's minimum. Use wv2runtime.error at build time so
	// Wails cannot start a second, unverified download after our check.
	webviewMinimum  = "94.0.992.31"
	evergreenURL    = "https://go.microsoft.com/fwlink/p/?LinkId=2124703"
	maxBootstrapper = 16 << 20
)

func webviewReady() (bool, error) {
	version, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	if version == "" || err != nil {
		return false, err
	}
	order, err := webviewloader.CompareBrowserVersions(version, webviewMinimum)
	return order >= 0, err
}

func runtimeMessage(message string, flags uint32) int32 {
	title, _ := windows.UTF16PtrFromString("Hackura Desktop")
	text, _ := windows.UTF16PtrFromString(message)
	result, _ := windows.MessageBox(0, text, title, flags|windows.MB_SETFOREGROUND)
	return result
}

func prepareRuntime(interactive bool) (bool, error) {
	// Apply the same DLL search policy as Wails before invoking the loader.
	// A portable executable often starts in a shared Downloads directory.
	if err := windows.SetDefaultDllDirectories(windows.LOAD_LIBRARY_SEARCH_SYSTEM32); err != nil {
		if interactive {
			runtimeMessage("Windows could not configure secure library loading. Update Windows and reopen Hackura.", windows.MB_ICONERROR)
		}
		return false, err
	}
	return checkRuntime(interactive, webviewReady, installWebview, runtimeMessage)
}

func checkRuntime(interactive bool, check func() (bool, error), install func() error, prompt func(string, uint32) int32) (bool, error) {
	const idOK, idRetry = 1, 4
	ready, err := check()
	if err != nil {
		if interactive {
			prompt("Windows could not check WebView2. Repair the Microsoft Edge WebView2 Runtime, then reopen Hackura.", windows.MB_ICONERROR)
		}
		return false, err
	}
	if ready {
		return true, nil
	}
	if !interactive {
		return false, errors.New("WebView2 is required for the window test")
	}
	const consent = "Hackura runs without installation. Its window needs the Microsoft Edge WebView2 Runtime.\n\nSelect OK to download and verify Microsoft’s setup program and install or update WebView2. This needs an internet connection. Hackura will open when setup finishes."
	if prompt(consent, windows.MB_OKCANCEL|windows.MB_ICONINFORMATION) != idOK {
		return false, nil
	}
	for {
		err = install()
		if err == nil {
			if ok, checkErr := check(); checkErr == nil && ok {
				return true, nil
			}
			err = errors.New("Microsoft setup finished, but Windows still cannot find a compatible WebView2 runtime.")
		}
		if prompt(err.Error()+"\n\nCheck your connection and Windows software policy. Select Retry to try again or Cancel to close Hackura.", windows.MB_RETRYCANCEL|windows.MB_ICONWARNING) != idRetry {
			return false, nil
		}
	}
}

func microsoftRedirect(req *http.Request, via []*http.Request) error {
	host := strings.ToLower(req.URL.Hostname())
	if len(via) > 5 || req.URL.Scheme != "https" || req.URL.User != nil || (req.URL.Port() != "" && req.URL.Port() != "443") || !strings.HasSuffix(host, ".microsoft.com") {
		return errors.New("unexpected WebView2 download redirect")
	}
	return nil
}

// The Evergreen bootstrapper changes as Microsoft updates it. Check the actual
// Authenticode signer on the downloaded file before ever starting a process.
func downloadEvergreen(client *http.Client) ([]byte, error) {
	res, err := client.Get(evergreenURL)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength > maxBootstrapper {
		return nil, errors.New("unexpected WebView2 download response")
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxBootstrapper+1))
	if err != nil || len(b) > maxBootstrapper || len(b) < 2 || b[0] != 'M' || b[1] != 'Z' {
		return nil, errors.New("invalid WebView2 download")
	}
	return b, nil
}

func installWebview() error {
	return withRuntimeProgress(func(status func(string)) error {
		status("Downloading Microsoft WebView2 setup…")
		client := &http.Client{Timeout: 45 * time.Second, CheckRedirect: microsoftRedirect}
		data, err := downloadEvergreen(client)
		if err != nil {
			status("Download interrupted. Retrying once…")
			time.Sleep(time.Second)
			data, err = downloadEvergreen(client)
			if err != nil {
				return errors.New("Could not download WebView2 from Microsoft.")
			}
		}
		status("Verifying Microsoft’s digital signature…")
		return withVerifiedBootstrapper(data, func(path string) error {
			status("Installing Microsoft WebView2…")
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, path, "/silent", "/install")
			cmd.Dir = filepath.Dir(path)
			cmd.Env = toolchain.PublicEnv()
			if err := cmd.Run(); err != nil {
				if ctx.Err() != nil {
					return errors.New("Microsoft WebView2 setup timed out.")
				}
				var failed *exec.ExitError
				if errors.As(err, &failed) {
					return fmt.Errorf("Microsoft WebView2 setup returned 0x%08X.", uint32(failed.ExitCode()))
				}
				return errors.New("Windows could not start Microsoft WebView2 setup.")
			}
			return nil
		})
	})
}

func withVerifiedBootstrapper(data []byte, run func(string) error) error {
	dir, err := os.MkdirTemp("", "hackura-webview2-*")
	if err != nil {
		return errors.New("Windows could not create a temporary WebView2 folder.")
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "MicrosoftEdgeWebview2Setup.exe")
	if err = os.WriteFile(path, data, 0600); err != nil {
		return errors.New("Could not save Microsoft’s setup program. Check available disk space.")
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return errors.New("Invalid temporary folder.")
	}
	// Prevent replacement or modification between verification and launch.
	file, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return errors.New("Could not open the downloaded WebView2 setup program.")
	}
	defer windows.CloseHandle(file)
	if err := verifyMicrosoft(name, file); err != nil {
		return errors.New("Could not verify Microsoft’s signature on the download. Hackura did not run it.")
	}
	return run(path)
}
