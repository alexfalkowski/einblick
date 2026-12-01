package timerange

import (
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/url"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// ResolveForm resolves the time controls for a browser search or continuation.
// It retains the applied preset on continuation and the exact bounds for Custom.
func ResolveForm(form url.Values, token string, now time.Time, maxRange time.Duration) (Selection, bool, error) {
	selection, err := resolveTime(form, token, now, maxRange)
	if err != nil {
		return Selection{}, false, err
	}
	custom, err := customSelection(form, selection, now)
	if err != nil {
		return Selection{}, false, err
	}
	if !custom && strings.IsEmpty(selection.SearchWindow) {
		preset := form.Get("search_window")
		if Duration(preset, maxRange) != 0 {
			selection.SearchWindow = preset
		}
	}
	return selection, custom, nil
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

func customSelection(form url.Values, selection Selection, now time.Time) (bool, error) {
	if !strings.IsEmpty(form.Get("window")) {
		return false, nil
	}

	if !submittedDates(form) {
		// Chart selections, saved links and filter clearing keep the applied bounds.
		if form.Get("custom") != "1" {
			return false, nil
		}
		if !form.Has("start_time") {
			return false, ErrInvalidDates
		}
		return true, nil
	}

	if !keepsAppliedDates(form, selection) && selection.EndTime.After(now) {
		return false, ErrInvalidDates
	}
	return true, nil
}

func keepsAppliedDates(form url.Values, selection Selection) bool {
	return form.Get("custom") == "1" &&
		selection.StartTime.Format(time.RFC3339Nano) == form.Get("start_time") &&
		selection.EndTime.Format(time.RFC3339Nano) == form.Get("end_time")
}

func submittedDates(form url.Values) bool {
	return form.Has("start_utc") || form.Has("end_utc")
}

func pickerSelection(form url.Values) (Selection, error) {
	mode := form.Get("custom")
	if mode != "picker" && mode != "1" {
		return Selection{}, ErrInvalidDates
	}

	start, err := parsePickerBound(form.Get("start_time"), form.Get("start_utc"), form.Get("rendered_start_utc"))
	if err != nil {
		return Selection{}, errors.Join(ErrInvalidDates, err)
	}

	end, err := parsePickerBound(form.Get("end_time"), form.Get("end_utc"), strings.Empty)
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
