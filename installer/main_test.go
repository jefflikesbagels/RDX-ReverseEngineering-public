package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/app"
)

func TestCLI(t *testing.T) {
	for _, tc := range []struct {
		args     []string
		input    string
		want     int
		contains string
	}{
		{[]string{"--version"}, "", 0, app.Version},
		{[]string{"help"}, "", 0, "hackura build"},
		{[]string{"check", "--target", "any"}, "", 2, "--target"},
		{[]string{"install", "--yes"}, "", 2, "flag provided but not defined"},
		{[]string{"install", "--apk", "missing.apk", "--root", t.TempDir()}, "", 1, "cannot open APK"},
		{[]string{"setup"}, "no\n", 2, "Cancelled"},
		{[]string{"setup-adb"}, "no\n", 2, "Cancelled"},
		{[]string{"setup"}, "", 2, "Cancelled"},
		{[]string{"invalid"}, "", 1, "unknown action"},
	} {
		var b bytes.Buffer
		if code := run(context.Background(), tc.args, strings.NewReader(tc.input), &b, &b); code != tc.want || !strings.Contains(b.String(), tc.contains) {
			t.Errorf("%v: status %d, %s", tc.args, code, b.String())
		}
	}
}
