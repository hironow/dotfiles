package releasestore

import (
	"fmt"
	"os"
	"time"

	json "github.com/goccy/go-json/v2"
)

// switchLockWait is how long a switch waits for another run's lock.
var switchLockWait = 30 * time.Second

// lockHolder is the one JSON line a holder writes into the lock file, so a
// run that waits can name it. Sync (scripts/agent_hook_wiring.py) writes the
// same line.
type lockHolder struct {
	PID     int      `json:"pid"`
	Argv    []string `json:"argv"`
	Started string   `json:"started"`
}

func notPlainLock(path, what string) error {
	return fmt.Errorf("%s is %s; nothing was changed", path, what)
}

// writeHolder replaces the last holder's line with this run's.
func writeHolder(file *os.File, argv []string) error {
	line, err := json.Marshal(lockHolder{PID: os.Getpid(), Argv: argv, Started: time.Now().UTC().Format(time.RFC3339)})
	if err != nil {
		return err
	}
	if err := file.Truncate(0); err != nil {
		return err
	}
	_, err = file.WriteAt(append(line, '\n'), 0)
	return err
}
