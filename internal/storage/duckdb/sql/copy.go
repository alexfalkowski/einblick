package sql

import (
	"fmt"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/strings"
)

const defaultSnapshotCatalog = "einblick_snapshot"

// Copy writes a consistent copy of the current database into a new file.
// It detaches the destination to close and checkpoint it before returning.
func (d *DB) Copy(ctx context.Context, path string) (err error) {
	conn, err := d.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	source, target, err := d.copyDatabases(ctx, conn)
	if err != nil {
		return err
	}

	filename := strings.ReplaceAll(path, "'", "''")
	attach := fmt.Sprintf(d.statements.MustLookup("queries/attach_snapshot.sql"), filename, target)
	if _, err := conn.ExecContext(ctx, attach); err != nil {
		return err
	}
	defer func() {
		detach := fmt.Sprintf(d.statements.MustLookup("queries/detach_snapshot.sql"), target)
		_, detachErr := conn.ExecContext(context.WithoutCancel(ctx), detach)
		err = errors.Join(err, detachErr)
	}()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	source = strings.ReplaceAll(source, `"`, `""`)
	copySQL := fmt.Sprintf(d.statements.MustLookup("queries/copy_database.sql"), source, target)
	if _, err := tx.ExecContext(ctx, copySQL); err != nil {
		return err
	}
	return tx.Commit()
}

// DiscardCopy detaches any snapshot left attached by a failed copy before its files are reclaimed.
func (d *DB) DiscardCopy(ctx context.Context) error {
	conn, err := d.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	_, target, err := d.copyDatabases(ctx, conn)
	if err != nil {
		return err
	}

	detach := fmt.Sprintf(d.statements.MustLookup("queries/detach_snapshot_if_exists.sql"), target)
	_, err = conn.ExecContext(ctx, detach)
	return err
}

// ReadCopy attaches a closed database copy read-only while run uses its catalog.
// The supplied connection also has access to the live database.
func (d *DB) ReadCopy(ctx context.Context, path string, run func(*sql.Conn, string) error) (err error) {
	conn, err := d.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	_, name, err := d.copyDatabases(ctx, conn)
	if err != nil {
		return err
	}

	filename := strings.ReplaceAll(path, "'", "''")
	attach := fmt.Sprintf(d.statements.MustLookup("queries/attach_snapshot_read_only.sql"), filename, name)

	if _, err := conn.ExecContext(ctx, attach); err != nil {
		return err
	}
	defer func() {
		detach := fmt.Sprintf(d.statements.MustLookup("queries/detach_snapshot.sql"), name)
		_, detachErr := conn.ExecContext(context.WithoutCancel(ctx), detach)
		err = errors.Join(err, detachErr)
	}()

	return run(conn, name)
}

func (d *DB) copyDatabases(ctx context.Context, conn *sql.Conn) (string, string, error) {
	var source string
	statement := d.statements.MustLookup("queries/current_database.sql")
	if err := conn.QueryRowContext(ctx, statement).Scan(&source); err != nil {
		return strings.Empty, strings.Empty, err
	}

	var target string
	if strings.ToLower(source) == defaultSnapshotCatalog {
		target = "einblick_snapshot_copy"
	} else {
		target = defaultSnapshotCatalog
	}

	return source, target, nil
}
