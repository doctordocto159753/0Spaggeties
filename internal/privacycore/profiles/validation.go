package profiles

func IsSupported(name string) bool {
	for _, supported := range Supported() {
		if supported == name {
			return true
		}
	}
	return false
}
