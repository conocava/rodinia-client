// Package rodiniacore is the gomobile bridge between the Swift tunnel and Xray-core.
//
// The NetworkExtension owns the utun device; Xray's TUN inbound reads and writes it
// through the file descriptor handed over in the xray.tun.fd environment variable.
package rodiniacore

import (
	"errors"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"

	"github.com/xtls/xray-core/core"
	"github.com/xtls/xray-core/infra/conf/serial"
	_ "github.com/xtls/xray-core/main/distro/all"
)

var (
	mu       sync.Mutex
	instance *core.Instance
)

// Start launches Xray with a JSON config, reading packets from tunFd.
// A running instance is stopped first, so Start doubles as a reload.
func Start(configJSON string, tunFd int) error {
	mu.Lock()
	defer mu.Unlock()

	if instance != nil {
		instance.Close()
		instance = nil
	}

	// An iOS packet tunnel extension is killed above ~50 MB, so there the Go heap
	// has to stay well below it. A macOS system extension has no such limit, and
	// Xray's live heap there sits above 32 MB with a few hundred connections open:
	// under that cap the GC ran back to back and burned one to two cores. On
	// macOS keep Go's defaults, with a generous soft limit as a backstop.
	if runtime.GOOS == "ios" {
		debug.SetGCPercent(20)
		debug.SetMemoryLimit(32 << 20)
	} else {
		debug.SetGCPercent(100)
		debug.SetMemoryLimit(512 << 20)
	}

	if err := os.Setenv("xray.tun.fd", strconv.Itoa(tunFd)); err != nil {
		return err
	}

	config, err := serial.LoadJSONConfig(strings.NewReader(configJSON))
	if err != nil {
		return err
	}
	server, err := core.New(config)
	if err != nil {
		return err
	}
	if err := server.Start(); err != nil {
		server.Close()
		return err
	}
	instance = server
	return nil
}

// Stop shuts Xray down. Stopping when nothing runs is not an error.
func Stop() error {
	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		return nil
	}
	err := instance.Close()
	instance = nil
	debug.FreeOSMemory()
	return err
}

// Running reports whether an instance is up.
func Running() bool {
	mu.Lock()
	defer mu.Unlock()
	return instance != nil
}

// Version is the bundled Xray-core version.
func Version() string {
	return core.Version()
}

// Validate checks a config without starting anything, for friendlier errors in the app.
func Validate(configJSON string) error {
	if strings.TrimSpace(configJSON) == "" {
		return errors.New("empty config")
	}
	_, err := serial.LoadJSONConfig(strings.NewReader(configJSON))
	return err
}
