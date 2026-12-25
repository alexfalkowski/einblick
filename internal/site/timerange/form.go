package timerange

import (
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/net/url"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
)

// Controls holds the applied interval and the values displayed in the time picker.
type Controls struct {
	// Selection holds the exact query bounds and applied preset.
	Selection
	// SelectedWindow identifies the highlighted preset, or is empty for Custom dates.
	SelectedWindow string
	// RecentWindow is the preset submitted by Search outside Custom mode.
	RecentWindow string
	// Windows lists the presets allowed by the configured search limit.
	Windows []Preset
	// KeepExactBounds displays the Custom picker for a fixed interval.
	KeepExactBounds bool
}

// Controls presents the applied selection and the presets allowed by the search limit.
func (s Selection) Controls(keepExactBounds bool, maxRange time.Duration) Controls {
	windows, selected := s.Presets(maxRange)
	return Controls{
		Selection: s, Windows: windows, SelectedWindow: selected,
		RecentWindow: s.SearchWindow, KeepExactBounds: keepExactBounds,
	}
}

// ResolveForm resolves the time controls for a browser search or continuation.
// It retains the applied preset on continuation and reports whether reload keeps the exact bounds.
func ResolveForm(form url.Values, token string, now time.Time, maxRange time.Duration) (Selection, bool, error) {
	selection, err := resolveTime(form, token, now, maxRange)
	if err != nil {
		return Selection{}, false, err
	}
	if !strings.IsEmpty(selection.SearchWindow) {
		return selection, false, nil
	}
	if submittedDates(form) {
		if selection.EndTime.After(now) && !keepsAppliedDates(form, selection) {
			return Selection{}, false, ErrInvalidDates
		}
		return selection, true, nil
	}
	preset := form.Get("search_window")
	if Duration(preset, maxRange) != 0 {
		selection.SearchWindow = preset
	}
	return selection, strings.IsEmpty(selection.SearchWindow), nil
}

// ResolveLookup fixes the background interval for a retained trace. Native lookup
// links carry the displayed bounds alongside the Search button's rolling preset.
func ResolveLookup(form url.Values, now time.Time, maxRange time.Duration) (Selection, error) {
	if form.Has("start_time") || form.Has("end_time") {
		return exactSelection(form.Get("start_time"), form.Get("end_time"))
	}
	// A saved preset can outlive the installation's search limit. Resolve its
	// original interval so the background search can report the range error.
	for _, preset := range presets {
		if preset.Value == form.Get("window") {
			maxRange = max(maxRange, preset.duration)
			break
		}
	}
	return Resolve(form, now, maxRange)
}

func resolveTime(form url.Values, token string, now time.Time, maxRange time.Duration) (Selection, error) {
	hasWindow := !strings.IsEmpty(form.Get("window"))
	hasCursor := !strings.IsEmpty(token)
	switch {
	case hasWindow && hasCursor:
		return Selection{}, errors.New("a rolling time window cannot continue a page")
	case !hasWindow && submittedDates(form):
		return pickerSelection(form)
	case hasCursor && !form.Has("start_time") && !form.Has("end_time"):
		return Selection{}, ErrInvalidDates
	default:
		return Resolve(form, now, maxRange)
	}
}

func keepsAppliedDates(form url.Values, selection Selection) bool {
	return strings.IsEmpty(form.Get("search_window")) &&
		selection.StartTime.Format(time.RFC3339Nano) == form.Get("start_time") &&
		selection.EndTime.Format(time.RFC3339Nano) == form.Get("end_time")
}

func submittedDates(form url.Values) bool {
	return form.Has("start_utc") || form.Has("end_utc")
}

func pickerSelection(form url.Values) (Selection, error) {
	start, err := parsePickerBound(form.Get("start_time"), form.Get("start_utc"), form.Get("rendered_start_utc"))
	if err != nil {
		return Selection{}, errors.Join(ErrInvalidDates, err)
	}

	end, err := parsePickerBound(form.Get("end_time"), form.Get("end_utc"), form.Get("rendered_end_utc"))
	if err != nil {
		return Selection{}, errors.Join(ErrInvalidDates, err)
	}

	return Selection{StartTime: start, EndTime: end}, nil
}

func parsePickerBound(exactText, pickerText, renderedText string) (time.Time, error) {
	var exactTime time.Time
	if err := exactTime.UnmarshalText([]byte(exactText)); err != nil {
		return time.Time{}, err
	}

	// A native datetime-local control omits seconds when they are zero.
	if len(pickerText) == len("2006-01-02T15:04") {
		pickerText += ":00"
	}

	var pickerTime time.Time
	if err := pickerTime.UnmarshalText([]byte(pickerText + "Z")); err != nil {
		return time.Time{}, err
	}

	// Keep the saved bound when the field still shows its rendered value.
	if pickerText == renderedText || pickerTime.Equal(exactTime.Truncate(time.Second.Duration())) {
		return exactTime.UTC(), nil
	}
	return pickerTime, nil
}
