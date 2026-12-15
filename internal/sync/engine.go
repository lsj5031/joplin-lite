package sync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/lsj5031/joplin-lite/internal/e2ee"
	"github.com/lsj5031/joplin-lite/internal/store"
)

// wrapAuthError labels a credential failure, but leaves a network outage
// readable as the request failure it is instead of calling it an auth error.
func wrapAuthError(err error) error {
	var ne net.Error
	if errors.As(err, &ne) || strings.HasPrefix(err.Error(), "authentication failed:") {
		return err
	}
	return fmt.Errorf("authentication failed: %w", err)
}

// Engine orchestrates the sync process: authenticate -> lock -> pull -> decrypt -> push -> unlock.
type Engine struct {
	backend        SyncBackend
	db             *store.DB
	e2ee           *e2ee.Service
	masterPassword string
	triggerCh      chan struct{}

	// OnProgress runs serially on the sync goroutine. Set it before starting.
	OnProgress func(string)

	// syncMu is a try-lock: a trigger that arrives while a sync is running
	// must not start a second overlapping pass over the same target and DB.
	syncMu sync.Mutex
}

// NewEngine creates a new sync engine with the given sync backend (HTTP client or S3).
func NewEngine(backend SyncBackend, db *store.DB, masterPassword string) *Engine {
	return &Engine{
		backend:        backend,
		db:             db,
		e2ee:           e2ee.NewService(),
		masterPassword: masterPassword,
		triggerCh:      make(chan struct{}, 1),
	}
}

// TriggerSync signals the background sync loop to run immediately.
func (e *Engine) TriggerSync() {
	select {
	case e.triggerCh <- struct{}{}:
	default:
		// Already a trigger pending
	}
}

// TriggerCh returns the channel that receives sync trigger signals.
func (e *Engine) TriggerCh() <-chan struct{} {
	return e.triggerCh
}

// usesFileLocks reports whether a sync target uses flat-file locks
// (locks/<type>_<clientType>_<clientId>.json): 2 = file system,
// 5 = Nextcloud, 6 = WebDAV, 7 = Dropbox, 8 = S3. Joplin Server (9) and
// Joplin Cloud (10) have built-in locks through /api/locks.
func usesFileLocks(syncTarget int) bool {
	switch syncTarget {
	case 2, 5, 6, 7, 8:
		return true
	}
	return false
}

// LockRefresher is optionally implemented by backends with TTL locks so the
// engine can refresh the held lock during long syncs (Joplin: every 60 s
// against a 3-minute TTL).
type LockRefresher interface {
	RefreshLock(lock interface{}) error
}

type lockKeeper interface {
	keepLock(ctx context.Context, lock interface{}) error
}

// startLockRefresh refreshes the held lock until the returned stop is called.
// An expired lock is not re-acquired — the failure is reported and the loop
// stops (Joplin 'lockExpired' cancels the operation).
func startLockRefresh(ctx context.Context, backend SyncBackend, lock interface{}, cancel context.CancelCauseFunc) func() {
	ctx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := keepBackendLock(ctx, backend, lock); err != nil &&
			(ctx.Err() == nil || errors.Is(err, ErrLockExpired) || errors.Is(err, ErrExclusiveLock)) {
			slog.Error("lock refresh failed", "error", err)
			cancel(fmt.Errorf("sync lock refresh failed: %w", err))
		}
	}()
	return func() {
		stop()
		<-done
	}
}

func keepBackendLock(ctx context.Context, backend SyncBackend, lock interface{}) error {
	if keeper, ok := backend.(lockKeeper); ok {
		return keeper.keepLock(ctx, lock)
	}
	if r, ok := backend.(LockRefresher); ok {
		ticker := time.NewTicker(LockRefreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
				if err := r.RefreshLock(lock); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Sync performs a full sync cycle. Overlapping calls are refused (not queued):
// the buffered trigger already coalesces requests, and two passes racing on
// one target is how duplicate pushes and lock churn happen.
func (e *Engine) Sync(ctx context.Context) (err error) {
	if !e.syncMu.TryLock() {
		slog.Info("sync already running; ignoring overlapping trigger")
		return nil
	}
	defer e.syncMu.Unlock()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	defer func() {
		if cause := context.Cause(ctx); cause != nil {
			err = cause
		}
		if err == nil {
			slog.Info("sync completed")
		}
	}()
	if remote, ok := e.backend.(syncSessionBackend); ok {
		defer remote.BeginSync(ctx, e.db)()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	e.progress("Checking remote")
	if err := SelectTarget(e.db, e.backend); err != nil {
		return err
	}

	// Authenticate if needed
	if !e.backend.IsAuthenticated() {
		if err := e.backend.Authenticate(); err != nil {
			return wrapAuthError(err)
		}
	}

	// Acquire lock. On file targets an active EXCLUSIVE lock (or any lock
	// failure) refuses the sync — proceeding unlocked risks data loss on a
	// shared target. Joplin Server/Cloud keep the lenient fallback because
	// some server versions don't support locks.
	lock, err := e.backend.AcquireLock()
	if err != nil {
		if usesFileLocks(e.backend.SyncTarget()) {
			return fmt.Errorf("sync refused: %w", err)
		}
		slog.Warn("cannot acquire sync lock, proceeding without lock", "error", err)
	}
	defer func() {
		if lock != nil {
			e.backend.ReleaseLock(lock)
		}
	}()
	if lock != nil {
		defer startLockRefresh(ctx, e.backend, lock, cancel)()
	}

	// Check for cancellation
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	// Lock acquisition can create a filesystem target or trigger Dropbox
	// credential refresh. Confirm the selection before reading or writing sync points.
	if target := e.backend.SyncTarget(); target == 2 || target == 7 {
		if err := SelectTarget(e.db, e.backend); err != nil {
			return err
		}
	}

	// Read target policy and master keys before making any pull decisions.
	if err := PullSyncInfo(e.backend, e.db); err != nil {
		return fmt.Errorf("sync refused: %w", err)
	}
	if _, err := loadSyncMasterKeys(e.db, e.e2ee, e.masterPassword); err != nil {
		return err
	}

	// Pull changes from server
	slog.Info("pulling changes from server")
	if err := pullChanges(e.backend, e.db, e.e2ee, func(done, total int, hasMore bool) {
		suffix := ""
		if hasMore {
			suffix = "+"
		}
		// Completed items include verified cache hits and resumed receipts;
		// this is work processed, not a count of network downloads.
		e.progress(fmt.Sprintf("Checking items — %d of %d%s", done, total, suffix))
	}); err != nil {
		return fmt.Errorf("pull failed: %w", err)
	}

	// Reconcile: fetch any items the delta missed (e.g. master keys)
	e.progress("Checking library")
	if err := pullMissingItems(e.backend, e.db, e.e2ee); err != nil {
		return fmt.Errorf("reconciliation failed: %w", err)
	}

	// Decrypt pulled items
	if e.masterPassword != "" {
		e.progress("Decrypting")
		slog.Info("decrypting pulled items")
		if err := DecryptPulledItems(e.db, e.e2ee, e.masterPassword); err != nil {
			return fmt.Errorf("decryption failed: %w", err)
		}
	}

	// Check for cancellation
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	if err := requireEncryptionKey(e.db, e.e2ee); err != nil {
		return err
	}

	// Publish local master keys / e2ee state to info.json before pushing
	// items encrypted with those keys, so other clients can decrypt them.
	e.progress("Uploading")
	if err := PushSyncInfo(e.backend, e.db); err != nil {
		return fmt.Errorf("push sync info failed: %w", err)
	}

	// Push local changes to server
	slog.Info("pushing local changes to server")
	if err := PushChanges(e.backend, e.db, e.e2ee); err != nil {
		return fmt.Errorf("push failed: %w", err)
	}

	e.progress("Finishing")
	return nil
}

func (e *Engine) progress(phase string) {
	if e.OnProgress != nil {
		e.OnProgress(phase)
	}
}
