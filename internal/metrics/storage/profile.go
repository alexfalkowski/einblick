package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/otlp"
	"github.com/alexfalkowski/go-service/v4/slices"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/contrib/instrumentation/host"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/contrib/instrumentation/runtime"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	"go.opentelemetry.io/otel/semconv/v1.45.0/dbconv"
	"go.opentelemetry.io/otel/semconv/v1.45.0/goconv"
	"go.opentelemetry.io/otel/semconv/v1.45.0/httpconv"
	"go.opentelemetry.io/otel/semconv/v1.45.0/processconv"
	"go.opentelemetry.io/otel/semconv/v1.45.0/rpcconv"
	"go.opentelemetry.io/otel/semconv/v1.45.0/systemconv"
)

// otelsql and redisotel keep their scopes and custom pool instrument names private.
const (
	sqlScopeName   = "github.com/XSAM/otelsql"
	redisScopeName = "github.com/redis/go-redis/extra/redisotel"

	sqlOpenName            = "db.sql.connection.open"
	sqlMaxOpenName         = "db.sql.connection.max_open"
	sqlWaitName            = "db.sql.connection.wait"
	sqlWaitDurationName    = "db.sql.connection.wait_duration"
	redisWaitsName         = "db.client.connections.waits"
	redisWaitsDurationName = "db.client.connections.waits_duration"
)

// RedisConnectionsUseTimeName identifies the v1.24.0 duration histogram emitted by redisotel.
const RedisConnectionsUseTimeName = semconv.DBClientConnectionsUseTimeName

// HTTPServerRequestDurationName identifies inbound HTTP request durations.
var HTTPServerRequestDurationName = httpconv.ServerRequestDuration{}.Name()

// HTTPClientRequestDurationName identifies outbound HTTP request durations.
var HTTPClientRequestDurationName = httpconv.ClientRequestDuration{}.Name()

// RPCServerCallDurationName identifies inbound RPC call durations.
var RPCServerCallDurationName = rpcconv.ServerCallDuration{}.Name()

// RPCClientCallDurationName identifies outbound RPC call durations.
var RPCClientCallDurationName = rpcconv.ClientCallDuration{}.Name()

// DBClientOperationDurationName identifies SQL operation durations.
var DBClientOperationDurationName = dbconv.ClientOperationDuration{}.Name()

// GoMemoryUsedName identifies the memory used by the Go runtime.
var GoMemoryUsedName = goconv.MemoryUsed{}.Name()

// GoGoroutineCountName identifies the number of live goroutines.
var GoGoroutineCountName = goconv.GoroutineCount{}.Name()

// GoMemoryAllocationsName identifies the heap allocation counter that ServiceMetrics converts to a rate.
var GoMemoryAllocationsName = goconv.MemoryAllocations{}.Name()

// GoMemoryAllocatedName identifies the allocated bytes counter that ServiceMetrics converts to a rate.
var GoMemoryAllocatedName = goconv.MemoryAllocated{}.Name()

// GoGCPauseDurationName identifies the GC pause histogram that ServiceMetrics converts to p95.
var GoGCPauseDurationName = goconv.MemoryGCPauseDuration{}.Name()

// ServiceProfile returns the instruments that repositories match when reading [ServiceMetrics].
// Each call returns an independent profile so a backend can prepare its queries at construction.
func ServiceProfile() []ServiceInstrument {
	return slices.Concat(requestInstruments(), runtimeInstruments(), hostInstruments(), filesystemInstruments(), poolInstruments())
}

// ServiceInstrument describes how a native instrument contributes to the dashboard.
type ServiceInstrument struct {
	// Monotonic requires an exact match unless nil, which accepts either value for pool instruments.
	Monotonic *bool
	// Name is the exact OTLP instrument name.
	Name string
	// Unit is the emitted unit, including an empty unit when the exporter omits it.
	Unit string
	// Kind selects a sum, gauge or histogram.
	Kind string
	// ScopeName identifies the instrumentation library that produces the readings.
	ScopeName string
	// Group selects the dashboard aggregation for the instrument.
	Group InstrumentGroup
	// Measurement distinguishes readings within a host, filesystem or pool.
	Measurement Measurement
	// ServerTransport restricts an inbound instrument to services with this transport.
	ServerTransport string
	// UsesLookback includes earlier readings when calculating changes across the range boundary.
	UsesLookback bool
}

// InstrumentGroup identifies which dashboard aggregation handles an instrument.
type InstrumentGroup string

// RequestGroup combines inbound requests and outbound operations by outcome.
const RequestGroup InstrumentGroup = "service"

// RuntimeGroup combines Go runtime readings across reporters.
const RuntimeGroup InstrumentGroup = "runtime"

// HostGroup groups CPU, memory and network readings by reporter.
const HostGroup InstrumentGroup = "host"

// FilesystemGroup groups capacity and usage by mountpoint.
const FilesystemGroup InstrumentGroup = "filesystem"

// SQLPoolGroup groups database connection readings by SQL pool.
const SQLPoolGroup InstrumentGroup = "sql_pool"

// RedisPoolGroup groups Redis connection readings by pool.
const RedisPoolGroup InstrumentGroup = "redis_pool"

// Measurement identifies what an instrument or an individual stream measures.
type Measurement string

// ProcessCPUTime counts CPU time used by the service process.
const ProcessCPUTime Measurement = "process_cpu"

// SystemCPUTime counts host CPU time by mode.
const SystemCPUTime Measurement = "system_cpu"

// SystemMemoryUsage reports host memory bytes by state.
const SystemMemoryUsage Measurement = "memory"

// NetworkIO counts network bytes by direction.
const NetworkIO Measurement = "network"

// FilesystemCapacity reports the total size of a mounted filesystem.
const FilesystemCapacity Measurement = "capacity"

// FilesystemUsage reports used and free bytes on a mounted filesystem.
const FilesystemUsage Measurement = "usage"

// PoolOpen reports open connections, optionally split by state.
const PoolOpen Measurement = "open"

// PoolLimit reports the configured maximum number of open connections.
const PoolLimit Measurement = "limit"

// PoolWaits counts acquisitions that waited for a connection.
const PoolWaits Measurement = "waits"

// PoolWaitMilliseconds measures cumulative SQL connection wait time in milliseconds.
const PoolWaitMilliseconds Measurement = "wait_ms"

// PoolWaitNanoseconds measures cumulative Redis connection wait time in nanoseconds.
const PoolWaitNanoseconds Measurement = "wait_ns"

// PoolTimeouts counts connection acquisitions that timed out.
const PoolTimeouts Measurement = "timeouts"

// IsPoolWait reports whether the reading counts waits or measures their duration.
func (m Measurement) IsPoolWait() bool {
	return m == PoolWaits || m.IsPoolWaitDuration()
}

// IsPoolWaitDuration reports whether the reading measures elapsed wait time in either pool's native unit.
func (m Measurement) IsPoolWaitDuration() bool {
	return m == PoolWaitMilliseconds || m == PoolWaitNanoseconds
}

func requestInstruments() []ServiceInstrument {
	return []ServiceInstrument{
		{
			Name: HTTPServerRequestDurationName, Unit: httpconv.ServerRequestDuration{}.Unit(),
			ScopeName: otelhttp.ScopeName, Kind: otlp.Histogram,
			Group: RequestGroup, ServerTransport: "http", Monotonic: new(false), UsesLookback: true,
		},
		{
			Name: RPCServerCallDurationName, Unit: rpcconv.ServerCallDuration{}.Unit(),
			ScopeName: otelgrpc.ScopeName, Kind: otlp.Histogram,
			Group: RequestGroup, ServerTransport: "grpc", Monotonic: new(false), UsesLookback: true,
		},
		{
			Name: HTTPClientRequestDurationName, Unit: httpconv.ClientRequestDuration{}.Unit(),
			ScopeName: otelhttp.ScopeName, Kind: otlp.Histogram,
			Group: RequestGroup, Monotonic: new(false), UsesLookback: true,
		},
		{
			Name: RPCClientCallDurationName, Unit: rpcconv.ClientCallDuration{}.Unit(),
			ScopeName: otelgrpc.ScopeName, Kind: otlp.Histogram,
			Group: RequestGroup, Monotonic: new(false), UsesLookback: true,
		},
		{
			Name: DBClientOperationDurationName, Unit: dbconv.ClientOperationDuration{}.Unit(),
			ScopeName: sqlScopeName, Kind: otlp.Histogram,
			Group: RequestGroup, Monotonic: new(false), UsesLookback: true,
		},
		{
			Name: RedisConnectionsUseTimeName, Unit: semconv.DBClientConnectionsUseTimeUnit,
			ScopeName: redisScopeName, Kind: otlp.Histogram,
			Group: RequestGroup, Monotonic: new(false), UsesLookback: true,
		},
	}
}

func runtimeInstruments() []ServiceInstrument {
	return []ServiceInstrument{
		{
			Name: GoMemoryUsedName, Unit: goconv.MemoryUsed{}.Unit(),
			ScopeName: runtime.ScopeName, Kind: otlp.Sum,
			Group: RuntimeGroup, Monotonic: new(false),
		},
		{
			Name: GoGoroutineCountName, Unit: goconv.GoroutineCount{}.Unit(),
			ScopeName: runtime.ScopeName, Kind: otlp.Sum,
			Group: RuntimeGroup, Monotonic: new(false),
		},
		{
			Name: GoMemoryAllocationsName, Unit: goconv.MemoryAllocations{}.Unit(),
			ScopeName: runtime.ScopeName, Kind: otlp.Sum,
			Group: RuntimeGroup, Monotonic: new(true), UsesLookback: true,
		},
		{
			Name: GoMemoryAllocatedName, Unit: goconv.MemoryAllocated{}.Unit(),
			ScopeName: runtime.ScopeName, Kind: otlp.Sum,
			Group: RuntimeGroup, Monotonic: new(true), UsesLookback: true,
		},
		{
			Name: GoGCPauseDurationName, Unit: goconv.MemoryGCPauseDuration{}.Unit(),
			ScopeName: runtime.ScopeName, Kind: otlp.Histogram,
			Group: RuntimeGroup, Monotonic: new(false), UsesLookback: true,
		},
	}
}

func hostInstruments() []ServiceInstrument {
	processCPU := processconv.CPUTime{}
	systemCPU := systemconv.CPUTime{}
	memory := systemconv.MemoryUsage{}
	network := systemconv.NetworkIO{}

	return []ServiceInstrument{
		{
			Name: processCPU.Name(), Unit: processCPU.Unit(),
			ScopeName: host.ScopeName, Kind: otlp.Sum,
			Group: HostGroup, Measurement: ProcessCPUTime, Monotonic: new(true), UsesLookback: true,
		},
		{
			Name: systemCPU.Name(), Unit: systemCPU.Unit(),
			ScopeName: host.ScopeName, Kind: otlp.Sum,
			Group: HostGroup, Measurement: SystemCPUTime, Monotonic: new(true), UsesLookback: true,
		},
		{
			Name: memory.Name(), Unit: memory.Unit(),
			ScopeName: host.ScopeName, Kind: otlp.Sum,
			Group: HostGroup, Measurement: SystemMemoryUsage, Monotonic: new(false),
		},
		{
			Name: network.Name(), Unit: network.Unit(),
			ScopeName: host.ScopeName, Kind: otlp.Sum,
			Group: HostGroup, Measurement: NetworkIO, Monotonic: new(true), UsesLookback: true,
		},
	}
}

func filesystemInstruments() []ServiceInstrument {
	limit := systemconv.FilesystemLimitObservable{}
	usage := systemconv.FilesystemUsageObservable{}

	return []ServiceInstrument{
		{
			Name: limit.Name(), Unit: limit.Unit(),
			ScopeName: metrics.ScopeName, Kind: otlp.Sum,
			Group: FilesystemGroup, Measurement: FilesystemCapacity, Monotonic: new(false),
		},
		{
			Name: usage.Name(), Unit: usage.Unit(),
			ScopeName: metrics.ScopeName, Kind: otlp.Sum,
			Group: FilesystemGroup, Measurement: FilesystemUsage, Monotonic: new(false),
		},
	}
}

func poolInstruments() []ServiceInstrument {
	// otelsql reports wait duration in milliseconds and redisotel in nanoseconds.
	// Both exporters omit units for their other pool instruments.
	return []ServiceInstrument{
		{
			Name: sqlOpenName, ScopeName: sqlScopeName, Kind: otlp.Gauge,
			Group: SQLPoolGroup, Measurement: PoolOpen,
		},
		{
			Name: sqlMaxOpenName, ScopeName: sqlScopeName, Kind: otlp.Gauge,
			Group: SQLPoolGroup, Measurement: PoolLimit,
		},
		{
			Name: sqlWaitName, ScopeName: sqlScopeName, Kind: otlp.Sum,
			Group: SQLPoolGroup, Measurement: PoolWaits, UsesLookback: true,
		},
		{
			Name: sqlWaitDurationName, ScopeName: sqlScopeName, Kind: otlp.Sum, Unit: "ms",
			Group: SQLPoolGroup, Measurement: PoolWaitMilliseconds, UsesLookback: true,
		},

		{
			Name: semconv.DBClientConnectionsUsageName, ScopeName: redisScopeName, Kind: otlp.Sum,
			Group: RedisPoolGroup, Measurement: PoolOpen,
		},
		{
			Name: redisWaitsName, ScopeName: redisScopeName, Kind: otlp.Sum,
			Group: RedisPoolGroup, Measurement: PoolWaits, UsesLookback: true,
		},
		{
			Name: redisWaitsDurationName, ScopeName: redisScopeName, Kind: otlp.Sum, Unit: "ns",
			Group: RedisPoolGroup, Measurement: PoolWaitNanoseconds, UsesLookback: true,
		},
		{
			Name: semconv.DBClientConnectionsTimeoutsName, ScopeName: redisScopeName, Kind: otlp.Sum,
			Group: RedisPoolGroup, Measurement: PoolTimeouts, UsesLookback: true,
		},
	}
}
