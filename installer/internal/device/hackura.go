// Operations provided by Hackura itself. No device management actions are
// available for the separate diagnostics app.
package device

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Phone struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Main bool   `json:"main"`
}

func (run command) checkHackura(expected Status) error {
	if !expected.Compatible || !expected.Hackura || expected.Serial == "" {
		return errors.New("check that Hackura is installed on a compatible head unit")
	}
	current, err := run.inspect()
	if err != nil {
		return err
	}
	if current.Serial != expected.Serial || !current.Compatible || !current.Hackura {
		return errors.New("the head unit or Hackura status changed. Check again")
	}
	return nil
}

const savedLogs = "/sdcard/Android/data/" + HackuraPackage + "/files/logs"

var savedLogName = regexp.MustCompile(`^hackura-[0-9]{8}-[0-9]{6}(-[a-z0-9-]+)?\.txt$`)

// Logs copies only the app's saved reports. Never print their contents or
// copy a remote directory recursively into the local project.
func (c Client) Logs(ctx context.Context, expected Status, root string) (string, error) {
	return c.commands(ctx).logs(expected, root)
}

func (run command) logs(expected Status, root string) (string, error) {
	if err := run.checkHackura(expected); err != nil {
		return "", err
	}
	files, err := run("-s", expected.Serial, "shell", "ls", savedLogs)
	if err != nil {
		return "", err
	}
	var names []string
	for _, line := range strings.Split(files, "\n") {
		name := strings.TrimSpace(line)
		if len(name) <= 128 && savedLogName.MatchString(name) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return "", errors.New("no saved Hackura logs found. Save a report in Hackura settings first")
	}
	parent := filepath.Join(root, "build", "car-logs")
	if err := os.MkdirAll(parent, 0700); err != nil {
		return "", errors.New("cannot create the local logs folder")
	}
	dir, err := os.MkdirTemp(parent, "headunit-")
	if err != nil {
		return "", errors.New("cannot create a private logs folder")
	}
	for _, name := range names {
		path := filepath.Join(dir, name)
		_, pullErr := run("-s", expected.Serial, "pull", savedLogs+"/"+name, path)
		info, statErr := os.Lstat(path)
		if pullErr != nil || statErr != nil || !info.Mode().IsRegular() || info.Size() == 0 || os.Chmod(path, 0600) != nil {
			os.RemoveAll(dir)
			return "", errors.New("could not copy all saved Hackura reports. Check the USB connection and local storage")
		}
	}
	return dir, nil
}

var (
	deviceLine  = regexp.MustCompile(`^[0-9]+ T340_DEVICE i=([0-9]+) serial=([a-zA-Z0-9._-]{1,64}) main=(true|false) product=([^ ]*) name=([^ ]*)$`)
	endLine     = regexp.MustCompile(`^[0-9]+ T340_DEVICES_END count=([0-9]+) setup=(true|false)$`)
	renamedLine = regexp.MustCompile(`(?m)^[0-9]+ T340_DEVICE_RENAMED saved=true\r*$`)
	nickname    = regexp.MustCompile(`^[a-zA-Z0-9 ._()-]{1,30}$`)
)

// Only the in-process lookup map contains phone serials. IDs stay stable
// across invocations for the same head unit but differ between vehicles.
func parsePhones(id, block string) ([]Phone, map[string]string, error) {
	phones := []Phone{}
	serials := map[string]string{}
	identifiers := []string{id}
	for _, line := range strings.Split(block, "\n") {
		line = strings.TrimSpace(line)
		if end := endLine.FindStringSubmatch(line); end != nil {
			if end[1] == strconv.Itoa(len(phones)) {
				for i := range phones {
					if !safeLabel(phones[i].Name, identifiers...) {
						phones[i].Name = "Phone"
					}
				}
				return phones, serials, nil
			}
			break
		}
		m := deviceLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if m[1] != strconv.Itoa(len(phones)) {
			break
		}
		hash := sha256.Sum256([]byte(id + "\x00" + m[2]))
		key := hex.EncodeToString(hash[:6])
		if _, exists := serials[key]; exists {
			break
		}
		serials[key] = m[2]
		identifiers = append(identifiers, m[2])
		name := m[5]
		if name == "" {
			name = m[4]
		}
		name, err := url.PathUnescape(name)
		if err != nil {
			name = "Phone"
		}
		phones = append(phones, Phone{ID: key, Name: name, Main: m[3] == "true"})
	}
	return nil, nil, errors.New("incomplete device list. Refresh before selecting a phone")
}

// The app reports results asynchronously. Place a unique boundary before
// each request and poll only the two relevant tags so an old reply can
// never confirm the current request.
func (run command) request(ctx context.Context, id, action, done string, extras ...string) (string, error) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	marker := "installer-" + hex.EncodeToString(nonce[:])
	if _, err := run("-s", id, "shell", "log", "-p", "i", "-t", "RDX.INSTALL", marker); err != nil {
		return "", err
	}
	args := []string{"-s", id, "shell", "am", "startservice", "-a", action, "-n", HackuraPackage + "/.UsbHelperService"}
	if _, err := run(append(args, extras...)...); err != nil {
		return "", err
	}
	for i := 0; i < 8; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(600 * time.Millisecond):
			}
		}
		lines, err := run("-s", id, "shell", "logcat", "-d", "-v", "raw", "RDX.INSTALL:I", "RDX.USB:I", "'*:S'")
		if err != nil {
			return "", err
		}
		_, block, ok := strings.Cut(lines, marker)
		if ok && strings.Contains(block, done) {
			return block, nil
		}
	}
	return "", errors.New("Hackura did not confirm the phone request. Verify the app version and refresh the list")
}

func (run command) phones(ctx context.Context, expected Status) ([]Phone, map[string]string, error) {
	if err := run.checkHackura(expected); err != nil {
		return nil, nil, err
	}
	block, err := run.request(ctx, expected.Serial, "usb.LIST_DEVICES", "T340_DEVICES_END")
	if err != nil {
		return nil, nil, err
	}
	return parsePhones(expected.Serial, block)
}

func (c Client) Phones(ctx context.Context, expected Status) ([]Phone, error) {
	phones, _, err := c.commands(ctx).phones(ctx, expected)
	return phones, err
}

func (c Client) Rename(ctx context.Context, expected Status, phone Phone, name string) error {
	return c.commands(ctx).rename(ctx, expected, phone, name)
}

func (run command) rename(ctx context.Context, expected Status, phone Phone, name string) error {
	name = strings.TrimSpace(name)
	if !nickname.MatchString(name) {
		return errors.New("use 1–30 letters A–Z, digits, spaces or . _ ( ) - for the phone name")
	}
	_, serials, err := run.phones(ctx, expected)
	if err != nil {
		return err
	}
	serial, ok := serials[phone.ID]
	if !ok {
		return errors.New("unknown phone ID. Refresh the phone list")
	}
	// ADB joins shell arguments on the device. Both values are strictly
	// allowlisted above and quotes keep spaces and parentheses literal.
	result, err := run.request(ctx, expected.Serial, "usb.RENAME_DEVICE", "T340_DEVICE_RENAMED", "--es", "phoneSerial", serial, "--es", "name", "'"+name+"'")
	if err != nil {
		return err
	}
	if !renamedLine.MatchString(result) {
		return errors.New("Hackura did not save the new name. Refresh the phone list")
	}
	return nil
}
