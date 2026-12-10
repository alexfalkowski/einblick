package controller

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/model"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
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
	return &Metrics{repo: repo, services: configured, config: cfg}
}

// Metrics queries the configured service's standard metric panels.
type Metrics struct {
	// config supplies the limits and retention cutoff for the time picker.
	config *query.Config
	repo   storage.Repository
	// services supplies the available dashboards in display order.
	services services.Config
}

// Controller renders the full page or the results fragment for one selection.
func (o *Metrics) Controller(view *mvc.View) mvc.Controller[model.Dashboard] {
	return func(ctx context.Context) (*mvc.View, *model.Dashboard, error) {
		req, res := meta.Request(ctx), meta.Response(ctx)
		res.Header().Set("Cache-Control", "no-store")
		partial := req.Method == http.MethodPut
		if partial {
			res.Header().Set("Einblick-View", "metrics-results")
		}

		if err := req.ParseForm(); err != nil {
			return nil, nil, status.BadRequestError(err)
		}

		dashboard, err := o.read(ctx, req.Form)
		if err != nil {
			return nil, nil, err
		}

		if partial && req.Header.Get("Hx-Request") == "true" {
			res.Header().Set("Hx-Push-Url", dashboard.Filters.ReloadURL())
		}

		return view, dashboard, nil
	}
}

// TimeoutPage builds the dashboard controls and empty charts after a deadline.
func (o *Metrics) TimeoutPage(form url.Values) *model.Dashboard {
	now := time.Now()

	maxRange := o.config.RecentRange()
	selection, exact, err := timerange.ResolveForm(metricBounds(form), strings.Empty, now, maxRange)
	if err != nil {
		selection = timerange.Default(now, maxRange)
	}
	protocol := form.Get("protocol")
	if !query.IsProtocolValid(protocol) {
		protocol = strings.Empty
	}
	filters := model.NewFilters(selection, exact, maxRange, o.selectedService(form), protocol, form.Get("instance"))

	dashboard := model.NewDashboard(filters, o.services, nil)
	dashboard.SetTimeout(o.services.Service(filters.Service), o.config.RetentionStart(now))
	return dashboard
}

func (o *Metrics) read(ctx context.Context, form url.Values) (*model.Dashboard, error) {
	now := time.Now()
	filters, err := o.filters(form, now)
	if err != nil {
		return nil, err
	}
	service := o.services.Service(filters.Service)
	if service != nil {
		readings, err := o.repo.ServiceMetrics(ctx, filters.Query(service))
		if err != nil {
			return nil, queryError(err)
		}

		dashboard := model.NewDashboard(filters, o.services, readings.InstanceIDs)
		dashboard.SetMetrics(service, readings)

		return dashboard, nil
	}

	dashboard := model.NewDashboard(filters, o.services, nil)
	dashboard.RetentionStart = o.config.RetentionStart(now)

	return dashboard, nil
}

func (o *Metrics) filters(form url.Values, now time.Time) (model.Filters, error) {
	maxRange := o.config.RecentRange()
	selection, exact, err := timerange.ResolveForm(metricBounds(form), strings.Empty, now, maxRange)
	if err != nil {
		return model.Filters{}, status.BadRequestError(err)
	}
	protocol := form.Get("protocol")
	if !query.IsProtocolValid(protocol) {
		return model.Filters{}, status.BadRequestError(query.ErrInvalidQuery)
	}
	return model.NewFilters(selection, exact, maxRange, o.selectedService(form), protocol, form.Get("instance")), nil
}

func (o *Metrics) selectedService(form url.Values) string {
	id := form.Get("service")
	if strings.IsEmpty(id) && len(o.services) > 0 {
		return o.services[0].ID
	}
	return id
}

func metricBounds(form url.Values) url.Values {
	if !form.Has("bucket") {
		return form
	}
	start, end, _ := strings.Cut(form.Get("bucket"), "/")
	return url.Values{"start_time": {start}, "end_time": {end}}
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
