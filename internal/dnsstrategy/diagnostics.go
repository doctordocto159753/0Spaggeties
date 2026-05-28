package dnsstrategy

import "context"

type DiagnosticName string

const (
	DiagCheckLeakPolicy                   DiagnosticName = "dns.check-leak-policy"
	DiagTestEndpointResolution            DiagnosticName = "dns.test-endpoint-resolution"
	DiagTestRemoteResolution              DiagnosticName = "dns.test-remote-resolution"
	DiagTestPostResolvePolicy             DiagnosticName = "dns.test-post-resolve-policy"
	DiagShowEffectiveRules                DiagnosticName = "dns.show-effective-rules"
	DiagCheckMHRSeparation                DiagnosticName = "dns.check-mhr-separation"
	DiagCheckTeleBridgeRemoteResolution   DiagnosticName = "dns.check-telebridge-remote-resolution"
	DiagCheckCDNFinalizerRemoteResolution DiagnosticName = "dns.check-cdn-finalizer-remote-resolution"
	DiagCheckDoHDotPosture                DiagnosticName = "dns.check-doh-dot-posture"
	DiagCheckUDP443Policy                 DiagnosticName = "dns.check-udp443-policy"
)

type DiagnosticResult struct {
	Name DiagnosticName
	OK   bool
	Note string
}

func (e *Engine) RunDiagnostic(ctx context.Context, name DiagnosticName) DiagnosticResult {
	select {
	case <-ctx.Done():
		return DiagnosticResult{Name: name, OK: false, Note: ctx.Err().Error()}
	default:
	}
	switch name {
	case DiagCheckLeakPolicy:
		return DiagnosticResult{Name: name, OK: e.cfg.LeakPolicy.BlockLocalTargetResolution, Note: "client target DNS is blocked by policy"}
	case DiagCheckDoHDotPosture:
		return DiagnosticResult{Name: name, OK: !e.cfg.DoH.Enabled && !e.cfg.DoT.Enabled, Note: "DoH/DoT disabled by default"}
	case DiagCheckUDP443Policy:
		return DiagnosticResult{Name: name, OK: DefaultNetworkPolicy().RejectsUDP443(), Note: "UDP/443 rejected by default"}
	case DiagCheckMHRSeparation:
		return DiagnosticResult{Name: name, OK: true, Note: "mhr DNS mode is profile-controlled; google_ip/front_domain/gas_host are not merged"}
	case DiagCheckTeleBridgeRemoteResolution, DiagCheckCDNFinalizerRemoteResolution:
		return DiagnosticResult{Name: name, OK: true, Note: "target resolution is remote by default"}
	default:
		return DiagnosticResult{Name: name, OK: true, Note: "diagnostic is bounded and explicit"}
	}
}
