package tests

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-orb/go-orb/codecs"
	"github.com/go-orb/go-orb/config"
	"github.com/go-orb/go-orb/log"
	"github.com/go-orb/go-orb/registry"
	"github.com/go-orb/go-orb/server"
	"github.com/go-orb/go-orb/types"
	mtls "github.com/go-orb/go-orb/util/tls"

	jsoncodec "github.com/go-orb/plugins/codecs/json"
	protocodec "github.com/go-orb/plugins/codecs/proto"
	yamlcodec "github.com/go-orb/plugins/codecs/yaml"
	"github.com/go-orb/plugins/config/source/file"
	slogplugin "github.com/go-orb/plugins/log/slog"
	"github.com/go-orb/plugins/registry/mdns"
	mgrpc "github.com/go-orb/plugins/server/grpc"
	"github.com/go-orb/plugins/server/grpc/tests/handler"
	"github.com/go-orb/plugins/server/grpc/tests/proto"
	tgrpc "github.com/go-orb/plugins/server/grpc/tests/util/grpc"
)

func streamsHandler() server.RegistrationFunc {
	return proto.RegisterStreamsHandler(new(handler.EchoHandler))
}

var _ proto.StreamsServer = (*handler.EchoHandler)(nil)

func TestGrpc(t *testing.T) {
	h := streamsHandler()
	srv, cleanup, err := tgrpc.SetupServer(
		mgrpc.WithInsecure(),
		mgrpc.WithTimeout(2),
		mgrpc.WithHandlers(h),
	)
	require.NoError(t, err, "setup server")
	defer cleanup(t)

	require.NoError(t, tgrpc.MakeRequest(srv.Address(), "Alex", nil), "make request")
}

func TestGrpcTLS(t *testing.T) {
	addr := "127.0.0.1:43069"
	tlsConfig, err := mtls.GenTLSConfig(addr)
	require.NoError(t, err, "generate TLS config")

	h := streamsHandler()
	srv, cleanup, err := tgrpc.SetupServer(
		mgrpc.WithTimeout(2),
		mgrpc.WithAddress(addr),
		mgrpc.WithTLS(tlsConfig),
		mgrpc.WithHandlers(h),
	)
	require.NoError(t, err, "setup server")
	defer cleanup(t)

	require.NoError(t, tgrpc.MakeRequest(srv.Address(), "Alex", tlsConfig), "unary request")
}

func TestGrpcStartStop(t *testing.T) {
	h := streamsHandler()
	srv, cleanup, err := tgrpc.SetupServer(
		mgrpc.WithInsecure(),
		mgrpc.WithTimeout(2),
		mgrpc.WithHandlers(h),
	)
	require.NoError(t, err, "setup server")

	require.NoError(t, srv.Start(context.Background()), "start server 1")
	require.NoError(t, srv.Start(context.Background()), "start server 2")
	require.NoError(t, srv.Start(context.Background()), "start server 3")

	require.NoError(t, tgrpc.MakeRequest(srv.Address(), "Alex", nil), "make request")

	cleanup(t)
	cleanup(t)
	cleanup(t)
}

func TestGrpcIntegration(t *testing.T) {
	name := "com.example.test"
	version := "v1.0.0"

	codecReg := codecs.NewRegistry(jsoncodec.New(), protocodec.New())
	components := types.NewComponents()

	logger, err := log.NewRegistry(slogplugin.Plugin).New()
	require.NoError(t, err, "failed to setup logger")

	regFactory := registry.NewFactory(registry.PluginRegistration{Name: mdns.Name, Factory: mdns.Provide})
	reg, err := regFactory.New(nil, components, logger, registry.WithCodecs(codecReg))
	require.NoError(t, err, "failed to setup the registry")

	srvReg := server.NewRegistry()
	mgrpc.Register(srvReg)

	h := streamsHandler()
	srv, err := srvReg.New(name, version, nil, logger, reg,
		server.WithCodecs(codecReg),
		server.WithEntrypointConfig("test-ep-1", mgrpc.NewConfig(
			mgrpc.WithReflection(true),
			mgrpc.WithHandlers(h),
			mgrpc.WithInsecure(),
			mgrpc.WithReflection(true),
			mgrpc.WithHealthService(true),
		)),
		server.WithEntrypointConfig("test-ep-2", mgrpc.NewConfig(
			mgrpc.WithHandlers(h),
			mgrpc.WithInsecure(),
			mgrpc.WithReflection(false),
			mgrpc.WithHealthService(true),
		)),
	)
	require.NoError(t, err, "failed to setup server")
	require.NoError(t, srv.Start(context.Background()), "failed to start server")

	e, err := srv.GetEntrypoint("test-ep-1")
	require.NoError(t, err, "failed to fetch entrypoint 1")
	ep := e.(*mgrpc.Server) //nolint:errcheck
	require.True(t, ep.Config().Reflection, "server 1 reflection")
	require.True(t, ep.Config().HealthService, "server 1 health")
	require.True(t, ep.Config().Insecure, "server 1 insecure")
	require.NoError(t, tgrpc.MakeRequest(ep.Address(), "Alex", nil), "make request")

	e, err = srv.GetEntrypoint("test-ep-2")
	require.NoError(t, err, "failed to fetch entrypoint 2")
	ep = e.(*mgrpc.Server) //nolint:errcheck
	require.False(t, ep.Config().Reflection, "server 2 reflection")
	require.True(t, ep.Config().HealthService, "server 2 health")
	require.True(t, ep.Config().Insecure, "server 2 insecure")
	require.NoError(t, tgrpc.MakeRequest(ep.Address(), "Alex", nil), "make request")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	require.NoError(t, srv.Stop(ctx))
}

func TestServerFileConfig(t *testing.T) {
	codecReg := codecs.NewRegistry(jsoncodec.New(), protocodec.New(), yamlcodec.New())
	loader := config.NewLoader(codecReg, file.New(codecReg))

	srvReg := server.NewRegistry()
	mgrpc.Register(srvReg)
	h := streamsHandler()
	srvReg.RegisterHandler("Streams", h)
	srvReg.RegisterHandler("handler-1", func(_ any) {})
	srvReg.RegisterHandler("handler-2", func(_ any) {})

	name := "com.example.test"
	version := "v1.0.0"

	fURL, err := url.Parse("file://config/config.yaml")
	require.NoError(t, err, "failed to parse file config url")

	configData, err := loader.Read(fURL)
	require.NoError(t, err, "failed to read file config")

	configData, err = config.WalkMap(types.SplitServiceName(name), configData)
	require.NoError(t, err, "failed to walk config")

	logger, err := log.NewRegistry(slogplugin.Plugin).New()
	require.NoError(t, err, "failed to setup logger")

	regFactory := registry.NewFactory(registry.PluginRegistration{Name: mdns.Name, Factory: mdns.Provide})
	reg, err := regFactory.New(nil, &types.Components{}, logger, registry.WithCodecs(codecReg))
	require.NoError(t, err, "failed to setup the registry")

	srv, err := srvReg.New(name, version, configData, logger, reg,
		server.WithCodecs(codecReg),
		server.WithEntrypointConfig("static-ep-1", mgrpc.NewConfig(
			mgrpc.WithAddress(":48081"),
			mgrpc.WithInsecure(),
			mgrpc.WithHandlers(h),
		)),
		server.WithEntrypointConfig("test-ep-5", mgrpc.NewConfig(
			mgrpc.WithHandlers(h),
		)),
	)

	require.NoError(t, err, "failed to setup server")
	require.NoError(t, srv.Start(context.Background()), "failed to start server")

	e, err := srv.GetEntrypoint("static-ep-1")
	require.NoError(t, err, "failed to fetch static ep 1")
	ep := e.(*mgrpc.Server) //nolint:errcheck
	require.True(t, ep.Config().Insecure, "static 1 insecure")
	require.NoError(t, tgrpc.MakeRequest(ep.Address(), "Alex", nil), "make request")

	e, err = srv.GetEntrypoint("test-ep-1")
	require.NoError(t, err, "failed to fetch ep 1")
	ep = e.(*mgrpc.Server) //nolint:errcheck
	require.True(t, ep.Config().Insecure, "server 1 insecure")
	require.False(t, ep.Config().Reflection, "server 1 reflection")
	require.NoError(t, tgrpc.MakeRequest(ep.Address(), "Alex", nil), "make request")

	e, err = srv.GetEntrypoint("test-ep-2")
	require.NoError(t, err, "failed to fetch ep 2")
	ep = e.(*mgrpc.Server) //nolint:errcheck
	require.True(t, ep.Config().Insecure, "server 2 insecure")
	require.False(t, ep.Config().HealthService, "server 2 health")
	require.NoError(t, tgrpc.MakeRequest(ep.Address(), "Alex", nil), "make request")

	e, err = srv.GetEntrypoint("test-ep-3")
	require.NoError(t, err, "failed to fetch ep 3")
	ep = e.(*mgrpc.Server) //nolint:errcheck
	require.True(t, ep.Config().Insecure, "server 3 insecure")
	require.False(t, ep.Config().HealthService, "server 3 health")
	require.False(t, ep.Config().Reflection, "server 3 reflection")
	require.Equal(t, config.Duration(time.Second*11), ep.Config().Timeout, "server 3 timeout")
	require.NoError(t, tgrpc.MakeRequest(ep.Address(), "Alex", nil), "make request")

	_, err = srv.GetEntrypoint("test-ep-4")
	require.Error(t, err, "should fail to fetch ep 4")

	e, err = srv.GetEntrypoint("test-ep-5")
	require.NoError(t, err, "failed to fetch ep 5")
	ep = e.(*mgrpc.Server) //nolint:errcheck
	require.True(t, ep.Config().Insecure, "server 5 insecure")
	require.NoError(t, tgrpc.MakeRequest(ep.Address(), "Alex", nil), "make request")
}
