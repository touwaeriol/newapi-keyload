package common

import "time"

// Version is overwritten at build time: -ldflags "-X github.com/touwaeriol/newapi-keyload/common.Version=..."
var Version = "v0.0.0-dev"

var StartTime = time.Now().Unix()

const SystemName = "KeyDispatch"

// GetTimestamp returns the current unix time in seconds.
func GetTimestamp() int64 {
	return time.Now().Unix()
}
