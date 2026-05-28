package replay

func SafeLabels(profile, purpose, backend string) map[string]string {
	return map[string]string{
		"profile": profile,
		"purpose": purpose,
		"backend": backend,
	}
}
