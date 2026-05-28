package fingerprint

const (
	ProfileDefault       = "default"
	ProfileConservative  = "conservative"
	ProfileChromeLike    = "chrome_like"
	ProfileCDNLike       = "cdn_like"
	ProfileAPIClient     = "api_client"
	ProfileLowNoise      = "low_noise"
	ProfileCustomDevOnly = "custom_dev_only"
)

func SupportedProfiles() []string {
	return []string{
		ProfileDefault,
		ProfileConservative,
		ProfileChromeLike,
		ProfileCDNLike,
		ProfileAPIClient,
		ProfileLowNoise,
		ProfileCustomDevOnly,
	}
}

func validProfile(profile string) bool {
	for _, p := range SupportedProfiles() {
		if p == profile {
			return true
		}
	}
	return false
}
