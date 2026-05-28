package dnsstrategy

type Scope string

const (
	ScopeEndpoint       Scope = "endpoint"
	ScopeTarget         Scope = "target"
	ScopeDiagnostics    Scope = "diagnostics"
	ScopeMHRDiagnostics Scope = "mhr_diagnostics"
)

type DomainStrategy string

const (
	StrategyAsIs              DomainStrategy = "AsIs"
	StrategyEndpointUseIP     DomainStrategy = "EndpointUseIP"
	StrategyRemoteTarget      DomainStrategy = "RemoteTarget"
	StrategyProfileControlled DomainStrategy = "ProfileControlled"
)

func (s Scope) IsTarget() bool {
	return s == ScopeTarget
}
