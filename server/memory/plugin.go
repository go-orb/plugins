package memory

import (
	"github.com/go-orb/go-orb/log"
	"github.com/go-orb/go-orb/registry"
	"github.com/go-orb/go-orb/server"
)

// Register registers the memory server entrypoint plugin on r with optional default options.
func Register(r *server.Registry, defaultOpts ...server.Option) {
	r.RegisterPlugin(Name, func(
		name string,
		version string,
		epName string,
		configData map[string]any,
		logger log.Logger,
		reg registry.Type,
		opts ...server.Option,
	) (server.Entrypoint, error) {
		allOpts := make([]server.Option, 0, len(defaultOpts)+len(opts))
		allOpts = append(allOpts, defaultOpts...)
		allOpts = append(allOpts, opts...)

		return Provide(name, version, epName, configData, logger, reg, allOpts...)
	})
	r.RegisterPluginNew(Name, func(
		name string,
		version string,
		epName string,
		epCfg any,
		logger log.Logger,
		reg registry.Type,
	) (server.Entrypoint, error) {
		if len(defaultOpts) > 0 {
			if cfg, ok := epCfg.(*Config); ok {
				defaults := NewConfig(defaultOpts...)
				if cfg.Memory == nil {
					cfg.Memory = defaults.Memory
				}

				if cfg.Codecs == nil {
					cfg.Codecs = defaults.Codecs
				}
			}
		}

		return New(name, version, epName, epCfg, logger, reg)
	})
}
