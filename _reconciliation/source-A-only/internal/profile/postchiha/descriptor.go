package postchiha

import (
	"falafel/internal/config"
	"falafel/internal/profile"
)

var Descriptor = profile.Descriptor{
	Name:                 config.ProfilePostchi,
	DisplayName:          "Postchiha",
	Description:          "Private multi-hop profile using Postchi workers, edge routing, sealed envelopes, and finalizer egress.",
	Stability:            "operational",
	Shareable:            false,
	SupportsHTTPConnect:  true,
	SupportsSOCKS5:       true,
	RequiresRemoteDeploy: true,
	RequiresMITM:         false,
}
