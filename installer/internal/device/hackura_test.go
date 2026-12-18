package device

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const listReply = "123 T340_DEVICE i=0 serial=FAKE-ONE main=true product=Pixel name=My%20Phone\r\r\n" +
	"124 T340_DEVICE i=1 serial=FAKE-TWO main=false product=FAKE-ONE name=\r\n" +
	"125 T340_DEVICES_END count=2 setup=false"

func TestParsePhones(t *testing.T) {
	phones, ids, err := parsePhones(testSerial, listReply)
	if err != nil || len(phones) != 2 || !phones[0].Main || phones[0].Name != "My Phone" || phones[1].Name != "Phone" || ids[phones[1].ID] != "FAKE-TWO" {
		t.Fatalf("incorrect phone list: %+v %v", phones, err)
	}
	data, err := json.Marshal(phones)
	if err != nil || strings.Contains(string(data), "FAKE-") {
		t.Fatal("serial in JSON")
	}
	other, _, err := parsePhones("OTHER", listReply)
	if err != nil || other[0].ID == phones[0].ID {
		t.Fatal("phone ID reused across head units")
	}
	for _, bad := range []string{
		strings.Replace(listReply, "count=2", "count=3", 1),
		strings.Replace(listReply, "FAKE-TWO", "FAKE-ONE", 1),
		strings.Replace(listReply, "FAKE-TWO", "bad$serial", 1),
	} {
		if _, _, err := parsePhones(testSerial, bad); err == nil {
			t.Error("accepted invalid phone list")
		}
	}
}

func TestRename(t *testing.T) {
	data := reference()
	data[packagesQuery] += "\npackage:" + HackuraPackage
	read := fake(t, data)
	s, err := read.inspect()
	if err != nil {
		t.Fatal(err)
	}
	var marker, reply string
	renames := 0
	result := "126 T340_DEVICE_RENAMED saved=true"
	run := command(func(args ...string) (string, error) {
		if len(args) < 4 {
			return read(args...)
		}
		if args[0] != "-s" || args[1] != testSerial || args[2] != "shell" {
			t.Fatal("not pinned")
		}
		switch args[3] {
		case "log":
			marker = args[len(args)-1]
		case "am":
			switch args[6] {
			case "usb.LIST_DEVICES":
				reply = listReply
			case "usb.RENAME_DEVICE":
				renames++
				if strings.Join(args[9:], " ") != "--es phoneSerial FAKE-ONE --es name 'My Phone (1)'" {
					t.Fatalf("unexpected rename %q", args)
				}
				reply = result
			default:
				t.Fatal("unexpected action")
			}
		case "logcat":
			return "100 T340_DEVICE_RENAMED saved=true\n" + marker + "\n" + reply, nil
		default:
			return read(args...)
		}
		return "", nil
	})
	ctx := context.Background()
	phones, _, err := run.phones(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	if run.rename(ctx, s, Phone{ID: "unknown"}, "Name") == nil {
		t.Error("renamed missing phone")
	}
	for _, name := range []string{"", "Bad'quote", "bad;name", "a\nb", strings.Repeat("a", 31)} {
		if run.rename(ctx, s, phones[0], name) == nil {
			t.Errorf("accepted %q", name)
		}
	}
	if renames != 0 {
		t.Fatal("invalid phone or name was sent to device")
	}
	if err := run.rename(ctx, s, phones[0], "My Phone (1)"); err != nil || renames != 1 {
		t.Fatalf("rename failed: %v", err)
	}
	result = "126 T340_DEVICE_RENAMED saved=false"
	if run.rename(ctx, s, phones[0], "My Phone (1)") == nil {
		t.Error("stale success reused")
	}
}

func TestSavedLogs(t *testing.T) {
	data := reference()
	data[packagesQuery] += "\npackage:" + HackuraPackage
	read := fake(t, data)
	s, err := read.inspect()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	const listing = "shell ls " + savedLogs
	data[listing] = "../hackura-20260101-120000.txt\nother-app.txt"
	if _, err := read.logs(s, root); err == nil {
		t.Fatal("accepted unknown filenames")
	}
	const filename = "hackura-20260101-120000-session-end.txt"
	data[listing] += "\r\n" + filename
	write := true
	run := command(func(args ...string) (string, error) {
		if len(args) > 2 && args[2] == "pull" {
			if len(args) != 5 || args[0] != "-s" || args[1] != testSerial || args[3] != savedLogs+"/"+filename || filepath.Base(args[4]) != filename {
				t.Fatal("unexpected file copy")
			}
			if write {
				return "", os.WriteFile(args[4], []byte("test"), 0600)
			}
			return "", nil
		}
		return read(args...)
	})
	dir, err := run.logs(s, root)
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(dir, filename))
	if err != nil || string(content) != "test" {
		t.Fatal("copy missing")
	}
	write = false
	if _, err := run.logs(s, root); err == nil {
		t.Error("unverified copy accepted")
	}
	entries, err := os.ReadDir(filepath.Dir(dir))
	if err != nil || len(entries) != 1 {
		t.Error("unexpected leftover directory")
	}
}
