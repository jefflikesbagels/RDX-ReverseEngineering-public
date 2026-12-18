package toolchain

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func (d download) install(ctx context.Context, dest string, log func(string)) error {
	return d.installArchive(ctx, dest, wrapped, log)
}

func (d download) installArchive(ctx context.Context, dest string, layout archiveLayout, log func(string)) error {
	client := &http.Client{Timeout: 15 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) > 8 {
			return errors.New("invalid download redirect")
		}
		return nil
	}}
	if err := os.MkdirAll(dest, 0700); err != nil {
		return err
	}
	for attempt := 1; ; attempt++ {
		retry, err := d.attempt(ctx, client, dest, layout, log)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !retry || attempt >= 3 {
			return err
		}
		log(fmt.Sprintf("Download interrupted. Retrying (%d of 3).", attempt+1))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt) * time.Second):
		}
	}
}

func transient(err error) bool {
	var n net.Error
	return errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) ||
		errors.Is(err, syscall.ECONNRESET) || (errors.As(err, &n) && n.Timeout())
}

// Each attempt uses a fresh file. Never retry invalid archives or extract
// anything before verifying the digest of the full download.
func (d download) attempt(ctx context.Context, client *http.Client, dest string, layout archiveLayout, log func(string)) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.url, nil)
	if err != nil || req.URL.Scheme != "https" {
		return false, errors.New("invalid HTTPS download URL")
	}
	res, err := client.Do(req)
	if err != nil {
		return transient(err), fmt.Errorf("cannot download %s, check network access", d.url)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		code := res.StatusCode
		retry := code == 408 || code == 429 || code == 500 || code == 502 || code == 503 || code == 504
		return retry, fmt.Errorf("download %s returned HTTP %d", d.url, code)
	}
	f, err := os.CreateTemp(filepath.Dir(dest), "download-")
	if err != nil {
		return false, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	progress := &downloadProgress{total: res.ContentLength, log: log}
	if err := d.verify(io.MultiWriter(f, progress), res.Body); err != nil {
		return transient(err), err
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	log("Checksum verified. Extracting files.")
	return false, extract(ctx, f, dest, strings.HasSuffix(d.url, ".tar.gz"), layout)
}

// Report every 10% or 8 MiB for a server that omits Content-Length.
type downloadProgress struct {
	received, total, last int64
	log                   func(string)
}

func (p *downloadProgress) Write(b []byte) (int, error) {
	p.received += int64(len(b))
	if p.total > 0 {
		step := p.received * 10 / p.total
		if step > p.last {
			p.last = step
			p.log(fmt.Sprintf("Downloaded %d%% of %.1f MiB", step*10, float64(p.total)/(1<<20)))
		}
	} else if p.received-p.last >= 8<<20 {
		p.last = p.received
		p.log(fmt.Sprintf("Downloaded %d MiB", p.received>>20))
	}
	return len(b), nil
}

func (d download) verify(dst io.Writer, src io.Reader) error {
	hash := sha256.New()
	const maxSize = 384 << 20
	n, err := io.Copy(io.MultiWriter(dst, hash), io.LimitReader(src, maxSize+1))
	if err != nil {
		return err
	}
	if n > maxSize || fmt.Sprintf("%x", hash.Sum(nil)) != d.digest {
		return errors.New("archive size or checksum mismatch, download discarded")
	}
	return nil
}
