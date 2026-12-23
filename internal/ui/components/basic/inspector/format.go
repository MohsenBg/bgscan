package inspector

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/MohsenBg/bgscan/internal/core/speedtest"
)

// FormatFunc renders an input value for display.
type FormatFunc func(any) string

// OrEmpty replaces an empty string input with text before formatting.
func (f FormatFunc) OrEmpty(text string) FormatFunc {
	return func(v any) string {
		if s, ok := v.(string); ok && s == "" {
			return text
		}
		return f(v)
	}
}

// OrZero replaces a numeric zero string input with text before formatting.
func (f FormatFunc) OrZero(text string) FormatFunc {
	return func(v any) string {
		if s, ok := v.(string); ok {
			if n, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && n == 0 {
				return text
			}
		}
		return f(v)
	}
}

// Base formatters. Use OrEmpty and OrZero to add display fallbacks.
var (
	// FormatText returns string values and fmt.Stringer values unchanged.
	FormatText = FormatFunc(formatText)
	// FormatString formats text and shows "<empty>" for an empty string.
	FormatString = FormatText.OrEmpty("<empty>")
	// FormatInt formats an integer string with comma separators.
	FormatInt = FormatFunc(formatInt)
	// FormatDurationMS formats a milliseconds string as a duration.
	FormatDurationMS = FormatFunc(formatDurationMS)
	// FormatBool formats a bool as "Active" or "Disabled".
	FormatBool = FormatFunc(formatBool)
	// FormatStringList joins a string list with commas, clipped at 20 columns.
	FormatStringList = FormatFunc(formatStringList)
	// FormatIntList formats an int list like FormatStringList.
	FormatIntList = FormatFunc(formatIntList)
	// FormatDataSpeed formats a kilobits-per-second string as a data speed.
	FormatDataSpeed = FormatFunc(formatDataSpeed)
	// FormatDataSizeKB formats a kilobytes string as a human-readable size.
	FormatDataSizeKB = FormatFunc(formatDataSizeKB)
	// FormatHex formats a string with a 0x prefix, cut after 15 characters.
	FormatHex = FormatFunc(formatHex)
	// FormatPublicKey shortens a public key string to a compact preview.
	FormatPublicKey = FormatFunc(formatPublicKey)
	// FormatPrivateKey renders an SSH private key as a safe preview.
	FormatPrivateKey = FormatFunc(formatPrivateKey)
	// FormatSeconds formats a seconds string as a duration.
	FormatSeconds = FormatFunc(formatSeconds)
)

func formatText(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case fmt.Stringer:
		return val.String()
	default:
		return ""
	}
}

func formatInt(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return ""
	}

	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}

	str := strconv.Itoa(n)
	var b strings.Builder
	b.Grow(len(str) + len(str)/3)
	for i, r := range str {
		if i > 0 && (len(str)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return sign + b.String()
}

func formatDurationMS(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	ms, err := strconv.Atoi(s)
	if err != nil {
		return ""
	}
	return (time.Duration(ms) * time.Millisecond).String()
}

func formatBool(v any) string {
	b, ok := v.(bool)
	if !ok {
		return ""
	}
	if b {
		return "Active"
	}
	return "Disabled"
}

func formatStringList(value any) string {
	const width = 20
	items, ok := value.([]string)
	if !ok {
		return ""
	}
	if len(items) == 0 {
		return "-"
	}

	var b strings.Builder
	for i, item := range items {
		part := item
		if i > 0 {
			part = ", " + part
		}
		if b.Len()+len(part) > width {
			fmt.Fprintf(&b, " (+%d)", len(items)-i)
			break
		}
		b.WriteString(part)
	}
	return b.String()
}

func formatIntList(value any) string {
	items, ok := value.([]int)
	if !ok {
		return ""
	}
	l := make([]string, 0, len(items))
	for _, item := range items {
		l = append(l, strconv.Itoa(item))
	}
	return formatStringList(l)
}

func formatDataSpeed(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	kbps, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return ""
	}
	return speedtest.BitsPerSec(kbps * 1000).String()
}

func formatDataSizeKB(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	kb, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || kb < 0 {
		return ""
	}

	const unit = 1024
	switch {
	case kb < unit:
		return strconv.FormatInt(kb, 10) + " KB"
	case kb < unit*unit:
		return formatScaledSize(float64(kb)/unit, "MB")
	case kb < unit*unit*unit:
		return formatScaledSize(float64(kb)/(unit*unit), "GB")
	default:
		return formatScaledSize(float64(kb)/(unit*unit*unit), "TB")
	}
}

func formatScaledSize(value float64, unit string) string {
	s := strconv.FormatFloat(value, 'f', 2, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s + " " + unit
}

func formatHex(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return "0x" + s[:min(len(s), 15)] + "..."
}

func formatPublicKey(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	s = strings.TrimSpace(s)
	if len(s) <= 10 {
		return s
	}
	return s[:6] + "..." + s[len(s)-4:]
}

func formatPrivateKey(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "<empty>"
	}

	keyType := "SSH private key"
	switch {
	case strings.Contains(s, "BEGIN OPENSSH PRIVATE KEY"):
		keyType = "OpenSSH private key"
	case strings.Contains(s, "BEGIN RSA PRIVATE KEY"):
		keyType = "RSA private key"
	case strings.Contains(s, "BEGIN EC PRIVATE KEY"):
		keyType = "EC private key"
	case strings.Contains(s, "BEGIN PRIVATE KEY"):
		keyType = "Private key"
	}
	return "🔑 " + keyType
}

func formatSeconds(v any) string {
	s, ok := v.(string)
	if !ok || s == "" {
		return ""
	}
	seconds, err := strconv.ParseFloat(s, 64)
	if err != nil || seconds < 0 {
		return ""
	}
	d := time.Duration(seconds * float64(time.Second))
	return d.Round(time.Millisecond).String()
}
