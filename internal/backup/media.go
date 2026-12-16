package backup

import "sync"

// MediaWrite coordinates the application's file writes with a backup snapshot.
var media sync.RWMutex

func MediaWrite() func() {
	media.Lock()
	return media.Unlock
}
