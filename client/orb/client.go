// Package orb provides the default client for go-orb.
package orb

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"sync"
	"time"

	"log/slog"

	"github.com/go-orb/go-orb/client"
	"github.com/go-orb/go-orb/config"
	"github.com/go-orb/go-orb/log"
	"github.com/go-orb/go-orb/registry"
	"github.com/go-orb/go-orb/types"
	"github.com/go-orb/go-orb/util/container"
	"github.com/go-orb/go-orb/util/orberrors"
)

var _ (client.Client) = (*Client)(nil)

// Client is the microservices client for go-orb.
type Client struct {
	config Config

	logger   log.Logger
	registry registry.Registry

	middlewares []client.Middleware

	transportLock sync.Mutex
	transports    *container.Map[string, Transport]
}

// Logger returns the logger.
func (c *Client) Logger() log.Logger {
	return c.logger
}

// Start starts the client.
func (c *Client) Start(_ context.Context) error {
	return nil
}

// Stop stops the client.
func (c *Client) Stop(ctx context.Context) error {
	hasError := false

	c.transports.Range(func(_ string, t Transport) bool {
		err := t.Stop(ctx)
		if err != nil {
			c.logger.Error("failed to stop a transport", "error", err)

			hasError = true
		}

		return true
	})

	if hasError {
		return errors.New("there has been an error stopping the orb client, see the logs")
	}

	return nil
}

func (c *Client) String() string {
	return Name
}

// Type returns the clients componenttype "client".
func (c *Client) Type() string {
	return client.ComponentType
}

// Config returns the internal config, this is for tests.
func (c *Client) Config() client.Config {
	return c.config.Config
}

// With closes all transports and configures the client with the given options.
func (c *Client) With(opts ...client.Option) error {
	err := c.Stop(context.Background())

	for _, o := range opts {
		o(&c.config)
	}

	return err
}

// SelectService selects a service node.
func (c *Client) SelectService(ctx context.Context, service string, opts ...client.CallOption) (string, string, error) {
	options := c.makeOptions(opts...)

	return c.selectNode(ctx, service, options)
}

// Request does the actual call.
func (c *Client) Request(
	ctx context.Context,
	service string,
	endpoint string,
	req any,
	result any,
	opts ...client.CallOption,
) error {
	options := c.makeOptions(opts...)

	address, transport, err := c.selectNode(ctx, service, options)
	if err != nil {
		return err
	}

	t, err := c.transport(transport)
	if err != nil {
		return err
	}

	infos := client.RequestInfos{
		Service:   service,
		Endpoint:  endpoint,
		Transport: transport,
		Address:   address,
	}

	// Add request infos to context
	ctx = context.WithValue(ctx, client.RequestInfosKey{}, &infos)

	err = t.Request(ctx, infos, req, result, options)
	if err != nil {
		return err
	}

	return nil
}

// Stream opens a bidirectional stream to the service endpoint.
func (c *Client) Stream(
	ctx context.Context,
	service string,
	endpoint string,
	opts ...client.CallOption,
) (client.StreamIface[any, any], error) {
	options := c.makeOptions(opts...)

	address, transport, err := c.selectNode(ctx, service, options)
	if err != nil {
		return nil, err
	}

	t, err := c.transport(transport)
	if err != nil {
		return nil, err
	}

	infos := client.RequestInfos{
		Service:   service,
		Endpoint:  endpoint,
		Transport: transport,
		Address:   address,
	}

	// Add request infos to context
	ctx = context.WithValue(ctx, client.RequestInfosKey{}, &infos)

	stream, err := t.Stream(ctx, infos, options)
	if err != nil {
		// Don't cancel here - the context is owned by the caller
		c.logger.Error("stream failed", "error", err, "address", address, "transport", transport)

		return nil, err
	}

	return stream, nil
}

// selectNode returns a node for the given service.
func (c *Client) selectNode(ctx context.Context, service string, opts *client.CallOptions) (string, string, error) {
	if opts.URL != "" {
		myURL, err := url.Parse(opts.URL)
		if err != nil {
			return "", "", orberrors.ErrBadRequest.Wrap(err)
		}

		return myURL.Host, myURL.Scheme, nil
	}

	// Resolve the service to a list of nodes in a per transport map.
	nodes, err := c.resolveService(ctx, service, opts)
	if err != nil {
		c.Logger().Error("Failed to resolve service", "error", err, "service", service)
		return "", "", err
	}

	// Run the configured Selector to get a node from the resolved nodes.
	node, err := opts.Selector(ctx, service, nodes)
	if err != nil {
		c.Logger().Error("Failed to resolve service", "error", err, "service", service)
		return "", "", err
	}

	return node.Address, node.Scheme, nil
}

// resolveService resolves a servicename to a Node with the help of the registry.
func (c *Client) resolveService(
	ctx context.Context,
	service string,
	opts *client.CallOptions,
) ([]registry.ServiceNode, error) {
	if service == "" {
		return nil, client.ErrServiceArgumentEmpty
	}

	// Try to resolve the service with retries
	var (
		services []registry.ServiceNode
		err      error
	)

	// Retry up to 5 times with a small delay between attempts
	for retries := range 5 {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		if c.config.Memory != nil {
			_, memErr := c.config.Memory.ResolveMemoryServer(service)
			if memErr == nil {
				rNodes := []registry.ServiceNode{{
					Name:    service,
					Scheme:  "memory",
					Address: "",
				}}

				return rNodes, nil
			}
		}

		if opts.AnyTransport {
			services, err = c.registry.GetService(ctx, opts.Namespace, opts.Region, service, nil)
		} else {
			services, err = c.registry.GetService(ctx, opts.Namespace, opts.Region, service, opts.PreferredTransports)
		}

		if err == nil && len(services) > 0 {
			break // Service found, exit retry loop
		}

		c.logger.Debug(
			"service resolution failed, retrying",
			"namespace", opts.Namespace,
			"region", opts.Region,
			"service", service,
			"attempt", retries+1,
			"error", err,
			"preferredTransports", opts.PreferredTransports,
		)

		timer := time.Duration(math.Pow(float64(retries+1), math.E)) * time.Millisecond * 100

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(timer):
		}
	}

	if err != nil {
		c.logger.Warn("service resolution failed after retries", "service", service, "error", err)
		return nil, err
	}

	if len(services) == 0 {
		return nil, fmt.Errorf("no instances found for service: %s", service)
	}

	return services, nil
}

func (c *Client) makeOptions(opts ...client.CallOption) *client.CallOptions {
	// Construct CallOptions, use the client's config as base.
	callOpts := &client.CallOptions{
		Accept:              c.config.Accept,
		ContentType:         c.config.ContentType,
		PreferredTransports: c.config.PreferredTransports,
		AnyTransport:        c.config.AnyTransport,
		Selector:            c.config.Selector,
		DialTimeout:         time.Duration(c.config.DialTimeout),
		ConnectionTimeout:   time.Duration(c.config.ConnectionTimeout),
		RequestTimeout:      time.Duration(c.config.RequestTimeout),
		StreamTimeout:       time.Duration(c.config.StreamTimeout),
		ConnClose:           false,
		TLSConfig:           c.config.TLSConfig,

		Metadata:         map[string]string{},
		ResponseMetadata: map[string]string{},

		RetryFunc:          client.DefaultCallOptionsRetryFunc,
		Retries:            client.DefaultCallOptionsRetries,
		MaxCallRecvMsgSize: client.DefaultMaxCallRecvMsgSize,
		MaxCallSendMsgSize: client.DefaultMaxCallSendMsgSize,

		Namespace: c.config.Namespace,
		Region:    c.config.Region,
	}

	// Apply options.
	for _, o := range opts {
		o(callOpts)
	}

	return callOpts
}

func (c *Client) transport(transport string) (Transport, error) {
	c.transportLock.Lock()
	defer c.transportLock.Unlock()

	// Try to fetch the transport from the internal registry.
	transportInstance, ok := c.transports.Get(transport)
	if ok {
		return transportInstance, nil
	}

	// Failed to get it from the registry, try to create a new one.
	tcreator, ok := c.config.Transports.Get(transport)
	if !ok {
		c.logger.Error("Failed to get a transport creator", slog.String("transport", transport))

		return nil, orberrors.ErrInternalServerError.Wrap(
			fmt.Errorf("%w: %s", client.ErrFailedToCreateTransport, transport),
		)
	}

	transportInstance, err := tcreator(c.logger.With("transport", transport), &c.config)
	if err != nil {
		c.logger.Error(
			"Failed to create a transport",
			slog.String("transport", transport),
			slog.Any("error", err),
		)

		return nil, orberrors.ErrInternalServerError.Wrap(
			fmt.Errorf("%w: %s", client.ErrFailedToCreateTransport, transport),
		)
	}

	err = transportInstance.Start()
	if err != nil {
		return nil, orberrors.From(err)
	}

	// Store the transport for later use.
	c.transports.Set(transport, transportInstance)

	return transportInstance, nil
}

// New creates a new orb client. This functions should rarely be called manually.
// To create a new client use ProvideClientOrb.
func New(cfg Config, log log.Logger, registry registry.Type) *Client {
	// Filter out unknown preferred transports from config.
	nPTransports := []string{}

	for _, pt := range cfg.PreferredTransports {
		if _, ok := cfg.Transports.Get(pt); ok {
			nPTransports = append(nPTransports, pt)
		}
	}

	// To keep the client working when no transports match,
	// we use all transports in any order as preferred ones.
	if len(nPTransports) == 0 && cfg.Transports != nil {
		cfg.Transports.Range(func(name string, _ TransportFactory) bool {
			nPTransports = append(nPTransports, name)
			return true
		})
	}

	cfg.PreferredTransports = nPTransports

	return &Client{
		config:     cfg,
		logger:     log,
		registry:   registry,
		transports: container.NewMap[string, Transport](),
	}
}

// Provide creates and registers a new orb client.
func Provide(
	configData map[string]any,
	components *types.Components,
	logger log.Logger,
	registry registry.Type,
	opts ...client.Option,
) (client.Type, error) {
	cfg := NewConfig(opts...)

	err := config.Parse(nil, client.DefaultConfigSection, configData, &cfg)
	if err != nil && !errors.Is(err, config.ErrNoSuchKey) {
		return client.Type{}, err
	}

	newClient := New(cfg, logger, registry)

	middlewares, err := loadMiddlewares(&cfg, configData, newClient, logger)
	if err != nil {
		return client.Type{}, err
	}

	if len(middlewares) > 0 {
		newClient.middlewares = middlewares
	}

	instance := client.Type{Client: newClient}

	// Register the client as a component.
	if components != nil {
		err := components.Add(&instance, types.PriorityClient)
		if err != nil {
			logger.Warn("while registering client/orb as a component", "error", err)
		}
	}

	return instance, nil
}

func getMiddlewareFactory(cfg *Config, name string) (client.MiddlewareFactory, error) {
	if cfg.Middlewares == nil {
		return nil, fmt.Errorf("Client middleware '%s' not found, no middleware registry configured", name)
	}

	fac, ok := cfg.Middlewares.GetMiddleware(name)
	if !ok {
		return nil, fmt.Errorf("Client middleware '%s' not found, did you register it?", name)
	}

	return fac, nil
}

func loadMiddlewares(
	cfg *Config,
	configData map[string]any,
	newClient *Client,
	logger log.Logger,
) ([]client.Middleware, error) {
	if !config.HasKey[[]any]([]string{client.DefaultConfigSection}, "middlewares", configData) && len(cfg.Middleware) == 0 {
		return nil, nil
	}

	// Get and factory them all.
	middlewares, err := loadConfigMiddlewares(cfg, configData, newClient, logger)
	if err != nil {
		return nil, err
	}

	for _, m := range cfg.Middleware {
		fac, err := getMiddlewareFactory(cfg, m.Name)
		if err != nil {
			return nil, err
		}

		mConfig, err := config.ParseStruct([]string{}, m)
		if err != nil && !errors.Is(err, config.ErrNoSuchKey) {
			return nil, err
		}

		mw, err := fac(mConfig, client.Type{Client: newClient}, logger)
		if err != nil {
			return nil, err
		}

		middlewares = append(middlewares, mw)
	}

	return middlewares, nil
}

func loadConfigMiddlewares(
	cfg *Config,
	configData map[string]any,
	newClient *Client,
	logger log.Logger,
) ([]client.Middleware, error) {
	middlewares := []client.Middleware{}

	for i := 0; ; i++ {
		mCfg := &client.MiddlewareConfig{}
		sections := []string{client.DefaultConfigSection, "middlewares"}

		err := config.Parse(sections, strconv.Itoa(i), configData, mCfg)
		if err != nil && !errors.Is(err, config.ErrNoSuchKey) || mCfg.Name == "" {
			logger.Debug("Unable to parse middleware config", "section", sections, "key", strconv.Itoa(i))
			break
		}

		fac, err := getMiddlewareFactory(cfg, mCfg.Name)
		if err != nil {
			return nil, err
		}

		mConfig, err := config.WalkMap([]string{client.DefaultConfigSection, "middlewares", strconv.Itoa(i)}, configData)
		if err != nil && !errors.Is(err, config.ErrNoSuchKey) {
			return nil, err
		}

		m, err := fac(mConfig, client.Type{Client: newClient}, logger)
		if err != nil {
			return nil, err
		}

		middlewares = append(middlewares, m)
	}

	return middlewares, nil
}
