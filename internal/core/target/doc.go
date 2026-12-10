// Package target reads, writes, and streams bgscan target lists.
//
// A list is a CSV file of Row values in the form value,port,uri,enable.
// The package splits mixed lists into separate IP and domain files,
// deduplicates rows on import, and streams enabled targets to a scan in
// file order or in shuffled order.
//
// Row is a list row: it carries the CSV columns and may hold a CIDR.
// Target is what a probe receives: one address (or domain), its port and
// URI, and the original domain when a name has been resolved to an address.
package target
