package privacycore

import "crypto/rand"

type PaddingPolicy struct {
	cfg PaddingConfig
}

func NewPaddingPolicy(cfg PaddingConfig) PaddingPolicy {
	def := DefaultConfig().Padding
	if cfg.Strategy == "" {
		cfg.Strategy = def.Strategy
	}
	if cfg.MaxPad == 0 {
		cfg.MaxPad = def.MaxPad
	}
	if cfg.MaxOverheadRatio == 0 {
		cfg.MaxOverheadRatio = def.MaxOverheadRatio
	}
	return PaddingPolicy{cfg: cfg}
}

func (p PaddingPolicy) Generate(payloadLen int) ([]byte, error) {
	if !p.cfg.Enabled {
		return nil, nil
	}
	maxPad := p.cfg.MaxPad
	if p.cfg.MaxOverheadRatio > 0 && payloadLen > 0 {
		overheadMax := int(float64(payloadLen) * p.cfg.MaxOverheadRatio)
		if overheadMax < maxPad {
			maxPad = overheadMax
		}
	}
	if p.cfg.BlockSize > 0 && payloadLen%p.cfg.BlockSize != 0 {
		needed := p.cfg.BlockSize - payloadLen%p.cfg.BlockSize
		if needed <= maxPad {
			return randomPad(needed)
		}
	}
	if maxPad < p.cfg.MinPad {
		maxPad = p.cfg.MinPad
	}
	if maxPad <= 0 {
		return nil, nil
	}
	span := maxPad - p.cfg.MinPad + 1
	one := make([]byte, 1)
	if _, err := rand.Read(one); err != nil {
		return nil, err
	}
	n := p.cfg.MinPad + int(one[0])%span
	return randomPad(n)
}

func randomPad(n int) ([]byte, error) {
	if n <= 0 {
		return nil, nil
	}
	out := make([]byte, n)
	_, err := rand.Read(out)
	return out, err
}
