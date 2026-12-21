package controller

import (
	"github.com/alexfalkowski/einblick/v3/internal/site/activity"
	siteerrors "github.com/alexfalkowski/einblick/v3/internal/site/errors"
	"github.com/alexfalkowski/einblick/v3/internal/site/response"
	"github.com/alexfalkowski/einblick/v3/internal/site/traces/internal/filter"
	"github.com/alexfalkowski/einblick/v3/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Activity serves a localized summary of the applied trace search.
func (t *Traces) Activity(view *mvc.View) mvc.Controller[activity.Fragment] {
	return func(ctx context.Context) (*mvc.View, *activity.Fragment, error) {
		req := meta.Request(ctx)
		response.SetFragment(ctx, "traces-activity")

		if err := req.ParseForm(); err != nil {
			return nil, nil, siteerrors.QueryError(errors.Join(query.ErrInvalidQuery, err))
		}

		search, err := filter.Parse(req.Form, time.Now(), t.config.RecentRange())
		if err != nil {
			return nil, nil, siteerrors.QueryError(err)
		}
		if !strings.IsEmpty(search.TraceID) {
			return nil, nil, siteerrors.QueryError(query.ErrInvalidQuery)
		}

		buckets, err := t.repo.Activity(ctx, search.Query())
		if err != nil {
			return nil, nil, siteerrors.QueryError(err)
		}

		return view, &activity.Fragment{Activity: activity.New(buckets, search.BucketURL), BucketLabel: "traces.activity_bucket"}, nil
	}
}
