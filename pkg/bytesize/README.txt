package bytesize // import "github.com/azorg/we/pkg/bytesize"

Package bytesize formats byte counts for compact terminal output.

It uses the conventional binary 1024-based unit ladder adapted from the
cnet/pkg/system formatter, with short B/K/M/G/T/P/E labels and two decimal
places for scaled units. Values below 1024 are printed as integer bytes.

Example outputs: 0 B, 512 B, 1.50 K, 2.25 M, 1.00 G.

CONSTANTS

const Base = 1024
    Base is the binary multiplier between adjacent byte-size units.


FUNCTIONS

func Format(n int64) string
    Format formats a signed byte count with human-readable units. Negative
    counts keep a leading minus sign.

func FormatUint(n uint64) string
    FormatUint formats a non-negative byte count with human-readable units.
    Counts below Base are printed as integer bytes; larger values are scaled to
    K/M/G/T/P/E with two decimal places.

