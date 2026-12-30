//go:build linux || localtest

package livegrant

// Only Linux and the loopback test build store the payload in a private file.
func seal(_ string, b []byte) ([]byte, error)   { return b, nil }
func unseal(_ string, b []byte) ([]byte, error) { return b, nil }
func erase(string) error                        { return nil }
