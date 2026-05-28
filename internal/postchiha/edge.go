package postchiha

import (
	"errors"
	"sort"

	"falafel/internal/config"
	"falafel/internal/worker"
)

// EdgeCapabilities is the runtime view of an edge worker. It is a copy of
// the validated config row plus internal scoring metadata. The selector
// never mutates the underlying config.
type EdgeCapabilities struct {
	Name                string
	Platform            string
	Endpoint            worker.EndpointIdentity
	Role                string
	SupportsLongStream  bool
	SupportsWebsocket   bool
	SupportsHTTP2Stream bool
	MaxStreamFinite     bool
	MaxStream           int64 // seconds; 0 + Finite=false means unbounded
	AllowStateful       bool
	Weight              int
	Enabled             bool
}

// FromConfig translates validated edge_workers configs into runtime
// capabilities. Disabled edges are filtered out so the selector never
// considers them.
func EdgesFromConfig(cfgs []config.EdgeWorkerConfig) []EdgeCapabilities {
	out := make([]EdgeCapabilities, 0, len(cfgs))
	for _, c := range cfgs {
		enabled := true
		if c.Enabled != nil {
			enabled = *c.Enabled
		}
		if !enabled {
			continue
		}
		bound, finite := c.MaxStreamDuration.EffectiveBound()
		out = append(out, EdgeCapabilities{
			Name:                c.Name,
			Platform:            c.Platform,
			Endpoint:            c.ResolvedEndpoint,
			Role:                c.Role,
			SupportsLongStream:  c.SupportsLongStream,
			SupportsWebsocket:   c.SupportsWebsocket,
			SupportsHTTP2Stream: c.SupportsHTTP2Stream,
			MaxStreamFinite:     finite,
			MaxStream:           int64(bound.Seconds()),
			AllowStateful:       c.AllowStatefulTunnel,
			Weight:              c.Weight,
			Enabled:             enabled,
		})
	}
	return out
}

// TrafficKind describes whether a stream needs stateful behavior. The
// gateway determines this from the inbound request type (e.g. CONNECT
// implies stateful).
type TrafficKind int

const (
	TrafficStateful TrafficKind = iota
	TrafficStateless
)

// ErrNoCompatibleEdge is returned when no edge satisfies the request.
var ErrNoCompatibleEdge = errors.New("no compatible postchiha edge")

// SelectEdge picks the best edge for the given traffic kind. It is
// deterministic: stable sort over (role priority, weight desc, name asc).
// Stateful traffic never lands on an edge that does not allow stateful
// tunnels unless `allowDegraded` is true (advanced mode opt-in).
func SelectEdge(edges []EdgeCapabilities, kind TrafficKind, allowDegraded bool) (EdgeCapabilities, error) {
	candidates := make([]EdgeCapabilities, 0, len(edges))
	for _, e := range edges {
		if !e.Enabled {
			continue
		}
		if kind == TrafficStateful {
			if !e.AllowStateful || !e.SupportsLongStream {
				continue
			}
			if e.Role == "lab" && !allowDegraded {
				continue
			}
			if e.Role == "degraded" && !allowDegraded {
				continue
			}
		}
		candidates = append(candidates, e)
	}
	if len(candidates) == 0 {
		return EdgeCapabilities{}, ErrNoCompatibleEdge
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		ri := rolePriority(candidates[i].Role)
		rj := rolePriority(candidates[j].Role)
		if ri != rj {
			return ri < rj
		}
		if candidates[i].Weight != candidates[j].Weight {
			return candidates[i].Weight > candidates[j].Weight
		}
		return candidates[i].Name < candidates[j].Name
	})
	return candidates[0], nil
}

func rolePriority(role string) int {
	switch role {
	case "primary":
		return 0
	case "fallback":
		return 1
	case "degraded":
		return 2
	case "lab":
		return 3
	default:
		return 99
	}
}
