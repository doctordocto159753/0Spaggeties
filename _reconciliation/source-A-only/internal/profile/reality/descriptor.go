package reality

import (
	"falafel/internal/config"
	"falafel/internal/profile"
)

var Descriptor = profile.Descriptor{
	Name:                 config.ProfileReality,
	DisplayName:          "Reality Server",
	Description:          "Reality/Xray-based profile for explicit operator-managed endpoints.",
	Stability:            "operational",
	Shareable:            true,
	SupportsHTTPConnect:  true,
	SupportsSOCKS5:       true,
	RequiresRemoteDeploy: true,
	RequiresMITM:         false,
}
