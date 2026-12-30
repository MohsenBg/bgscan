package fileutil

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

func StreamTXTWithOffset(path string, handler func(line string, offset int64) error) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open file: %w", err)
	}

	defer func() {
		_ = f.Close()
	}()

	br := bufio.NewReader(f)
	var currentByteOffset int64 = 0

	for {
		lineOffset := currentByteOffset

		lineBytes, err := br.ReadBytes('\n')
		if err != nil && err != io.EOF {
			return fmt.Errorf("read line bytes error: %w", err)
		}
		if len(lineBytes) == 0 && err == io.EOF {
			break
		}
		currentByteOffset += int64(len(lineBytes))

		line := strings.TrimSpace(string(lineBytes))

		if err := handler(line, lineOffset); err != nil {
			if err == io.EOF {
				break
			}
			return err
		}

		if err == io.EOF {
			break
		}
	}
	return nil
}
