package speedtest

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func testSession(t *testing.T, handler http.Handler) (*session, func()) {
	t.Helper()
	srv := httptest.NewServer(handler)
	svc := &service{
		sem:            make(chan struct{}, 2),
		now:            time.Now,
		clientFactory:  newHTTPClient,
		downloadURLFmt: srv.URL + "/down?bytes=%d",
		uploadURL:      srv.URL + "/up",
	}
	sess := &session{svc: svc, client: srv.Client(), now: time.Now}
	return sess, srv.Close
}

func TestDownloadSlopeStopsAtDuration(t *testing.T) {
	// Server drips 512 KB over about 1 second.
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("bytes"))
		chunk := make([]byte, 16<<10)
		for sent := 0; sent < n; sent += len(chunk) {
			_, _ = w.Write(chunk)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			time.Sleep(30 * time.Millisecond)
		}
	})
	sess, closeFn := testSession(t, handler)
	defer closeFn()

	cfg := DefaultDownloadConfig()
	cfg.MinSpeed = 0
	res, err := sess.MeasureDownload(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if res.Window < cfg.MinSlopeDuration {
		t.Fatalf("window %s below target", res.Window)
	}
	if res.Bytes >= uint64(cfg.Size) {
		t.Fatalf("expected early stop before ceiling, read %d", res.Bytes)
	}
	if res.Speed == 0 {
		t.Fatal("speed is zero")
	}
}

func TestUploadFixedSize(t *testing.T) {
	var uploaded int64
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, _ := io.Copy(io.Discard, r.Body)
		uploaded += n
		w.WriteHeader(http.StatusOK)
	})
	sess, closeFn := testSession(t, handler)
	defer closeFn()

	cfg := DefaultUploadConfig()
	cfg.MinSpeed = 0
	res, err := sess.MeasureUpload(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := int64(uploadProbeSize) + cfg.Size
	if res.Bytes != uint64(want) || uploaded != want {
		t.Fatalf("bytes %d, server got %d, want %d", res.Bytes, uploaded, want)
	}
	if res.Speed == 0 {
		t.Fatal("speed is zero")
	}
}

func TestUploadSlowKeepsProbe(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		time.Sleep(uploadQuickProbe)
	})
	sess, closeFn := testSession(t, handler)
	defer closeFn()

	cfg := DefaultUploadConfig()
	cfg.MinSpeed = 0
	res, err := sess.MeasureUpload(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if res.Bytes != uploadProbeSize || res.Speed == 0 {
		t.Fatalf("expected probe-only result, got %+v", res)
	}
}

func TestConfigValidate(t *testing.T) {
	if err := DefaultDownloadConfig().Validate(); err != nil {
		t.Fatal(err)
	}
	if err := DefaultUploadConfig().Validate(); err != nil {
		t.Fatal(err)
	}
	bad := DefaultDownloadConfig()
	bad.WarmUpSkip = bad.Size
	if err := bad.Validate(); err == nil {
		t.Fatal("expected error when skip equals size")
	}

	badUpload := DefaultUploadConfig()
	badUpload.Timeout = MinUploadTimeout - time.Second
	if err := badUpload.Validate(); err == nil {
		t.Fatal("expected error when upload timeout is below minimum")
	}
	badUpload.Timeout = MinUploadTimeout
	if err := badUpload.Validate(); err != nil {
		t.Fatalf("upload timeout at minimum should be valid: %v", err)
	}
}
