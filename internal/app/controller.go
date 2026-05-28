package app

import (
	"errors"

	"falafel/internal/observability"
)

var ErrNotRunning = errors.New("app: runtime not running")

type Controller interface {
	Start(path string) error
	Stop() error
	Status() observability.RuntimeStatus
	RecentEvents() []observability.Event
	RunDiagnostic(name string) (observability.DiagnosticResult, error)
	ListDiagnostics() []string
	ProfileDescriptors() []ProfileDescriptor
	ExportSupportBundle() (string, error)
}

type ProfileDescriptor struct {
	Name                 string
	DisplayName          string
	Description          string
	Stability            string
	Shareable            bool
	SupportsHTTPConnect  bool
	SupportsSOCKS5       bool
	RequiresRemoteDeploy bool
	RequiresMITM         bool
}
