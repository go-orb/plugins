package orb

import (
	"github.com/go-orb/go-orb/client"
	"github.com/go-orb/go-orb/log"
	"github.com/go-orb/go-orb/registry"
	"github.com/go-orb/go-orb/types"
)

// Name contains the plugins name.
const Name = "orb"

// Config is the config for the orb client.
type Config struct {
	client.Config `yaml:",inline"`

	Transports *TransportRegistry `json:"-" yaml:"-"`
}

// WithTransports sets the transport registry used by the orb client.
func WithTransports(r *TransportRegistry) client.Option {
	return func(c client.ConfigType) {
		cfg, ok := c.(*Config)
		if ok {
			cfg.Transports = r
		}
	}
}

// WithTransport registers a single transport factory on the orb client's config.
func WithTransport(name string, factory TransportFactory) client.Option {
	return func(c client.ConfigType) {
		cfg, ok := c.(*Config)
		if !ok {
			return
		}

		if cfg.Transports == nil {
			cfg.Transports = NewTransportRegistry()
		}

		cfg.Transports.Register(name, factory)
	}
}

// NewConfig creates a new config object.
func NewConfig(
	opts ...client.Option,
) Config {
	cfg := Config{
		Config:     client.NewConfig(),
		Transports: NewTransportRegistry(),
	}

	// Apply options.
	for _, o := range opts {
		o(&cfg)
	}

	return cfg
}

// Provider returns a client.ProviderFunc pre-configured with default options
// (such as codecs, transports, and memory bus).
func Provider(defaultOpts ...client.Option) client.ProviderFunc {
	return func(
		configData map[string]any,
		components *types.Components,
		logger log.Logger,
		reg registry.Type,
		opts ...client.Option,
	) (client.Type, error) {
		allOpts := make([]client.Option, 0, len(defaultOpts)+len(opts))
		allOpts = append(allOpts, defaultOpts...)
		allOpts = append(allOpts, opts...)

		return Provide(configData, components, logger, reg, allOpts...)
	}
}
