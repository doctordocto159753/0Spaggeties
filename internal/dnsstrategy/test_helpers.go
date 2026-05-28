package dnsstrategy

import (
	"context"
	"net/netip"
)

func FakeResolver(addrs ...string) Resolver {
	parsed := make([]netip.Addr, 0, len(addrs))
	for _, raw := range addrs {
		parsed = append(parsed, netip.MustParseAddr(raw))
	}
	return ResolverFunc(func(context.Context, string) ([]netip.Addr, error) {
		return parsed, nil
	})
}

func FakeResolverByHost(values map[string][]string) Resolver {
	return ResolverFunc(func(_ context.Context, host string) ([]netip.Addr, error) {
		raw := values[host]
		out := make([]netip.Addr, 0, len(raw))
		for _, ip := range raw {
			out = append(out, netip.MustParseAddr(ip))
		}
		return out, nil
	})
}
