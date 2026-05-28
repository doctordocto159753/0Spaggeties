package privacycore

import (
	"context"
	"crypto/rand"
	"io"
	"sync"
	"time"
)

type Writer struct {
	ctx           context.Context
	codec         *Codec
	w             io.Writer
	mu            sync.Mutex
	writeMu       sync.Mutex
	seq           uint64
	closed        bool
	padding       PaddingPolicy
	scheduler     *Scheduler
	schedulerDone chan struct{}
	schedulerErr  error
}

func NewWriter(w io.Writer, codec *Codec) *Writer {
	return &Writer{ctx: context.Background(), w: w, codec: codec}
}

func NewShapingWriter(ctx context.Context, w io.Writer, codec *Codec, cfg Config) *Writer {
	if ctx == nil {
		ctx = context.Background()
	}
	writer := &Writer{
		ctx:     ctx,
		w:       w,
		codec:   codec,
		padding: NewPaddingPolicy(cfg.Padding),
	}
	if cfg.Timing.Enabled {
		writer.scheduler = NewScheduler(cfg.Timing)
		writer.schedulerDone = make(chan struct{})
		go writer.runScheduler()
	}
	return writer
}

func (w *Writer) Write(p []byte) (int, error) {
	if err := w.WriteFrame(FrameData, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (w *Writer) WriteFrame(t FrameType, payload []byte) error {
	if t == FrameData {
		if err := w.writeOne(t, payload); err != nil {
			return err
		}
		pad, err := w.padding.Generate(len(payload))
		if err != nil {
			return err
		}
		if len(pad) > 0 {
			if err := w.writeOne(FramePAD, pad); err != nil {
				return err
			}
		}
		return nil
	}
	return w.writeOne(t, payload)
}

func (w *Writer) writeOne(t FrameType, payload []byte) error {
	if w.scheduler != nil {
		return w.scheduler.EnqueueWait(w.ctx, ScheduledFrame{Type: t, Payload: payload})
	}
	return w.writeDirect(t, payload)
}

func (w *Writer) writeDirect(t FrameType, payload []byte) error {
	w.writeMu.Lock()
	defer w.writeMu.Unlock()

	w.mu.Lock()
	if w.closed && (t == FrameData || t == FramePAD || t == FrameCover) {
		w.mu.Unlock()
		return ErrClosed
	}
	tracking, err := NewTrackingID()
	if err != nil {
		w.mu.Unlock()
		return err
	}
	frame := Frame{
		Type:       t,
		Sequence:   w.seq,
		TrackingID: tracking,
		IssuedAt:   time.Now().UTC(),
		Payload:    payload,
	}
	w.seq++
	encoded, err := w.codec.Seal(frame)
	if err != nil {
		w.mu.Unlock()
		return err
	}
	w.mu.Unlock()
	if _, err := w.w.Write(encoded); err != nil {
		return err
	}
	if t == FrameClose || t == FrameReset {
		w.mu.Lock()
		w.closed = true
		w.mu.Unlock()
	}
	return nil
}

func (w *Writer) Close() error {
	if err := w.WriteFrame(FrameClose, nil); err != nil {
		return err
	}
	if w.scheduler != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := w.scheduler.Flush(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (w *Writer) MarkClosed() error {
	w.mu.Lock()
	w.closed = true
	w.mu.Unlock()
	if w.scheduler != nil {
		w.scheduler.Close()
		if w.schedulerDone != nil {
			<-w.schedulerDone
		}
	}
	return nil
}

func (w *Writer) runScheduler() {
	defer close(w.schedulerDone)
	for frame := range w.scheduler.Frames() {
		if err := w.writeDirect(frame.Type, frame.Payload); err != nil {
			frame.acknowledge(err)
			w.mu.Lock()
			if w.schedulerErr == nil {
				w.schedulerErr = err
			}
			w.closed = true
			w.mu.Unlock()
			w.scheduler.Cancel()
			return
		}
		frame.acknowledge(nil)
	}
}

func randomBytes(n int) ([]byte, error) {
	out := make([]byte, n)
	if n == 0 {
		return out, nil
	}
	_, err := rand.Read(out)
	return out, err
}
