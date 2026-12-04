package drpc

import (
	"context"
	"os"
	"testing"

	"github.com/go-orb/go-orb/client"
	"github.com/go-orb/go-orb/codecs"
	"github.com/go-orb/go-orb/log"
	"github.com/go-orb/go-orb/registry"
	"github.com/go-orb/go-orb/server"
	"github.com/go-orb/go-orb/types"
	"github.com/go-orb/plugins/client/orb"
	"github.com/go-orb/plugins/client/tests"
	"github.com/stretchr/testify/suite"

	jsoncodec "github.com/go-orb/plugins/codecs/json"
	protocodec "github.com/go-orb/plugins/codecs/proto"
	slogplugin "github.com/go-orb/plugins/log/slog"
	"github.com/go-orb/plugins/registry/mdns"
	"github.com/go-orb/plugins/server/drpc"

	echohandler "github.com/go-orb/plugins/client/tests/handler/echo"
	echoproto "github.com/go-orb/plugins/client/tests/proto/echo"

	filehandler "github.com/go-orb/plugins/client/tests/handler/file"
	fileproto "github.com/go-orb/plugins/client/tests/proto/file"
)

func setupServer(sn string) (*tests.SetupData, error) {
	ctx, cancel := context.WithCancel(context.Background())

	setupData := &tests.SetupData{}

	codecReg := codecs.NewRegistry(jsoncodec.New(), protocodec.New())

	logger, err := log.NewRegistry(slogplugin.Plugin).New(log.WithLevel(log.LevelTrace))
	if err != nil {
		cancel()

		return nil, err
	}

	regFactory := registry.NewFactory(registry.PluginRegistration{Name: mdns.Name, Factory: mdns.Provide})
	reg, err := regFactory.New(nil, &types.Components{}, logger, registry.WithCodecs(codecReg))
	if err != nil {
		cancel()

		return nil, err
	}

	transports := orb.NewTransportRegistry()
	Register(transports)

	cli, err := orb.Provide(nil, &types.Components{}, logger, reg,
		orb.WithTransports(transports),
		client.WithClientCodecs(codecReg),
	)
	if err != nil {
		cancel()

		return nil, err
	}

	echoHInstance := new(echohandler.Handler)
	echoHRegister := echoproto.RegisterStreamsHandler(echoHInstance)

	fileHInstance := new(filehandler.Handler)
	fileHRegister := fileproto.RegisterFileServiceHandler(fileHInstance)

	ep, err := drpc.New(
		sn, "", "drpc",
		drpc.NewConfig(
			drpc.WithHandlers(echoHRegister, fileHRegister),
			server.WithEntrypointCodecs(codecReg),
		),
		logger, reg)
	if err != nil {
		cancel()

		return nil, err
	}

	epUnix, err := drpc.New(
		sn, "", "unix+drpc",
		drpc.NewConfig(
			drpc.WithNetwork("unix"),
			drpc.WithAddress("/tmp/orb-rps-server-drpc-"+sn+".sock"),
			drpc.WithHandlers(echoHRegister, fileHRegister),
			server.WithEntrypointCodecs(codecReg),
		),
		logger, reg)
	if err != nil {
		cancel()

		return nil, err
	}

	setupData.Logger = logger
	setupData.Registry = reg
	setupData.Client = cli
	setupData.Entrypoints = []server.Entrypoint{ep, epUnix}
	setupData.Ctx = ctx
	setupData.Stop = cancel

	return setupData, nil
}

func newSuite() *tests.TestSuite {
	s := tests.NewSuite(setupServer, []string{Name, "unix+" + Name})
	// s.Debug = true
	return s
}

func TestSuite(t *testing.T) {
	if os.Getenv("CI") != "" {
		t.Skip("Skipping testing in CI environment")
	}

	// Run the tests.
	suite.Run(t, newSuite())
}
