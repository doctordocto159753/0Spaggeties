package privacycore

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

type StreamOptions struct {
	KeyID         string
	SessionID     string
	Profile       string
	Purpose       string
	Replay        ReplayConfig
	Config        Config
	FrameObserver FrameObserver
}

type FrameObserver func(FrameType, int)

type Stream struct {
	raw          io.ReadWriteCloser
	reader       *Reader
	writer       *Writer
	cancel       context.CancelFunc
	coverDone    chan struct{}
	lastActivity atomic.Int64
	once         sync.Once
}

func WrapClient(raw io.ReadWriteCloser, master []byte, opts StreamOptions) (*Stream, error) {
	return wrapStream(raw, master, opts, ClientToServer, ServerToClient)
}

func WrapServer(raw io.ReadWriteCloser, master []byte, opts StreamOptions) (*Stream, error) {
	return wrapStream(raw, master, opts, ServerToClient, ClientToServer)
}

func wrapStream(raw io.ReadWriteCloser, master []byte, opts StreamOptions, send, receive Direction) (*Stream, error) {
	keys, err := DeriveSessionKeys(master, opts.KeyID, opts.SessionID, opts.Profile, opts.Purpose)
	if err != nil {
		return nil, err
	}
	writeCodec, err := NewCodec(keys, send)
	if err != nil {
		return nil, err
	}
	readCodec, err := NewCodec(keys, receive)
	if err != nil {
		return nil, err
	}
	replayCfg := opts.Replay
	if replayCfg.Window == 0 || replayCfg.MaxEntries == 0 || replayCfg.SequenceWindow == 0 {
		defaultReplay := DefaultConfig().Replay
		if replayCfg.Window == 0 {
			replayCfg.Window = defaultReplay.Window
		}
		if replayCfg.MaxEntries == 0 {
			replayCfg.MaxEntries = defaultReplay.MaxEntries
		}
		if replayCfg.SequenceWindow == 0 {
			replayCfg.SequenceWindow = defaultReplay.SequenceWindow
		}
	}
	cfg := opts.Config
	cfg.ApplyDefaults()
	ctx, cancel := context.WithCancel(context.Background())
	stream := &Stream{
		raw:    raw,
		reader: NewReader(raw, readCodec, NewReplayGuard(replayCfg), opts.FrameObserver),
		writer: NewShapingWriter(ctx, raw, writeCodec, cfg),
		cancel: cancel,
	}
	stream.lastActivity.Store(time.Now().UnixNano())
	if cfg.Cover.Enabled {
		stream.coverDone = make(chan struct{})
		cover := NewCoverGenerator(cfg.Cover)
		go func() {
			defer close(stream.coverDone)
			_ = cover.Run(ctx, stream.writer, func() time.Time {
				return time.Unix(0, stream.lastActivity.Load())
			})
		}()
	}
	return stream, nil
}

func (s *Stream) Read(p []byte) (int, error) {
	n, err := s.reader.Read(p)
	if n > 0 {
		s.lastActivity.Store(time.Now().UnixNano())
	}
	return n, err
}

func (s *Stream) Write(p []byte) (int, error) {
	n, err := s.writer.Write(p)
	if n > 0 {
		s.lastActivity.Store(time.Now().UnixNano())
	}
	return n, err
}

func (s *Stream) WriteFrame(t FrameType, payload []byte) error {
	return s.writer.WriteFrame(t, payload)
}

func (s *Stream) CloseWrite() error {
	if err := s.writer.Close(); err != nil {
		return err
	}
	if s.cancel != nil {
		s.cancel()
	}
	if half, ok := s.raw.(interface{ CloseWrite() error }); ok {
		return half.CloseWrite()
	}
	return nil
}

func (s *Stream) Close() error {
	var err error
	s.once.Do(func() {
		if s.cancel != nil {
			s.cancel()
		}
		err = s.raw.Close()
		if s.coverDone != nil {
			<-s.coverDone
		}
		_ = s.writer.MarkClosed()
		s.reader.Close()
	})
	return err
}
