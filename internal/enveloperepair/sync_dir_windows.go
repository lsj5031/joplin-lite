//go:build windows

package enveloperepair

// syncDir is a no-op on Windows. File.Sync there calls FlushFileBuffers, which
// a directory handle refuses with ERROR_ACCESS_DENIED. Windows has no directory
// fsync and keeps the directory metadata in its own journal, so there is
// nothing to flush and nothing else to call.
func syncDir(string) error { return nil }
