package service

import "github.com/alexfalkowski/einblick/v2/internal/metrics/storage"

func serviceProfile() []map[string]any {
	instruments := storage.ServiceProfile()
	rows := make([]map[string]any, len(instruments))
	for i, instrument := range instruments {
		rows[i] = map[string]any{
			"metric_name":            instrument.Name,
			"metric_unit":            instrument.Unit,
			"metric_kind":            instrument.Kind,
			"scope_name":             instrument.ScopeName,
			"series_group":           string(instrument.Group),
			"instrument_measurement": string(instrument.Measurement),
			"server_transport":       instrument.ServerTransport,
			"uses_lookback":          instrument.UsesLookback,
		}
		if instrument.Monotonic != nil {
			rows[i]["is_monotonic"] = *instrument.Monotonic
		}
	}
	return rows
}
