package target

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"math/bits"
	"math/rand"
	"net/netip"
	"os"
	"time"

	"github.com/MohsenBg/bgscan/internal/logger"
)

// lineBufSize is the read buffer for the shuffled walk. It reads one line
// after each seek, so a small buffer is enough.
const lineBufSize = 512

// errStopStreaming is returned by the ReadCSV callback when the target limit
// has been reached, so the read loop ends without treating it as a failure.
var errStopStreaming = errors.New("stop streaming")

// sink sends targets to out and enforces one limit across every row, so a
// CIDR range and the rows after it share the same count.
type sink struct {
	ctx   context.Context
	out   chan<- Target
	limit uint64 // 0 means unlimited
	count uint64
}

// full reports whether the limit has been reached.
func (s *sink) full() bool { return s.limit > 0 && s.count >= s.limit }

// send delivers one target, or returns the context error if it is cancelled
// first.
func (s *sink) send(t Target) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}

	select {
	case s.out <- t:
		s.count++
		return nil
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}

// sendRow converts a single-address or domain row and sends it.
func (s *sink) sendRow(row Row) error {
	t, err := row.ToTarget()
	if err != nil {
		return err
	}
	return s.send(t)
}

// sendCIDR expands row's prefix into one target per address, stopping at the
// limit. Port and URI are copied onto every address.
func (s *sink) sendCIDR(row Row) error {
	prefix := row.IP.Masked()

	for addr := prefix.Addr(); prefix.Contains(addr); addr = addr.Next() {
		if s.full() {
			return errStopStreaming
		}
		row.IP = netip.PrefixFrom(addr, addr.BitLen())
		if err := s.sendRow(row); err != nil {
			return err
		}
	}
	return nil
}

// StreamActive sends one Target per enabled row to out, keeping each row's
// port and URI. A domain and a single address are one target; a CIDR is
// expanded into one target per address. Resolving a domain is the caller's
// job: the stream only says what the user asked for. limit 0 means unlimited.
func StreamActive(log *logger.Logger, ctx context.Context, path string, limit uint64, shuffled bool, out chan<- Target) error {
	s := &sink{ctx: ctx, out: out, limit: limit}
	if shuffled {
		return streamActiveShuffled(log, s, path)
	}
	return streamActiveSequential(s, path)
}

func streamActiveSequential(s *sink, path string) error {
	err := ReadCSV(path, func(row Row, _ int64) error {
		if !row.Enable {
			return nil
		}
		if s.full() {
			return errStopStreaming
		}
		if row.Kind == KindIP && !row.IsSingle() {
			return s.sendCIDR(row)
		}
		return s.sendRow(row)
	})
	if errors.Is(err, errStopStreaming) {
		return nil
	}
	return err
}

// streamActiveShuffled walks the index in pseudo-random order, so memory
// stays flat no matter how many addresses the list holds.
func streamActiveShuffled(log *logger.Logger, s *sink, path string) error {
	indexer, err := NewMasterIndexer(log, path)
	if err != nil {
		return fmt.Errorf("shuffled pre-scan initialization failed: %w", err)
	}
	if indexer.GrandTotal == 0 {
		return nil
	}

	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() {
		if err := file.Close(); err != nil {
			log.Error("failed to close file: %v", err)
		}
	}()

	reader := bufio.NewReaderSize(file, lineBufSize)
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	perm := newPermuter(permBits(indexer.GrandTotal), rng)

	// rowAt returns the row behind one index position: an address inside a
	// range, or a single IP or domain read back by file offset.
	rowAt := func(state uint64) (Row, error) {
		if state < indexer.TotalCIDRIPs {
			block, addr := indexer.cidrBlockAt(state)
			row := block.Row
			row.IP = netip.PrefixFrom(addr, addr.BitLen())
			return row, nil
		}
		return readRowAtCSVOffset(file, reader, indexer.SingleOffsets[state-indexer.TotalCIDRIPs])
	}

	var visited, ctr uint64
	for visited < indexer.GrandTotal && !s.full() {
		if err := s.ctx.Err(); err != nil {
			return err
		}

		state := perm.at(ctr)
		ctr++
		if state >= indexer.GrandTotal {
			continue // landed in the padding above GrandTotal
		}
		visited++

		row, err := rowAt(state)
		if err != nil {
			continue // skip an unreadable line rather than abort the scan
		}
		if err := s.sendRow(row); err != nil {
			return err
		}
	}
	return nil
}

// permBits returns the bit width of the smallest power of two that is at
// least total, so the permuter rejects less than half of its outputs. Past
// 2^63 there is no bigger power of two, so it uses all 64 bits.
func permBits(total uint64) uint {
	if total > 1<<63 {
		return 64
	}
	n := uint(bits.Len64(total))
	if total&(total-1) == 0 {
		n-- // already a power of two
	}
	return n
}
