package privacycore

import (
	"bytes"
	"context"
	"io"
	"time"
)

type Reader struct {
	codec    *Codec
	replay   *ReplayGuard
	r        io.Reader
	observer FrameObserver
	buf      bytes.Buffer
	closed   bool
}

func NewReader(r io.Reader, codec *Codec, replay *ReplayGuard, observer ...FrameObserver) *Reader {
	var obs FrameObserver
	if len(observer) > 0 {
		obs = observer[0]
	}
	return &Reader{r: r, codec: codec, replay: replay, observer: obs}
}

func (r *Reader) Read(p []byte) (int, error) {
	for r.buf.Len() == 0 {
		frame, err := r.codec.ReadFrame(r.r)
		if err != nil {
			return 0, err
		}
		if r.replay != nil {
			if err := r.replay.Check(frame, time.Now().UTC(), 10*time.Second); err != nil {
				return 0, err
			}
		}
		if r.observer != nil {
			r.observer(frame.Type, len(frame.Payload))
		}
		switch frame.Type {
		case FrameData:
			_, _ = r.buf.Write(frame.Payload)
		case FramePAD, FrameCover, FramePing, FramePong:
			continue
		case FrameClose:
			r.closed = true
			return 0, io.EOF
		case FrameReset:
			r.closed = true
			return 0, ErrClosed
		default:
			return 0, ErrUnsupportedFrame
		}
	}
	return r.buf.Read(p)
}

func (r *Reader) DrainUntilClose(ctx context.Context) error {
	buf := make([]byte, 4096)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if _, err := r.Read(buf); err != nil {
			return err
		}
	}
}

func (r *Reader) Close() {
	if r.replay != nil {
		r.replay.Close()
	}
	r.closed = true
}
