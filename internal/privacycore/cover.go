package privacycore

import (
	"context"
	"math/rand/v2"
	"time"
)

type CoverGenerator struct {
	cfg CoverConfig
}

func NewCoverGenerator(cfg CoverConfig) CoverGenerator {
	def := DefaultConfig().Cover
	if cfg.Probability == 0 {
		cfg.Probability = def.Probability
	}
	if cfg.MinInterval == 0 {
		cfg.MinInterval = def.MinInterval
	}
	if cfg.MaxInterval == 0 {
		cfg.MaxInterval = def.MaxInterval
	}
	if cfg.MaxCoverFrameSize == 0 {
		cfg.MaxCoverFrameSize = def.MaxCoverFrameSize
	}
	if cfg.StopWhenIdleFor == 0 {
		cfg.StopWhenIdleFor = def.StopWhenIdleFor
	}
	return CoverGenerator{cfg: cfg}
}

func (g CoverGenerator) Run(ctx context.Context, writer interface {
	WriteFrame(FrameType, []byte) error
}, idleSince func() time.Time) error {
	if !g.cfg.Enabled {
		return nil
	}
	for {
		delay := g.nextInterval()
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		if idleSince != nil && time.Since(idleSince()) > g.cfg.StopWhenIdleFor {
			return nil
		}
		if rand.Float64() > g.cfg.Probability {
			continue
		}
		size := 1
		if g.cfg.MaxCoverFrameSize > 1 {
			size += rand.IntN(g.cfg.MaxCoverFrameSize)
		}
		payload, err := randomPad(size)
		if err != nil {
			return err
		}
		if err := writer.WriteFrame(FrameCover, payload); err != nil {
			return err
		}
	}
}

func (g CoverGenerator) nextInterval() time.Duration {
	if g.cfg.MaxInterval <= g.cfg.MinInterval {
		return g.cfg.MinInterval
	}
	return g.cfg.MinInterval + time.Duration(rand.Int64N(int64(g.cfg.MaxInterval-g.cfg.MinInterval)+1))
}
