package controller

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/model"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Activity serves a localized summary of the applied trace search.
func (t *Traces) Activity(view, errorView *mvc.View) mvc.Controller[activity.Fragment] {
	return func(ctx context.Context) (*mvc.View, *activity.Fragment, error) {
		req, res := meta.Request(ctx), meta.Response(ctx)
		res.Header().Set("Cache-Control", "no-store")
		res.Header().Set("Einblick-View", "traces-activity")

		if err := req.ParseForm(); err != nil {
			return errorView, nil, queryError(errors.Join(query.ErrInvalidQuery, err))
		}

		filters, err := model.ParseFilters(req.Form, time.Now(), t.maxRange)
		if err != nil {
			return errorView, nil, queryError(err)
		}
		if !strings.IsEmpty(filters.TraceID) {
			return errorView, nil, queryError(query.ErrInvalidQuery)
		}

		buckets, err := t.repo.Activity(ctx, filters.Search)
		if err != nil {
			return errorView, nil, queryError(err)
		}

		return view, &activity.Fragment{Activity: activity.New(buckets), BucketLabel: "traces.activity_bucket"}, nil
	}
}
