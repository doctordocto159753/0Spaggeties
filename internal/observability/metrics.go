package observability

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

type Labels map[string]string

type Counter interface {
	Add(delta float64)
}

type Gauge interface {
	Set(value float64)
	Add(delta float64)
}

type Histogram interface {
	Observe(value float64)
}

type Metrics interface {
	Counter(name string, labels Labels) Counter
	Gauge(name string, labels Labels) Gauge
	Histogram(name string, labels Labels) Histogram
	Snapshot() MetricSnapshot
}

type MetricSnapshot struct {
	Counters   []MetricPoint `json:"counters"`
	Gauges     []MetricPoint `json:"gauges"`
	Histograms []MetricPoint `json:"histograms"`
}

type MetricPoint struct {
	Name   string  `json:"name"`
	Labels Labels  `json:"labels,omitempty"`
	Value  float64 `json:"value"`
}

type InMemoryMetrics struct {
	mu         sync.Mutex
	counters   map[string]float64
	gauges     map[string]float64
	histograms map[string]float64
}

func NewInMemoryMetrics() *InMemoryMetrics {
	return &InMemoryMetrics{
		counters:   make(map[string]float64),
		gauges:     make(map[string]float64),
		histograms: make(map[string]float64),
	}
}

func (m *InMemoryMetrics) Counter(name string, labels Labels) Counter {
	key := metricKey(name, sanitizeLabels(labels))
	return counterFn(func(delta float64) {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.counters[key] += delta
	})
}

func (m *InMemoryMetrics) Gauge(name string, labels Labels) Gauge {
	key := metricKey(name, sanitizeLabels(labels))
	return gaugeFn{
		set: func(v float64) {
			m.mu.Lock()
			defer m.mu.Unlock()
			m.gauges[key] = v
		},
		add: func(delta float64) {
			m.mu.Lock()
			defer m.mu.Unlock()
			m.gauges[key] += delta
		},
	}
}

func (m *InMemoryMetrics) Histogram(name string, labels Labels) Histogram {
	key := metricKey(name, sanitizeLabels(labels))
	return histogramFn(func(v float64) {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.histograms[key] += v
	})
}

func (m *InMemoryMetrics) Snapshot() MetricSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := MetricSnapshot{
		Counters:   make([]MetricPoint, 0, len(m.counters)),
		Gauges:     make([]MetricPoint, 0, len(m.gauges)),
		Histograms: make([]MetricPoint, 0, len(m.histograms)),
	}
	for key, val := range m.counters {
		name, labels := splitMetricKey(key)
		out.Counters = append(out.Counters, MetricPoint{Name: name, Labels: labels, Value: val})
	}
	for key, val := range m.gauges {
		name, labels := splitMetricKey(key)
		out.Gauges = append(out.Gauges, MetricPoint{Name: name, Labels: labels, Value: val})
	}
	for key, val := range m.histograms {
		name, labels := splitMetricKey(key)
		out.Histograms = append(out.Histograms, MetricPoint{Name: name, Labels: labels, Value: val})
	}
	return out
}

type counterFn func(delta float64)

func (f counterFn) Add(delta float64) { f(delta) }

type gaugeFn struct {
	set func(v float64)
	add func(delta float64)
}

func (g gaugeFn) Set(v float64)     { g.set(v) }
func (g gaugeFn) Add(delta float64) { g.add(delta) }

type histogramFn func(v float64)

func (f histogramFn) Observe(v float64) { f(v) }

func metricKey(name string, labels Labels) string {
	if len(labels) == 0 {
		return name
	}
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(name)
	for _, k := range keys {
		b.WriteString("|")
		b.WriteString(k)
		b.WriteString("=")
		b.WriteString(labels[k])
	}
	return b.String()
}

func splitMetricKey(key string) (string, Labels) {
	parts := strings.Split(key, "|")
	if len(parts) == 1 {
		return key, nil
	}
	labels := make(Labels, len(parts)-1)
	for _, pair := range parts[1:] {
		kv := strings.SplitN(pair, "=", 2)
		if len(kv) != 2 {
			continue
		}
		labels[kv[0]] = kv[1]
	}
	return parts[0], labels
}

func sanitizeLabels(in Labels) Labels {
	if len(in) == 0 {
		return nil
	}
	out := make(Labels, len(in))
	for k, v := range in {
		lk := strings.ToLower(strings.TrimSpace(k))
		if lk == "" {
			continue
		}
		switch lk {
		case "target", "target_host", "target_url", "url", "client_ip", "deployment_id", "token":
			panic(fmt.Sprintf("observability label %q is forbidden", k))
		default:
			out[k] = v
		}
	}
	return out
}
