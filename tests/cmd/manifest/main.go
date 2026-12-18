// Command manifest checks the public file inventory or refreshes it from the
// Git index. It never stages files or includes untracked working directories.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const name = "PUBLIC-MANIFEST.json"

type entry struct {
	Path  string `json:"path"`
	Bytes int    `json:"bytes"`
	Hash  string `json:"sha256"`
}
type inventory struct {
	Date           string  `json:"snapshotDate"`
	PrivateHistory bool    `json:"privateHistoryIncluded"`
	Sanitized      bool    `json:"sanitized"`
	Note           string  `json:"note"`
	Files          []entry `json:"files"`
}

func git(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	return cmd.Output()
}

// Hash the bytes Git will publish, independent of checkout line endings.
func collect(root string) ([]entry, error) {
	listing, err := git(root, "ls-files", "-z", "--cached")
	if err != nil {
		return nil, err
	}
	var files []entry
	for _, p := range bytes.Split(listing, []byte{0}) {
		if len(p) == 0 || string(p) == name {
			continue
		}
		data, err := git(root, "cat-file", "blob", ":"+string(p))
		if err != nil {
			return nil, fmt.Errorf("read indexed file %q: %w", p, err)
		}
		files = append(files, entry{string(p), len(data), fmt.Sprintf("%x", sha256.Sum256(data))})
	}
	return files, nil
}

func run(write bool) error {
	parent, err := git(".", "rev-parse", "--show-toplevel")
	if err != nil {
		return errors.New("run this command inside the fork's Git checkout")
	}
	root := string(bytes.TrimRight(parent, "\r\n"))
	path := filepath.Join(root, name)
	previous, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var index inventory
	if err = json.Unmarshal(previous, &index); err != nil {
		return err
	}
	if index.PrivateHistory || !index.Sanitized {
		return errors.New("expected public snapshot metadata")
	}
	if _, err = time.Parse(time.DateOnly, index.Date); err != nil {
		return errors.New("snapshotDate must use YYYY-MM-DD")
	}
	files, err := collect(root)
	if err != nil {
		return err
	}
	if write {
		index.Date = time.Now().UTC().Format(time.DateOnly)
	}
	index.Files = files
	data, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if write {
		if err = os.WriteFile(path, data, 0644); err != nil {
			return err
		}
		fmt.Printf("Updated %s for %d staged files. Review and stage the inventory separately.\n", name, len(files))
		return nil
	}
	if !bytes.Equal(data, bytes.ReplaceAll(previous, []byte("\r\n"), []byte("\n"))) {
		return errors.New("PUBLIC-MANIFEST.json differs from the Git index. Review staged files, then run go run ./cmd/manifest -write from tests")
	}
	fmt.Printf("Verified %d indexed files against %s.\n", len(files), name)
	return nil
}

func main() {
	write := flag.Bool("write", false, "update PUBLIC-MANIFEST.json after reviewing staged changes")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*write); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
