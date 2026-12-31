package permission

// SiteLogs covers the home redirect, Logs page, searches and activity.
const SiteLogs = "site:logs"

// SiteMetrics covers the Metrics page and its queries.
const SiteMetrics = "site:metrics"

// SiteTraces covers the Traces page, searches and activity.
const SiteTraces = "site:traces"

// SiteEvents covers the Events page and its searches.
const SiteEvents = "site:events"

// SiteSignOut allows a user to end their browser session.
const SiteSignOut = "site:sign-out"

// LogsRead allows log queries over HTTP and authenticated gRPC.
const LogsRead = "logs:read"

// MetricsRead allows metric discovery and queries over HTTP and authenticated gRPC.
const MetricsRead = "metrics:read"

// TracesRead allows trace searches and lookups over HTTP and authenticated gRPC.
const TracesRead = "traces:read"

// LogsWrite allows OTLP log exports.
const LogsWrite = "logs:write"

// MetricsWrite allows OTLP metric exports.
const MetricsWrite = "metrics:write"

// TracesWrite allows OTLP trace exports.
const TracesWrite = "traces:write"
