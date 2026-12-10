package controller

import (
	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/model"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/query"
	database "github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewLogs creates the controller shared by the log routes.
func NewLogs(repo storage.Repository, cfg *database.Config, configured services.Config) *Logs {
	return &Logs{
		config: cfg, repo: repo, services: configured.IDs(),
	}
}

// Logs serves log results and activity using shared query dependencies.
type Logs struct {
	config   *database.Config
	repo     storage.Repository
	services []string
}

// Controller binds a full or partial logs view.
func (l *Logs) Controller(view *mvc.View) mvc.Controller[model.LogPage] {
	return func(ctx context.Context) (*mvc.View, *model.LogPage, error) {
		req, res := meta.Request(ctx), meta.Response(ctx)
		res.Header().Set("Cache-Control", "no-store")
		partial := req.Method == http.MethodPut
		if partial {
			res.Header().Set("Einblick-View", "logs-results")
		}

		formErr := req.ParseForm()
		now, maxRange := time.Now(), l.config.RecentRange()
		search, err := query.Parse(req.Form, now, maxRange)
		page := model.NewLogPage(search, l.services, l.config.RetentionStart(now), maxRange)
		if formErr != nil {
			return view, page, queryError(req, errors.Join(database.ErrInvalidQuery, formErr))
		}
		if err != nil {
			return view, page, queryError(req, err)
		}

		if err := l.readLogs(ctx, page, search.Query(), partial); err != nil {
			return view, page, queryError(req, err)
		}

		if partial && req.Header.Get("Hx-Request") == "true" {
			res.Header().Set("Hx-Push-Url", page.QueryURL)
		}

		return view, page, nil
	}
}

func (l *Logs) readLogs(ctx context.Context, page *model.LogPage, filters storage.Query, partial bool) error {
	filters.IncludeInstanceIDs = true
	var (
		records *storage.LogRecords
		buckets *database.Activity
		err     error
	)
	if !partial || strings.IsEmpty(filters.PageToken) {
		records, buckets, err = l.repo.ListWithActivity(ctx, filters)
	} else {
		records, err = l.repo.List(ctx, filters)
	}
	if err != nil {
		return err
	}
	return page.SetResults(ctx, records, buckets)
}
