package target

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"math/big"
	"math/rand"
	"net/netip"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/MohsenBg/bgscan/internal/logger"
)

// Each single IP or domain costs 8 bytes in memory (one file offset),
// so even 10M lines stay near 100MB.
const shuffleMemWarnThreshold = 10_000_000

// avgLineBytes is a rough guess, used only for the warning and preallocation.
const avgLineBytes = 20

// maxIndexPrealloc caps the up-front allocation so a huge file doesn't blow
// up memory before we've read a single line.
const maxIndexPrealloc = 1 << 20

// cidrRow is one CIDR range found while reading the file.
// There is usually only a handful of these, so keeping a Row is cheap.
type cidrRow struct {
	start netip.Addr
	size  *big.Int
	row   Row
}

// CIDRBlock is one contiguous run of addresses in the shuffle index.
//
// Row is the row the block came from. Port, URI, and enable are the same for
// every address the block expands into, so the block keeps one copy instead
// of the index storing a full Row per address.
type CIDRBlock struct {
	StartIP   netip.Addr
	TotalIPs  uint64
	GlobalIdx uint64 // index of StartIP in the global address space
	Row       Row
}

// MasterIndexer is the shuffle index for a list. CIDR ranges stay ranges;
// single IPs and domains are kept as byte offsets into the file and read on
// demand.
type MasterIndexer struct {
	FilePath      string
	CIDRBlocks    []CIDRBlock
	SingleOffsets []int64
	TotalCIDRIPs  uint64
	TotalSingles  uint64
	GrandTotal    uint64
}

// NewMasterIndexer builds the index streamActiveShuffled walks.
//
// Single IPs and domains are "points": one target each. We store only their
// byte offset in the file (8 bytes each) and read the row back later.
// CIDR ranges stay as ranges.
//
// If the total count fits in uint64, every address gets its own index.
// Otherwise each range gets a proportional slice of the 2^64 space, starting
// at a random offset, so huge IPv6 ranges still get spread out.
func NewMasterIndexer(log *logger.Logger, filePath string) (*MasterIndexer, error) {
	indexer := &MasterIndexer{FilePath: filePath}

	fi, err := os.Stat(filePath)
	if err != nil {
		return nil, err
	}
	if fi.Size() == 0 {
		return indexer, nil
	}

	estimatedLines := fi.Size() / avgLineBytes
	if estimatedLines > shuffleMemWarnThreshold && log != nil {
		log.Warn(
			"shuffled mode: file %q has ~%dM estimated lines; indexing needs ~8 bytes per line — consider sequential mode for very large lists",
			filePath, estimatedLines/1_000_000,
		)
	}

	prealloc := min(estimatedLines, maxIndexPrealloc)

	// points is the FINAL slice (no copy later): offsets of single IPs and
	// domains. cidrs holds the ranges.
	points := make([]int64, 0, int(prealloc))
	var cidrs []cidrRow

	err = ReadCSV(filePath, func(row Row, offset int64) error {
		if !row.Enable {
			return nil
		}

		// A domain or a single IP is exactly one target:
		// remember where its line is, read it when its turn comes.
		if row.Kind == KindDomain || row.IsSingle() {
			points = append(points, offset)
			return nil
		}

		prefix := row.IP.Masked()
		addr := prefix.Addr()
		cidrs = append(cidrs, cidrRow{
			start: addr,
			size:  new(big.Int).Lsh(big.NewInt(1), uint(addr.BitLen()-prefix.Bits())),
			row:   row,
		})
		return nil
	})

	if err != nil {
		return nil, err
	}

	// Total number of targets = points + every address in every range.
	totalCount := new(big.Int).SetUint64(uint64(len(points)))
	for _, c := range cidrs {
		totalCount.Add(totalCount, c.size)
	}
	if totalCount.Sign() == 0 {
		return indexer, nil
	}

	// SingleOffsets / TotalSingles now mean "single IPs and domains".
	indexer.SingleOffsets = points
	indexer.TotalSingles = uint64(len(points))

	maxUint64 := new(big.Int).SetUint64(^uint64(0))
	if totalCount.Cmp(maxUint64) <= 0 {
		indexer.buildDirect(cidrs)
	} else {
		rng := rand.New(rand.NewSource(time.Now().UnixNano()))
		indexer.buildSampled(cidrs, totalCount, maxUint64, rng)
	}
	return indexer, nil
}

// buildDirect gives every address its own index. Only used when the total
// fits in uint64.
//
// Global index layout:  [ range addresses ... | points ... ]
func (mi *MasterIndexer) buildDirect(cidrs []cidrRow) {
	mi.CIDRBlocks = make([]CIDRBlock, 0, len(cidrs))
	for _, c := range cidrs {
		count := c.size.Uint64()
		mi.CIDRBlocks = append(mi.CIDRBlocks, CIDRBlock{
			StartIP:   c.start,
			TotalIPs:  count,
			GlobalIdx: mi.TotalCIDRIPs,
			Row:       c.row,
		})
		mi.TotalCIDRIPs = saturatingAdd(mi.TotalCIDRIPs, count)
	}
	mi.GrandTotal = saturatingAdd(mi.TotalCIDRIPs, mi.TotalSingles)
}

// buildSampled hands each range a quota of the 2^64 space proportional to its
// size, then starts it at a random offset inside the range. Ranges too small
// to earn a quota are dropped; single IPs and domains are always kept.
func (mi *MasterIndexer) buildSampled(cidrs []cidrRow, totalCount, maxUint64 *big.Int, rng *rand.Rand) {
	for _, c := range cidrs {
		quotaBig := new(big.Int).Mul(c.size, maxUint64)
		quotaBig.Div(quotaBig, totalCount)
		if quotaBig.Sign() == 0 {
			continue // range too small to matter at this scale
		}
		quota := quotaBig.Uint64() // always fits: quota <= maxUint64

		offset := new(big.Int)
		if maxOffset := new(big.Int).Sub(c.size, quotaBig); maxOffset.Sign() > 0 {
			offset.Rand(rng, maxOffset)
		}
		mi.CIDRBlocks = append(mi.CIDRBlocks, CIDRBlock{
			StartIP:   addBigOffset(c.start, offset),
			TotalIPs:  quota,
			GlobalIdx: mi.TotalCIDRIPs,
			Row:       c.row,
		})
		mi.TotalCIDRIPs = saturatingAdd(mi.TotalCIDRIPs, quota)
	}
	mi.GrandTotal = saturatingAdd(mi.TotalCIDRIPs, mi.TotalSingles)
}

// permuter is a keyed bijection on [0, 2^bits): every input maps to exactly
// one output, and no two inputs share an output. Each round is invertible:
//
//	x ^= key        (xor again to undo)
//	x ^= x >> s     (high bits stay the same, so it can be undone)
//	x *= odd        (an odd number has an inverse mod 2^bits)
//
// Not cryptographic, just well mixed. Memory is O(1).
type permuter struct {
	mask uint64
	s    uint
	mul  [3]uint64 // odd multipliers
	xor  [3]uint64 // xor keys
}

func newPermuter(nbits uint, rng *rand.Rand) permuter {
	p := permuter{mask: ^uint64(0), s: (nbits + 1) / 2}
	if nbits < 64 {
		p.mask = uint64(1)<<nbits - 1
	}
	if p.s == 0 {
		p.s = 1
	}
	for i := range p.mul {
		p.mul[i] = rng.Uint64() | 1 // odd => invertible
		p.xor[i] = rng.Uint64() & p.mask
	}
	return p
}

// at returns the shuffled value for counter i (i must be < 2^nbits).
func (p *permuter) at(i uint64) uint64 {
	x := i
	for r := range p.mul {
		x ^= p.xor[r]
		x ^= x >> p.s
		x = (x * p.mul[r]) & p.mask
	}
	return x
}

// cidrBlockAt finds the block owning globalIdx and returns it together with
// the address at that offset inside it. The block carries the source row, so
// the caller can copy its port and URI onto the address.
func (mi *MasterIndexer) cidrBlockAt(globalIdx uint64) (CIDRBlock, netip.Addr) {
	// Last block whose GlobalIdx <= globalIdx.
	i := sort.Search(len(mi.CIDRBlocks), func(i int) bool {
		return mi.CIDRBlocks[i].GlobalIdx > globalIdx
	}) - 1
	block := mi.CIDRBlocks[i]
	return block, addOffsetToAddr(block.StartIP, globalIdx-block.GlobalIdx)
}

// addOffsetToAddr adds offset to addr byte by byte, carrying across bytes.
// Works for IPv4 and IPv6 alike.
func addOffsetToAddr(addr netip.Addr, offset uint64) netip.Addr {
	b := addr.As16()
	carry := offset
	for i := 15; i >= 0 && carry > 0; i-- {
		sum := uint64(b[i]) + (carry & 0xff)
		b[i] = byte(sum)
		carry = (carry >> 8) + (sum >> 8)
	}
	return netip.AddrFrom16(b).Unmap()
}

// addBigOffset is addOffsetToAddr for offsets that don't fit in uint64
// (IPv6 /63 and wider). The sum always fits in 128 bits: the offset is
// smaller than the range it points into.
func addBigOffset(addr netip.Addr, offset *big.Int) netip.Addr {
	b := addr.As16()
	sum := new(big.Int).SetBytes(b[:])
	sum.Add(sum, offset)
	var out [16]byte
	sum.FillBytes(out[:])
	return netip.AddrFrom16(out).Unmap()
}

// readRowAtCSVOffset seeks to a byte offset and parses the row there.
// The row can be a single IP or a domain.
//
// The index was built from this same file, so the row is expected to still
// be a canonical record.
func readRowAtCSVOffset(file *os.File, reader *bufio.Reader, offset int64) (Row, error) {
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return Row{}, err
	}
	reader.Reset(file)
	lineBytes, err := reader.ReadBytes('\n')
	if err != nil && err != io.EOF {
		return Row{}, err
	}
	line := strings.TrimSpace(string(lineBytes))
	if line == "" {
		return Row{}, fmt.Errorf("empty target row at offset %d", offset)
	}

	// Fast path: no quotes means plain fields. Splitting is much cheaper than
	// creating a csv.Reader for every row. If the field count is not what
	// we expect, fall through to the full CSV parser.
	if !strings.ContainsRune(line, '"') {
		rec := strings.Split(line, string(csvConfig.Comma))
		if len(rec) == 4 {
			if csvConfig.TrimLeadingSpace {
				for i := range rec {
					rec[i] = strings.TrimLeft(rec[i], " \t")
				}
			}
			row, err := ParseRecord(rec)
			if err != nil {
				return Row{}, fmt.Errorf("target row at offset %d: %w", offset, err)
			}
			return row, nil
		}
	}

	// Slow path: a URI may contain a comma or quotes, so parse the line the
	// way ReadCSV does.
	cr := csv.NewReader(strings.NewReader(line))
	cr.Comma = csvConfig.Comma
	cr.FieldsPerRecord = csvConfig.FieldsPerRecord
	cr.LazyQuotes = csvConfig.LazyQuotes
	cr.TrimLeadingSpace = csvConfig.TrimLeadingSpace

	rec, err := cr.Read()
	if err != nil {
		return Row{}, fmt.Errorf("read target row at offset %d: %w", offset, err)
	}

	row, err := ParseRecord(rec)
	if err != nil {
		return Row{}, fmt.Errorf("target row at offset %d: %w", offset, err)
	}
	return row, nil
}
