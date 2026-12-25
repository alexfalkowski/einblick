package timerange

import (
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/net/url"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
)

const (
	quarterHour  = 15 * time.Minute
	threeHours   = 3 * time.Hour
	sixHours     = 6 * time.Hour
	twelveHours  = 12 * time.Hour
	day          = 24 * time.Hour
	threeDays    = 3 * day
	week         = 7 * day
	recentWindow = "recent"
	oneHour      = "1h"
)

// ErrInvalidDates identifies missing or malformed exact bounds.
var ErrInvalidDates = errors.New("could not read the submitted dates")

// Selection holds the exact query bounds and the preset to use for the next search.
type Selection struct {
	// StartTime is the inclusive bound in UTC.
	StartTime time.Time

	// EndTime is the exclusive bound in UTC.
	EndTime time.Time

	// SearchWindow is the preset to submit with the next search. An empty value keeps the exact bounds on form submission.
	SearchWindow string
}

// Navigation carries the applied selection across query views.
type Navigation struct {
	// Metrics opens the dashboard for the applied interval and selectors.
	Metrics string
	// Logs opens the log view with the applied interval and service.
	Logs string
	// Traces opens the trace view with the applied interval and service.
	Traces string
	// Events opens deployment history with the applied interval and service.
	Events string
}

// SetExactBounds writes the exact interval to the URL values.
func (s Selection) SetExactBounds(values url.Values) {
	values.Set("start_time", s.StartTime.Format(time.RFC3339Nano))
	values.Set("end_time", s.EndTime.Format(time.RFC3339Nano))
}

// SetBounds preserves the displayed interval and rolling preset in an investigation link.
func (s Selection) SetBounds(values url.Values) {
	s.SetExactBounds(values)
	if !strings.IsEmpty(s.SearchWindow) {
		values.Set("search_window", s.SearchWindow)
	}
}

// Navigation links each view to the displayed interval and investigation selectors.
func (s Selection) Navigation(service, protocol, instance string) Navigation {
	values := url.Values{}
	s.SetBounds(values)

	for name, value := range map[string]string{"service": service, "protocol": protocol, "instance": instance} {
		if !strings.IsEmpty(value) {
			values.Set(name, value)
		}
	}

	params := values.Encode()
	values.Del("protocol")
	values.Del("instance")

	return Navigation{
		Metrics: strings.Concat("/metrics?", params),
		Logs:    strings.Concat("/logs?", params),
		Traces:  strings.Concat("/traces?", params),
		Events:  strings.Concat("/events?", values.Encode()),
	}
}

// Preset is an available duration in the browser's time picker.
type Preset struct {
	// Value is the duration submitted by the browser.
	Value string

	// LabelKey identifies the localized label for a preset without a displayed duration.
	LabelKey string

	duration time.Duration
}

var presets = []Preset{
	{Value: "15m", duration: quarterHour},
	{Value: oneHour, duration: time.Hour},
	{Value: "3h", duration: threeHours},
	{Value: "6h", duration: sixHours},
	{Value: "12h", duration: twelveHours},
	{Value: "24h", duration: day},
	{Value: "3d", duration: threeDays},
	{Value: "7d", duration: week},
}

// Resolve applies a supported window against now or reads an exact RFC 3339 interval.
// A supplied window takes precedence over exact bounds. With neither, Resolve uses the default window.
// The query repository validates whether the resulting exact bounds are usable for its data.
func Resolve(values url.Values, now time.Time, maxRange time.Duration) (Selection, error) {
	window := values.Get("window")
	if strings.IsEmpty(window) {
		if values.Has("start_time") || values.Has("end_time") {
			return exactSelection(values.Get("start_time"), values.Get("end_time"))
		}
		return Default(now, maxRange), nil
	}

	duration := Duration(window, maxRange)
	if duration == 0 {
		return Selection{}, errors.New("unsupported time window")
	}
	return rollingSelection(window, duration, now), nil
}

// Default returns the rolling interval used when no time controls were submitted.
func Default(now time.Time, maxRange time.Duration) Selection {
	window := defaultWindow(maxRange)
	return rollingSelection(window, Duration(window, maxRange), now)
}

func rollingSelection(window string, duration time.Duration, now time.Time) Selection {
	end := now.UTC()
	requestedStart := end.Add(-duration.Duration())
	epoch := time.Unix(0).UTC()

	var start time.Time
	if requestedStart.Before(epoch) {
		start = epoch
	} else {
		start = requestedStart
	}

	return Selection{StartTime: start, EndTime: end, SearchWindow: window}
}

// ReloadWindow returns the preset for the address bar. An exact selection without
// a preset reloads with the default rolling window.
func (s Selection) ReloadWindow(maxRange time.Duration) string {
	if strings.IsEmpty(s.SearchWindow) {
		return defaultWindow(maxRange)
	}
	return s.SearchWindow
}

// Presets returns the available time picker presets and the value to highlight.
func (s Selection) Presets(maxRange time.Duration) ([]Preset, string) {
	var applied time.Duration
	if !strings.IsEmpty(s.SearchWindow) {
		applied = time.Duration(s.EndTime.Sub(s.StartTime))
	}

	options := make([]Preset, 0, len(presets))
	selected := strings.Empty
	for _, preset := range presets {
		if preset.duration <= maxRange {
			options = append(options, preset)
			if preset.duration == applied {
				selected = preset.Value
			}
		}
	}

	if len(options) == 0 {
		options = append(options, Preset{Value: recentWindow, LabelKey: "time_range.recent", duration: maxRange})
		if applied == maxRange {
			selected = recentWindow
		}
	}
	return options, selected
}

// Duration returns the preset's duration within maxRange. Zero denotes an unsupported preset.
func Duration(window string, maxRange time.Duration) time.Duration {
	if window == recentWindow {
		return maxRange
	}
	for _, preset := range presets {
		if preset.Value == window && preset.duration <= maxRange {
			return preset.duration
		}
	}
	return 0
}

func defaultWindow(maxRange time.Duration) string {
	if maxRange >= time.Hour {
		return oneHour
	}
	return recentWindow
}

func exactSelection(startText, endText string) (Selection, error) {
	var start, end time.Time
	if err := start.UnmarshalText([]byte(startText)); err != nil {
		return Selection{}, errors.Join(ErrInvalidDates, err)
	}
	if err := end.UnmarshalText([]byte(endText)); err != nil {
		return Selection{}, errors.Join(ErrInvalidDates, err)
	}

	return Selection{StartTime: start.UTC(), EndTime: end.UTC()}, nil
}
