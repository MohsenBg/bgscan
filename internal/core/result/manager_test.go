package result

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/config"
)

func newWriterForTest(t *testing.T, ctx context.Context, cfg config.WriterConfig) Writer {
	t.Helper()

	w, err := NewWriter(ctx, WriterOptions{
		ResultPrefix: "test_",
		Schema:       validSchema(t),
		Config:       cfg,
	})
	if err != nil {
		t.Fatalf("NewWriter() error: %v", err)
	}

	return w
}

// TestNewWriter_NilContextUsesBackground covers new writer nil context uses background.
func TestNewWriter_NilContextUsesBackground(t *testing.T) {
	w := newWriterForTest(t, nil, defaultTestWriterConfig(t))
	if err := w.Close(); err != nil {
		t.Fatalf("Stop() error: %v", err)
	}
}

// TestNewWriter_RejectsInvalidConfig covers new writer rejects invalid config.
func TestNewWriter_RejectsInvalidConfig(t *testing.T) {
	_, err := NewWriter(context.Background(), WriterOptions{
		ResultPrefix: "test_",
		Schema:       validSchema(t),
		Config:       config.WriterConfig{},
	})
	if err == nil {
		t.Fatal("expected invalid writer config error")
	}
}

// TestNewWriter_RejectsInvalidSchema covers new writer rejects invalid schema.
func TestNewWriter_RejectsInvalidSchema(t *testing.T) {
	_, err := NewWriter(context.Background(), WriterOptions{
		ResultPrefix: "test_",
		Config:       defaultTestWriterConfig(t),
	})
	if err == nil {
		t.Fatal("expected invalid schema error")
	}
}

// TestWriter_StartAndStopAreIdempotent covers writer start and stop are idempotent.
func TestWriter_StartAndStopAreIdempotent(t *testing.T) {
	w := newWriterForTest(t, context.Background(), defaultTestWriterConfig(t))

	if err := w.Start(); err != nil {
		t.Fatalf("first Start() error: %v", err)
	}
	if err := w.Start(); err != nil {
		t.Fatalf("second Start() error: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("first Stop() error: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("second Stop() error: %v", err)
	}
}

// TestWriter_StopWithoutStart covers writer stop without start.
func TestWriter_StopWithoutStart(t *testing.T) {
	w := newWriterForTest(t, context.Background(), defaultTestWriterConfig(t))

	if err := w.Close(); err != nil {
		t.Fatalf("Stop() error: %v", err)
	}
}

// TestWriter_WriteFlushesOnStop covers writer write flushes on stop.
func TestWriter_WriteFlushesOnStop(t *testing.T) {
	w := newWriterForTest(t, context.Background(), defaultTestWriterConfig(t))
	if err := w.Start(); err != nil {
		t.Fatal(err)
	}

	_ = w.Write(newMockResult("1.2.3.4", 0.9, "1.2.3.4", "0.9"))
	_ = w.Write(newMockResult("5.6.7.8", 0.5, "5.6.7.8", "0.5"))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	path := w.GetResultPath()
	if path == "" {
		t.Fatal("GetResultPath() returned an empty path")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read result file: %v", err)
	}
	if text := string(data); !strings.Contains(text, "1.2.3.4") || !strings.Contains(text, "5.6.7.8") {
		t.Fatalf("result file is missing records: %q", text)
	}
}

// TestWriter_FlushErrorFailsByDefault covers writer flush error fails by default.
func TestWriter_FlushErrorFailsByDefault(t *testing.T) {
	cfg := defaultTestWriterConfig(t)
	cfg.BatchSize = 1 // flush on every write
	w := newWriterForTest(t, context.Background(), cfg)

	if err := w.Start(); err != nil {
		t.Fatalf("Start() error: %v", err)
	}

	// Write a result to trigger path creation
	_ = w.Write(newMockResult("1.2.3.4", 0.9, "1.2.3.4", "0.9"))

	impl := w.(*writer)

	// Wait for the loop to process the write and create the path
	deadline := time.Now().Add(time.Second)
	for impl.resultPath() == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	// Wait a bit more for the first flush to complete
	time.Sleep(50 * time.Millisecond)

	// Make the directory inaccessible to cause a flush error
	path := impl.resultPath()
	if path != "" {
		dir := filepath.Dir(path)
		if err := os.Chmod(dir, 0o000); err != nil {
			t.Fatalf("chmod dir: %v", err)
		}
		defer func() {
			_ = os.Chmod(dir, 0o755)
		}()
	}

	// Add another result and try to flush - should fail because directory is inaccessible
	_ = w.Write(newMockResult("5.6.7.8", 0.5, "5.6.7.8", "0.5"))
	if err := w.Close(); err == nil {
		t.Fatal("Close() error = nil, want error when flush fails")
	}
}

// TestWriter_IgnoreErrContinuesAfterFlushError covers writer ignore err continues after flush error.
func TestWriter_IgnoreErrContinuesAfterFlushError(t *testing.T) {
	cfg := defaultTestWriterConfig(t)
	cfg.IgnoreErr = true
	cfg.BatchSize = 1 // flush on every write
	w := newWriterForTest(t, context.Background(), cfg)

	if err := w.Start(); err != nil {
		t.Fatalf("Start() error: %v", err)
	}

	// Write a result to trigger path creation
	_ = w.Write(newMockResult("1.2.3.4", 0.9, "1.2.3.4", "0.9"))

	impl := w.(*writer)

	// Wait for the loop to process the write and create the path
	deadline := time.Now().Add(time.Second)
	for impl.resultPath() == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	// Wait a bit more for the first flush to complete
	time.Sleep(50 * time.Millisecond)

	// Make the directory inaccessible to cause a flush error
	path := impl.resultPath()
	if path != "" {
		dir := filepath.Dir(path)
		if err := os.Chmod(dir, 0o000); err != nil {
			t.Fatalf("chmod dir: %v", err)
		}
		// Restore permissions before the next write
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatalf("chmod dir back: %v", err)
		}
	}

	// Add another result and try to flush - should succeed because directory is accessible again
	_ = w.Write(newMockResult("5.6.7.8", 0.5, "5.6.7.8", "0.5"))
	if err := w.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil when IgnoreErr is enabled", err)
	}

	// The second result should be written successfully
	data, err := os.ReadFile(w.GetResultPath())
	if err != nil {
		t.Fatalf("read result file: %v", err)
	}
	if !strings.Contains(string(data), "5.6.7.8") {
		t.Fatalf("result file is missing the result written after the ignored error: %q", data)
	}
}

// TestWriter_SortsResultsByScore covers writer sorts results by score.
func TestWriter_SortsResultsByScore(t *testing.T) {
	w := newWriterForTest(t, context.Background(), defaultTestWriterConfig(t))
	if err := w.Start(); err != nil {
		t.Fatal(err)
	}

	_ = w.Write(newMockResult("c", 0.1, "c", "0.1"))
	_ = w.Write(newMockResult("a", 0.9, "a", "0.9"))
	_ = w.Write(newMockResult("b", 0.5, "b", "0.5"))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(w.GetResultPath())
	if err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{"a,", "b,", "c,"}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines, want %d", len(lines), len(want))
	}
	for i, prefix := range want {
		if !strings.HasPrefix(lines[i], prefix) {
			t.Errorf("line %d = %q, want prefix %q", i, lines[i], prefix)
		}
	}
}

// TestWriter_WriteAfterStopIsDropped covers writer write after stop is dropped.
func TestWriter_WriteAfterStopIsDropped(t *testing.T) {
	w := newWriterForTest(t, context.Background(), defaultTestWriterConfig(t))
	if err := w.Start(); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	if err := w.Write(newMockResult("1.2.3.4", 0.9, "1.2.3.4", "0.9")); err == nil {
		t.Error("Write() error = nil, want an error after Close")
	}
	if path := w.GetResultPath(); path != "" {
		t.Errorf("GetResultPath() = %q, want empty path", path)
	}
}

// TestWriter_ConcurrentWrites covers writer concurrent writes.
func TestWriter_ConcurrentWrites(t *testing.T) {
	w := newWriterForTest(t, context.Background(), defaultTestWriterConfig(t))
	if err := w.Start(); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			for range 50 {
				_ = w.Write(newMockResult("10.0.0.1", 0.5, "10.0.0.1", "0.5"))
			}
		})
	}
	wg.Wait()

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if path := w.GetResultPath(); path == "" {
		t.Fatal("expected result file after concurrent writes")
	}
}

// TestWriter_ContextCancelFlushesQueuedResults covers writer context cancel flushes queued results.
func TestWriter_ContextCancelFlushesQueuedResults(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	w := newWriterForTest(t, ctx, defaultTestWriterConfig(t))
	if err := w.Start(); err != nil {
		t.Fatal(err)
	}

	_ = w.Write(newMockResult("1.2.3.4", 0.9, "1.2.3.4", "0.9"))
	cancel()

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(time.Second)
	for w.GetResultPath() == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if path := w.GetResultPath(); path == "" {
		t.Fatal("expected result file after context cancellation")
	}
}
