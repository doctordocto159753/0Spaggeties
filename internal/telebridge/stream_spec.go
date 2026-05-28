package telebridge

import (
	"time"

	"falafel/internal/transport"
)

type StreamSpec struct {
	SessionID  string
	TargetHost string
	TargetPort int
	Protocol   string
	CreatedAt  time.Time
	ClientID   string
	Ingress    string
}

func SpecFromTarget(sessionID string, target transport.Target, clientID, ingress string) StreamSpec {
	return StreamSpec{
		SessionID:  sessionID,
		TargetHost: target.Host,
		TargetPort: target.Port,
		Protocol:   "tcp",
		CreatedAt:  time.Now(),
		ClientID:   clientID,
		Ingress:    ingress,
	}
}
