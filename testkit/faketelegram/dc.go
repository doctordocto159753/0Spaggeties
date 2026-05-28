package faketelegram

import (
	"io"
	"net"
)

type DC struct {
	ln net.Listener
}

func Start() (*DC, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	d := &DC{ln: ln}
	go d.acceptLoop()
	return d, nil
}

func (d *DC) Addr() string {
	if d == nil || d.ln == nil {
		return ""
	}
	return d.ln.Addr().String()
}

func (d *DC) Close() error {
	if d == nil || d.ln == nil {
		return nil
	}
	return d.ln.Close()
}

func (d *DC) acceptLoop() {
	for {
		conn, err := d.ln.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			defer c.Close()
			_, _ = io.Copy(c, c)
		}(conn)
	}
}
