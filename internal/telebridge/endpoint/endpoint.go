package endpoint

import "time"

type Endpoint struct {
	Name       string
	URL        string
	SNI        string
	HostHeader string
	Weight     int
	Priority   int
	Carrier    string
}

type DialResult struct {
	Err      error
	Duration time.Duration
}
