package traces

import (
	v1 "github.com/alexfalkowski/einblick/v2/api/einblick/v1"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/meta"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

// GetTrace returns retained spans across services, ordered by start time within each resource and scope.
func (s *Service) GetTrace(ctx context.Context, req *v1.GetTraceRequest) (*v1.GetTraceResponse, error) {
	result, err := s.repo.Get(ctx, req.GetTraceId())
	if err != nil {
		return nil, err
	}

	type resourceGroup struct {
		resource *v1.TraceResource
		scopes   map[*trace.ScopeSpans]*v1.TraceScope
	}

	resp := &v1.GetTraceResponse{Meta: meta.Strings(ctx)}
	groups := make(map[*trace.ResourceSpans]resourceGroup)
	for _, span := range result.Spans {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		group, ok := groups[span.Resource]
		if !ok {
			group = resourceGroup{
				resource: &v1.TraceResource{Resource: span.Resource.GetResource(), SchemaUrl: span.Resource.GetSchemaUrl()},
				scopes:   make(map[*trace.ScopeSpans]*v1.TraceScope),
			}
			groups[span.Resource] = group
			resp.Resources = append(resp.Resources, group.resource)
		}
		scope := group.scopes[span.Scope]
		if scope == nil {
			scope = &v1.TraceScope{Scope: span.Scope.GetScope(), SchemaUrl: span.Scope.GetSchemaUrl()}
			group.scopes[span.Scope] = scope
			group.resource.Scopes = append(group.resource.Scopes, scope)
		}
		scope.Spans = append(scope.Spans, &v1.TraceSpan{Record: span.Record, ParentState: parentState(span.ParentState)})
	}
	return resp, nil
}

func parentState(state storage.ParentState) v1.TraceSpan_ParentState {
	switch state {
	case storage.ParentRoot:
		return v1.TraceSpan_PARENT_STATE_ROOT
	case storage.ParentPresent:
		return v1.TraceSpan_PARENT_STATE_PRESENT
	case storage.ParentMissing:
		return v1.TraceSpan_PARENT_STATE_MISSING
	default:
		return v1.TraceSpan_PARENT_STATE_UNSPECIFIED
	}
}
