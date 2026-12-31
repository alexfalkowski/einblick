package service

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/service"
	"github.com/alexfalkowski/go-service/v4/database/sql"
)

func (w *queryWindow) readRuntime(rows *sql.Rows, first *servicePoint, runtime *service.Runtime) (*servicePoint, error) {
	group := instrumentGroup{values: service.NewRuntimeAggregation(w.Window, first.name)}
	next, err := group.read(rows, first)
	if err != nil {
		return nil, err
	}
	runtime.Add(first.name, group.values, group.streams)
	return next, nil
}
