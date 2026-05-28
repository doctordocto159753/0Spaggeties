package privacycore

type Shaper struct {
	padding PaddingPolicy
}

func NewShaper(cfg PaddingConfig) Shaper {
	return Shaper{padding: NewPaddingPolicy(cfg)}
}

func (s Shaper) PadFor(payloadLen int) ([]byte, error) {
	return s.padding.Generate(payloadLen)
}
