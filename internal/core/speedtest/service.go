package speedtest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

// Sentinel errors returned by Session methods. Use errors.Is to test.
var (
	// ErrBelowMinimum is wrapped when a measurement succeeds but falls
	// short of the configured minimum speed.
	ErrBelowMinimum = errors.New("speedtest: below minimum speed")

	// ErrAboveMaximum is wrapped when a measurement succeeds but exceeds
	// the configured maximum latency.
	ErrAboveMaximum = errors.New("speedtest: above maximum latency")
)

// Test endpoint URLs. The download URL has one %d verb for the
// requested byte count.
const (
	CloudflareTraceHTTP    = "http://speed.cloudflare.com/cdn-cgi/trace"
	CloudflareTraceHTTPS   = "https://speed.cloudflare.com/cdn-cgi/trace"
	GoogleGenerate204HTTP  = "http://www.google.com/generate_204"
	GoogleGenerate204HTTPS = "https://www.google.com/generate_204"
	CloudflareDownloadURL  = "https://speed.cloudflare.com/__down?bytes=%d"
	CloudflareUploadURL    = "https://speed.cloudflare.com/__up"
)

const defaultConcurrency = 2

// Options configures a Service.
type Options struct {
	// Concurrency caps how many speed phases (download/upload) run at the
	// same time across every session of the service. Latency probes are
	// not gated. Zero uses the default (2).
	Concurrency int
}

// SessionConfig describes how to reach the test endpoints. Either
// DialContext or ProxyPort must be set.
type SessionConfig struct {
	ProxyPort   uint16
	DialContext func(ctx context.Context, network, address string) (net.Conn, error)
}

// Service opens measurement sessions.
type Service interface {
	Open(SessionConfig) (Session, error)
}

// Session measures latency, download, and upload over kept-alive
// connections. Close releases them.
type Session interface {
	MeasureLatency(context.Context, LatencyConfig) (LatencyResult, error)
	MeasureDownload(context.Context, DownloadConfig) (SpeedResult, error)
	MeasureUpload(context.Context, UploadConfig) (SpeedResult, error)
	Close()
}

type service struct {
	sem chan struct{}

	now            func() time.Time
	clientFactory  func(httpClientConfig) (*http.Client, error)
	downloadURLFmt string
	uploadURL      string
}

// NewService returns a Service that measures against the Cloudflare speed
// test endpoints.
func NewService(opts Options) Service {
	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = defaultConcurrency
	}

	return &service{
		sem:            make(chan struct{}, concurrency),
		now:            time.Now,
		clientFactory:  newHTTPClient,
		downloadURLFmt: CloudflareDownloadURL,
		uploadURL:      CloudflareUploadURL,
	}
}

type session struct {
	svc    *service
	client *http.Client
	now    func() time.Time
}

func (s *service) Open(cfg SessionConfig) (Session, error) {
	client, err := s.clientFactory(httpClientConfig(cfg))
	if err != nil {
		return nil, fmt.Errorf("speedtest session setup failed: %w", err)
	}

	return &session{svc: s, client: client, now: s.now}, nil
}

// Close releases the session's idle connections. Call once when done.
func (s *session) Close() {
	s.client.CloseIdleConnections()
}

// acquire takes one speed-phase slot from the service-wide semaphore.
// Waiting here does not count against the transfer timeout.
func (s *session) acquire(ctx context.Context) (func(), error) {
	select {
	case s.svc.sem <- struct{}{}:
		return func() { <-s.svc.sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// transferOutcome is the raw result of one download or upload stream.
// Bytes is the measurement byte count, TotalBytes the data cost,
// Window the measurement window.
type transferOutcome struct {
	Bytes      int64
	TotalBytes int64
	Window     time.Duration
}

func (o transferOutcome) speed() BitsPerSec {
	return bitsPerSec(uint64(max(o.Bytes, 0)), o.Window.Seconds())
}

// finish builds the public result. On transfer error the speed is
// zero: partial bytes are diagnostic only, never a speed. This keeps
// a timeout from reporting a buffer-inflated upload speed.
func finish(
	op string,
	minSpeed BitsPerSec,
	outcome transferOutcome,
	transferErr error,
) (SpeedResult, error) {
	out := SpeedResult{
		Bytes:    uint64(max(outcome.TotalBytes, 0)),
		MinSpeed: minSpeed,
		Window:   outcome.Window,
	}
	if transferErr != nil {
		return out, transferErr
	}
	out.Speed = outcome.speed()
	if out.BelowMinimum() {
		return out, fmt.Errorf("%s speed %s is below minimum %s: %w",
			op, out.Speed, out.MinSpeed, ErrBelowMinimum)
	}
	return out, nil
}

// transferError wraps a transfer error, preserving the context error when
// one is present so errors.Is(err, context.DeadlineExceeded) keeps working.
func transferError(ctx context.Context, op string, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("%s probe: %w: %w", op, ctxErr, err)
	}
	return fmt.Errorf("%s probe: %w", op, err)
}

// MeasureLatency implements Session with one timed request. The
// connection stays in the pool for later measurements.
func (s *session) MeasureLatency(ctx context.Context, cfg LatencyConfig) (LatencyResult, error) {
	reqCtx := ctx

	if cfg.Timeout > 0 {
		var cancel context.CancelFunc
		reqCtx, cancel = context.WithTimeout(ctx, cfg.Timeout)
		defer cancel()
	}

	url := cfg.URL
	if url == "" {
		url = GoogleGenerate204HTTP
	}

	elapsed, err := s.pingOnce(reqCtx, url)
	if err != nil {
		return LatencyResult{}, err
	}

	result := LatencyResult{RTT: elapsed, MaxLatency: cfg.MaxLatency}
	if result.AboveMaximum() {
		return result, fmt.Errorf("latency %s exceeds maximum %s: %w", result.RTT, cfg.MaxLatency, ErrAboveMaximum)
	}
	return result, nil
}

func (s *session) pingOnce(ctx context.Context, url string) (time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, fmt.Errorf("latency probe request build failed: %w", err)
	}

	start := s.now()
	resp, err := s.client.Do(req)
	elapsed := s.now().Sub(start)

	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return elapsed, fmt.Errorf("latency probe timed out: %w", ctx.Err())
		}
		return elapsed, fmt.Errorf("latency probe failed: %w", err)
	}

	// Drain and close so the keep-alive connection stays reusable.
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	// Cloudflare trace returns 200; Google generate_204 returns 204.
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return elapsed, fmt.Errorf("latency probe unexpected status: %s", resp.Status)
	}
	return elapsed, nil
}
