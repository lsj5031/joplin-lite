//go:build !windows

package enveloperepair

import "os"

// syncDir flushes a directory so a rename or new entry is durable.
func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
