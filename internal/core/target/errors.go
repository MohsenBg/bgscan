package target

import "errors"

// ErrListNotFound is returned when a named target list file does not exist.
var ErrListNotFound = errors.New("target list not found")

// ErrUnsupportedKind is returned when a row has a kind other than
// KindIP or KindDomain.
var ErrUnsupportedKind = errors.New("unsupported kind")

// ErrNotSingle is returned when an IP row holds a CIDR range instead
// of a single address; callers must expand it before probing.
var ErrNotSingle = errors.New("target is not a single address")
