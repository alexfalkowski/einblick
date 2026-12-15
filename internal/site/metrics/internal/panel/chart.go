package panel

import (
	"math"
	"strconv"
	"unicode/utf8"

	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/internal/filter"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/number"
)

const (
	percentScale             = 100
	readingSignificantDigits = 4
)

var powerSeparator = strings.NewReplacer("×", " × ", "·", " × ")

// Chart presents one metric panel, with a shared time axis across all panels.
type Chart struct {
	// Label identifies the localized panel heading.
	Label string
	// Unit identifies the localized display unit.
	Unit string
	// Hint optionally identifies mode-specific tooltip text.
	Hint string
	// Start is the first time shown on the chart axis.
	Start time.Time
	// End is the last time shown on the chart axis.
	End time.Time
	// Series identifies the localized value labels in each bucket.
	Series []string
	// Buckets contains time-ordered values and coverage.
	Buckets []Bucket
	// Maximum optionally fixes the upper bound for the vertical scale.
	Maximum float64
	// Primary selects the featured series by its zero-based index.
	Primary int
}

func (chart *Chart) setHeights(bottom, top float64) {
	for _, bucket := range chart.Buckets {
		for i := range bucket.Values {
			value := &bucket.Values[i]
			value.Bottom = percentScale * ((min(0, value.Height) - bottom) / (top - bottom))
			value.Height = percentScale * (math.Abs(value.Height) / (top - bottom))
		}
	}
}

func buildChart(filters filter.Selection, chart Chart, count int, measure func(int) (storage.MetricBucket, []Value)) Chart {
	chart.Start, chart.End = filters.StartTime, filters.EndTime
	// Instruments without observations use the same retained time axis as their siblings.
	if count == 0 {
		periods := query.NewActivity(filters.StartTime, filters.EndTime).Buckets
		count = len(periods)
		measure = func(i int) (storage.MetricBucket, []Value) {
			period := periods[i]
			bucket := storage.MetricBucket{StartTime: period.StartTime, EndTime: period.EndTime, Coverage: storage.NoData}
			return bucket, make([]Value, max(1, len(chart.Series)))
		}
	}
	chart.Buckets = make([]Bucket, count)

	bottom, top := 0.0, chart.Maximum
	for i := range chart.Buckets {
		bucket, values := measure(i)
		for j := range values {
			if len(chart.Series) > 0 {
				values[j].Label = chart.Series[j]
			}
			top = max(top, values[j].Height)
			bottom = min(bottom, values[j].Height)
		}
		chart.Buckets[i] = Bucket{
			Start: bucket.StartTime, End: bucket.EndTime, Coverage: coverageLabel(bucket.Coverage), Values: values,
		}
		if strings.IsEmpty(filters.Instance) {
			chart.Buckets[i].URL = filters.BucketURL(bucket.StartTime, bucket.EndTime)
		}
	}
	if top > bottom {
		chart.setHeights(bottom, top)
	}
	if len(chart.Buckets) > 0 {
		chart.Start, chart.End = chart.Buckets[0].Start, chart.Buckets[len(chart.Buckets)-1].End
	}
	return chart
}

func buildSeriesChart(filters filter.Selection, chart Chart, series [][]storage.MetricBucket, factor float64) Chart {
	var periods []storage.MetricBucket
	for _, samples := range series {
		if len(samples) > 0 {
			periods = samples
			break
		}
	}

	// The repository supplies the same bucket boundaries for every series.
	return buildChart(filters, chart, len(periods), func(i int) (storage.MetricBucket, []Value) {
		period := periods[i]
		period.Coverage = storage.NoData
		values := make([]Value, len(series))
		var missingSample bool
		for j, samples := range series {
			if len(samples) == 0 {
				continue
			}
			if samples[i].Coverage == storage.NoData {
				missingSample = true
				continue
			}
			sample := samples[i]
			values[j] = chartValue(scale(sample.DoubleValue, factor))
			values[j].Coverage = coverageLabel(sample.Coverage)
			period.Coverage = period.Coverage.Merge(sample.Coverage)
		}
		if missingSample && period.Coverage == storage.Observed {
			period.Coverage = storage.Partial
		}
		return period, values
	})
}

// Bucket is one group of chart readings on the shared axis.
type Bucket struct {
	// Start is the inclusive displayed time in UTC.
	Start time.Time
	// End is the exclusive displayed time in UTC.
	End time.Time
	// URL narrows Metrics to this bucket when no instance filter is needed.
	URL string
	// Coverage identifies the localized coverage message, if any.
	Coverage string
	// Values contains available measurements in the chart's series order.
	Values []Value
}

// Labels formats each reading once for the popup, keyboard label and HTML fallback.
func (b Bucket) Labels(tag language.Tag) []string {
	printer := message.NewPrinter(tag)
	labels := make([]string, len(b.Values))
	for i, value := range b.Values {
		if value.Reading != nil {
			labels[i] = readingLabel(printer, *value.Reading)
		}
	}
	return labels
}

func chartValue(reading *float64) Value {
	if reading == nil || math.IsNaN(*reading) || math.IsInf(*reading, 0) {
		return Value{}
	}
	return Value{Reading: reading, Height: *reading}
}

// Value carries the unrounded reading and its height on a shared chart scale.
type Value struct {
	// Reading supplies the plot data. A missing reading leaves a gap.
	Reading *float64
	// Label identifies the localized measurement name, if applicable.
	Label string
	// Coverage identifies a localized status for an individual runtime series.
	Coverage string
	// Height is the proportion of the chart's vertical scale, as a percentage.
	Height float64
	// Bottom places the bar relative to the plot floor when the scale crosses zero.
	Bottom float64
}

func readingLabel(printer *message.Printer, reading float64) string {
	// Keep whole counts exact even when a power of ten would be shorter.
	if math.Trunc(reading) == reading && math.Abs(reading) < math.MaxInt64 {
		return printer.Sprint(int64(reading))
	}

	power := powerSeparator.Replace(printer.Sprint(number.Scientific(reading, number.Precision(readingSignificantDigits))))
	// Round before localization so a carry into the next power of ten changes the exponent.
	rounded, err := strconv.ParseFloat(strconv.FormatFloat(reading, 'g', readingSignificantDigits, 64), 64)
	if err != nil {
		// The rounded value can exceed the largest finite float64.
		return power
	}
	decimal := printer.Sprint(number.Decimal(rounded, number.MaxFractionDigits(-1)))
	if utf8.RuneCountInString(decimal) <= utf8.RuneCountInString(power) {
		return decimal
	}
	return power
}

func scale(value *float64, factor float64) *float64 {
	if value == nil {
		return nil
	}

	scaled := *value * factor
	return &scaled
}

func coverageLabel(coverage storage.Coverage) string {
	switch coverage {
	case storage.NoData:
		return "metrics.no_samples"
	case storage.Stale:
		return "metrics.stale"
	case storage.Partial:
		return "metrics.partial"
	case storage.Unavailable:
		return "metrics.unavailable_value"
	case storage.Observed:
		return strings.Empty
	}
	return strings.Empty
}
