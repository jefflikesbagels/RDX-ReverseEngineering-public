package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func projectFixture(version string) fstest.MapFS {
	return fstest.MapFS{
		projectManifest:                     {Data: []byte(`<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="com.rdx.fullscreen.usbhelper" android:versionName="` + version + `"/>`)},
		"src/pkg/Shared.java":               {Data: []byte("class Shared {}")},
		"usb-helper/source/pkg/Test.java":   {Data: []byte("class Test {}")},
		"usb-helper/res/values/strings.xml": {Data: []byte("<resources/>")},
	}
}

func fixtureInputs() fstest.MapFS {
	return fstest.MapFS{
		"assets/example.txt":          {Data: []byte("test")},
		"libs/armeabi-v7a/libtest.so": {Data: []byte("example")},
	}
}

func fixtureArchive(t *testing.T, prefix string, files fstest.MapFS) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "selected.zip")
	out, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(out)
	for key, file := range files {
		h := &zip.FileHeader{Name: prefix + key}
		h.SetMode(file.Mode)
		entry, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.Data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestManagedProjectLifecycle(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Receiver")
	if err := seedProject(root, projectFixture("starter")); err != nil {
		t.Fatal(err)
	}
	if s := inspectProject(root); s.Ready || !s.Source || s.Version != "starter" || len(s.Missing) != 2 {
		t.Fatalf("starter: %+v", s)
	}
	inputs := fixtureInputs()
	inputs["assets/stale.txt"] = &fstest.MapFile{Data: []byte("old")}
	if s, err := importProject(root, fixtureArchive(t, "app-source/", inputs)); err != nil || !s.Ready {
		t.Fatalf("supplement: %+v, %v", s, err)
	}
	prepared := t.TempDir()
	if err := os.CopyFS(prepared, fixtureInputs()); err != nil {
		t.Fatal(err)
	}
	if s, err := importProject(root, prepared); err != nil || !s.Ready || s.Version != "starter" {
		t.Fatalf("folder supplement: %+v, %v", s, err)
	}
	if _, err := os.Stat(filepath.Join(root, "app-source/assets/stale.txt")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("stale supplement file retained")
	}
	sentinel := filepath.Join(root, "unrelated")
	if err := os.WriteFile(sentinel, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "app-source/notes.txt"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	kit := projectFixture("T400")
	kit["src/install.ps1"] = &fstest.MapFile{Data: []byte("ignore")}
	kit["installer/build-config.json"] = &fstest.MapFile{Data: []byte("ignore")}
	kit["owner-key/owner-signing.p12"] = &fstest.MapFile{Data: []byte("ignore")}
	kit["assets/other.p12"] = &fstest.MapFile{Data: []byte("ignore")}
	kit["usb-helper/res/setup.exe"] = &fstest.MapFile{Data: []byte("ignore")}
	s, err := importProject(root, fixtureArchive(t, "wrapper/app-source/", kit))
	if err != nil || s.Ready || !s.Source || s.Version != "T400" || len(s.Missing) != 2 {
		t.Fatalf("new kit: %+v %v", s, err)
	}
	all, err := os.ReadFile(sentinel)
	if err != nil || string(all) != "keep" {
		t.Fatal("unrelated file lost")
	}
	if copies, _ := filepath.Glob(filepath.Join(root, ".receiver-import-*/previous/notes.txt")); len(copies) != 1 {
		t.Fatal("unrelated file in previous app-source lost")
	}
	imported, err := scanProject(os.DirFS(filepath.Join(root, "app-source")))
	if err != nil || imported.extra || len(imported.files) != len(projectFixture("T400")) {
		t.Fatalf("kit included unrelated files or stale inputs: %+v, %v", imported, err)
	}
	if err := fstest.TestFS(os.DirFS(filepath.Join(root, "app-source")), projectManifest, "src/pkg/Shared.java", "usb-helper/source/pkg/Test.java", "usb-helper/res/values/strings.xml"); err != nil {
		t.Fatal(err)
	}
	if err := seedProject(root, projectFixture("updated starter")); err != nil || inspectProject(root).Version != "T400" {
		t.Fatal("startup overwrote selected project")
	}
}

func TestImportPreparedDirectory(t *testing.T) {
	root, folder := t.TempDir(), t.TempDir()
	full := projectFixture("complete")
	for k, v := range fixtureInputs() {
		full[k] = v
	}
	source := filepath.Join(folder, "app-source")
	if err := os.CopyFS(source, full); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{folder, source, fixtureArchive(t, "", full)} {
		if s, err := importProject(root, input); err != nil || !s.Ready || !s.Source || s.Version != "complete" || len(s.Missing) != 0 || s.Missing == nil {
			t.Fatalf("%s: %+v %v", input, s, err)
		}
	}
}

func TestImportRejectsUnsafeAndInvalidInputsWithoutReplacing(t *testing.T) {
	root := t.TempDir()
	if err := seedProject(root, projectFixture("original")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../escape", "assets/../../escape", "usb-helper/./res/file.xml", "/absolute", "C:/windows", `assets\..\escape`, "src/PKG/SHARED.JAVA", "src/symlink", "second/app-source/src/Other.java"} {
		t.Run(name, func(t *testing.T) {
			input := projectFixture("bad")
			input[name] = &fstest.MapFile{Data: []byte("bad")}
			if name == "src/symlink" {
				input[name].Mode = fs.ModeSymlink
			}
			if _, err := importProject(root, fixtureArchive(t, "", input)); err == nil {
				t.Fatal("unsafe import accepted")
			}
		})
	}
	for _, file := range []string{projectManifest, "src/pkg/Shared.java", "usb-helper/source/pkg/Test.java", "usb-helper/res/values/strings.xml"} {
		input := projectFixture("incomplete")
		delete(input, file)
		if _, err := importProject(root, fixtureArchive(t, "", input)); err == nil {
			t.Fatalf("accepted project missing %s", file)
		}
	}
	for _, file := range []string{"assets/example.txt", "libs/armeabi-v7a/libtest.so"} {
		input := fixtureInputs()
		delete(input, file)
		if _, err := importProject(root, fixtureArchive(t, "", input)); err == nil {
			t.Fatal("accepted unmatched supplement")
		}
		for k, v := range projectFixture("partial") {
			input[k] = v
		}
		if _, err := importProject(root, fixtureArchive(t, "", input)); err == nil {
			t.Fatal("accepted a partial set of private inputs in source kit")
		}
	}
	bad := projectFixture("other")
	bad[projectManifest].Data = []byte(`<manifest package="unexpected" versionName="other"/>`)
	if _, err := importProject(root, fixtureArchive(t, "", bad)); err == nil {
		t.Fatal("accepted wrong package")
	}
	if _, err := projectZip(&zip.Reader{File: []*zip.File{{FileHeader: zip.FileHeader{Name: "assets/huge.bin", UncompressedSize64: maxProjectFile + 1}}}}); err == nil {
		t.Fatal("oversized entry accepted")
	}
	if s := inspectProject(root); s.Version != "original" || s.Ready {
		t.Fatalf("changed by failed import: %+v", s)
	}
}

func TestDirectoryLinkRejected(t *testing.T) {
	input := t.TempDir()
	if err := os.CopyFS(input, projectFixture("unsafe")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(input, "assets")); err != nil {
		t.Skip(err)
	}
	if _, err := importProject(t.TempDir(), input); err == nil {
		t.Fatal("imported symlink")
	}
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "Receiver")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := seedProject(link, projectFixture("starter")); err == nil {
		t.Fatal("prepared a workspace through a symlink")
	}
	if _, err := importProject(link, fixtureArchive(t, "", projectFixture("incoming"))); err == nil {
		t.Fatal("imported through a symlink")
	}
}

func TestCorruptProjectDoesNotReplaceSource(t *testing.T) {
	root := t.TempDir()
	if err := seedProject(root, projectFixture("original")); err != nil {
		t.Fatal(err)
	}
	selected := fixtureArchive(t, "", projectFixture("corrupt"))
	raw, err := os.ReadFile(selected)
	if err != nil {
		t.Fatal(err)
	}
	// Break the CRC of one stored Java input after inventory and manifest checks.
	i := bytes.Index(raw, []byte("class Shared {}"))
	if i < 0 {
		t.Fatal("fixture missing Java source")
	}
	raw[i] ^= 1
	if err := os.WriteFile(selected, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = importProject(root, selected); !errors.Is(err, zip.ErrChecksum) {
		t.Fatalf("expected a checksum failure, got %v", err)
	}
	if s := inspectProject(root); s.Version != "original" || !s.Source {
		t.Fatalf("replaced source: %+v", s)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 1 {
		t.Fatal("failed import left staged data")
	}
}

func TestPublicStarter(t *testing.T) {
	root := t.TempDir()
	if err := seedProject(root, os.DirFS("../../receiver")); err != nil {
		t.Fatal(err)
	}
	if s := inspectProject(root); !s.Source || s.Version == "" || s.Ready || len(s.Missing) != 2 {
		t.Fatalf("starter: %+v", s)
	}
	if _, err := importProject(root, fixtureArchive(t, "", fixtureInputs())); err == nil {
		t.Fatal("placeholder files accepted as stock receiver inputs")
	}
	// Exercise path matching without using any real private material.
	names := fstest.MapFS{
		"assets/private-test-material/platform.creds": {Data: []byte("dummy test fixture")},
		"libs/armeabi-v7a/libautoreceiver_jni.so":     {Data: []byte("dummy test fixture")},
	}
	if s, err := importProject(root, fixtureArchive(t, "", names)); err != nil || !s.Ready {
		t.Fatalf("matching stock filenames not recognized: %+v, %v", s, err)
	}
}

func TestLocalKitImport(t *testing.T) {
	picks := filepath.SplitList(os.Getenv("HACKURA_TEST_KITS"))
	if len(picks) == 0 {
		t.Skip("optional local source-kit smoke test")
	}
	for _, picked := range picks {
		s, err := importProject(t.TempDir(), picked)
		if err != nil || !s.Source || !strings.Contains(s.Version, "T400") || s.Ready || len(s.Missing) != 2 {
			t.Errorf("source kit: %+v %v", s, err)
		}
	}
}
