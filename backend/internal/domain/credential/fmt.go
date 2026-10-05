package credential

import "strconv"

// itoa / ftoa are tiny local formatters so the decision reasons stay a single
// dependency-free string build (no fmt allocation on the hot decision path,
// and no risk of the package ever importing fmt). Kept unexported + adjacent to
// their only caller so they can't drift.
func itoa(n int) string   { return strconv.Itoa(n) }
func ftoa(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
