package fileutil

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStreamTXTWithOffset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lines.txt")
	if err := os.WriteFile(path, []byte("first\n\nthird\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var lines []string
	var offsets []int64
	err := StreamTXTWithOffset(path, func(line string, offset int64) error {
		lines = append(lines, line)
		offsets = append(offsets, offset)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamTXTWithOffset() error = %v", err)
	}

	wantLines := []string{"first", "", "third"}
	if !reflect.DeepEqual(lines, wantLines) {
		t.Fatalf("lines = %q, want %q", lines, wantLines)
	}
	wantOffsets := []int64{0, int64(len("first\n")), int64(len("first\n\n"))}
	if !reflect.DeepEqual(offsets, wantOffsets) {
		t.Fatalf("offsets = %v, want %v", offsets, wantOffsets)
	}
}

func TestStreamTXTWithOffset_HandlerError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lines.txt")
	if err := os.WriteFile(path, []byte("first\nsecond\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	wantErr := errors.New("stop")
	err := StreamTXTWithOffset(path, func(line string, _ int64) error {
		if line == "second" {
			return wantErr
		}
		return nil
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
}
