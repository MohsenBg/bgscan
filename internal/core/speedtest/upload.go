package speedtest

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"sync"
	"sync/atomic"
	"time"
)

const (
	uploadProbeSize  = 64 << 10        // small first POST: slow proxies still get a result
	uploadQuickProbe = 2 * time.Second // send the big POST only if the probe was faster
)

// MeasureUpload implements Session. It times a small POST, then, on a quick
// proxy, a POST of cfg.Size. cfg.Timeout bounds both together. The time
// includes the round trip, so it is the effective upload speed.
func (s *session) MeasureUpload(ctx context.Context, cfg UploadConfig) (SpeedResult, error) {
	if err := cfg.Validate(); err != nil {
		return SpeedResult{MinSpeed: cfg.MinSpeed}, err
	}

	release, err := s.acquire(ctx)
	if err != nil {
		return SpeedResult{MinSpeed: cfg.MinSpeed}, err
	}
	defer release()

	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()

	outcome, err := s.uploadStream(ctx, cfg.Size)
	res, finishErr := finish("upload", cfg.MinSpeed, outcome, err)
	return res, finishErr
}

func (s *session) uploadStream(ctx context.Context, size int64) (transferOutcome, error) {
	probe := min(size, uploadProbeSize)
	elapsed, err := s.timedPost(ctx, probe)
	if err != nil {
		return transferOutcome{}, err
	}
	out := transferOutcome{Bytes: probe, TotalBytes: probe, Window: elapsed}

	if size <= probe || elapsed >= uploadQuickProbe {
		return out, nil
	}

	elapsed, err = s.timedPost(ctx, size)
	if errors.Is(ctx.Err(), context.Canceled) {
		return transferOutcome{}, ctx.Err()
	}
	if err != nil {
		return out, nil
	}
	return transferOutcome{Bytes: size, TotalBytes: probe + size, Window: elapsed}, nil
}

// timedPost uploads n bytes and returns the time from request headers
// written (connection ready) to the server's response.
func (s *session) timedPost(ctx context.Context, n int64) (time.Duration, error) {
	var started atomic.Int64
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		WroteHeaders: func() { started.Store(s.now().UnixNano()) },
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.svc.uploadURL,
		io.LimitReader(&repeatReader{block: uploadBlock()}, n))
	if err != nil {
		return 0, fmt.Errorf("build upload request: %w", err)
	}
	req.ContentLength = n
	req.Header.Set("Content-Type", "application/octet-stream")

	resp, err := s.client.Do(req)
	end := s.now()
	if err != nil {
		return 0, transferError(ctx, "upload", err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("upload unexpected status: %s", resp.Status)
	}
	return time.Duration(end.UnixNano() - started.Load()), nil
}

const uploadBlockSize = 64 << 10

var (
	uploadBlockOnce sync.Once
	uploadBlockData []byte
)

// uploadBlock returns one process-wide block of random (incompressible) bytes.
func uploadBlock() []byte {
	uploadBlockOnce.Do(func() {
		uploadBlockData = make([]byte, uploadBlockSize)
		_, _ = rand.Read(uploadBlockData)
	})
	return uploadBlockData
}

// repeatReader repeats a fixed block forever; callers limit it.
type repeatReader struct {
	block []byte
	off   int
}

func (r *repeatReader) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		k := copy(p[n:], r.block[r.off:])
		n += k
		r.off = (r.off + k) % len(r.block)
	}
	return n, nil
}
