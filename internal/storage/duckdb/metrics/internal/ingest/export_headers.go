package ingest

import (
	"github.com/alexfalkowski/einblick/v3/internal/metrics/otlp"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/internal/protojson"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// headerKey compares the full stored message under its parent in this export.
// A stream identity alone omits fields such as description and metadata.
type headerKey struct {
	content string
	parent  int
}

type headerID struct {
	value    int64
	retained bool
}

// headerBatch uses one-based ordinals to reference parents without repeating
// their JSON for every child. Only unseen rows need a sequence ID and insert.
type headerBatch[T interface {
	columns(parentID int64) map[string]any
}] struct {
	indices  map[headerKey]int
	headers  []T
	contents []string
	parents  []int
	ids      []headerID
}

func (b *headerBatch[T]) include(h T, parent int, message proto.Message) (int, error) {
	content, err := protojson.Header(message)
	if err != nil {
		return 0, err
	}
	key := headerKey{content: content, parent: parent}
	if index := b.indices[key]; index != 0 {
		return index, nil
	}
	if b.indices == nil {
		b.indices = make(map[headerKey]int)
	}
	b.headers = append(b.headers, h)
	b.parents = append(b.parents, parent)
	b.contents = append(b.contents, content)
	b.ids = append(b.ids, headerID{})
	index := len(b.headers)
	b.indices[key] = index
	return index, nil
}

type exportHeaders struct {
	resources   headerBatch[*resourceHeader]
	scopes      headerBatch[*scopeHeader]
	descriptors headerBatch[*metricHeader]
}

func (h *exportHeaders) include(m *metricHeader) error {
	scope := m.scope
	resource := scope.resource
	var err error
	if resource.ordinal == 0 {
		group := resource.group
		message := &metrics.ResourceMetrics{Resource: group.GetResource(), SchemaUrl: group.GetSchemaUrl()}
		resource.ordinal, err = h.resources.include(resource, 0, message)
		if err != nil {
			return err
		}
	}
	if scope.ordinal == 0 {
		group := scope.group
		message := &metrics.ScopeMetrics{Scope: group.GetScope(), SchemaUrl: group.GetSchemaUrl()}
		scope.ordinal, err = h.scopes.include(scope, resource.ordinal, message)
		if err != nil {
			return err
		}
	}
	m.ordinal, err = h.descriptors.include(m, scope.ordinal, m.descriptor())
	return err
}

func (b *exportTx) storeHeaders(ctx context.Context, pointHeaders []*metricHeader) ([]int64, error) {
	var h exportHeaders
	for _, m := range pointHeaders {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if m.ordinal == 0 {
			if err := h.include(m); err != nil {
				return nil, err
			}
		}
	}
	if err := h.resolve(ctx, b); err != nil {
		return nil, err
	}
	if err := h.resources.insert(ctx, b, nil, "queries/insert_resource.sql"); err != nil {
		return nil, err
	}
	if err := h.scopes.insert(ctx, b, h.resources.ids, "queries/insert_scope.sql"); err != nil {
		return nil, err
	}
	if err := h.descriptors.insert(ctx, b, h.scopes.ids, "queries/insert_descriptor.sql"); err != nil {
		return nil, err
	}

	pointDescriptors := make([]int64, len(pointHeaders))
	for i, m := range pointHeaders {
		pointDescriptors[i] = h.descriptors.ids[m.ordinal-1].value
	}
	return pointDescriptors, nil
}

// resolve looks up all three levels together in the same snapshot as the point insert.
func (h *exportHeaders) resolve(ctx context.Context, b *exportTx) error {
	find := b.writer.statements.MustLookup("queries/find_headers.sql")
	rows, err := b.tx.QueryContext(ctx, find, h.descriptors.contents, h.descriptors.parents,
		h.scopes.contents, h.scopes.parents, h.resources.contents)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var i int
		var resource, scope, descriptor headerID
		err := rows.Scan(&i, &resource.value, &resource.retained, &scope.value, &scope.retained, &descriptor.value, &descriptor.retained)
		if err != nil {
			return err
		}
		scopeIndex := h.descriptors.parents[i] - 1
		resourceIndex := h.scopes.parents[scopeIndex] - 1
		h.resources.resolve(resourceIndex, resource)
		h.scopes.resolve(scopeIndex, scope)
		h.descriptors.resolve(i, descriptor)
	}
	return rows.Err()
}

// Concurrent first exports can both create a header. Reuse the oldest visible
// match and allocate a new row only when no matching path exists.
func (b *headerBatch[T]) resolve(i int, id headerID) {
	current := b.ids[i]
	if !current.retained || (id.retained && id.value < current.value) {
		b.ids[i] = id
	}
}

func (b *headerBatch[T]) insert(ctx context.Context, batch *exportTx, parents []headerID, statement string) error {
	var rows []map[string]any
	for i, id := range b.ids {
		if id.retained {
			continue
		}
		var parent int64
		if b.parents[i] != 0 {
			parent = parents[b.parents[i]-1].value
		}
		row := b.headers[i].columns(parent)
		row["id"], row["content"] = id.value, b.contents[i]
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil
	}
	_, err := batch.tx.ExecContext(ctx, batch.writer.statements.MustLookup(statement), rows)
	return err
}

func (r *resourceHeader) columns(_ int64) map[string]any {
	attrs := r.group.GetResource().GetAttributes()
	return map[string]any{
		"service_name":        otlp.StringAttribute(attrs, "service.name"),
		"service_instance_id": otlp.StringAttribute(attrs, "service.instance.id"),
	}
}

func (s *scopeHeader) columns(parentID int64) map[string]any {
	return map[string]any{
		"resource_id":   parentID,
		"scope_name":    s.group.GetScope().GetName(),
		"scope_version": s.group.GetScope().GetVersion(),
	}
}

func (m *metricHeader) columns(parentID int64) map[string]any {
	return map[string]any{
		"scope_id":                parentID,
		"metric_name":             m.metric.GetName(),
		"metric_unit":             m.metric.GetUnit(),
		"metric_kind":             m.kind,
		"aggregation_temporality": int32(m.temporality),
		"is_monotonic":            m.monotonic,
	}
}
