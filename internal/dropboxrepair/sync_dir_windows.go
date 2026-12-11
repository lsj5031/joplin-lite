//go:build windows

package dropboxrepair

// syncDir is a no-op on Windows. File.Sync there calls FlushFileBuffers, which
// a directory handle refuses with ERROR_ACCESS_DENIED, so opening the directory
// and syncing it fails every repair. Windows keeps the directory metadata in
// its own journal, and it has no directory fsync, so there is nothing to flush
// and nothing else to call.
func syncDir(string) error { return nil }
