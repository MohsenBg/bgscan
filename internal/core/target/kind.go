package target

// Kind is what a list row points at.
type Kind uint8

const (
	KindIP Kind = iota
	KindDomain
)

// String returns a short label for the entry kind.
func (k Kind) String() string {
	switch k {
	case KindIP:
		return "IP"
	case KindDomain:
		return "Domain"
	default:
		return "Unknown"
	}
}

// Dir returns the directory name, below targets/, that holds lists of
// this kind.
func (k Kind) Dir() string {
	switch k {
	case KindIP:
		return "ips"
	case KindDomain:
		return "domains"
	default:
		return ""
	}
}
