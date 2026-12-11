package controller

import (
	"cmp"

	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/site/errors"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/internal/filter"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/model"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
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
	config   *query.Config
	repo     storage.Repository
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

		formErr := req.ParseForm()
		now := time.Now()
		filters, err := o.filters(req.Form, now)
		service := o.services.Service(filters.Service)
		dashboard := model.NewDashboard(filters, o.services, service, o.config.RetentionStart(now))
		if err := cmp.Or(formErr, err); err != nil {
			return view, dashboard, status.BadRequestError(err)
		}

		var readings *storage.ServiceMetrics
		if service != nil {
			readings, err = o.repo.ServiceMetrics(ctx, filters.Query(service))
			if err != nil {
				return view, dashboard, errors.QueryError(err)
			}
		}
		dashboard.SetMetrics(readings)

		if partial && req.Header.Get("Hx-Request") == "true" {
			res.Header().Set("Hx-Push-Url", dashboard.Filters.ReloadURL())
		}

		return view, dashboard, nil
	}
}

func (o *Metrics) filters(form url.Values, now time.Time) (filter.Selection, error) {
	maxRange := o.config.RecentRange()
	selection, exact, err := timerange.ResolveForm(metricBounds(form), strings.Empty, now, maxRange)
	if err != nil {
		selection = timerange.Default(now, maxRange)
	}

	protocol := form.Get("protocol")
	if !query.IsProtocolValid(protocol) {
		protocol = strings.Empty
		err = cmp.Or(err, query.ErrInvalidQuery)
	}
	return filter.New(selection, exact, maxRange, o.selectedService(form), protocol, form.Get("instance")), err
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
