package logs

import (
	v1 "github.com/alexfalkowski/einblick/v2/api/einblick/v1"
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/meta"
	logs "go.opentelemetry.io/proto/otlp/logs/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ListLogs returns a latest-first page of complete OTLP records. Required
// timestamps are validated before conversion; storage owns bounds and filters.
func (s *Service) ListLogs(ctx context.Context, req *v1.ListLogsRequest) (*v1.ListLogsResponse, error) {
	if err := req.GetStartTime().CheckValid(); err != nil {
		return nil, errors.Join(query.ErrInvalidQuery, err)
	}

	if err := req.GetEndTime().CheckValid(); err != nil {
		return nil, errors.Join(query.ErrInvalidQuery, err)
	}

	records, err := s.repo.List(ctx, storage.Query{
		StartTime: req.GetStartTime().AsTime(), EndTime: req.GetEndTime().AsTime(),
		Service: req.GetService(), Severity: req.GetSeverity(), Text: req.GetText(),
		TraceID: req.GetTraceId(), PageSize: int(req.GetPageSize()), PageToken: req.GetPageToken(),
	})
	if err != nil {
		return nil, err
	}

	resp := &v1.ListLogsResponse{
		Meta: meta.Strings(ctx), NextPageToken: records.NextPageToken,
		Logs: make([]*v1.Log, len(records.Logs)),
	}
	if records.RetentionStart.After(req.GetStartTime().AsTime()) {
		resp.EffectiveStartTime = timestamppb.New(records.RetentionStart)
	}
	for i, row := range records.Logs {
		log, err := storedLog(row)
		if err != nil {
			return nil, err
		}
		resp.Logs[i] = log
	}
	return resp, nil
}

func storedLog(row *storage.Log) (*v1.Log, error) {
	log := &v1.Log{
		Id: row.ID, EventTime: timestamppb.New(row.EventTime), ReceiveTime: timestamppb.New(row.ReceiveTime),
		Resource: &logs.ResourceLogs{}, Scope: &logs.ScopeLogs{}, Record: &logs.LogRecord{},
	}
	encoder := proto.NewJSON()

	if err := encoder.Decode(bytes.NewReader(row.Resource), log.GetResource()); err != nil {
		return nil, err
	}

	if err := encoder.Decode(bytes.NewReader(row.Scope), log.GetScope()); err != nil {
		return nil, err
	}

	if err := encoder.Decode(bytes.NewReader(row.Record), log.GetRecord()); err != nil {
		return nil, err
	}

	return log, nil
}
