package controller

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/model"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
	"github.com/alexfalkowski/go-service/v3/net/url"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewMetrics creates the controller shared by the Metrics routes.
func NewMetrics(repo storage.Repository, cfg *query.Config, configured services.Config) *Metrics {
	return &Metrics{repo: repo, services: configured, maxRange: cfg.RecentRange()}
}

// Metrics queries the configured service's standard metric panels.
type Metrics struct {
	// repo reads the dashboard's native metric buckets.
	repo storage.Repository
	// services supplies the available dashboards in display order.
	services services.Config
	// maxRange bounds the browser time presets.
	maxRange time.Duration
}

// Controller renders the full page or the results fragment for one selection.
func (o *Metrics) Controller(view, errorView *mvc.View) mvc.Controller[model.Results] {
	return func(ctx context.Context) (*mvc.View, *model.Results, error) {
		req, res := meta.Request(ctx), meta.Response(ctx)
		res.Header().Set("Cache-Control", "no-store")
		if req.Method == http.MethodPut {
			res.Header().Set("Einblick-View", "metrics-results")
		}
		if err := req.ParseForm(); err != nil {
			return errorView, nil, status.BadRequestError(err)
		}
		results, err := o.read(ctx, req.Form)
		if err != nil {
			return errorView, nil, err
		}
		if req.Method == http.MethodPut && req.Header.Get("Hx-Request") == "true" {
			res.Header().Set("Hx-Push-Url", results.Filters.ReloadURL())
		}
		return view, results, nil
	}
}

func (o *Metrics) read(ctx context.Context, form url.Values) (*model.Results, error) {
	bounds := form
	if form.Has("bucket") {
		start, end, _ := strings.Cut(form.Get("bucket"), "/")
		bounds = url.Values{"start_time": {start}, "end_time": {end}}
	}
	selection, keepExactBounds, err := timerange.ResolveForm(bounds, strings.Empty, time.Now(), o.maxRange)
	if err != nil {
		return nil, status.BadRequestError(err)
	}

	id := form.Get("service")
	if strings.IsEmpty(id) && len(o.services) > 0 {
		id = o.services[0].ID
	}

	filters := model.NewFilters(selection, keepExactBounds, o.maxRange, id, form.Get("instance"))
	results := model.NewResults(filters, o.services)
	if strings.IsEmpty(id) {
		return results, nil
	}

	service := o.services.Service(id)
	if service == nil {
		return nil, status.Error(http.StatusNotFound, "metrics.unknown_service")
	}

	readings, err := o.repo.ServiceMetrics(ctx, filters.Query(service))
	if err != nil {
		return nil, queryError(err)
	}

	results.SetMetrics(service, readings)
	return results, nil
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
