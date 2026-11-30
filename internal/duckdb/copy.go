package duckdb

import (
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

	source, target, err := copyDatabases(ctx, conn)
	if err != nil {
		return err
	}

	filename := strings.ReplaceAll(path, "'", "''")
	attach := strings.Concat("ATTACH '", filename, "' AS ", target)
	if _, err := conn.ExecContext(ctx, attach); err != nil {
		return err
	}
	defer func() {
		_, detachErr := conn.ExecContext(context.WithoutCancel(ctx), strings.Concat("DETACH ", target))
		err = errors.Join(err, detachErr)
	}()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	source = strings.ReplaceAll(source, `"`, `""`)
	copySQL := strings.Concat(`COPY FROM DATABASE "`, source, `" TO `, target)
	// COPY requires quoted identifiers and the target is a fixed alias.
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

	_, target, err := copyDatabases(ctx, conn)
	if err != nil {
		return err
	}

	_, err = conn.ExecContext(ctx, strings.Concat("DETACH IF EXISTS ", target))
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

	_, name, err := copyDatabases(ctx, conn)
	if err != nil {
		return err
	}

	filename := strings.ReplaceAll(path, "'", "''")
	attach := strings.Concat("ATTACH '", filename, "' AS ", name, " (READ_ONLY)")

	if _, err := conn.ExecContext(ctx, attach); err != nil {
		return err
	}
	defer func() {
		_, detachErr := conn.ExecContext(context.WithoutCancel(ctx), strings.Concat("DETACH ", name))
		err = errors.Join(err, detachErr)
	}()

	return run(conn, name)
}

func copyDatabases(ctx context.Context, conn *sql.Conn) (string, string, error) {
	var source string
	if err := conn.QueryRowContext(ctx, "SELECT current_database()").Scan(&source); err != nil {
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
