package backup

import (
	"syscall"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/os"
)

const (
	stagedSuffix    = ".restore"
	privateFileMode = 0o600
)

// OpenRestoreTarget prepares the destination for a missing database.
// It returns nil without error when the live database already exists.
// A returned target holds the restore lock until Close.
func OpenRestoreTarget(fs *os.FS, path string) (*RestoreTarget, error) {
	root, err := os.OpenRoot(fs.Dir(path))
	if err != nil {
		return nil, err
	}

	target := &RestoreTarget{root: root, fs: fs, path: path, name: fs.Base(path)}

	needed, err := target.prepare()
	if err != nil || !needed {
		return nil, errors.Join(err, target.release())
	}

	return target, nil
}

// RestoreTarget owns the lock and staging file beside the live database.
// Open it with OpenRestoreTarget and close it when the restore attempt ends.
type RestoreTarget struct {
	root *os.Root
	lock *os.File
	fs   *os.FS
	path string
	name string
}

// Close removes the staging file and releases the restore lock and directory handle.
func (t *RestoreTarget) Close() error {
	return errors.Join(t.clearStage(), t.release())
}

// prepare checks for a missing database and reclaims abandoned staging under
// the same lock that protects the next download.
func (t *RestoreTarget) prepare() (bool, error) {
	if err := t.lockIfNeeded(); err != nil || t.lock == nil {
		return false, err
	}
	if err := t.clearStage(); err != nil {
		return false, err
	}

	live, err := t.liveExists()
	if err != nil || live {
		return false, err
	}
	wal, err := t.exists(t.name + ".wal")
	if err != nil {
		return false, err
	}
	if wal {
		return false, errors.New("database is missing but its WAL is still present")
	}
	return true, nil
}

func (t *RestoreTarget) createStage() (*os.File, error) {
	return t.root.OpenFile(t.stagedName(), os.OpenCreate|os.OpenExclusive|os.OpenWriteOnly, privateFileMode)
}

func (t *RestoreTarget) stagedPath() string {
	return t.path + stagedSuffix
}

func (t *RestoreTarget) install(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	// Linking the closed file installs it atomically and refuses to replace a
	// live path created by another process.
	if err := t.root.Link(t.stagedName(), t.name); err != nil {
		return err
	}
	return syncDirectory(t.root)
}

func (t *RestoreTarget) release() error {
	if t.lock == nil {
		return t.root.Close()
	}
	return errors.Join(t.lock.Close(), t.root.Close())
}

func (t *RestoreTarget) clearStage() error {
	err := t.root.Remove(t.stagedName())
	if errors.Is(err, io.ErrNotExist) {
		return nil
	}
	return err
}

func (t *RestoreTarget) lockIfNeeded() error {
	live, err := t.liveExists()
	if err != nil {
		return err
	}

	stage := t.stagedName()
	if live {
		present, err := t.exists(stage)
		if err != nil || !present {
			return err
		}
	}

	// Keep the lock inode stable across processes, including after a crash.
	lock, err := t.root.OpenFile(stage+".lock", os.OpenCreate|os.OpenReadWrite, privateFileMode)
	if err != nil {
		return err
	}

	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if live && errors.Is(err, syscall.EWOULDBLOCK) {
			return lock.Close()
		}
		return errors.Join(errors.Prefix("lock restore workspace", err), lock.Close())
	}

	t.lock = lock
	return nil
}

func (t *RestoreTarget) liveExists() (bool, error) {
	info, err := t.root.Lstat(t.name)
	if t.fs.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Mode()&io.ModeSymlink == 0 {
		return true, nil
	}

	// Inspect the configured path as DuckDB does, including links outside the restore directory.
	_, err = t.fs.Stat(t.path)
	if t.fs.IsNotExist(err) {
		return false, errors.Prefix("database path is a dangling symlink", err)
	}
	return err == nil, err
}

func (t *RestoreTarget) exists(name string) (bool, error) {
	_, err := t.root.Lstat(name)
	if errors.Is(err, io.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func (t *RestoreTarget) stagedName() string {
	return t.name + stagedSuffix
}
