// File: "doc.go"

// Package bytesize formats byte counts for compact terminal output.
//
// It uses the conventional binary 1024-based unit ladder adapted from the
// cnet/pkg/system formatter, with short B/K/M/G/T/P/E labels and two decimal
// places for scaled units. Values below 1024 are printed as integer bytes.
//
// Example outputs: 0 B, 512 B, 1.50 K, 2.25 M, 1.00 G.
package bytesize

// EOF: "doc.go"
