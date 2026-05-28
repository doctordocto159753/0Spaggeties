package app

import (
	"time"

	"falafel/internal/profile"
)

type RuntimeState string

const (
	RuntimeStopped  RuntimeState = "stopped"
	RuntimeStarting RuntimeState = "starting"
	RuntimeRunning  RuntimeState = "running"
	RuntimeStopping RuntimeState = "stopping"
	RuntimeFailed   RuntimeState = "failed"
)

type RuntimeStatus struct {
	State         RuntimeState
	ActiveProfile string
	ListenAddrs   []string
	StartedAt     time.Time
	LastError     string
	ProfileHealth profile.Health
}

type Event struct {
	Time      time.Time
	Level     string
	Component string
	Message   string
	Fields    map[string]string
}
