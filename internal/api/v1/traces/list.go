package traces

import (
	v1 "github.com/alexfalkowski/einblick/v2/api/einblick/v1"
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/meta"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ListTraces returns a summary of the latest matching span for each trace.
func (s *Service) ListTraces(ctx context.Context, req *v1.ListTracesRequest) (*v1.ListTracesResponse, error) {
	paging, err := pageQuery(req)
	if err != nil {
		return nil, err
	}

	var status string
	if req.Status != nil {
		status = req.GetStatus().String()
	} else {
		status = strings.Empty
	}

	duration, err := minimumNanoseconds(req.GetMinDuration())
	if err != nil {
		return nil, err
	}

	page, err := s.repo.List(ctx, storage.Search{
		PageQuery: paging, Service: req.GetService(), Operation: req.GetOperation(),
		MinDurationNS: duration, Status: status,
	})
	if err != nil {
		return nil, err
	}

	resp := &v1.ListTracesResponse{
		Meta: meta.Strings(ctx), NextPageToken: page.NextPageToken,
		EffectiveStartTime: effectiveStart(paging.StartTime, page.RetentionStart),
		Traces:             make([]*v1.TraceSummary, len(page.Rows)),
	}
	for i, row := range page.Rows {
		resp.Traces[i] = &v1.TraceSummary{
			TraceId: row.TraceID, Service: row.Service, Operation: row.Operation, Scope: row.Scope,
			Status: row.Status, StartTime: timestamppb.New(row.StartTime), Duration: spanDuration(row.DurationNS),
		}
	}
	return resp, nil
}

func pageQuery(req *v1.ListTracesRequest) (storage.PageQuery, error) {
	if err := req.GetStartTime().CheckValid(); err != nil {
		return storage.PageQuery{}, errors.Join(query.ErrInvalidQuery, err)
	}

	if err := req.GetEndTime().CheckValid(); err != nil {
		return storage.PageQuery{}, errors.Join(query.ErrInvalidQuery, err)
	}

	return storage.PageQuery{
		StartTime: req.GetStartTime().AsTime(), EndTime: req.GetEndTime().AsTime(),
		PageSize: int(req.GetPageSize()), PageToken: req.GetPageToken(),
	}, nil
}

func effectiveStart(start, cutoff time.Time) *timestamppb.Timestamp {
	if cutoff.After(start) {
		return timestamppb.New(cutoff)
	}
	return nil
}
