package ingest

// Counts describes committed and rejected points in an export.
type Counts struct {
	// Stored counts newly committed points.
	Stored int
	// Replayed counts identical points already in storage.
	Replayed int
	// Invalid counts points with invalid data, metadata or timestamps.
	Invalid int
	// Unsupported counts points of unsupported metric types.
	Unsupported int
	// Conflicting counts points that differ from a retained point at the same identity.
	Conflicting int
}
