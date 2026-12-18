package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type projectStatus struct {
	Ready   bool     `json:"ready"`
	Source  bool     `json:"source"`
	Version string   `json:"version"`
	Missing []string `json:"missing"`
}

const projectManifest = "usb-helper/AndroidManifest.xml"

var errReceiverChanged = errors.New("the bundled receiver workspace changed. Reopen Hackura to restore the bundled source")

// The only source of build inputs is the embedded, manifest-pinned bundle
// produced by go generate. Even readiness is derived from the bundle alone.
type receiverBundle struct {
	status  projectStatus
	entries map[string][]byte // nil denotes an expected directory
}

func readReceiverBundle(data []byte) (receiverBundle, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return receiverBundle{}, errors.New("damaged embedded receiver bundle")
	}
	b := receiverBundle{entries: make(map[string][]byte)}
	var helper, shared, resources, assets, native bool
	for _, f := range z.File {
		if f.Mode().IsDir() {
			continue // Parent directories are derived from the files below.
		}
		name := f.Name
		if !f.Mode().IsRegular() || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") {
			return receiverBundle{}, errors.New("invalid embedded receiver path")
		}
		if _, err := filepath.Localize(name); err != nil {
			return receiverBundle{}, err
		}
		contents, err := fs.ReadFile(z, name)
		if err != nil || len(contents) == 0 {
			return receiverBundle{}, errors.New("damaged embedded receiver file")
		}
		b.entries[name] = contents
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			b.entries[dir] = nil
		}
		switch {
		case strings.HasPrefix(name, "usb-helper/source/") && path.Ext(name) == ".java":
			helper = true
		case strings.HasPrefix(name, "src/") && path.Ext(name) == ".java":
			shared = true
		case strings.HasPrefix(name, "usb-helper/res/"):
			resources = true
		case name == "assets/private-test-material/platform.creds":
			assets = true
		case strings.HasPrefix(name, "libs/") && strings.Count(name, "/") == 2 && path.Base(name) == "libautoreceiver_jni.so":
			native = true
		}
	}
	var manifest struct {
		XMLName xml.Name `xml:"manifest"`
		Package string   `xml:"package,attr"`
		Version string   `xml:"versionName,attr"`
	}
	if xml.Unmarshal(b.entries[projectManifest], &manifest) != nil || manifest.Package != "com.rdx.fullscreen.usbhelper" ||
		strings.TrimSpace(manifest.Version) == "" || !helper || !shared || !resources {
		return receiverBundle{}, errors.New("incomplete embedded receiver source")
	}
	b.status = projectStatus{Version: manifest.Version, Source: true, Missing: []string{}}
	if !assets {
		b.status.Missing = append(b.status.Missing, "Authorized receiver assets")
	}
	if !native {
		b.status.Missing = append(b.status.Missing, "Native receiver libraries")
	}
	b.status.Ready = len(b.status.Missing) == 0
	return b, nil
}

func checkReceiverDir(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("the receiver workspace contains a redirected or invalid directory")
	}
	return nil
}

func receiverWorkspace(home string, data []byte) string {
	return filepath.Join(home, "Receiver", fmt.Sprintf("%x", sha256.Sum256(data)))
}

// Each application bundle gets its own workspace. Older versions, reports,
// signing data and unrelated files are never cleaned up by this operation.
func prepareBundledProject(home string, data []byte) (string, projectStatus, error) {
	b, err := readReceiverBundle(data)
	if err != nil {
		return "", projectStatus{}, err
	}
	root := receiverWorkspace(home, data)
	if err := os.MkdirAll(home, 0700); err != nil {
		return "", projectStatus{}, err
	}
	if err := checkReceiverDir(home); err != nil {
		return "", projectStatus{}, err
	}
	for _, dir := range []string{filepath.Dir(root), root} {
		if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", projectStatus{}, err
		}
		if err := checkReceiverDir(dir); err != nil {
			return "", projectStatus{}, err
		}
	}
	live := filepath.Join(root, "app-source")
	err = checkReceiverDir(live)
	exists := err == nil
	if exists {
		if err := b.verify(live); err == nil {
			return root, b.status, nil
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", projectStatus{}, err
	}
	if err := b.restore(root, live, exists); err != nil {
		return "", projectStatus{}, err
	}
	return root, b.status, nil
}

func (b receiverBundle) restore(root, live string, exists bool) error {
	stage, err := os.MkdirTemp(root, ".receiver-")
	if err != nil {
		return err
	}
	previous, next := filepath.Join(stage, "previous"), filepath.Join(stage, "app-source")
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(stage)
		}
	}()
	for name, contents := range b.entries {
		if contents == nil {
			continue
		}
		target := filepath.Join(next, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(target, contents, 0600); err != nil {
			return err
		}
	}
	if err := b.verify(next); err != nil {
		return err
	}
	if exists {
		// Keep an altered tree intact. Never merge it with the bundled files.
		if err := os.Rename(live, previous); err != nil {
			return err
		}
		keep = true
	}
	if err := os.Rename(next, live); err != nil {
		if exists {
			if restoreErr := os.Rename(previous, live); restoreErr != nil {
				return fmt.Errorf("previous receiver preserved in %s: %w", previous, restoreErr)
			}
			keep = false
		}
		return err
	}
	return nil
}

func verifyBundledProject(root string, data []byte) (projectStatus, error) {
	home := filepath.Dir(filepath.Dir(root))
	if root != receiverWorkspace(home, data) {
		return projectStatus{}, errReceiverChanged
	}
	b, err := readReceiverBundle(data)
	if err != nil {
		return projectStatus{}, err
	}
	live := filepath.Join(root, "app-source")
	for _, dir := range []string{home, filepath.Dir(root), root, live} {
		if err := checkReceiverDir(dir); err != nil {
			return projectStatus{}, err
		}
	}
	if err := b.verify(live); err != nil {
		return projectStatus{}, err
	}
	return b.status, nil
}

// Check exact membership as well as file bytes. The Java build walks its
// input directories, so even a new, unlisted file must invalidate the check.
func (b receiverBundle) verify(source string) error {
	dir, err := os.OpenRoot(source)
	if err != nil {
		return err
	}
	defer dir.Close()
	tree := dir.FS()
	left := len(b.entries)
	err = fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		want, ok := b.entries[name]
		if !ok || d.IsDir() != (want == nil) {
			return errReceiverChanged
		}
		left--
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return errReceiverChanged
		}
		f, err := tree.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		actual, err := io.ReadAll(io.LimitReader(f, int64(len(want))+1))
		if err != nil {
			return err
		}
		if !bytes.Equal(actual, want) {
			return errReceiverChanged
		}
		return nil
	})
	if err != nil {
		return err
	}
	if left != 0 {
		return errReceiverChanged
	}
	return nil
}
