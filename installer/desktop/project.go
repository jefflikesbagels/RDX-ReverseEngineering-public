package main

import (
	"archive/zip"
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

// Only copy inputs consumed by the built-in Java build. A kit is never run,
// installed, or unpacked wholesale. Signing material lives outside app-source.
const (
	projectManifest   = "usb-helper/AndroidManifest.xml"
	maxProjectEntries = 4096
	maxProjectBytes   = 128 << 20
	maxProjectFile    = 64 << 20
)

type projectStatus struct {
	Ready   bool     `json:"ready"`
	Source  bool     `json:"source"`
	Version string   `json:"version"`
	Missing []string `json:"missing"`
}

func checkProjectRoot(root string) error {
	info, err := os.Lstat(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("managed receiver workspace must be a directory, not a link or file")
	}
	return nil
}

func inspectProject(root string) projectStatus {
	if checkProjectRoot(root) != nil {
		return projectStatus{Missing: []string{"Valid managed receiver workspace"}}
	}
	dir, err := openProjectDir(filepath.Join(root, "app-source"))
	if err == nil {
		defer dir.Close()
		p, err := scanProject(dir.FS())
		if err == nil {
			return p.status()
		}
	}
	return projectStatus{Missing: []string{"Valid Hackura receiver source project"}}
}

type projectFiles struct {
	files                                 map[string]int64
	fsys                                  fs.FS
	version                               string
	hasSource, helper, shared, resources  bool
	assets, libs, stock, platform, native bool
	extra                                 bool
}

func (p projectFiles) status() projectStatus {
	s := projectStatus{Version: p.version, Missing: []string{}}
	if p.version == "" || !p.helper || !p.shared || !p.resources {
		s.Missing = append(s.Missing, "Complete receiver source (manifest, Java and resources)")
	} else {
		s.Source = true
	}
	if !p.assets || (p.stock && !p.platform) {
		s.Missing = append(s.Missing, "Authorized receiver assets (assets/)")
	}
	if !p.libs || (p.stock && !p.native) {
		s.Missing = append(s.Missing, "Matching native receiver libraries (libs/<abi>/)")
	}
	s.Ready = len(s.Missing) == 0
	return s
}

func isSourceTree(tree string) bool { return tree == "usb-helper" || tree == "src" }
func isInputTree(tree string) bool  { return isSourceTree(tree) || tree == "libs" || tree == "assets" }

func validProjectName(name string) bool {
	if !fs.ValidPath(name) || name == "." || len(name) > 512 || strings.Count(name, "/") > 24 ||
		strings.ContainsAny(name, "\\:\x00\r\n") {
		return false
	}
	for part := range strings.SplitSeq(name, "/") {
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
	}
	_, err := filepath.Localize(name)
	return err == nil
}

func receiverLibrary(name string) bool {
	parts := strings.Split(name, "/")
	if len(parts) != 3 || parts[0] != "libs" || path.Ext(parts[2]) != ".so" {
		return false
	}
	switch parts[1] {
	case "armeabi", "armeabi-v7a", "arm64-v8a", "x86", "x86_64", "riscv64", "mips", "mips64":
		return true
	}
	return false
}

func scanProject(fsys fs.FS) (projectFiles, error) {
	p := projectFiles{fsys: fsys, files: map[string]int64{}}
	var total int64
	entries := 0
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		entries++
		if entries > maxProjectEntries {
			return errors.New("too many receiver project entries")
		}
		tree, _, _ := strings.Cut(name, "/")
		if !isInputTree(tree) {
			p.extra = true
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !validProjectName(name) || (!d.IsDir() && !d.Type().IsRegular()) {
			return errors.New("invalid path, link or special file in receiver project")
		}
		if isSourceTree(tree) {
			p.hasSource = true
		}
		if strings.HasPrefix(d.Name(), ".") {
			p.extra = true
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		size := info.Size()
		if size < 0 || size > maxProjectFile || size > maxProjectBytes-total {
			return errors.New("receiver project exceeds size limits")
		}
		if size == 0 || !p.accept(name) {
			p.extra = true
			return nil
		}
		total += size
		p.files[name] = size
		return nil
	})
	return p, err
}

// Accept only receiver inputs. In particular, exclude bundled tools, signing
// keys, scripts, previously built APKs and kit-supplied build configuration.
func (p *projectFiles) accept(name string) bool {
	ext := path.Ext(name)
	switch {
	case name == projectManifest:
		var m struct {
			XMLName xml.Name `xml:"manifest"`
			Package string   `xml:"package,attr"`
			Version string   `xml:"versionName,attr"`
		}
		f, err := p.fsys.Open(name)
		if err != nil {
			return false
		}
		defer f.Close()
		if xml.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&m) != nil ||
			m.Package != "com.rdx.fullscreen.usbhelper" || strings.TrimSpace(m.Version) == "" {
			return false
		}
		p.version = m.Version
	case ext == ".java" && strings.HasPrefix(name, "usb-helper/source/"):
		p.helper = true
		p.stock = p.stock || path.Base(name) == "AaSessionService.java"
	case ext == ".java" && strings.HasPrefix(name, "src/"):
		p.shared = true
		p.stock = p.stock || path.Base(name) == "GalReceiver.java"
	case strings.HasPrefix(name, "usb-helper/res/"):
		switch ext {
		case ".xml", ".png", ".jpg", ".jpeg", ".webp":
			p.resources = true
		default:
			return false
		}
	case strings.HasPrefix(name, "assets/"):
		switch ext {
		case ".txt", ".bin", ".json", ".dat", ".xml", ".png", ".jpg", ".jpeg", ".webp":
		case ".creds":
			if name != "assets/private-test-material/platform.creds" {
				return false
			}
			p.platform = true
		default:
			return false
		}
		p.assets = true
	case receiverLibrary(name):
		p.libs = true
		p.native = p.native || path.Base(name) == "libautoreceiver_jni.so"
	default:
		return false
	}
	return true
}

func openProjectDir(name string) (*os.Root, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("expected a real folder, not a link or file")
	}
	return os.OpenRoot(name)
}

// A ZIP may have a wrapper directory. Reject ambiguous roots before selecting
// any files so source and private inputs from different kits cannot be mixed.
func projectZip(z *zip.Reader) (fs.FS, error) {
	if len(z.File) > maxProjectEntries {
		return nil, errors.New("too many ZIP entries")
	}
	var total uint64
	seen := map[string]bool{}
	roots := map[string]bool{}
	for _, f := range z.File {
		name := strings.TrimSuffix(f.Name, "/")
		key := strings.ToLower(name)
		if !validProjectName(name) || seen[key] || f.Mode()&fs.ModeSymlink != 0 || (!f.Mode().IsRegular() && !f.Mode().IsDir()) {
			return nil, errors.New("unsafe, duplicate or linked ZIP entry")
		}
		seen[key] = true
		if f.UncompressedSize64 > maxProjectFile || f.UncompressedSize64 > maxProjectBytes-total {
			return nil, errors.New("receiver ZIP exceeds size limits")
		}
		total += f.UncompressedSize64
		parts := strings.Split(name, "/")
		for i, part := range parts {
			if isInputTree(part) {
				if i == 0 || i == 1 || (i == 2 && parts[1] == "app-source") {
					roots[strings.Join(parts[:i], "/")] = true
				}
				break
			}
		}
	}
	if len(roots) != 1 {
		return nil, errors.New("select a ZIP containing exactly one receiver project or matching assets and libraries")
	}
	for root := range roots {
		if root != "" {
			return fs.Sub(z, root)
		}
	}
	return z, nil
}

func importProject(root, selected string) (projectStatus, error) {
	if err := checkProjectRoot(root); err != nil {
		return projectStatus{}, err
	}
	if !filepath.IsAbs(selected) {
		return projectStatus{}, errors.New("select a local receiver folder or ZIP")
	}
	info, err := os.Lstat(selected)
	if err != nil {
		return projectStatus{}, err
	}
	var src fs.FS
	switch {
	case info.IsDir():
		// Picking the existing workspace is a no-op. In particular, don't
		// keep an open handle on the directory being renamed on Windows.
		if live, err := os.Lstat(filepath.Join(root, "app-source")); err == nil && os.SameFile(info, live) {
			if status := inspectProject(root); status.Source {
				return status, nil
			}
			return projectStatus{}, errors.New("choose a complete receiver source project")
		}
		dir, err := openProjectDir(selected)
		if err != nil {
			return projectStatus{}, err
		}
		defer dir.Close()
		src = dir.FS()
		if sub, err := dir.Lstat("app-source"); err == nil {
			if !sub.IsDir() {
				return projectStatus{}, errors.New("invalid app-source folder")
			}
			for _, tree := range []string{"usb-helper", "src", "assets", "libs"} {
				if _, err := dir.Lstat(tree); err == nil {
					return projectStatus{}, errors.New("multiple receiver roots, select just one app-source folder")
				}
			}
			src, err = fs.Sub(src, "app-source")
			if err != nil {
				return projectStatus{}, err
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return projectStatus{}, err
		}
	case info.Mode().IsRegular() && strings.EqualFold(filepath.Ext(selected), ".zip"):
		if info.Size() > maxProjectBytes {
			return projectStatus{}, errors.New("receiver ZIP is too large")
		}
		z, err := zip.OpenReader(selected)
		if err != nil {
			return projectStatus{}, err
		}
		defer z.Close()
		src, err = projectZip(&z.Reader)
		if err != nil {
			return projectStatus{}, err
		}
	default:
		return projectStatus{}, errors.New("select a receiver folder or ZIP, not a link or executable")
	}
	return stageProject(root, src, false)
}

func seedProject(root string, src fs.FS) error {
	if err := checkProjectRoot(root); err != nil {
		return err
	}
	if info, err := os.Lstat(filepath.Join(root, "app-source")); err == nil {
		if !info.IsDir() {
			return errors.New("invalid managed receiver directory")
		}
		return nil // Never replace the owner's selected project during startup.
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	_, err := stageProject(root, src, true)
	return err
}

func stageProject(root string, src fs.FS, seed bool) (projectStatus, error) {
	in, err := scanProject(src)
	if err != nil {
		return projectStatus{}, err
	}
	if in.hasSource || seed {
		if !in.status().Source {
			return projectStatus{}, errors.New("incomplete Hackura source: select the kit containing the receiver manifest, Java and resources")
		}
	} else if !in.assets || !in.libs {
		return projectStatus{}, errors.New("select a project or one matching set of authorized assets/ and libs/ together")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return projectStatus{}, err
	}
	stage, err := os.MkdirTemp(root, ".receiver-import-")
	if err != nil {
		return projectStatus{}, err
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(stage)
		}
	}()
	live, next := filepath.Join(root, "app-source"), filepath.Join(stage, "app-source")
	old, err := openProjectDir(live)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return projectStatus{}, err
	}
	preserve := false
	if old != nil {
		if seed {
			old.Close()
			return inspectProject(root), nil
		}
		prev, scanErr := scanProject(old.FS())
		preserve = scanErr != nil || prev.extra || !prev.status().Source
		if !in.hasSource {
			if scanErr != nil || !prev.status().Source {
				old.Close()
				return projectStatus{}, errors.New("import the receiver source before adding assets and libraries")
			}
			// A supplement replaces both private trees, never overlay stale files.
			err = prev.copyTo(next, true)
		}
		old.Close()
		if err != nil {
			return projectStatus{}, err
		}
	}
	if err := in.copyTo(next, false); err != nil {
		return projectStatus{}, err
	}
	status := inspectProject(stage)
	if !status.Source || ((in.assets || in.libs) && !status.Ready) {
		return projectStatus{}, errors.New("inputs do not match this receiver, check the source, authorized assets and native libraries")
	}
	backup := filepath.Join(stage, "previous")
	if old != nil {
		if err := os.Rename(live, backup); err != nil {
			return projectStatus{}, err
		}
	}
	if err := os.Rename(next, live); err != nil {
		if old != nil {
			if restoreErr := os.Rename(backup, live); restoreErr != nil {
				keep = true
				return projectStatus{}, fmt.Errorf("restore prior receiver from %s: %w", backup, restoreErr)
			}
		}
		return projectStatus{}, err
	}
	keep = preserve // Never erase unrelated files found in a pre-existing tree.
	return status, nil
}

func (p projectFiles) copyTo(dst string, sourceOnly bool) error {
	for name, size := range p.files {
		tree, _, _ := strings.Cut(name, "/")
		if sourceOnly && !isSourceTree(tree) {
			continue
		}
		target := filepath.Join(dst, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		if err := copyProjectFile(p.fsys, name, target, size); err != nil {
			return err
		}
	}
	return nil
}

func copyProjectFile(src fs.FS, name, target string, size int64) error {
	f, err := src.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(f, size+1))
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if n != size {
		return errors.New("receiver input changed size during import")
	}
	return closeErr
}
