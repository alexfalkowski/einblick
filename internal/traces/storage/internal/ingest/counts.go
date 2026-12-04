package ingest

// Counts records the stored, replayed and rejected spans in one export.
type Counts struct {
	// Stored counts newly committed spans.
	Stored int
	// Replayed counts identical spans already present in storage.
	Replayed int
	// InvalidIDs counts spans with invalid trace or span IDs.
	InvalidIDs int
	// InvalidTimestamps counts spans with missing or reversed timestamps.
	InvalidTimestamps int
	// Conflicting counts spans that differ from the retained span with the same IDs.
	Conflicting int
}
