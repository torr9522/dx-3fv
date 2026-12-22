package port

import (
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

var (
	tcpkillOnce sync.Once
	tcpkillPath string
)

func resolveTCPKillPath() string {
	tcpkillOnce.Do(func() {
		if p, err := exec.LookPath("tcpkill"); err == nil {
			tcpkillPath = p
		}
	})
	return tcpkillPath
}

func ForceClosePortConnections(addr string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Printf("⚠️ ForceClosePortConnections panic recovered: %v\n", r)
			err = nil // 永远返回 nil
		}
	}()

	if addr == "" {
		return nil
	}

	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return nil
	}

	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		return nil
	}

	binPath := resolveTCPKillPath()
	if binPath == "" {
		// Minimal Linux/IX hosts normally do not install dsniff/tcpkill.
		// Listeners are already closed directly by GOST; avoid log spam.
		return nil
	}

	cmd := exec.Command(binPath, "-i", "any", "port", fmt.Sprintf("%d", port))
	if err := cmd.Start(); err != nil {
		return nil
	}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Printf("⚠️ tcpkill goroutine panic recovered: %v\n", r)
			}
		}()
		done := make(chan error, 1)
		go func() {
			done <- cmd.Wait()
		}()
		select {
		case <-done:
			return
		case <-time.After(2 * time.Second):
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			<-done
		}
	}()

	return nil
}
