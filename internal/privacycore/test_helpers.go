package privacycore

import "net"

func NewTestStreamPair(master []byte, opts StreamOptions) (*Stream, *Stream, error) {
	clientRaw, serverRaw := net.Pipe()
	client, err := WrapClient(clientRaw, master, opts)
	if err != nil {
		_ = clientRaw.Close()
		_ = serverRaw.Close()
		return nil, nil, err
	}
	server, err := WrapServer(serverRaw, master, opts)
	if err != nil {
		_ = client.Close()
		_ = serverRaw.Close()
		return nil, nil, err
	}
	return client, server, nil
}
