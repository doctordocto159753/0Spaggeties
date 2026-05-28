package dnsstrategy

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"
)

type Resolver interface {
	LookupIP(ctx context.Context, host string) ([]netip.Addr, error)
}

type ResolverFunc func(context.Context, string) ([]netip.Addr, error)

func (f ResolverFunc) LookupIP(ctx context.Context, host string) ([]netip.Addr, error) {
	return f(ctx, host)
}

type SystemResolver struct{}

func (SystemResolver) LookupIP(ctx context.Context, host string) ([]netip.Addr, error) {
	raw, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	out := make([]netip.Addr, 0, len(raw))
	for _, ip := range raw {
		if addr, ok := netip.AddrFromSlice(ip.IP); ok {
			out = append(out, addr.Unmap())
		}
	}
	return out, nil
}

type Engine struct {
	cfg       Config
	resolvers map[string]Resolver
}

type Query struct {
	Host       string
	Scope      Scope
	Source     string
	TargetKind string
}

type Result struct {
	OriginalHost string
	QueryHost    string
	ResolverTag  string
	Addresses    []netip.Addr
	Pinned       bool
	RemoteOnly   bool
}

func NewEngine(cfg Config, resolvers map[string]Resolver) (*Engine, error) {
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if resolvers == nil {
		resolvers = map[string]Resolver{}
	}
	for _, server := range cfg.Servers {
		if server.Enabled && server.Address == "system" {
			resolvers[server.Tag] = SystemResolver{}
		}
	}
	return &Engine{cfg: cfg, resolvers: resolvers}, nil
}

func (e *Engine) Config() Config { return e.cfg }

func (e *Engine) Resolve(ctx context.Context, q Query) (Result, error) {
	host := strings.TrimSpace(q.Host)
	if host == "" {
		return Result{}, fmt.Errorf("%w: host required", ErrInvalidConfig)
	}
	if q.Scope.IsTarget() && e.cfg.LeakPolicy.BlockLocalTargetResolution && !e.cfg.Scopes.Target.LocalResolutionAllowed {
		return Result{OriginalHost: host, QueryHost: host, RemoteOnly: true}, ErrLocalTargetResolution
	}
	queryHost := e.cfg.Alias(host, q.Scope)
	if addrs, pinned, err := e.cfg.Pin(queryHost, q.Scope); pinned {
		if err != nil {
			return Result{}, err
		}
		if err := e.cfg.CheckExpectIPs(addrs, nil); err != nil {
			return Result{}, err
		}
		return Result{OriginalHost: host, QueryHost: queryHost, Addresses: addrs, Pinned: true}, nil
	}
	rule := e.cfg.MatchRule(queryHost, q.Scope)
	resolverTag := e.cfg.Scopes.Endpoint.DefaultResolver
	expect := []string(nil)
	skipFallback := false
	if rule != nil && rule.Resolver != "" {
		resolverTag = rule.Resolver
		expect = rule.ExpectIPs
		skipFallback = rule.SkipFallback
	}
	addrs, err := e.resolveWithTag(ctx, resolverTag, queryHost)
	if err == nil {
		if expectErr := e.cfg.CheckExpectIPs(addrs, expect); expectErr == nil {
			return Result{OriginalHost: host, QueryHost: queryHost, ResolverTag: resolverTag, Addresses: addrs}, nil
		} else if skipFallback {
			return Result{}, expectErr
		}
	} else if skipFallback {
		return Result{}, err
	}
	for _, server := range e.cfg.Servers {
		if !server.Enabled || server.Tag == resolverTag {
			continue
		}
		addrs, fallbackErr := e.resolveWithTag(ctx, server.Tag, queryHost)
		if fallbackErr != nil {
			continue
		}
		if err := e.cfg.CheckExpectIPs(addrs, server.ExpectIPs); err != nil {
			continue
		}
		return Result{OriginalHost: host, QueryHost: queryHost, ResolverTag: server.Tag, Addresses: addrs}, nil
	}
	if err != nil {
		return Result{}, err
	}
	return Result{}, ErrExpectIPMismatch
}

func (e *Engine) resolveWithTag(ctx context.Context, tag, host string) ([]netip.Addr, error) {
	resolver, ok := e.resolvers[tag]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNoResolver, tag)
	}
	return resolver.LookupIP(ctx, host)
}
