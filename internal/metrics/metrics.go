package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type IndexerMetrics struct {
	CheckpointHeight prometheus.Gauge
	SafeLag          prometheus.Gauge
	ChunkSize        prometheus.Gauge
	JobsEnqueued     prometheus.Counter
	JobsCompleted    prometheus.Counter
	JobsFailed       prometheus.Counter
	QueuePending     prometheus.Gauge
	DLQCount         prometheus.Gauge
	RPCDuration      *prometheus.HistogramVec
	JobDuration      prometheus.Histogram
	RPCErrors        *prometheus.CounterVec
}

func New() *IndexerMetrics {
	return &IndexerMetrics{
		CheckpointHeight: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "indexer_checkpoint_height",
			Help: "Highest contiguous canonical block persisted.",
		}),
		SafeLag: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "indexer_safe_lag_blocks",
			Help: "Safe head minus indexed checkpoint.",
		}),
		ChunkSize: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "indexer_chunk_size_blocks",
			Help: "Current adaptive chunk size in blocks.",
		}),
		JobsEnqueued: promauto.NewCounter(prometheus.CounterOpts{
			Name: "indexer_jobs_enqueued_total",
			Help: "Total jobs enqueued by coordinator.",
		}),
		JobsCompleted: promauto.NewCounter(prometheus.CounterOpts{
			Name: "indexer_jobs_completed_total",
			Help: "Total jobs completed by workers.",
		}),
		JobsFailed: promauto.NewCounter(prometheus.CounterOpts{
			Name: "indexer_jobs_failed_total",
			Help: "Total jobs failed by workers.",
		}),
		QueuePending: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "indexer_queue_pending_count",
			Help: "Approximate pending messages in queue consumer group.",
		}),
		DLQCount: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "indexer_dlq_count",
			Help: "Approximate number of items in DLQ stream.",
		}),
		RPCDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "indexer_rpc_duration_seconds",
			Help:    "RPC request duration by method.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method"}),
		JobDuration: promauto.NewHistogram(prometheus.HistogramOpts{
			Name:    "indexer_job_duration_seconds",
			Help:    "End-to-end job processing duration.",
			Buckets: prometheus.DefBuckets,
		}),
		RPCErrors: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "indexer_rpc_errors_total",
			Help: "RPC errors by method and class.",
		}, []string{"method", "class"}),
	}
}

func Handler() http.Handler {
	return promhttp.Handler()
}
