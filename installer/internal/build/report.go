package build

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type sourceHash struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

func digest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%X", h.Sum(nil)), nil
}

func (p *project) inputs() ([]sourceHash, error) {
	var files []sourceHash
	for _, path := range append(p.sources, p.manifest) {
		rel, err := filepath.Rel(p.source, path)
		if err != nil {
			return nil, err
		}
		hash, err := digest(path)
		if err != nil {
			return nil, err
		}
		files = append(files, sourceHash{filepath.ToSlash(rel), hash})
	}
	return files, nil
}

var diagnosticEntry = regexp.MustCompile(`^(AndroidManifest\.xml|classes\.dex|resources\.arsc|META-INF/[^/]*)$`)

func archive(path string, diagnostic bool) ([]string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	var entries []string
	seen := map[string]bool{}
	for _, f := range z.File {
		if seen[f.Name] || (diagnostic && !diagnosticEntry.MatchString(f.Name)) {
			return nil, errors.New("duplicate or unexpected APK entry")
		}
		entries = append(entries, f.Name)
		seen[f.Name] = true
		if diagnostic && f.Name == "classes.dex" {
			reader, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer reader.Close()
			const maxDex = 8 << 20
			data, err := io.ReadAll(io.LimitReader(reader, maxDex+1))
			if err != nil {
				return nil, err
			}
			if len(data) > maxDex {
				return nil, errors.New("diagnostic DEX exceeds expected size")
			}
			data = bytes.ToLower(data)
			for _, marker := range []string{"private key", "private-test-material", "libautoreceiver"} {
				if bytes.Contains(data, []byte(marker)) {
					return nil, errors.New("unexpected private marker in diagnostic DEX")
				}
			}
		}
	}
	if !seen["AndroidManifest.xml"] || !seen["classes.dex"] {
		return nil, errors.New("APK missing manifest or DEX")
	}
	return entries, nil
}

func (r run) report(before []sourceHash) error {
	apk := filepath.Join(r.dir, r.artifact)
	permissions, err := os.ReadFile(filepath.Join(r.dir, "permissions.log"))
	if err != nil {
		return err
	}
	text := strings.ReplaceAll(strings.TrimSpace(string(permissions)), "\r\n", "\n")
	if !strings.Contains("\n"+text+"\n", "\npackage: "+r.name+"\n") {
		return errors.New("unexpected package reported by aapt")
	}
	if r.diagnostic && strings.Contains(text, "uses-permission") {
		return errors.New("unexpected permission request in diagnostic APK")
	}
	entries, err := archive(apk, r.diagnostic)
	if err != nil {
		return err
	}
	after, err := r.inputs()
	if err != nil {
		return err
	}
	if !slices.Equal(before, after) {
		return errors.New("source or manifest changed during build")
	}
	hash, err := digest(apk)
	if err != nil {
		return err
	}
	info, err := os.Stat(apk)
	if err != nil {
		return err
	}
	report := map[string]any{
		"artifact": r.artifact, "package": r.name, "version": r.version, "label": r.label,
		"bytes": info.Size(), "sha256": hash, "sourceHashes": after, "apkEntries": entries,
		"permissions": strings.Split(text, "\n"), "signatureVerified": true,
		"alignmentVerified": true, "hardwareTested": false,
	}
	if r.diagnostic {
		report["minSdk"] = 21
		report["targetSdk"] = 22
		report["assetsIncluded"] = false
		report["nativeLibrariesIncluded"] = false
		report["protocolCredentialsIncluded"] = false
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(r.dir, "build.json"), append(data, '\n'), 0600)
}
