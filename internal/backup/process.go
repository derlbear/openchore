package backup

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

const workerFlag = "OPENCHORE_INTERNAL_WORKER"
const RestartExit = 75

// Supervise lets the worker restart after a restore on both Docker and bare
// installations. The previous worker exits before any files are exchanged.
func Supervise() (bool, error) {
	if os.Getenv(workerFlag) == "1" {
		return false, nil
	}
	binary, err := os.Executable()
	if err != nil {
		return true, err
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	for {
		child := exec.Command(binary, os.Args[1:]...)
		child.Env = append(os.Environ(), workerFlag+"=1")
		child.Stdin, child.Stdout, child.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			return true, err
		}
		wait := make(chan error, 1)
		go func() { wait <- child.Wait() }()
		select {
		case sig := <-signals:
			if child.Process.Signal(sig) != nil {
				_ = child.Process.Kill()
			}
			<-wait
			return true, nil
		case err := <-wait:
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != RestartExit {
				return true, err
			}
		}
	}
}
