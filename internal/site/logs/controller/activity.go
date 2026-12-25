package controller

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/internal/filter"
	"github.com/alexfalkowski/einblick/v2/internal/site/response"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/time"
)

// Activity serves a localized summary of the applied log search.
func (l *Logs) Activity(view *mvc.View) mvc.Controller[activity.Fragment] {
	return func(ctx context.Context) (*mvc.View, *activity.Fragment, error) {
		req := meta.Request(ctx)
		response.SetFragment(ctx, "logs-activity")

		if err := req.ParseForm(); err != nil {
			return nil, nil, queryError(req, errors.Join(query.ErrInvalidQuery, err))
		}

		search, err := filter.Parse(req.Form, time.Now(), l.config.RecentRange())
		if err != nil {
			return nil, nil, queryError(req, err)
		}

		buckets, err := l.repo.Activity(ctx, search.Query())
		if err != nil {
			return nil, nil, queryError(req, err)
		}

		return view, &activity.Fragment{Activity: activity.New(buckets, search.BucketURL), BucketLabel: "logs.activity_bucket"}, nil
	}
}
