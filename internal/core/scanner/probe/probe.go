// Package probe defines the core interface for all active scanning primitives.
// Each probe package under this one checks one protocol or tunnel type
// and reports its outcome as a result.Result. The engine calls Init
// once, then Run for each target, possibly from several goroutines at
// once, then Close once. Implementations must be safe for concurrent
// Run calls.
package probe

import (
	"context"

	"github.com/MohsenBg/bgscan/internal/core/result"
	"github.com/MohsenBg/bgscan/internal/core/target"
)

// Kindset is the set of target kinds a probe accepts.
type Kindset uint8

const (
	AcceptIP Kindset = 1 << iota
	AcceptDomain
)

// IP reports whether the set includes IP targets.
func (k Kindset) IP() bool { return k&AcceptIP != 0 }

// Domain reports whether the set includes domain targets.
func (k Kindset) Domain() bool { return k&AcceptDomain != 0 }

// Accepts reports whether k accepts t. An address-bearing target (an IP row
// or a resolved domain) needs AcceptIP; an unresolved domain needs
// AcceptDomain unless the caller resolves it first.
func Accepts(k Kindset, t target.Target) bool {
	if t.Addr().IsValid() && k.IP() {
		return true
	}
	if t.IsDomain() && k.Domain() {
		return true
	}
	return false
}

// Probe defines the interface for all active scanning primitives.
type Probe interface {
	// Init is called once before any Run calls and lets probes allocate
	// resources such as sockets, background goroutines, caches, or protocol
	// state. Implementations that require no initialization may return nil.
	Init(ctx context.Context) error

	// Kinds reports which target kinds the probe accepts. The engine uses
	// it once per stage to decide whether a domain must be resolved first.
	Kinds() Kindset

	// Run probes one target. It must honor ctx for cancellation, return
	// a populated Result on success, and return an error if the probe fails
	// or times out. Use probe.NormalizeErr to map low-level timeouts and
	// refusals into the shared sentinel errors.
	Run(ctx context.Context, t target.Target) (result.Result, error)

	// Schema returns the schema describing this probe's results.
	Schema() result.ResultSchema

	// Close releases probe-specific resources such as sockets, goroutines,
	// or file descriptors. It is called once at the end of the scanner
	// lifecycle.
	Close() error
}
