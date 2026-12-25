package search

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"

	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
)

func (r *Reader) logStatement(path string, filters storage.Query, args ...any) (string, []any) {
	statement := r.statements.MustLookup(path)
	filter := r.statements.MustLookup("queries/filter_logs.sql")
	filterValues := filterArgs(filters)
	if !strings.IsEmpty(filters.Service) {
		filter = strings.Concat(filter, r.statements.MustLookup("queries/filter_service.sql"))
		filterValues = append(filterValues, filters.Service)
	}
	if !strings.IsEmpty(filters.Instance) {
		filter = strings.Concat(filter, r.statements.MustLookup("queries/filter_instance.sql"))
		filterValues = append(filterValues, filters.Instance)
	}
	if !strings.IsEmpty(filters.Protocol) {
		filter = strings.Concat(filter, r.statements.MustLookup("queries/filter_protocol.sql"))
		filterValues = append(filterValues, filters.Protocol)
	}

	querySQL := fmt.Sprintf(r.statements.MustLookup("queries/filtered_logs.sql"), filter, statement)
	return querySQL, append(filterValues, args...)
}

func filterArgs(filters storage.Query) []any {
	trace, _ := hex.DecodeString(filters.TraceID)

	var severity string
	if !strings.IsEmpty(filters.Severity) {
		severity = strings.Concat("SEVERITY_NUMBER_", filters.Severity)
	} else {
		severity = strings.Empty
	}

	return []any{
		query.UnixNanoseconds(filters.StartTime).String(), query.UnixNanoseconds(filters.EndTime.Add(-time.Nanosecond.Duration())).String(),
		severity, severity, filters.Text, filters.Text,
		filters.TraceID, base64.StdEncoding.EncodeToString(trace),
	}
}
