package main

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestRuntimePreflight(t *testing.T) {
	const ok, cancel, retry = 1, 2, 4
	for _, tc := range []struct {
		name                 string
		headless, checkError bool
		readyAfter           int
		failFirst            bool
		answers              []int32
		installs             int
		ready, wantErr       bool
	}{
		{name: "already installed", ready: true},
		{name: "window test", headless: true, readyAfter: 1, wantErr: true},
		{name: "detection failed", checkError: true, answers: []int32{ok}, wantErr: true},
		{name: "declined", readyAfter: 1, answers: []int32{cancel}},
		{name: "accepted", readyAfter: 1, answers: []int32{ok}, installs: 1, ready: true},
		{name: "failed and cancelled", readyAfter: 1, failFirst: true, answers: []int32{ok, cancel}, installs: 1},
		{name: "retry", readyAfter: 2, failFirst: true, answers: []int32{ok, retry}, installs: 2, ready: true},
		{name: "still missing after setup", readyAfter: 2, answers: []int32{ok, cancel}, installs: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installs, prompts := 0, 0
			ready, err := checkRuntime(!tc.headless, func() (bool, error) {
				if tc.checkError {
					return false, errors.New("check failed")
				}
				return installs >= tc.readyAfter, nil
			}, func() error {
				if prompts == 0 {
					t.Fatal("setup before consent")
				}
				installs++
				if installs == 1 && tc.failFirst {
					return errors.New("interrupted")
				}
				return nil
			}, func(text string, flags uint32) int32 {
				if prompts >= len(tc.answers) {
					t.Fatalf("unexpected dialog %q", text)
				}
				if !tc.checkError && prompts == 0 && (flags&0xF != windows.MB_OKCANCEL || !strings.Contains(text, "Microsoft")) {
					t.Fatalf("expected Microsoft consent dialog, got %q", text)
				}
				if prompts > 0 && flags&0xF != windows.MB_RETRYCANCEL {
					t.Fatal("expected retry or cancel")
				}
				prompts++
				return tc.answers[prompts-1]
			})
			if installs != tc.installs || prompts != len(tc.answers) || ready != tc.ready || (err != nil) != tc.wantErr {
				t.Fatalf("installs=%d prompts=%d ready=%v err=%v", installs, prompts, ready, err)
			}
		})
	}
}

func TestMicrosoftRedirect(t *testing.T) {
	for raw, allowed := range map[string]bool{
		"https://msedge.sf.dl.delivery.mp.microsoft.com/setup.exe": true,
		"http://download.microsoft.com/setup.exe":                  false,
		"https://download.microsoft.com.invalid/setup.exe":         false,
		"https://notmicrosoft.com/setup.exe":                       false,
		"https://other@download.microsoft.com/setup.exe":           false,
		"https://download.microsoft.com:1443/setup.exe":            false,
	} {
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		if (microsoftRedirect(req, nil) == nil) != allowed {
			t.Errorf("unexpected decision for %s", raw)
		}
	}
}

type bootstrapResponse struct {
	status int
	length int64
	body   string
}

func (r bootstrapResponse) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: r.status, ContentLength: r.length, Body: io.NopCloser(strings.NewReader(r.body))}, nil
}

func TestRejectUnexpectedDownloads(t *testing.T) {
	for _, r := range []bootstrapResponse{
		{404, 2, "MZ"},
		{200, maxBootstrapper + 1, "MZ"},
		{200, -1, "MZ" + strings.Repeat("x", maxBootstrapper)},
		{200, -1, "<html>"},
	} {
		if _, err := downloadEvergreen(&http.Client{Transport: r}); err == nil {
			t.Fatal("accepted invalid response")
		}
	}
}

func TestRejectUnsignedBootstrapper(t *testing.T) {
	err := withVerifiedBootstrapper([]byte("MZ invalid"), func(string) error {
		t.Fatal("ran an unsigned file")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("expected signature rejection, got %v", err)
	}
}

// Optional online check of Microsoft's current signing chain. Never launch setup.
func TestEvergreenAuthenticatedDownload(t *testing.T) {
	if os.Getenv("HACKURA_CHECK_WEBVIEW_DOWNLOAD") != "1" {
		t.Skip("offline tests only")
	}
	data, err := downloadEvergreen(&http.Client{Timeout: 45 * time.Second, CheckRedirect: microsoftRedirect})
	if err != nil {
		t.Fatal(err)
	}
	var verified string
	err = withVerifiedBootstrapper(data, func(path string) error {
		verified = path
		// A second writer must be denied between verification and launch.
		if f, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
			f.Close()
			t.Fatal("file can be modified")
		}
		return nil
	})
	if err != nil || verified == "" {
		t.Fatalf("Microsoft verification failed: %v", err)
	}
	if _, err := os.Stat(verified); !os.IsNotExist(err) {
		t.Fatalf("temporary file still present: %v", err)
	}
}
