package storage

// ListQuery selects instruments from retained metrics.
type ListQuery struct {
	// Service selects an exact OTLP service.name when non-nil.
	Service *string

	// ServiceInstanceID selects an exact OTLP service.instance.id when non-nil.
	ServiceInstanceID *string

	// PageToken continues the listing with the same filters.
	PageToken string

	// PageSize limits the number of instruments returned. Zero uses the configured maximum.
	PageSize int
}

// Instruments contains the distinct instruments matching a discovery query.
type Instruments struct {
	// NextPageToken is empty at exhaustion.
	NextPageToken string

	// Metrics contains each matching instrument once.
	Metrics []Metric
}
