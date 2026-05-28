package security

import (
	"os"
	"strings"
	"testing"
)

func TestP2SecurityArtifactsExist(t *testing.T) {
	required := []string{
		"../../docs/ECH_GUIDE.md",
		"../../docs/ECH_IMPLEMENTATION.md",
		"../../docs/ECH_OPERATOR_GUIDE.md",
		"../../docs/ECH_DIAGNOSTICS.md",
		"../../docs/ECH_PROVIDER_SETUP.md",
		"../../docs/ECH_LIMITATIONS.md",
		"../../docs/REPLAY_BACKENDS.md",
		"../../docs/MULTI_FINALIZER_REPLAY.md",
		"../../docs/QA_GATES.md",
		"../../docs/SOAK_TESTING.md",
		"../../docs/RELEASE_SECURITY_GATE.md",
		"../../docs/ADAPTIVE_SHAPING.md",
		"../../docs/THREAT_MODEL.md",
		"../../docs/SECURITY_REVIEW_CHECKLIST.md",
		"../../docs/QUIC_POSTURE.md",
		"../../scripts/qa/soak.sh",
		"../../scripts/qa/race.sh",
		"../../scripts/qa/fd_census.sh",
		"../../scripts/qa/resource_baseline.sh",
		"../../scripts/qa/release_gate.sh",
		"../../scripts/qa/soak.ps1",
		"../../scripts/qa/race.ps1",
		"../../scripts/qa/resource_baseline.ps1",
		"../../scripts/qa/release_gate.ps1",
		"../../apps-script/mhr_bridge/Code.gs",
		"../../apps-script/mhr_bridge/appsscript.json",
		"../../apps-script/mhr_bridge/README.md",
		"../../apps-script/mhr_bridge/DEPLOYMENT.md",
		"../../apps-script/mhr_bridge/SECURITY.md",
		"../../apps-script/mhr_bridge/examples/request.json",
		"../../apps-script/mhr_bridge/examples/response.json",
		"../../docs/mhr_bridge/BOOTSTRAP_TICKET_SPEC.md",
	}
	for _, path := range required {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("missing P2 artifact %s: %v", path, err)
		}
		if info.Size() == 0 {
			t.Fatalf("empty P2 artifact %s", path)
		}
	}
}

func TestP2QAScriptsReportPassFail(t *testing.T) {
	required := []string{
		"../../scripts/qa/soak.sh",
		"../../scripts/qa/race.sh",
		"../../scripts/qa/fd_census.sh",
		"../../scripts/qa/resource_baseline.sh",
		"../../scripts/qa/release_gate.sh",
		"../../scripts/qa/soak.ps1",
		"../../scripts/qa/race.ps1",
		"../../scripts/qa/resource_baseline.ps1",
		"../../scripts/qa/release_gate.ps1",
	}
	for _, path := range required {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		if !strings.Contains(text, "PASS") {
			t.Fatalf("%s does not print PASS", path)
		}
		if strings.Contains(path, "release_gate") && !strings.Contains(text, "FAIL") {
			t.Fatalf("%s does not print FAIL for missing gates", path)
		}
	}
}

func TestP2DocsDoNotClaimUniversalECHOrInvisibility(t *testing.T) {
	for _, path := range []string{"../../README.md", "../../README.fa.md", "../../docs/ECH_GUIDE.md", "../../docs/ECH_LIMITATIONS.md", "../../docs/THREAT_MODEL.md"} {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ToLower(string(body))
		for _, forbidden := range []string{"universal ech support", "guarantees invisibility", "full dpi bypass"} {
			if strings.Contains(text, forbidden) {
				t.Fatalf("%s contains unsupported claim %q", path, forbidden)
			}
		}
	}
}
