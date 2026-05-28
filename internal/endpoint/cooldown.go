package endpoint

import "time"

var now = time.Now

func zeroTime() time.Time { return time.Time{} }
