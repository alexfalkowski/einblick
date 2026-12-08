package backup

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/go-service/v3/compress/stream"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/crypto/rand"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-signal/v2"
)

const (
	workingDir    = ".working"
	directoryMode = 0o700
	// attemptNameLength matches the directory token length used by Go's crypto/rand.Text.
	attemptNameLength = 26
)

// WorkspaceParams supplies the backup destination and dependencies for local staging.
type WorkspaceParams struct {
	// In marks the fields as constructor dependencies for go-signal.
	signal.In

	// Config identifies the staging directory and R2 destination. A nil value disables staging.
	Config *Config
	// DB creates a consistent copy of the live database.
	DB *sql.DB
	// FS resolves and validates paths within the staging workspace.
	FS *os.FS
	// Random supplies unpredictable names for working directories.
	Random *rand.Generator
	// Compressors supplies streaming codecs for capture and staged snapshot recovery.
	Compressors *stream.Map
}

// NewWorkspace derives the staging directory for the configured R2 destination.
// A nil config disables staging. The worker opens the directory on its first publication attempt.
func NewWorkspace(params WorkspaceParams) *Workspace {
	cfg := params.Config
	if cfg == nil {
		return nil
	}

	endpoint := strings.TrimSuffix(cfg.R2.Client.Endpoint, "/")
	destination := sha256.Sum256([]byte(strings.Concat(endpoint, "\x00", cfg.R2.Bucket, "\x00", cfg.ObjectPrefix())))
	path := params.FS.Join(cfg.Workspace, "snapshots", hex.EncodeToString(destination[:]))
	return &Workspace{
		fs:          params.FS,
		db:          params.DB,
		random:      params.Random,
		compressors: params.Compressors,
		compressor:  cfg.GetCompressor(),
		path:        path,
	}
}

// Workspace holds the staged DuckDB copy for one publication destination across retries.
// Use its operations serially, including Close.
type Workspace struct {
	compressors *stream.Map
	fs          *os.FS
	db          *sql.DB
	random      *rand.Generator
	root        *os.Root
	compressor  string
	path        string
}

// Close releases the staging directory handle after the last workspace operation.
// A worker closes the workspace when its publication loop exits.
func (w *Workspace) Close() error {
	if w.root == nil {
		return nil
	}
	return w.root.Close()
}

func (w *Workspace) prepare() error {
	if w.root != nil {
		return w.checkDirectory(".")
	}

	for _, path := range []string{w.fs.Dir(w.path), w.path} {
		if err := w.prepareDirectory(path); err != nil {
			return err
		}
	}

	root, err := os.OpenRoot(w.path)
	if err != nil {
		return err
	}
	w.root = root
	if err := w.checkDirectory("."); err != nil {
		w.root = nil
		return errors.Join(err, root.Close())
	}
	return nil
}

func (w *Workspace) prepareDirectory(path string) error {
	if err := w.fs.Mkdir(path, directoryMode); err != nil && !errors.Is(err, io.ErrExist) {
		return err
	}

	info, err := w.fs.Lstat(path)
	if err != nil {
		return err
	}

	return validateDirectory(path, info)
}

func (w *Workspace) checkDirectory(name string) error {
	opened, err := w.root.Stat(name)
	if err != nil {
		return err
	}

	path := w.fs.Join(w.path, name)
	current, err := w.fs.Lstat(path)
	if err != nil {
		return errors.Prefix("snapshot staging directory changed since startup", err)
	}
	if !w.fs.SameFile(current, opened) {
		return errors.New("snapshot staging directory changed since startup: " + path)
	}

	return validateDirectory(path, opened)
}

func (w *Workspace) reclaimWorking(ctx context.Context) error {
	if err := w.prepare(); err != nil {
		return err
	}

	_, err := w.root.Lstat(workingDir)
	if errors.Is(err, io.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	if err := w.db.DiscardCopy(ctx); err != nil {
		return err
	}

	return w.root.RemoveAll(workingDir)
}

func (w *Workspace) newAttempt() (string, error) {
	// DuckDB needs a filesystem path. An unpredictable child prevents a replacement
	// workspace from already containing the destination parent.
	name, err := w.random.GenerateText(attemptNameLength)
	if err != nil {
		return strings.Empty, err
	}

	attempt := w.fs.Join(workingDir, name)
	if err := w.root.MkdirAll(attempt, directoryMode); err != nil {
		return strings.Empty, err
	}
	return attempt, w.checkDirectory(attempt)
}

func validateDirectory(path string, info os.FileInfo) error {
	if !info.IsDir() {
		return errors.New("snapshot staging requires a directory at " + path)
	}
	return nil
}

func syncDirectory(root *os.Root) error {
	file, err := root.Open(".")
	if err != nil {
		return err
	}
	return errors.Join(file.Sync(), file.Close())
}
