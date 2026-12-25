package ingest

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/otlp"
	"github.com/alexfalkowski/go-service/v4/context"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// exportHeaders groups the headers referenced by newly inserted points.
type exportHeaders struct {
	resources   headerBatch[*resourceHeader]
	scopes      headerBatch[*scopeHeader]
	descriptors headerBatch[*metricHeader]

	// ids holds the destination of each generated ID in allocation order.
	ids []*int64
}

func collectHeaders(pointHeaders []*metricHeader) exportHeaders {
	var headers exportHeaders
	seen := make(map[*int64]bool)
	include := func(id *int64) bool {
		if seen[id] {
			return false
		}
		seen[id] = true
		headers.ids = append(headers.ids, id)
		return true
	}

	for _, descriptor := range pointHeaders {
		if !include(&descriptor.id) {
			continue
		}
		headers.descriptors = append(headers.descriptors, descriptor)
		scope := descriptor.scope
		if !include(&scope.id) {
			continue
		}
		headers.scopes = append(headers.scopes, scope)
		resource := scope.resource
		if include(&resource.id) {
			headers.resources = append(headers.resources, resource)
		}
	}
	return headers
}

func (b *exportTx) storeHeaders(ctx context.Context, pointHeaders []*metricHeader) ([]int64, error) {
	headers := collectHeaders(pointHeaders)
	if err := b.assignHeaderIDs(ctx, headers.ids); err != nil {
		return nil, err
	}
	if err := headers.resources.insert(ctx, b, "queries/insert_resource.sql"); err != nil {
		return nil, err
	}
	if err := headers.scopes.insert(ctx, b, "queries/insert_scope.sql"); err != nil {
		return nil, err
	}
	if err := headers.descriptors.insert(ctx, b, "queries/insert_descriptor.sql"); err != nil {
		return nil, err
	}

	pointDescriptors := make([]int64, len(pointHeaders))
	for i, header := range pointHeaders {
		pointDescriptors[i] = header.id
	}
	return pointDescriptors, nil
}

func (b *exportTx) assignHeaderIDs(ctx context.Context, ids []*int64) error {
	statement := b.writer.statements.MustLookup("queries/allocate_header_ids.sql")
	rows, err := b.tx.QueryContext(ctx, statement, len(ids))
	if err != nil {
		return err
	}
	defer rows.Close()

	// Match each generated ID to its header by ordinal, independent of result order.
	for rows.Next() {
		var (
			ordinal int
			id      int64
		)
		if err := rows.Scan(&ordinal, &id); err != nil {
			return err
		}
		*ids[ordinal] = id
	}
	return rows.Err()
}

type headerBatch[T interface {
	row() (map[string]any, error)
}] []T

func (headers headerBatch[T]) insert(ctx context.Context, batch *exportTx, statement string) error {
	rows := make([]map[string]any, len(headers))
	for i, header := range headers {
		if err := ctx.Err(); err != nil {
			return err
		}
		row, err := header.row()
		if err != nil {
			return err
		}
		rows[i] = row
	}
	_, err := batch.tx.ExecContext(ctx, batch.writer.statements.MustLookup(statement), rows)
	return err
}

func (r *resourceHeader) row() (map[string]any, error) {
	header := &metrics.ResourceMetrics{Resource: r.group.GetResource(), SchemaUrl: r.group.GetSchemaUrl()}
	content, err := encodeJSON(header)
	if err != nil {
		return nil, err
	}
	attrs := header.GetResource().GetAttributes()
	return map[string]any{
		"id":                  r.id,
		"service_name":        otlp.StringAttribute(attrs, "service.name"),
		"service_instance_id": otlp.StringAttribute(attrs, "service.instance.id"),
		"content":             content,
	}, nil
}

func (s *scopeHeader) row() (map[string]any, error) {
	header := &metrics.ScopeMetrics{Scope: s.group.GetScope(), SchemaUrl: s.group.GetSchemaUrl()}
	content, err := encodeJSON(header)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id":            s.id,
		"resource_id":   s.resource.id,
		"scope_name":    header.GetScope().GetName(),
		"scope_version": header.GetScope().GetVersion(),
		"content":       content,
	}, nil
}

func (m *metricHeader) row() (map[string]any, error) {
	descriptor := m.descriptor()
	content, err := encodeJSON(descriptor)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id":                      m.id,
		"scope_id":                m.scope.id,
		"metric_name":             descriptor.GetName(),
		"metric_unit":             descriptor.GetUnit(),
		"metric_kind":             m.kind,
		"aggregation_temporality": int32(m.temporality),
		"is_monotonic":            m.monotonic,
		"content":                 content,
	}, nil
}
