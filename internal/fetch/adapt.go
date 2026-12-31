//go:build !e2e

package fetch

// adapt changes nothing in the Dogear that people use. The one for the end-to-end
// tests is in adapt_e2e.go.
func adapt(*Client) {}
