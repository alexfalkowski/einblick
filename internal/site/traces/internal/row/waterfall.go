package row

import (
	"encoding/hex"
	"math"
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/site/fields"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/internal/filter"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/time"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

const (
	timelineHalves    = 2
	timelineTickScale = 100
)

// SpanRow places a retained span in the chronological waterfall.
type SpanRow struct {
	// Span supplies the details shown when the row is selected.
	Span SpanDetails
	// Depth counts distinct retained ancestors.
	Depth int
	// Bar positions the span on the shared time axis.
	Bar WaterfallBar
}

// WaterfallBar positions a span relative to the full trace duration.
type WaterfallBar struct {
	// OffsetPercent is the distance from the start of the trace.
	OffsetPercent float64
	// WidthPercent is the portion of the trace covered by the span.
	WidthPercent float64
}

// TraceResource groups the fields and labels shared by spans from the same resource.
type TraceResource struct {
	// Service is the resource's service.name, when present.
	Service string
	// Environment is the deployment environment reported by the producer.
	Environment string
	// AnchorID identifies the shared resource section in this waterfall.
	AnchorID string
	// Fields contains the resource identity, attributes and schema URL.
	Fields []fields.Field
}

// TraceScope contains the instrumentation fields shared by waterfall rows.
type TraceScope struct {
	// AnchorID identifies the shared scope section in this waterfall.
	AnchorID string
	// Fields contains the scope identity, attributes and schema URL.
	Fields []fields.Field
}

// Waterfall presents the retained spans for one trace ID.
type Waterfall struct {
	// TraceID identifies the selected trace across services.
	TraceID string
	// QueryURL opens this lookup with its exact search context.
	QueryURL string
	// BackURL returns from lookup to the originating trace search.
	BackURL string
	// RelatedLogsURL searches logs for the same trace within the same dates.
	RelatedLogsURL string
	// TimelineTicks labels the start, midpoint and end in a shared time unit.
	TimelineTicks [3]string
	// Resources holds the shared source details referenced by waterfall rows.
	Resources []*TraceResource
	// Scopes holds the instrumentation fields referenced by waterfall rows.
	Scopes []*TraceScope

	// RetentionStart is the cutoff used for this lookup.
	RetentionStart time.Time

	// Spans contains all retained spans in chronological order.
	Spans []SpanRow
}

// NewWaterfall builds a waterfall from the original start and end times of all retained spans.
func NewWaterfall(ctx context.Context, search filter.Search, result *storage.Trace) (*Waterfall, error) {
	page := &Waterfall{
		TraceID: search.TraceID, QueryURL: search.TraceURL(search.TraceID),
		RetentionStart: result.RetentionStart, BackURL: search.BackURL(), RelatedLogsURL: search.RelatedLogsURL(),
	}
	if len(result.Spans) == 0 {
		return page, ctx.Err()
	}

	first := result.Spans[0].Record.GetStartTimeUnixNano()
	last := first
	for _, span := range result.Spans {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		last = max(last, span.Record.GetEndTimeUnixNano())
	}

	duration := last - first
	page.TimelineTicks = timelineTicks(duration)

	if err := page.setSpanRows(ctx, result.Spans, first, max(duration, 1)); err != nil {
		return nil, err
	}

	if err := setSpanDepths(ctx, page.Spans); err != nil {
		return nil, err
	}

	return page, nil
}

func (p *Waterfall) setSpanRows(ctx context.Context, spans []storage.Span, origin, width uint64) error {
	resources := make(map[*trace.ResourceSpans]*TraceResource)
	scopes := make(map[*trace.ScopeSpans]*TraceScope)
	p.Spans = make([]SpanRow, len(spans))
	for i, span := range spans {
		if err := ctx.Err(); err != nil {
			return err
		}

		record := span.Record
		id := hex.EncodeToString(record.GetSpanId())
		resource := resources[span.Resource]
		if resource == nil {
			source := span.Resource.GetResource()
			attrs := source.GetAttributes()
			resource = &TraceResource{
				Service:     spanAttribute(attrs, "service.name"),
				Environment: spanAttribute(attrs, "deployment.environment.name"),
				AnchorID:    "trace-resource-" + id,
				Fields:      fields.FromResource(source, span.Resource.GetSchemaUrl()),
			}
			resources[span.Resource] = resource
			p.Resources = append(p.Resources, resource)
		}
		scope := scopes[span.Scope]
		if scope == nil {
			scope = &TraceScope{
				AnchorID: "trace-scope-" + id,
				Fields:   fields.FromScope(span.Scope.GetScope(), span.Scope.GetSchemaUrl()),
			}
			scopes[span.Scope] = scope
			p.Scopes = append(p.Scopes, scope)
		}
		details := SpanDetails{
			Record:     record,
			ID:         id,
			Parent:     SpanParent{ID: hex.EncodeToString(record.GetParentSpanId()), State: span.ParentState},
			Resource:   resource,
			Scope:      scope,
			Attributes: fields.FromAttributes(record.GetAttributes()),
		}
		bar := WaterfallBar{
			OffsetPercent: float64(record.GetStartTimeUnixNano()-origin) * 100 / float64(width),
			WidthPercent:  float64(details.DurationNS()) * 100 / float64(width),
		}
		p.Spans[i] = SpanRow{Span: details, Bar: bar}
	}
	return nil
}

func timelineTicks(duration uint64) [3]string {
	unit, suffix := spanDurationUnit(duration)
	extent := float64(duration) / float64(unit)
	format := func(value float64) string {
		rounded := math.Round(value*timelineTickScale) / timelineTickScale
		return strconv.FormatFloat(rounded, 'f', -1, 64) + " " + suffix
	}
	return [3]string{format(0), format(extent / timelineHalves), format(extent)}
}

func setSpanDepths(ctx context.Context, rows []SpanRow) error {
	byID := make(map[string]*SpanRow, len(rows))
	for i := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}

		byID[rows[i].Span.ID] = &rows[i]
		rows[i].Depth = -1
	}

	// Positions are one-based and only consulted while the row is unresolved.
	positions := make(map[*SpanRow]int, len(rows))
	var path []*SpanRow
	for i := range rows {
		if rows[i].Depth >= 0 {
			continue
		}
		path = path[:0]
		parent := &rows[i]
		for parent != nil && parent.Depth < 0 && positions[parent] == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}

			path = append(path, parent)
			positions[parent] = len(path)
			parent = byID[parent.Span.Parent.ID]
		}

		if err := resolveSpanPath(ctx, path, parent, positions[parent]); err != nil {
			return err
		}
	}

	return ctx.Err()
}

func resolveSpanPath(ctx context.Context, path []*SpanRow, parent *SpanRow, position int) error {
	depth, cycleStart := 0, len(path)
	if parent != nil {
		if parent.Depth >= 0 {
			depth = parent.Depth + 1
		} else {
			cycleStart = position - 1
			depth = len(path) - cycleStart
		}
	}

	for i, row := range slices.Backward(path) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if i >= cycleStart {
			// Every member has the other members as its distinct ancestors.
			row.Depth = len(path) - cycleStart - 1
		} else {
			row.Depth = depth
			depth++
		}
	}
	return nil
}
