package mdns

import (
	"context"
	"testing"
	"time"

	"github.com/go-orb/go-orb/codecs"
	"github.com/go-orb/go-orb/log"
	"github.com/go-orb/go-orb/registry"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	jsoncodec "github.com/go-orb/plugins/codecs/json"
	slogplugin "github.com/go-orb/plugins/log/slog"
	"github.com/go-orb/plugins/registry/tests"
)

func createRegistry(suite *tests.TestSuite) (registry.Registry, error) {
	t := suite.T()
	t.Helper()

	cfg := NewConfig(WithDomain("orb.local"), registry.WithCodecs(codecs.NewRegistry(jsoncodec.New())))
	reg, err := New(cfg, suite.Logger.With("reg", "custom"))
	require.NoError(t, err, "while creating a registry")
	err = reg.Start(suite.Ctx)
	require.NoError(t, err, "while starting a registry")

	return reg, nil
}

func createSuite(tb testing.TB) (*tests.TestSuite, func() error) {
	tb.Helper()

	logger, err := log.NewRegistry(slogplugin.Plugin).New(log.WithLevel(log.LevelTrace))
	require.NoError(tb, err, "while creating a logger")

	codecReg := codecs.NewRegistry(jsoncodec.New())

	cfg1 := NewConfig(WithDomain("orb.local"), registry.WithCodecs(codecReg))
	reg1, err := New(cfg1, logger.With("reg", "reg1"))
	require.NoError(tb, err, "while creating registry one")

	cfg2 := NewConfig(WithDomain("orb.local"), registry.WithCodecs(codecReg))
	reg2, err := New(cfg2, logger.With("reg", "reg2"))
	require.NoError(tb, err, "while creating registry two")

	cleanup := func() error {
		return nil
	}

	r := &tests.TestSuite{
		Ctx:            context.Background(),
		Logger:         logger,
		Registries:     []registry.Registry{reg1, reg2},
		UpdateTime:     time.Second,
		CreateRegistry: createRegistry,
	}

	return r, cleanup
}

func TestSuite(t *testing.T) {
	s, cleanup := createSuite(t)

	// Run the tests.
	suite.Run(t, s)

	require.NoError(t, cleanup(), "while cleaning up")
}

func BenchmarkGetService(b *testing.B) {
	s, cleanup := createSuite(b)

	s.BenchmarkGetService(b)

	require.NoError(b, cleanup(), "while cleaning up")
}

func BenchmarkParallelGetService(b *testing.B) {
	s, cleanup := createSuite(b)

	s.BenchmarkGetService(b)

	require.NoError(b, cleanup(), "while cleaning up")
}

func BenchmarkGetServiceWithNoNodes(b *testing.B) {
	s, cleanup := createSuite(b)

	s.BenchmarkGetServiceWithNoNodes(b)

	require.NoError(b, cleanup(), "while cleaning up")
}
