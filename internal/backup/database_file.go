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

// openMissingDatabase returns nil when the live database is already present.
// Otherwise the caller holds the lock until it closes the database file.
func openMissingDatabase(fs *os.FS, path string) (*databaseFile, error) {
	root, err := os.OpenRoot(fs.Dir(path))
	if err != nil {
		return nil, err
	}
	file := &databaseFile{root: root, fs: fs, path: path, name: fs.Base(path)}
	needed, err := file.prepare()
	if err != nil || !needed {
		return nil, errors.Join(err, file.close())
	}
	return file, nil
}

// databaseFile owns the lock and staging file beside the live database.
type databaseFile struct {
	root *os.Root
	lock *os.File
	fs   *os.FS
	path string
	name string
}

// prepare checks for a missing database and reclaims abandoned staging under
// the same lock that protects the next download.
func (f *databaseFile) prepare() (bool, error) {
	if err := f.lockIfNeeded(); err != nil || f.lock == nil {
		return false, err
	}
	if err := f.clearStage(); err != nil {
		return false, err
	}

	live, err := f.liveExists()
	if err != nil || live {
		return false, err
	}
	wal, err := f.exists(f.name + ".wal")
	if err != nil {
		return false, err
	}
	if wal {
		return false, errors.New("database is missing but its WAL is still present")
	}
	return true, nil
}

func (f *databaseFile) createStage() (*os.File, error) {
	return f.root.OpenFile(f.stagedName(), os.OpenCreate|os.OpenExclusive|os.OpenWriteOnly, privateFileMode)
}

func (f *databaseFile) stagedPath() string {
	return f.path + stagedSuffix
}

func (f *databaseFile) install(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	// Linking the closed file installs it atomically and refuses to replace a
	// live path created by another process.
	if err := f.root.Link(f.stagedName(), f.name); err != nil {
		return err
	}
	return syncDirectory(f.root)
}

func (f *databaseFile) close() error {
	if f.lock == nil {
		return f.root.Close()
	}
	return errors.Join(f.lock.Close(), f.root.Close())
}

func (f *databaseFile) clearStage() error {
	err := f.root.Remove(f.stagedName())
	if errors.Is(err, io.ErrNotExist) {
		return nil
	}
	return err
}

func (f *databaseFile) lockIfNeeded() error {
	live, err := f.liveExists()
	if err != nil {
		return err
	}

	stage := f.stagedName()
	if live {
		present, err := f.exists(stage)
		if err != nil || !present {
			return err
		}
	}

	// Keep the lock inode stable across processes, including after a crash.
	lock, err := f.root.OpenFile(stage+".lock", os.OpenCreate|os.OpenReadWrite, privateFileMode)
	if err != nil {
		return err
	}

	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if live && errors.Is(err, syscall.EWOULDBLOCK) {
			return lock.Close()
		}
		return errors.Join(errors.Prefix("lock restore workspace", err), lock.Close())
	}

	f.lock = lock
	return nil
}

func (f *databaseFile) liveExists() (bool, error) {
	info, err := f.root.Lstat(f.name)
	if f.fs.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Mode()&io.ModeSymlink == 0 {
		return true, nil
	}

	// Inspect the configured path as DuckDB does, including links outside the restore directory.
	_, err = f.fs.Stat(f.path)
	if f.fs.IsNotExist(err) {
		return false, errors.Prefix("database path is a dangling symlink", err)
	}
	return err == nil, err
}

func (f *databaseFile) exists(name string) (bool, error) {
	_, err := f.root.Lstat(name)
	if errors.Is(err, io.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func (f *databaseFile) stagedName() string {
	return f.name + stagedSuffix
}
