package adaptive

import (
	"context"
	"time"
)

type Controller struct {
	cfg Config
}

func NewController(cfg Config) (*Controller, error) {
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &Controller{cfg: cfg}, nil
}

func (c *Controller) Decide(signals Signals) Decision {
	if !c.cfg.Enabled {
		return DisabledDecision()
	}
	if c.cfg.PreserveLowLatency && signals.TrafficProfile == "low_latency" {
		return Decision{JitterMax: 0, PaddingOverhead: 0.02, CoverProbability: 0, Reason: "preserve_low_latency"}
	}
	decision := Decision{
		JitterMax:        c.cfg.MaxJitter / 2,
		PaddingOverhead:  c.cfg.MaxPaddingOverhead / 2,
		CoverProbability: c.cfg.MaxCoverProbability / 2,
		Reason:           "stable",
	}
	if signals.Congested || signals.QueueDepth > 64 || signals.WriteLatency > c.cfg.MaxJitter {
		decision.JitterMax = c.cfg.MaxJitter / 4
		decision.PaddingOverhead = c.cfg.MaxPaddingOverhead / 4
		if c.cfg.ReduceCoverOnCongestion {
			decision.CoverProbability = 0
		}
		decision.Reason = "congestion"
	}
	if signals.TrafficProfile == "bulk" && !signals.Congested {
		decision.CoalesceWindow = 20 * time.Millisecond
	}
	decision.PaddingOverhead = clampFloat(decision.PaddingOverhead, 0, c.cfg.MaxPaddingOverhead)
	decision.CoverProbability = clampFloat(decision.CoverProbability, 0, c.cfg.MaxCoverProbability)
	if decision.JitterMax > c.cfg.MaxJitter {
		decision.JitterMax = c.cfg.MaxJitter
	}
	return decision
}

func (c *Controller) Run(ctx context.Context, in <-chan Signals, out chan<- Decision) error {
	ticker := time.NewTicker(c.cfg.MinUpdateInterval)
	defer ticker.Stop()
	var latest Signals
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case sig := <-in:
			latest = sig
		case <-ticker.C:
			select {
			case out <- c.Decide(latest):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
}
