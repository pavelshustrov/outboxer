package metrics

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"gopkg.in/alexcesaro/statsd.v2"
)

type metricsCtxKey struct{}

// WithMetrics returns a new context with the given Metrics instance.
func WithMetrics(ctx context.Context, m Metrics) context.Context {
	return context.WithValue(ctx, metricsCtxKey{}, m)
}

// FromContext extracts the Metrics instance from the context.
// Returns a no-op implementation if none is found.
func FromContext(ctx context.Context) Metrics {
	if m, ok := ctx.Value(metricsCtxKey{}).(Metrics); ok {
		return m
	}
	return NewNoop()
}

// Metrics defines the interface for application metrics.
type Metrics interface {
	Increment(name string)
	Count(name string, n int)
	Gauge(name string, value float64)
	Timing(name string, duration time.Duration)
	WithTags(tags ...string) Metrics
	Close()
}

// Options configures the metrics client.
type Options struct {
	Address string
	Prefix  string
}

var nonAlphanumeric = regexp.MustCompile(`[^a-zA-Z0-9]+`)

// sanitize replaces non-alphanumeric characters with underscores and trims edges.
func sanitize(s string) string {
	return strings.Trim(nonAlphanumeric.ReplaceAllString(s, "_"), "_")
}

// statsdMetrics wraps a statsd.Client implementing the Metrics interface.
type statsdMetrics struct {
	client *statsd.Client
}

// New creates a new StatsD-backed Metrics instance.
func New(opts Options) (Metrics, error) {
	client, err := statsd.New(
		statsd.Address(opts.Address),
		statsd.Prefix(opts.Prefix),
	)
	if err != nil {
		return nil, fmt.Errorf("create statsd client: %w", err)
	}
	return &statsdMetrics{client: client}, nil
}

func (m *statsdMetrics) Increment(name string) {
	m.client.Increment(name)
}

func (m *statsdMetrics) Count(name string, n int) {
	m.client.Count(name, n)
}

func (m *statsdMetrics) Gauge(name string, value float64) {
	m.client.Gauge(name, value)
}

func (m *statsdMetrics) Timing(name string, duration time.Duration) {
	m.client.Timing(name, int(duration.Milliseconds()))
}

func (m *statsdMetrics) WithTags(tags ...string) Metrics {
	if len(tags) == 0 {
		return m
	}
	sanitized := make([]string, len(tags))
	for i, t := range tags {
		sanitized[i] = sanitize(t)
	}
	return &taggedMetrics{
		parent: m,
		suffix: "." + strings.Join(sanitized, "."),
	}
}

func (m *statsdMetrics) Close() {
	m.client.Close()
}

// taggedMetrics appends Graphite-compatible dot-separated tag suffixes to metric names.
type taggedMetrics struct {
	parent Metrics
	suffix string
}

func (m *taggedMetrics) Increment(name string) {
	m.parent.Increment(name + m.suffix)
}

func (m *taggedMetrics) Count(name string, n int) {
	m.parent.Count(name+m.suffix, n)
}

func (m *taggedMetrics) Gauge(name string, value float64) {
	m.parent.Gauge(name+m.suffix, value)
}

func (m *taggedMetrics) Timing(name string, duration time.Duration) {
	m.parent.Timing(name+m.suffix, duration)
}

func (m *taggedMetrics) WithTags(tags ...string) Metrics {
	if len(tags) == 0 {
		return m
	}
	sanitized := make([]string, len(tags))
	for i, t := range tags {
		sanitized[i] = sanitize(t)
	}
	return &taggedMetrics{
		parent: m.parent,
		suffix: m.suffix + "." + strings.Join(sanitized, "."),
	}
}

func (m *taggedMetrics) Close() {
	// Only the root client should be closed.
}

// noopMetrics implements Metrics as a no-op.
type noopMetrics struct{}

// NewNoop returns a Metrics implementation that does nothing.
func NewNoop() Metrics {
	return &noopMetrics{}
}

func (m *noopMetrics) Increment(string)                {}
func (m *noopMetrics) Count(string, int)               {}
func (m *noopMetrics) Gauge(string, float64)           {}
func (m *noopMetrics) Timing(string, time.Duration)    {}
func (m *noopMetrics) WithTags(...string) Metrics      { return m }
func (m *noopMetrics) Close()                          {}
