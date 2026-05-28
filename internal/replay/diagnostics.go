package replay

type DiagnosticResult struct {
	Name     string
	OK       bool
	Backend  string
	Warnings []string
}

func CheckConfig(cfg Config, production bool, multiNode bool) DiagnosticResult {
	cfg.ApplyDefaults()
	res := DiagnosticResult{Name: "replay.check-config", OK: true, Backend: cfg.Backend}
	if err := cfg.Validate(production); err != nil {
		res.OK = false
		res.Warnings = append(res.Warnings, err.Error())
	}
	if production && multiNode && cfg.Backend == "memory" {
		res.Warnings = append(res.Warnings, "memory replay backend is single-process only")
	}
	return res
}
