package model

// Status supplies the presentation for a full HTTP error page or an in-page alert.
type Status struct {
	// Label is the catalog prefix for the heading and recovery instructions.
	Label string
	// Icon is the Lucide name shown beside the status code.
	Icon string
	// RetryAfter is the rate limiter's wait in seconds, when available.
	RetryAfter string
	// Retry offers a link back to the current GET, including its query string.
	Retry bool
}
