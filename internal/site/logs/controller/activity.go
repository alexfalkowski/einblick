package controller

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/query"
	database "github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Activity serves a localized summary of the applied log search.
func (l *Logs) Activity(view *mvc.View) mvc.Controller[activity.Fragment] {
	return func(ctx context.Context) (*mvc.View, *activity.Fragment, error) {
		req, res := meta.Request(ctx), meta.Response(ctx)
		res.Header().Set("Cache-Control", "no-store")
		res.Header().Set("Einblick-View", "logs-activity")

		if err := req.ParseForm(); err != nil {
			return nil, nil, queryError(req, errors.Join(database.ErrInvalidQuery, err))
		}

		search, err := query.Parse(req.Form, time.Now(), l.config.RecentRange())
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
