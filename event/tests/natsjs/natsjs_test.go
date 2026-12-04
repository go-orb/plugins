package natsjs

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-orb/go-orb/codecs"
	"github.com/go-orb/go-orb/event"
	"github.com/go-orb/go-orb/log"
	jsoncodec "github.com/go-orb/plugins/codecs/json"
	protocodec "github.com/go-orb/plugins/codecs/proto"
	"github.com/go-orb/plugins/event/tests"
	slogplugin "github.com/go-orb/plugins/log/slog"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/go-orb/plugins/event/natsjs"
)

func createServer() (log.Logger, event.Client, context.CancelFunc, error) {
	logger, err := log.NewRegistry(slogplugin.Plugin).New(log.WithLevel("DEBUG"))
	if err != nil {
		log.Error("while creating a logger", err)
		return log.Logger{}, nil, func() {}, errors.New("while creating a logger")
	}

	codecReg := codecs.NewRegistry(jsoncodec.New(), protocodec.New())

	var (
		started bool

		handler event.Client
	)

	// start the NATS with JetStream server
	addr, cleanup, err := natsServer()
	if err != nil {
		log.Error("failed to setup NATS server", err)
	}

	// Sometimes the nats server has isssues with starting, so we attempt 5
	// times.
	for range 5 {
		cfg, err := natsjs.NewConfig(natsjs.WithURL(addr), event.WithCodecs(codecReg))
		if err != nil {
			log.Error("failed to create config", err)
		}

		handler, err = natsjs.New(cfg, logger)
		if err != nil {
			return log.Logger{}, nil, func() {}, err
		}

		err = handler.Start(context.Background())
		if err != nil {
			time.Sleep(time.Second)
			continue
		}

		started = true
	}

	if !started {
		log.Error("failed to start NATS server", err)
		return log.Logger{}, nil, func() {}, errors.New("failed to start nats server")
	}

	return logger, handler, cleanup, nil
}

func getFreeLocalhostAddress() (string, error) {
	var lc net.ListenConfig

	l, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}

	return l.Addr().String(), l.Close()
}

func natsServer() (string, context.CancelFunc, error) {
	addr, err := getFreeLocalhostAddress()
	if err != nil {
		return "", nil, err
	}
	host, _, _ := strings.Cut(addr, ":")
	port, _ := strconv.Atoi(strings.Split(addr, ":")[1]) //nolint:errcheck

	natsCmd, err := filepath.Abs(filepath.Join("../test/bin/", runtime.GOOS+"_"+runtime.GOARCH, "nats-server"))
	if err != nil {
		return addr, nil, err
	}

	args := []string{"--addr", host, "--port", strconv.Itoa(port), "-js"}
	cmd := exec.CommandContext(context.Background(), natsCmd, args...)

	err = cmd.Start()
	if err != nil {
		return addr, nil, fmt.Errorf("failed starting command: %w", err)
	}

	cleanup := func() {
		if cmd.Process == nil {
			return
		}

		if runtime.GOOS == "windows" {
			err := cmd.Process.Kill()
			if err != nil {
				return
			}
		} else { // interrupt is not supported in windows
			err := cmd.Process.Signal(os.Interrupt)
			if err != nil {
				return
			}
		}
	}

	return addr, cleanup, nil
}

func TestSuite(t *testing.T) {
	logger, handler, cleanup, err := createServer()
	require.NoError(t, err)

	suite.Run(t, tests.New(logger, handler))

	cleanup()
}

func BenchmarkRequest(b *testing.B) {
	b.StopTimer()

	logger, handler, cleanup, err := createServer()
	require.NoError(b, err, "while creating a server")

	s := tests.New(logger, handler)
	s.BenchmarkRequest(b)

	cleanup()
}

func BenchmarkRequestLarge(b *testing.B) {
	b.StopTimer()

	logger, handler, cleanup, err := createServer()
	require.NoError(b, err, "while creating a server")

	s := tests.New(logger, handler)
	s.BenchmarkRequestLarge(b)

	cleanup()
}

func BenchmarkRequestParallel(b *testing.B) {
	b.StopTimer()

	logger, handler, cleanup, err := createServer()
	require.NoError(b, err, "while creating a server")

	s := tests.New(logger, handler)
	s.BenchmarkRequestParallel(b)

	cleanup()
}

func BenchmarkRequestAuth(b *testing.B) {
	b.StopTimer()

	logger, handler, cleanup, err := createServer()
	require.NoError(b, err, "while creating a server")

	s := tests.New(logger, handler)
	s.BenchmarkRequestAuth(b)

	cleanup()
}

func BenchmarkPublish(b *testing.B) {
	b.StopTimer()

	logger, handler, cleanup, err := createServer()
	require.NoError(b, err, "while creating a server")

	s := tests.New(logger, handler)
	s.BenchmarkPublish(b)

	cleanup()
}

func BenchmarkPublishLarge(b *testing.B) {
	b.StopTimer()

	logger, handler, cleanup, err := createServer()
	require.NoError(b, err, "while creating a server")

	s := tests.New(logger, handler)
	s.BenchmarkPublishLarge(b)

	cleanup()
}

func BenchmarkPublishMetadata(b *testing.B) {
	b.StopTimer()

	logger, handler, cleanup, err := createServer()
	require.NoError(b, err, "while creating a server")

	s := tests.New(logger, handler)
	s.BenchmarkPublishMetadata(b)

	cleanup()
}

func BenchmarkConsume(b *testing.B) {
	b.StopTimer()

	logger, handler, cleanup, err := createServer()
	require.NoError(b, err, "while creating a server")

	s := tests.New(logger, handler)
	s.BenchmarkConsume(b)

	cleanup()
}
