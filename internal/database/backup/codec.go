package backup

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/os"
)

func (w *Workspace) compressSnapshot(ctx context.Context, dst, src string) (err error) {
	files, err := w.openSnapshotFiles(dst, src)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, files.close())
	}()

	return w.compressors.Get(w.compressor).Compress(ctx, files.output, files.input)
}

func (w *Workspace) decompressSnapshot(ctx context.Context, dst string, snapshot Snapshot) (err error) {
	files, err := w.openSnapshotFiles(dst, snapshot.Name())
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, files.close())
	}()

	return w.compressors.Get(snapshot.compressor).Decompress(ctx, files.output, files.input)
}

type snapshotFiles struct {
	input  *os.File
	output *os.File
}

func (w *Workspace) openSnapshotFiles(dst, src string) (snapshotFiles, error) {
	input, err := w.root.Open(src)
	if err != nil {
		return snapshotFiles{}, err
	}

	output, err := w.root.OpenFile(dst, os.OpenCreate|os.OpenExclusive|os.OpenWriteOnly, privateFileMode)
	if err != nil {
		return snapshotFiles{}, errors.Join(err, input.Close())
	}

	return snapshotFiles{input: input, output: output}, nil
}

func (f snapshotFiles) close() error {
	return errors.Join(f.output.Close(), f.input.Close())
}
