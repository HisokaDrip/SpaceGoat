package dupes

import "time"

func tick() <-chan time.Time { return time.After(150 * time.Millisecond) }
