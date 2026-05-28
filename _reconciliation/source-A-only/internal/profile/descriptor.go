package profile

import "falafel/internal/config"

type Descriptor struct {
	Name                 config.ProfileName
	DisplayName          string
	Description          string
	Stability            string
	Shareable            bool
	SupportsHTTPConnect  bool
	SupportsSOCKS5       bool
	RequiresRemoteDeploy bool
	RequiresMITM         bool
}

func Descriptors() []Descriptor {
	return []Descriptor{
		{
			Name:                 config.ProfileNational,
			DisplayName:          "National Server",
			Description:          "Legacy migration profile",
			Stability:            "migration",
			Shareable:            false,
			SupportsHTTPConnect:  true,
			SupportsSOCKS5:       true,
			RequiresRemoteDeploy: true,
		},
		{
			Name:                 config.ProfileReality,
			DisplayName:          "Reality Server",
			Description:          "Reality/Xray-based profile for explicit operator-managed endpoints.",
			Stability:            "operational",
			Shareable:            true,
			SupportsHTTPConnect:  true,
			SupportsSOCKS5:       true,
			RequiresRemoteDeploy: true,
		},
		{
			Name:                 config.ProfilePostchi,
			DisplayName:          "Postchiha",
			Description:          "Private multi-hop profile using Postchi workers, edge routing, sealed envelopes, and finalizer egress.",
			Stability:            "operational",
			Shareable:            false,
			SupportsHTTPConnect:  true,
			SupportsSOCKS5:       true,
			RequiresRemoteDeploy: true,
		},
		{
			Name:                 config.ProfileMHRBridge,
			DisplayName:          "MHR Bridge",
			Description:          "Google-fronted and Worker-assisted profile authentic to mhr-cfw connection model.",
			Stability:            "operational",
			Shareable:            false,
			SupportsHTTPConnect:  true,
			SupportsSOCKS5:       true,
			RequiresRemoteDeploy: true,
			RequiresMITM:         false,
		},
		{
			Name:                 config.ProfileCDNFinalizer,
			DisplayName:          "CDN Finalizer",
			Description:          "CDN-to-finalizer stream profile",
			Stability:            "planned",
			Shareable:            false,
			SupportsHTTPConnect:  true,
			SupportsSOCKS5:       true,
			RequiresRemoteDeploy: true,
		},
	}
}
