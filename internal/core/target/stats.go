package target

import "math"

// LoadAll reads the whole list into memory. Fine for small files; for big
// ones prefer ReadCSV or StreamActive.
func LoadAll(path string) ([]Row, error) {
	items := make([]Row, 0, 1024)
	err := ReadCSV(path, func(row Row, _ int64) error {
		items = append(items, row)
		return nil
	})
	return items, err
}

// CountAll returns how many scan targets the list at path stands for,
// counting enabled and disabled rows.
func CountAll(path string) (uint64, error) {
	var total uint64
	err := ReadCSV(path, func(row Row, _ int64) error {
		total = saturatingAdd(total, countRow(row))
		return nil
	})
	return total, err
}

// CountActive returns how many scan targets the enabled rows in the list at
// path stand for.
func CountActive(path string) (uint64, error) {
	var total uint64
	err := ReadCSV(path, func(row Row, _ int64) error {
		if !row.Enable || total == math.MaxUint64 {
			return nil
		}
		total = saturatingAdd(total, countRow(row))
		return nil
	})
	return total, err
}

// countRow is how many scan targets a row stands for: one for a domain,
// every address in the prefix for an IP. Prefixes wider than /64 saturate.
func countRow(r Row) uint64 {
	if r.Kind != KindIP {
		return 1
	}
	hostBits := r.IP.Addr().BitLen() - r.IP.Bits()
	if hostBits >= 64 {
		return math.MaxUint64
	}
	return uint64(1) << hostBits
}

// saturatingAdd adds a+b, clamping at MaxUint64 instead of wrapping.
func saturatingAdd(a, b uint64) uint64 {
	sum := a + b
	if sum < a {
		return ^uint64(0)
	}
	return sum
}
