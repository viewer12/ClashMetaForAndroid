// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Standalone Yamabiko proxy. Configuration and credentials only cross private pipes.
package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/AFK-in-RL/yamabiko/internal/socks"
	"github.com/AFK-in-RL/yamabiko/internal/yamabiko"
	"github.com/AFK-in-RL/yamabiko/mobile"
)

var controlMu sync.Mutex

// The VPN service must protect each transport socket before connect, including
// replacement paths. Send a duplicate descriptor and wait for acknowledgement.
func protect(_, _ string, raw syscall.RawConn) error {
	controlMu.Lock()
	defer controlMu.Unlock()
	var sendErr error
	if err := raw.Control(func(fd uintptr) {
		sendErr = syscall.Sendmsg(3, []byte{1}, syscall.UnixRights(int(fd)), nil, 0)
	}); err != nil {
		return err
	}
	if sendErr != nil {
		return sendErr
	}
	var reply [1]byte
	if n, err := syscall.Read(3, reply[:]); err != nil || n != 1 || reply[0] != 1 {
		return fmt.Errorf("socket protection failed")
	}
	return nil
}

func main() {
	config, err := io.ReadAll(os.Stdin)
	if err != nil {
		os.Exit(1)
	}
	relay, body, ok := strings.Cut(string(config), "\n")
	via, err := strconv.Unquote(relay)
	if !ok || err != nil {
		os.Exit(1)
	}
	yamabiko.RelayPassword = via
	key, err := socks.NewKey()
	if err != nil {
		os.Exit(1)
	}
	yamabiko.SocketControl = protect
	mobile.SetMemoryLimit(64)
	if err := mobile.Start(body + "\n[socks-keys]\nclient = " + key + "\n"); err != nil {
		os.Exit(1)
	}
	fmt.Println(mobile.Listening(), key)
	// The parent owns the lifetime of the proxy.
	for mobile.Running() {
		time.Sleep(time.Second)
		controlMu.Lock()
		var b [1]byte
		n, _, _ := syscall.Recvfrom(3, b[:], syscall.MSG_PEEK|syscall.MSG_DONTWAIT)
		controlMu.Unlock()
		if n == 0 {
			break
		}
	}
	mobile.Stop()
}
