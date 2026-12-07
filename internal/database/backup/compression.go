package backup

import "github.com/alexfalkowski/go-service/v3/compress/stream"

// NewSnapshotCompressor selects the registered Zstandard stream codec for DuckDB backups.
func NewSnapshotCompressor(compressors *stream.Map) SnapshotCompressor {
	return compressors.Get("zstd")
}

// SnapshotCompressor identifies the backup codec in the dependency graph.
type SnapshotCompressor stream.Compressor
