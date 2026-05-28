package transport

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
)

// BufferPool exposes the shared buffer pool used by the pump. Profiles can
// register their preferred buffer size at startup. The pump only uses this
// pool indirectly via Copy.
type BufferPool struct {
	sizeBytes int
	pool      sync.Pool
}

// NewBufferPool returns a pool that yields fresh slices of sizeBytes.
// A non-positive size falls back to 64 KiB which mirrors the project default.
func NewBufferPool(sizeBytes int) *BufferPool {
	if sizeBytes <= 0 {
		sizeBytes = 64 * 1024
	}
	bp := &BufferPool{sizeBytes: sizeBytes}
	bp.pool.New = func() any {
		buf := make([]byte, bp.sizeBytes)
		return &buf
	}
	return bp
}

// Get returns a pooled buffer. Callers must return it with Put when done.
func (p *BufferPool) Get() []byte {
	bp := p.pool.Get().(*[]byte)
	return *bp
}

// Put returns a buffer to the pool. Buffers with a different size are
// silently discarded to avoid pool poisoning.
func (p *BufferPool) Put(buf []byte) {
	if len(buf) != p.sizeBytes {
		return
	}
	p.pool.Put(&buf)
}

// Pump performs a full-duplex copy between client and upstream until both
// directions complete. Each direction runs in its own goroutine and they
// communicate end-of-stream via half-close when supported. The function
// returns the first non-EOF error encountered, or nil if the streams ended
// normally.
//
// Pump deliberately does not implement retries or migration. Once it is
// called the stream is treated as live; any error tears it down.
func Pump(ctx context.Context, client, upstream io.ReadWriteCloser, pool *BufferPool) error {
	if pool == nil {
		pool = NewBufferPool(0)
	}

	type result struct {
		err error
	}

	res := make(chan result, 2)
	var wg sync.WaitGroup
	wg.Add(2)

	// client -> upstream
	go func() {
		defer wg.Done()
		buf := pool.Get()
		defer pool.Put(buf)
		_, err := io.CopyBuffer(upstream, client, buf)
		halfClose(upstream)
		res <- result{err: filterCopyErr(err)}
	}()

	// upstream -> client
	go func() {
		defer wg.Done()
		buf := pool.Get()
		defer pool.Put(buf)
		_, err := io.CopyBuffer(client, upstream, buf)
		halfClose(client)
		res <- result{err: filterCopyErr(err)}
	}()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-ctx.Done():
		_ = client.Close()
		_ = upstream.Close()
		<-done
	case <-done:
	}

	close(res)

	var firstErr error
	for r := range res {
		if r.err != nil && firstErr == nil {
			firstErr = r.err
		}
	}
	return firstErr
}

func halfClose(stream io.ReadWriteCloser) {
	if hc, ok := stream.(HalfCloser); ok {
		_ = hc.CloseWrite()
		return
	}
	if tcp, ok := stream.(*net.TCPConn); ok {
		_ = tcp.CloseWrite()
	}
}

func filterCopyErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, io.EOF) {
		return nil
	}
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}
