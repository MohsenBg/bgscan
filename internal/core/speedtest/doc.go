// Package speedtest measures latency and transfer speed over HTTP.
//
// A Service opens a Session per target (normally through a local SOCKS5
// proxy port or a caller supplied DialContext). A session keeps HTTP
// connections alive across latency, download, and upload measurements so
// the tunnel handshake is paid once.
//
// Download is one stream: slope rate after a skip, stopping when the slope
// window reaches the configured duration or the size ceiling is reached.
// Upload times a small POST and, on a quick proxy, a larger one. The time
// includes the round trip, so it is the effective upload speed.
//
// Uploads stream a repeated random block, so memory use does not depend on
// how many bytes are sent. Speeds use BitsPerSec. DownloadConfig and
// UploadConfig hold the per-direction parameters.
package speedtest
