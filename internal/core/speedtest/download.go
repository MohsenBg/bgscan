package speedtest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// MeasureDownload implements Session: one stream, slope rate after
// WarmUpSkip, stopping at MinSlopeDuration or the Size ceiling.
func (s *session) MeasureDownload(ctx context.Context, cfg DownloadConfig) (SpeedResult, error) {
	if err := cfg.Validate(); err != nil {
		return SpeedResult{MinSpeed: cfg.MinSpeed}, err
	}

	release, err := s.acquire(ctx)
	if err != nil {
		return SpeedResult{MinSpeed: cfg.MinSpeed}, err
	}
	defer release()

	runCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()

	outcome, err := s.downloadStream(runCtx, cfg)
	return finish("download", cfg.MinSpeed, outcome, err)
}

func (s *session) downloadStream(
	ctx context.Context,
	cfg DownloadConfig,
) (transferOutcome, error) {
	url := fmt.Sprintf(s.svc.downloadURLFmt, cfg.Size)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return transferOutcome{},
			fmt.Errorf("build download request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return transferOutcome{}, transferError(ctx, "download", err)
	}

	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return transferOutcome{},
			fmt.Errorf("download probe unexpected status: %s", resp.Status)
	}

	reader := newSlopeReader(
		resp.Body,
		cfg.WarmUpSkip,
		cfg.MinSlopeDuration,
		s.now,
	)

	_, readErr := io.Copy(io.Discard, reader)
	_ = resp.Body.Close()

	outcome := transferOutcome{
		Bytes:      reader.slopeBytes(),
		TotalBytes: reader.totalBytes(),
		Window:     reader.windowDuration(),
	}

	if readErr != nil {
		return outcome, transferError(ctx, "download", readErr)
	}
	if outcome.Bytes <= 0 {
		return outcome, fmt.Errorf(
			"download: not enough data for slope, read %d bytes, skip %d",
			outcome.TotalBytes, cfg.WarmUpSkip)
	}

	return outcome, nil
}

// slopeReader counts bytes, starts the slope clock after warmUpSkip,
// and stops the stream with io.EOF when the slope window reaches
// minWindow. It owns all its state; the caller reads the result from
// its methods after io.Copy returns.
type slopeReader struct {
	r          io.Reader
	warmUpSkip int64
	minWindow  time.Duration
	now        func() time.Time
	countByte  int64
	startBytes int64
	start      time.Time
	started    bool
	window     time.Duration
}

func newSlopeReader(
	r io.Reader,
	warmUpSkip int64,
	minWindow time.Duration,
	now func() time.Time,
) *slopeReader {
	return &slopeReader{
		r:          r,
		warmUpSkip: warmUpSkip,
		minWindow:  minWindow,
		now:        now,
	}
}

func (l *slopeReader) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	l.countByte += int64(n)

	if l.countByte >= l.warmUpSkip {
		if !l.started {
			l.start = l.now()
			l.startBytes = l.countByte
			l.started = true
		}

		l.window = l.now().Sub(l.start)

		if l.window >= l.minWindow &&
			(err == nil || errors.Is(err, io.EOF)) {
			return n, io.EOF
		}
	}

	return n, err
}

// slopeBytes is bytes counted inside the slope window.
// Zero when the slope clock never started.
func (l *slopeReader) slopeBytes() int64 {
	if !l.started {
		return 0
	}
	return l.countByte - l.startBytes
}

func (l *slopeReader) windowDuration() time.Duration {
	return l.window
}

func (l *slopeReader) totalBytes() int64 {
	return l.countByte
}
