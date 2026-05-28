package mhrbridge

import (
	"falafel/internal/config"
	"falafel/internal/profile"
)

var Descriptor = profile.Descriptor{
	Name:                 config.ProfileMHRBridge,
	DisplayName:          "MHR Bridge",
	Description:          "Google-fronted and Worker-assisted profile authentic to mhr-cfw connection model.",
	Stability:            "operational",
	Shareable:            false,
	SupportsHTTPConnect:  true,
	SupportsSOCKS5:       true,
	RequiresRemoteDeploy: true,
	RequiresMITM:         false,
}
