//go:build !windows

package dropboxrepair

import "os"

// syncDir flushes a directory so a rename or new entry is durable.
func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
