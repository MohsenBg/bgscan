package probe

import (
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/target"
)

// BaseResult holds the fields every probe result shares: the probed target
// and the measured latency. Probe result types embed it to inherit the
// common Result identity and latency score.
type BaseResult struct {
	Target  target.Target
	Latency time.Duration
}

// Key returns the identity of the probed target.
func (r BaseResult) Key() string { return r.Target.Key() }

// KeyType returns the kind of the probed target.
func (r BaseResult) KeyType() target.Kind { return r.Target.Kind() }

// Host returns the target's display host: host name, optional port, and URI.
func (r BaseResult) Host() string {
	host := r.Target.HostName()
	if port := r.Target.Port(); port != 0 {
		host = net.JoinHostPort(host, strconv.Itoa(int(port)))
	}
	return host + r.Target.URI()
}

// Equal reports whether r and other probe the same target.
func (r BaseResult) Equal(other result.Result) bool {
	return r.Key() == other.Key()
}

// Score rates lower latency higher; sub-millisecond values clamp to 1ms to
// avoid dividing by zero.
func (r BaseResult) Score() float64 {
	return 1000 / float64(max(1, r.Latency.Milliseconds()))
}

// SplitResultRecord validates a stored result record, parses its leading
// target cells into a Target, and returns the probe-specific fields.
// name is the schema name used in the error message.
func SplitResultRecord(record []string, name string, resultFields int) (target.Target, []string, error) {
	minFields := target.RowFieldCount + resultFields
	if len(record) < minFields {
		return target.Target{}, nil, fmt.Errorf(
			"invalid %s result record: expected at least %d fields, got %d",
			name, minFields, len(record),
		)
	}

	t, err := target.ParseTargetRecord(record[:target.RowFieldCount])
	if err != nil {
		return target.Target{}, nil, err
	}
	return t, record[target.RowFieldCount:], nil
}
