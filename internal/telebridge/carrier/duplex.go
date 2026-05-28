package carrier

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"

	"falafel/internal/transport"
)

type PumpResult struct {
	BytesAB uint64
	BytesBA uint64
	ErrAB   error
	ErrBA   error
}

type DuplexPump struct {
	BufferPool *transport.BufferPool
}

func (p *DuplexPump) Run(ctx context.Context, a io.ReadWriteCloser, b io.ReadWriteCloser) PumpResult {
	var bytesAB atomic.Uint64
	var bytesBA atomic.Uint64
	errCh := make(chan error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		n, err := copyCount(a, b, p.BufferPool)
		if n > 0 {
			bytesAB.Add(uint64(n))
		}
		if hc, ok := a.(transport.HalfCloser); ok {
			_ = hc.CloseWrite()
		}
		errCh <- normalize(err)
	}()
	go func() {
		defer wg.Done()
		n, err := copyCount(b, a, p.BufferPool)
		if n > 0 {
			bytesBA.Add(uint64(n))
		}
		if hc, ok := b.(transport.HalfCloser); ok {
			_ = hc.CloseWrite()
		}
		errCh <- normalize(err)
	}()
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	var result PumpResult
	for i := 0; i < 2; i++ {
		select {
		case <-ctx.Done():
			result.ErrAB = ctx.Err()
			result.ErrBA = ctx.Err()
			_ = a.Close()
			_ = b.Close()
			<-done
			result.BytesAB = bytesAB.Load()
			result.BytesBA = bytesBA.Load()
			return result
		case err := <-errCh:
			if result.ErrAB == nil {
				result.ErrAB = err
			} else if result.ErrBA == nil {
				result.ErrBA = err
			}
		}
	}
	_ = a.Close()
	_ = b.Close()
	<-done
	result.BytesAB = bytesAB.Load()
	result.BytesBA = bytesBA.Load()
	return result
}

func copyCount(dst io.Writer, src io.Reader, pool *transport.BufferPool) (int64, error) {
	if pool == nil {
		return io.Copy(dst, src)
	}
	buf := pool.Get()
	defer pool.Put(buf)
	return io.CopyBuffer(dst, src, buf)
}

func normalize(err error) error {
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) {
		return nil
	}
	return err
}
