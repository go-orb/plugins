// Package http provides an HTTP server implementation.
// It provides an HTTP1, HTTP2, and HTTP3 server, the first two enabled by default.
//
// One server contains multiple entrypoints, with one entrypoint being one
// address to listen on. Each entrypoint with start its own HTTP2 server, and
// optionally also an HTTP3 server. Each entrypoint can be customized individually,
// but default options are provided, and can be tweaked.
//
// The architecture is based on the Traefik server implementation.
package http

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"

	"log/slog"

	"github.com/go-orb/go-orb/config"
	"github.com/go-orb/go-orb/log"
	"github.com/go-orb/go-orb/registry"
	"github.com/go-orb/go-orb/server"
	"github.com/go-orb/go-orb/util/addr"
	mtls "github.com/go-orb/go-orb/util/tls"

	mtcp "github.com/go-orb/plugins/server/http/utils/tcp"
	mudp "github.com/go-orb/plugins/server/http/utils/udp"

	"github.com/lithammer/shortuuid/v4"
)

const networkUnix = "unix"

var _ server.Entrypoint = (*Server)(nil)

// Plugin is the plugin name.
const Plugin = "http"

// Server represents a listener on one address. You can create multiple
// entrypoints for multiple addresses and ports. This is e.g. useful if you
// want to listen on multiple interfaces, or multiple ports in parallel, even
// with the same handler.
type Server struct {
	id string

	serviceName    string
	serviceVersion string
	epName         string

	config   *Config
	logger   log.Logger
	registry registry.Type

	// router is not exported as you can't change the router after server creation.
	// The router here is merely a reference to the router that is used in the servers
	// themselves. You can fetch the router with the getter, and register handlers,
	// or mount other routers.
	router  *Router
	handler http.Handler

	httpServer  *httpServer
	http3Server *http3server

	listenerUDP net.PacketConn
	listenerTCP net.Listener

	started bool

	activeRequests atomic.Int64 // accessed atomically
}

// Provide creates a new entrypoint for a single address. You can create
// multiple entrypoints for multiple addresses and ports. One entrypoint
// can serve a HTTP1, HTTP2 and HTTP3 server. If you enable HTTP3 it will listen
// on both TCP and UDP on the same port.
func Provide(
	serviceName string,
	serviceVersion string,
	epName string,
	configData map[string]any,
	logger log.Logger,
	reg registry.Type,
	opts ...server.Option,
) (server.Entrypoint, error) {
	cfg := NewConfig(opts...)

	err := config.Parse(nil, "", configData, cfg)
	if err != nil && !errors.Is(err, config.ErrNoSuchKey) {
		return nil, err
	}

	return New(serviceName, serviceVersion, epName, cfg, logger, reg)
}

// New creates a http server by options.
func New(
	serviceName string,
	serviceVersion string,
	epName string,
	acfg any,
	logger log.Logger,
	reg registry.Type,
) (server.Entrypoint, error) {
	cfg, ok := acfg.(*Config)
	if !ok {
		return nil, fmt.Errorf("http invalid config: %v", cfg)
	}

	router := NewRouter(logger)

	entrypoint := Server{
		id:             shortuuid.New(),
		serviceName:    serviceName,
		serviceVersion: serviceVersion,
		epName:         epName,
		config:         cfg,
		logger:         logger,
		registry:       reg,
		router:         router,
	}

	return &entrypoint, nil
}

// Start will create the listeners and start the server on the entrypoint.
//
//nolint:gocyclo,funlen
func (s *Server) Start(ctx context.Context) error {
	if s.started {
		return nil
	}

	var err error

	s.logger.Info("Starting", "address", s.config.Address)

	// Register handlers.
	for _, f := range s.config.OptHandlers {
		s.Register(f)
	}

	if s.config.Network == networkUnix { //nolint:nestif
		s.config.Insecure = true

		err := os.MkdirAll(filepath.Dir(s.config.Address), 0o700)
		if err != nil {
			return fmt.Errorf("while creating the directory for %s: %w", s.config.Address, err)
		}

		s.listenerTCP, err = (&net.ListenConfig{}).Listen(ctx, s.config.Network, s.config.Address)
		if err != nil {
			return fmt.Errorf("failed to create listener for %s: %w", s.config.Address, err)
		}
	} else {
		var err error

		s.config.Address, err = addr.GetAddress(s.config.Address)
		if err != nil {
			return fmt.Errorf("http validate addr '%s': %w", s.config.Address, err)
		}

		err = addr.ValidateAddress(s.config.Address)
		if err != nil {
			return err
		}

		s.config.TLS, err = s.setupTLS()
		if err != nil {
			return err
		}

		var tlsConfig *tls.Config

		if s.config.TLS != nil {
			tlsConfig = s.config.TLS.Config
		}

		s.listenerTCP, err = mtcp.BuildListenerTCP(s.config.Address, tlsConfig)
		if err != nil {
			return err
		}
	}

	s.httpServer, err = s.newHTTPServer(s.router)
	if err != nil {
		return fmt.Errorf("failed to create HTTP server: %w", err)
	}

	s.logger = s.logger.With(slog.String("transport", s.Transport()), slog.String("address", s.Address()))

	s.logger.Info("HTTP server listening")

	go func() {
		err = s.httpServer.Start(s.listenerTCP)
		if err != nil {
			s.logger.Error("failed to start HTTP server: %w", "err", err)
		}
	}()

	if !s.config.HTTP3 || s.config.Network == networkUnix {
		err := s.registryRegister(ctx)
		if err != nil {
			return fmt.Errorf("failed to register the HTTP server: %w", err)
		}

		s.started = true

		return nil
	}

	// Listen on the same UDP port as TCP for HTTP3
	s.listenerUDP, err = mudp.BuildListenerUDP(s.listenerTCP.Addr().String())
	if err != nil {
		return fmt.Errorf("failed to start UDP listener: %w", err)
	}

	s.http3Server = s.newHTTP3Server()

	go func() {
		err := s.http3Server.Start()
		if err != nil {
			s.logger.Error("failed to start HTTP3 server", "error", err)
		}
	}()

	err = s.registryRegister(ctx)
	if err != nil {
		return fmt.Errorf("failed to register the HTTP server: %w", err)
	}

	s.started = true

	return nil
}

// Stop will stop the HTTP server(s).
func (s *Server) Stop(ctx context.Context) error {
	if !s.started {
		return nil
	}

	errChan := make(chan error)
	defer close(errChan)

	s.logger.Debug("Stopping")

	err := s.registryDeregister(ctx)
	if err != nil {
		return err
	}

	c := 1
	if s.config.HTTP3 {
		c++

		go func() {
			errChan <- s.http3Server.Stop(ctx)

			// Listener most likely already closed, just as a double check.
			_ = s.listenerUDP.Close() //nolint:errcheck
		}()
	}

	type stopper interface {
		Stop(ctx context.Context) error
	}

	go func(srv stopper, l net.Listener) {
		errChan <- srv.Stop(ctx)

		// Listener most likely already closed, just as a double check.
		_ = l.Close() //nolint:errcheck
	}(s.httpServer, s.listenerTCP)

	for i := 0; i < c; i++ {
		nerr := <-errChan
		if nerr != nil {
			err = nerr
		}
	}

	s.started = false

	return err
}

// Config returns a copy of the internal config.
func (s *Server) Config() Config {
	return *s.config
}

// AddHandler adds a handler for later registration.
func (s *Server) AddHandler(handler server.RegistrationFunc) {
	s.config.OptHandlers = append(s.config.OptHandlers, handler)
}

// Register executes a registration function on the entrypoint.
func (s *Server) Register(register server.RegistrationFunc) {
	register(s)
}

// Network returns the network the entrypoint is listening on.
func (s *Server) Network() string {
	return s.config.Network
}

// Address returns the address the entrypoint is listening on.
func (s *Server) Address() string {
	if s.listenerTCP != nil {
		return s.listenerTCP.Addr().String()
	}

	return s.config.Address
}

// Transport returns the client transport to use.
func (s *Server) Transport() string {
	switch {
	case s.config.Network == networkUnix:
		return "unix+http"
	case s.config.HTTP3:
		return "http3"
	case !s.config.Insecure:
		return "https"
	default:
		return "http"
	}
}

// String returns the entrypoint type; http.
func (s *Server) String() string {
	return Plugin
}

// Enabled returns if this entrypoint has been enbaled in config.
func (s *Server) Enabled() bool {
	return s.config.Enabled
}

// Name returns the entrypoint name.
func (s *Server) Name() string {
	return s.epName
}

// Type returns the component type.
func (s *Server) Type() string {
	return server.EntrypointType
}

// Router returns the router used by the HTTP server.
// You can use this to register extra handlers, or mount additional routers.
func (s *Server) Router() *Router {
	return s.router
}

func (s *Server) setupTLS() (*mtls.Config, error) {
	// TLS already provided or not needed.
	if s.config.TLS != nil || s.config.Insecure {
		return s.config.TLS, nil
	}

	var (
		config *tls.Config
		err    error
	)

	// Generate self signed cert.
	if s.config.TLS == nil {
		config, err = mtls.GenTLSConfig(s.config.Address)
		if err != nil {
			return nil, fmt.Errorf("failed to generate self signed certificate: %w", err)
		}
	}

	return &mtls.Config{Config: config}, nil
}

func (s *Server) registryService() registry.ServiceNode {
	return registry.ServiceNode{
		Name:     s.serviceName,
		Version:  s.serviceVersion,
		Node:     s.id,
		Address:  s.Address(),
		Network:  s.Network(),
		Scheme:   s.Transport(),
		Metadata: make(map[string]string),
	}
}

func (s *Server) registryRegister(ctx context.Context) error {
	return s.registry.Register(ctx, s.registryService())
}

func (s *Server) registryDeregister(ctx context.Context) error {
	return s.registry.Deregister(ctx, s.registryService())
}
