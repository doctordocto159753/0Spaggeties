# Apps Script Raw TCP Limitation

Apps Script cannot carry arbitrary full-duplex raw TCP streams.

Do not use Apps Script for MTProto, SSH, IMAP, SOCKS tunneling, opaque TCP, or WebSocket tunneling. Raw TCP must use a stream-capable component such as TeleBridge, `cdn_finalizer`, or a Worker stream path.

`raw_tcp_bootstrap` is delegation only: Apps Script validates the request and returns a short-lived signed descriptor pointing to a stream-capable carrier. It does not proxy bytes.
