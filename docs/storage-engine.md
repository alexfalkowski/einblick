# 🗄️ Embedded Observability Storage Engine

[← Back to README](../README.md) · [Development](development.md#-product-and-design)

**Exploratory proposal.** DuckDB remains Einblick's supported storage engine.
[Decision D-004](requirements.md#architecture-and-decisions) allows development
builds to try another storage module. This document records the research,
design options and experiments that could inform a future decision.

**Would a Go engine reduce query latency or resource use enough to justify
owning persistence and recovery?** Start with log search. Compare the same
data layout in DuckDB and Go before attributing a gain to the engine.

## 🔎 Why start with logs?

In the [combined workload experiment](operations.md#-combined-workload-sizing),
a search for text absent from the whole window took 3.41–3.50 seconds twice
and timed out once during ingestion and snapshot work. After restore it took
0.33 seconds. The run used 500 mCPU, a 512 MiB container and synthetic data.
The measurements leave the cost of parsing, scanning and competing work open.

The v3 [log filter](../internal/storage/duckdb/logs/queries/filter_logs.sql)
reads severity, trace ID and string body from native columns. The
[browser query](../internal/storage/duckdb/logs/internal/search/activity.go)
reads a page and counts activity in separate queries within one transaction.
An absent substring exercises the full search because the reader cannot stop
after finding enough rows for a page.

Two questions are worth separating. How much work disappears if ingestion
extracts the searchable fields once? How much more disappears if the reader
can skip message blocks and calculate the page and chart in one pass?

## 📚 Research and design choices

### Scuba and Honeycomb

[Charity Majors describes using Scuba at Parse](https://charity.wtf/p/deploys-its-not-actually-about-fridays)
after Facebook acquired it. She [credits Scuba as Honeycomb's inspiration](https://www.honeycomb.io/blog/time-to-version-observability-signs-point-to-yes).
The [original Scuba paper](https://www.vldb.org/pvldb/vol6/p1057-wiener.pdf)
describes compressed rows in memory, dictionaries for repeated strings,
parallel scans and a tree that combines partial results. Self-describing
events let engineers group by attributes they had never planned to graph.

Honeycomb's [Retriever](https://www.honeycomb.io/blog/virtualizing-storage-engine)
groups events into segments and stores each field separately. Readers select
overlapping segments and read the columns needed for a query. Honeycomb later
[distributed scans of older segments](https://www.honeycomb.io/blog/outgrowing-lambda-functions-not-lambda)
across workers. Einblick could apply the same selection locally and combine
results within the existing query budget.

Consider a latency spike after a deployment. A future investigation could
compare the distribution of service versions, hosts and routes among slow
spans with the distribution among other spans in the same interval, as in
[Honeycomb BubbleUp](https://www.honeycomb.io/platform/bubbleup). This needs
the attributes on individual spans. A histogram alone cannot identify the
requests in its slowest bucket. Preserving typed attributes keeps that option
open. Adding an investigation to the browser would be a separate decision.

### VictoriaMetrics, VictoriaLogs and VictoriaTraces

[VictoriaMetrics](https://docs.victoriametrics.com/victoriametrics/single-server-victoriametrics/)
stores compressed timestamps and values in blocks ordered by time series
identifier and time. Its [query path](https://victoriametrics.com/blog/vmstorage-how-it-handles-query-requests/)
intersects sets of identifiers for matching labels before reading samples.
Background merges replace smaller parts with larger ones through an atomic
update to the list of live parts. Einblick could use the same publication
pattern. VictoriaMetrics periodically flushes memory to disk, which can lose
recent samples on an unclean shutdown. Einblick needs durability before success.

[VictoriaLogs](https://victoriametrics.com/blog/victorialogs-internals-columnar-storage-on-disk/)
groups logs by stream and time, maps column names to short IDs and packs
column values into shared files. Block time bounds and token Bloom filters
help skip work. [VictoriaTraces](https://docs.victoriametrics.com/victoriatraces/keyconcepts/)
uses that machinery for spans and defaults to span end time. Einblick could
share the storage code while retaining span **start** time for search and
expiration.

### Monoscope and TimeFusion

[Monoscope](https://github.com/monoscope-tech/monoscope) uses
[TimeFusion](https://github.com/monoscope-tech/timefusion) for telemetry.
DataFusion queries recent buffered rows together with Parquet files in
Delta Lake on object storage. Its [log and span schema](https://github.com/monoscope-tech/timefusion/blob/master/schemas/otel_logs_and_spans.yaml)
combines dedicated fields, exact identifier indexes and trigrams for text.
The [write-ahead log design](https://github.com/monoscope-tech/timefusion/blob/master/docs/WAL.md)
describes an exclusive writer lock and periodic synchronisation with a
possible loss window. The useful separation for Einblick is between recent
committed rows and immutable files. Both would live on the local volume.

### Grafana

| Project | What to investigate |
| --- | --- |
| [Loki](https://grafana.com/docs/loki/latest/get-started/labels/structured-metadata/) | Keep stream labels low in cardinality. A trace ID belongs on the record and can have a separate lookup index. A stream per trace would fragment the data. |
| [Loki DataObj](https://github.com/grafana/loki/blob/main/pkg/dataobj/README.md) | Study the Go implementation of independently readable column pages, presence bitmaps, metadata and checksums for a custom format. |
| [Tempo](https://grafana.com/docs/tempo/latest/reference-tempo-architecture/block-format/) | Trace ID Bloom filters and a row group index support direct lookup. [Dedicated columns](https://grafana.com/docs/tempo/latest/operations/dedicated_columns/) speed up common attribute filters. |
| [Mimir](https://grafana.com/docs/mimir/latest/references/architecture/components/ingester/) | Study how recent series become immutable TSDB blocks and how recovery handles out-of-order samples. Einblick can keep its single local writer. |

## ⚖️ Alternatives

| Candidate | What Einblick would own | Main trade-off |
| --- | --- | --- |
| Optimised DuckDB | Project search fields during ingestion and evaluate a shared filtered result for the page and chart. | Retains SQL, transactions and snapshot support. Extra columns cost space and write work. |
| Pebble alone | Design ordered keys and secondary indexes for retained records. Implement filtering, aggregation, expiration and verified backups. | One store handles commits and recovery. Measure the cost of scanning message bodies and rewriting data during compaction. |
| Pebble with local Parquet | Keep active rows, identity indexes and the manifest in Pebble. Seal older transactions into Parquet and query both together. | An established columnar format reduces encoding work. Einblick coordinates publication, recovery and snapshots across both stores. |
| Pebble with custom segments | Keep the same writer and replace Parquet with specialised pages, indexes and integrity checks. | Isolates the benefit of a custom layout. Einblick owns format evolution, inspection tools and upgrades. |
| Fully custom Go engine | Implement the transaction log, commit protocol, recovery and segment storage. | Allows control over write scheduling and data layout. Every failure and upgrade path becomes Einblick’s responsibility. |

DuckDB already [stores columns and skips row groups using min/max statistics](https://duckdb.org/2025/05/14/sorting-for-fast-selective-queries).
Keep the current implementation as the control. If projecting fields in
DuckDB delivers the benefit, that is a reason to stop there.

## 📚 Go libraries to investigate

These are research candidates. Evaluate the writer, file format and indexes
independently so that a gain in one area can be used without replacing the
others.

| Library | What to try | What to measure |
| --- | --- | --- |
| [Pebble](https://github.com/cockroachdb/pebble) | Commit active records and identity keys in one synchronous batch. Read the page and activity chart from one snapshot. | Acknowledgement latency, memory used by caches and write buffers, bytes rewritten by compaction and checkpoint space. |
| [bbolt](https://github.com/etcd-io/bbolt#transactions) | Compare its single read-write transaction and concurrent read transactions with Pebble for the same active rows and metadata. | Writer stalls, file growth and space reuse while queries hold read transactions open. |
| [parquet-go](https://github.com/parquet-go/parquet-go) | Read projected search columns from sealed row groups, then fetch full records for the selected page. Try column Bloom filters for exact trace IDs. | Bytes read, writer memory, small-file overhead and the cost of retrieving scattered rows. |
| [RoaringBitmap](https://github.com/RoaringBitmap/roaring) | Intersect sets of row positions for service, severity and instance within a segment. Try the same approach for metric stream IDs. | Index size, build time and intersection cost compared with scanning the selected columns. |
| [bits-and-blooms/bloom](https://github.com/bits-and-blooms/bloom) | Build a Bloom filter of message byte trigrams per block as a baseline. | Construction cost, filter size and how many blocks pass the filter without a match. |
| [FastFilter/xorfilter](https://github.com/FastFilter/xorfilter) | Build a binary fuse filter from the same trigrams when sealing a block. Rebuild it when compaction changes the block. | Peak construction memory, build time and bytes skipped at comparable filter sizes. |
| [klauspost/compress](https://github.com/klauspost/compress) | Encode each custom page as a [Zstandard frame](https://pkg.go.dev/github.com/klauspost/compress/zstd#Encoder.EncodeAll) or a [Snappy block](https://pkg.go.dev/github.com/klauspost/compress/snappy#Encode). Use the same uncompressed pages as a baseline. | Stored bytes, encoding and decoding CPU time, and peak memory for selective reads and full scans. |

Einblick already vendors both codecs. If compression costs justify another
dependency, repeat the comparison with [MinLZ](https://github.com/minio/minlz).
The [S2 maintainer](https://pkg.go.dev/github.com/klauspost/compress/s2#pkg-overview)
recommends MinLZ for new work and has deprecated S2-specific encoding.
Snappy encoding and S2 decoding remain supported.

### Where custom code might help

Start with the smallest component that addresses a measured cost. For
example, a [Parquet Bloom filter](https://parquet.apache.org/docs/file-format/bloomfilter/)
over whole messages can rule out an exact value. It cannot rule out
`timeout` inside `upstream timeout`. Try a separate trigram index alongside
Parquet before designing a file format. If fetching a few full records
still dominates the query, compare custom pages with the same index.

Use the same approach for writes. If Pebble compaction competes with
ingestion, compare bbolt and a purpose-built append-only transaction log
while keeping the same Parquet files. This preserves the option of a custom
writer even if Parquet meets the read requirements.

## 🧱 Proposed Go design

The [server module](../internal/cmd/module.go) selects one backend. A
development alternative under `internal/storage/engine` could implement the
existing [signal repository contracts](agents/accepted-design/composition.md)
and share [query admission](../internal/storage/query). Keep the receivers,
API and MVC callers unchanged. Implement the fixed repository operations
inside the engine and retain the existing deadlines and cancellation behaviour.

The design below applies to candidates that seal rows into separate files.
The Pebble-only experiment keeps all retained records in one database.

```text
OTLP exports and confirmed deployments
                 |
          single writer
                 |
        durable transaction log
                 |
       committed active rows -----> query view <----- immutable segments
                 |                                         |
                 +---- seal and publish a new manifest ----+
                                                           |
                                              verified snapshot to R2
```

A manifest would list the live segments and the transaction sequence through
which they cover the log. A query would pin one manifest, the corresponding
committed rows beyond that checkpoint and one retention cutoff. Publication
would switch the segment list and active rows together. An older reader
could finish without losing rows or reading them twice.

### Using Pebble for active rows and the manifest

The single writer could check replay identities and commit new rows, index
entries and an Einblick commit sequence in one [atomic batch](https://pkg.go.dev/github.com/cockroachdb/pebble/v2#Batch).
Keep the write-ahead log enabled and wait for a successful
`Batch.Commit(pebble.Sync)` before acknowledging the export. Use that log
for recovery of active rows to avoid writing the export to a second log.

After synchronising a sealed file and its directory entry, publish its
manifest entry and advance the covered sequence in one synchronous batch.
Read the manifest and remaining active rows from the same
[Pebble snapshot](https://pkg.go.dev/github.com/cockroachdb/pebble/v2#DB.NewSnapshot).
Pin the referenced files while acquiring that view so compaction cannot
remove them underneath a reader. Retain replay identities for sealed data
until the corresponding records expire.

A [Pebble checkpoint](https://pkg.go.dev/github.com/cockroachdb/pebble/v2#DB.Checkpoint)
captures Pebble’s own files. For a hybrid backup, also pin and include every
segment referenced by the checkpoint’s manifest. Verify that the combined
capture restores the same committed view before using it to authorise
expiration.

### Physical layout

Logs, spans and deployments could share event storage code with separate
segments per signal. Metrics would group measurements by stream. Both could
share the writer, manifest, recovery and snapshot machinery.

For a custom format, try one file per immutable segment. A versioned directory
would locate each column's pages by offset and length. Each page would carry
its encoding, presence information and checksum. Block metadata would include
actual event-time bounds. A late record could enter a new segment overlapping
an older one. Never infer coverage from the file creation time.

| Data | Candidate representation |
| --- | --- |
| Event, collection and receipt times | Preserve exact unsigned nanoseconds. Try deltas within ordered blocks and delta-of-delta for regular samples. |
| Services, scopes and repeated values | Segment dictionaries with compact identifiers. |
| Trace and span IDs | Fixed-width binary values with presence information for optional fields. |
| Messages and sparse attributes | Compressed byte pages with offsets. Keep the string body separate for literal search. |
| Full records | Compare complete OTLP Protobuf records with the [v3 DuckDB layout](requirements.md#architecture-and-decisions). Preserve resource and scope context, links, events and exemplars. Keep original deployment JSON. |
| Metric values | Try lossless integer and floating-point encodings. Preserve flags, start times, histogram bounds and bucket counts. |

### Queries

**Logs.** For an error search in one service over the last hour, narrow the
blocks by time and service, then filter severity. A search for `timeout`
requires the byte trigrams `tim`, `ime`, `meo`, `eou` and `out`. If a Bloom
or binary fuse filter rules out any of them, skip the block. Verify every candidate
with a case-sensitive literal substring search on string bodies. Scan directly
for shorter strings or blocks without an index. Token filters alone could miss
matches inside words.

Count every match for the activity chart while retaining the newest page
of qualifying row locations. Apply the cursor only to the page and load full
records for the selected rows. Preserve [event-time and ID ordering](queries.md#-results-and-pagination)
through compaction and restart. Each continuation gets a fresh view so late
arrivals behind the cursor can appear.

**Traces.** Apply all filters to the same span and choose the latest matching
span per trace before pagination. The browser searches roots. For a direct
lookup, use a trace ID index to collect all retained spans across services
and segments, including children that arrived before their parent.
[Trace search and lookup](agents/accepted-design/telemetry.md#trace-search-and-lookup)

**Metrics.** Resolve the full typed [stream identity](ingestion.md#-metric-support-and-delivery)
before reading points. Fetch the necessary predecessor for each stream,
including across segment boundaries. Handle resets, gaps and temporality
per stream before combining rates. Merge compatible histogram counts before
estimating [percentiles](queries.md#-query-metric-series-through-the-api).

**Deployments.** Filter by service, environment and occurrence time. Break
ties by source and ID and count activity over all matches.
[Deployment history](queries.md#-browse-deployment-history-in-the-browser)

## 💾 Commit, recovery and expiration

The [delivery contract](ingestion.md) determines what the writer can
acknowledge. Empty exports succeed without a write. A repeated log export
adds records. Retained spans, metric
points and deployments require identity checks against active and sealed
data, including after restore. Identical replays keep the original receipt
time. Conflicting content follows each signal's rejection rules. Once the
original expires from storage, its identity can be accepted again.

For a custom writer, evaluate the following recovery protocol against the
library-backed alternatives.

1. Classify the export and assign stable IDs to new records. Append those
   records as one versioned, checksummed transaction to the write-ahead log
   (WAL). Include the receipt time and a commit sequence for replay.
2. Synchronise the WAL, publish the committed rows to readers and then
   acknowledge the export. Group commit could share one sync across exports
   if every caller waits for its result. Return a retryable write failure
   when storage cannot safely commit. A lost response can still cause a retry.
3. Seal a complete prefix of transactions into immutable files. Synchronise
   the files and their directory entries before publishing a new manifest.
   Replace the manifest atomically and synchronise its directory before
   reclaiming covered WAL records.
4. On restart, validate the manifest and referenced files. Replay complete
   transactions beyond the checkpoint using their recorded identities.
   Distinguish an incomplete final append from corruption of committed data.
   Keep readiness closed if recovery cannot establish the committed view.

Compaction would publish replacement segments through the same manifest
protocol. Reclaim obsolete files only after readers and snapshot captures
release them. Account for simultaneous input and output files when measuring
disk headroom.

### Snapshot coverage

Keep R2 off the query path. First explore a self-contained snapshot that
includes every committed row through a chosen sequence. Seal the active
rows through that sequence and pin the resulting files for capture. Record
the format version and verify the complete snapshot before using it for
expiration or restore. A new format would need an explicit compatibility and
cutover decision for [existing DuckDB backups](agents/accepted-design/backups.md).

Suppose capture ends at transaction 501. During upload, transaction 502 adds
a log from eight days ago. It falls outside a seven-day search immediately.
With backup enabled, verifying 501 cannot authorise deletion of that log.
Compaction must preserve its identity and commit sequence until a verified
capture of the same database history covers it. A cutoff based only on
event time or the upload completion time would lose data.

Incremental snapshots could later reuse unchanged segments by content hash.
That option needs a way to keep every referenced object alive while any
restorable manifest needs it. The current [object-age expiration policy](requirements.md#85-retention-and-delivery-semantics)
could otherwise remove a shared segment before a newer snapshot expires.

## 🐧 Linux integration

Use ordinary Go file operations for the initial reads and writes. The
[go-linux/v7](https://github.com/alexfalkowski/go-linux) packages expose
specific Linux operations that the prototype could evaluate.

| Facility | Proposed use and constraint |
| --- | --- |
| [file](https://github.com/alexfalkowski/go-linux/blob/master/docs/file.md) | Hold an exclusive `Flock` on a stable lock file across recovery and writing. Use `Fdatasync` for WAL commits and `Rename` for publication. Sync the parent directory separately after creating or replacing names. Check available space with `StatFS`. |
| [mmap](https://github.com/alexfalkowski/go-linux/blob/master/docs/mmap.md) | Compare read-only mappings of immutable indexes with positional reads. Keep each mapping alive while readers use it. Include resident mapped pages in the container budget. |
| [uring](https://github.com/alexfalkowski/go-linux/blob/master/docs/uring.md) | If independent page reads dominate latency, compare queued reads with `ReadAt`. Match completions to buffers, handle short transfers and check operation errors. Write completion alone gives no durability guarantee. |
| [perf](https://github.com/alexfalkowski/go-linux/blob/master/docs/perf.md) and [procfs](https://github.com/alexfalkowski/go-linux/blob/master/docs/procfs.md) | Relate CPU work, page faults and resident memory to query and ingestion measurements where the host permits collection. |

Check the library's [support policy](https://github.com/alexfalkowski/go-linux/blob/master/docs/support.md)
against the deployment kernel, container permissions and persistent filesystem.
Verify writer handoff on the actual volume. A Linux-only implementation also
needs a decision about the development workflow on other platforms.

## 🧪 Experiments and decision criteria

1. **Reproduce the control.** Replay identical exports and queries under the
   [documented resource settings](operations.md#-combined-workload-sizing)
   of 500 mCPU and 512 MiB per container.
   Separate idle reads from reads during ingestion and backup. Record cache
   state, data distribution, batch sizes and compression settings.
2. **Compare DuckDB layouts.** Measure the effect of projecting log search
   fields at ingestion in v3 separately from sharing filter work between the
   page and activity queries.
3. **Compare log reads.** Query the same projected fields in Pebble alone,
   Parquet and custom pages. Compare absent, common and rare substrings,
   short text, trace ID and service searches. On sealed blocks, compare a
   direct scan, Bloom filters and binary fuse filters. Check that every
   variant returns the same ordered page and activity counts. Measure bitmap
   intersections separately. Compare Linux I/O options only after identifying
   where the reader spends time.
4. **Exercise a complete writer.** If the read results justify further work,
   evaluate WAL commit, crash recovery, compaction, backup and restore.
   Interrupt a writer before and after acknowledgement, overlap readers with
   compaction and replay the late-arrival example during upload and retry.
   For hybrid designs, interrupt publication after the file is durable and
   again after the manifest changes. Check for missing or duplicate rows,
   lost replay identities and unreferenced files after restart.
5. **Broaden the comparison.** Use the [development backend workflow](development.md#try-a-storage-backend)
   and shared Cucumber scenarios for public ingestion, query and browser
   behaviour. Include trace assembly, metric calculations and deployment
   replay. DuckDB-specific fault injection and snapshot scenarios need
   equivalent recovery evidence for a candidate engine.

Compare acknowledged throughput and latency, query percentiles and timeouts,
peak container memory, CPU time, bytes read and written, bytes per retained
record, peak staging space, verified backup age and time to restore readiness.
Record the workload, revisions and detailed results in review evidence.
An isolated scan benchmark cannot establish the cost of durable ingestion.

### Open questions

- Which queries dominate the one-application pilot, and what improvement
  over optimised DuckDB would justify maintaining a recovery protocol?
- How do segment size and sort order affect recent pages, full-window
  searches and late arrivals? When does compaction compete with ingestion?
- Does Parquet meet the measured needs? Which operation, if any, warrants
  a custom format and its long-term compatibility cost?
- Can a candidate preserve the [durability and recovery contract](requirements.md#9-durability-and-recovery-contract)
  during a full disk, R2 outage and overlapping replacement startup?

Keep experimental results separate from product commitments. If the owner
selects a new direction, update the [requirements](requirements.md) and
record the decision, trade-offs and compatibility plan in the owning
[accepted design](agents/accepted-design.md) area.
