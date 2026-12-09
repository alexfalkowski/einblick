package controller

import (
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/model"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewTraces creates the controller shared by the trace routes.
func NewTraces(repo storage.Repository, cfg *query.Config, configured services.Config) *Traces {
	return &Traces{
		repo:              repo,
		services:          configured.IDs(),
		maxRange:          cfg.RecentRange(),
		activityTimeoutMS: cfg.Timeout.Duration().Milliseconds(),
	}
}

// Traces serves trace search and lookup using shared query dependencies.
type Traces struct {
	repo     storage.Repository
	services []string
	maxRange time.Duration
	// activityTimeoutMS bounds the standalone browser chart request.
	activityTimeoutMS int64
}

// Controller binds a full or partial traces view and its localized error view.
func (t *Traces) Controller(view, errorView *mvc.View) mvc.Controller[model.TracePage] {
	return func(ctx context.Context) (*mvc.View, *model.TracePage, error) {
		req, res := meta.Request(ctx), meta.Response(ctx)
		res.Header().Set("Cache-Control", "no-store")
		partial := req.Method == http.MethodPut
		if partial {
			res.Header().Set("Einblick-View", "traces-results")
		}

		if err := req.ParseForm(); err != nil {
			return errorView, nil, queryError(errors.Join(query.ErrInvalidQuery, err))
		}

		filters, err := model.ParseFilters(req.Form, time.Now(), t.maxRange)
		if err != nil {
			return errorView, nil, queryError(err)
		}

		var page *model.TracePage
		if partial {
			page, err = t.readTraces(ctx, filters)
		} else {
			page, err = t.readFullPage(ctx, filters)
		}
		if err != nil {
			return errorView, nil, queryError(err)
		}

		if partial && req.Header.Get("Hx-Request") == "true" {
			res.Header().Set("Hx-Push-Url", page.QueryURL)
		}
		page.Services = t.services
		page.ActivityTimeoutMS = t.activityTimeoutMS
		return view, page, nil
	}
}

func (t *Traces) readFullPage(ctx context.Context, filters model.Filters) (*model.TracePage, error) {
	if strings.IsEmpty(filters.TraceID) {
		return t.readSearch(ctx, filters)
	}

	selected, err := t.readTraces(ctx, filters)
	if err != nil {
		return nil, err
	}

	filters.TraceID, filters.PageToken = strings.Empty, strings.Empty
	page, err := t.readSearch(ctx, filters)
	if err != nil {
		// The trace ID lookup is independent of the saved search interval.
		var label string
		switch {
		case errors.Is(err, query.ErrTimeRangeTooWide):
			label = "logs.date_range_too_wide"
		case errors.Is(err, query.ErrExpiredRange):
			label = "traces.expired_range"
		default:
			return nil, err
		}

		summaries := &storage.TraceSummaries{RetentionStart: selected.RetentionStart}
		page = model.NewSearchPage(filters, summaries, t.maxRange)
		page.SearchErrorLabel = label
	}

	page.OpenTrace = selected
	return page, nil
}

func (t *Traces) readTraces(ctx context.Context, filters model.Filters) (*model.TracePage, error) {
	if strings.IsEmpty(filters.TraceID) {
		return t.readSearch(ctx, filters)
	}

	result, err := t.repo.Get(ctx, filters.TraceID)
	if err != nil {
		return nil, err
	}

	return model.NewLookupPage(ctx, filters, result)
}

func (t *Traces) readSearch(ctx context.Context, filters model.Filters) (*model.TracePage, error) {
	filters.IncludeInstanceIDs = true
	if meta.Request(ctx).Method == http.MethodPut && strings.IsEmpty(filters.PageToken) {
		summaries, buckets, err := t.repo.ListWithActivity(ctx, filters.Search)
		if err != nil {
			return nil, err
		}

		page := model.NewSearchPage(filters, summaries, t.maxRange)
		page.Activity = activity.New(buckets)

		return page, nil
	}

	summaries, err := t.repo.List(ctx, filters.Search)
	if err != nil {
		return nil, err
	}

	return model.NewSearchPage(filters, summaries, t.maxRange), nil
}

func queryError(err error) error {
	switch {
	case errors.Is(err, query.ErrExpiredRange):
		return status.SafeError(http.StatusGone, err)
	case errors.Is(err, query.ErrInvalidQuery):
		return status.SafeError(http.StatusBadRequest, err)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	default:
		return status.ServiceUnavailableError(err)
	}
}
