package metrics

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNoopDoesNotPanic(t *testing.T) {
	m := NewNoop()

	assert.NotPanics(t, func() {
		m.Increment("test")
		m.Count("test", 5)
		m.Gauge("test", 1.5)
		m.Timing("test", 100*time.Millisecond)
		m.WithTags("a", "b").Increment("test")
		m.Close()
	})
}

func TestSanitize(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"simple", "simple"},
		{"/users", "users"},
		{"GET", "GET"},
		{"/users/{id}", "users_id"},
		{"hello-world", "hello_world"},
		{"foo//bar", "foo_bar"},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			assert.Equal(t, tt.expected, sanitize(tt.input))
		})
	}
}

func TestWithTagsSuffixBuilding(t *testing.T) {
	noop := NewNoop()

	// WithTags on noop always returns noop
	tagged := noop.WithTags("GET", "/users", "200")
	assert.Equal(t, noop, tagged)

	// Test taggedMetrics suffix building using the concrete type
	base := &statsdMetrics{}
	tagged = base.WithTags("GET", "/users", "200")

	tm, ok := tagged.(*taggedMetrics)
	assert.True(t, ok)
	assert.Equal(t, ".GET.users.200", tm.suffix)

	// Chained WithTags
	tagged2 := tm.WithTags("extra")
	tm2, ok := tagged2.(*taggedMetrics)
	assert.True(t, ok)
	assert.Equal(t, ".GET.users.200.extra", tm2.suffix)
}

func TestWithTagsEmpty(t *testing.T) {
	base := &statsdMetrics{}
	tagged := base.WithTags()
	assert.Equal(t, base, tagged)
}

func TestFromContext(t *testing.T) {
	t.Run("returns noop when no metrics in context", func(t *testing.T) {
		m := FromContext(context.Background())
		assert.IsType(t, &noopMetrics{}, m)
	})

	t.Run("returns metrics from context", func(t *testing.T) {
		noop := NewNoop()
		ctx := WithMetrics(context.Background(), noop)
		m := FromContext(ctx)
		assert.Equal(t, noop, m)
	})
}
