package orb

import (
	"context"
	"sync"

	"github.com/go-orb/go-orb/client"
	"github.com/go-orb/go-orb/log"
)

// Transport is the interface for each transport.
type Transport interface {
	Start() error
	Stop(ctx context.Context) error
	Name() string

	// Request does the actual call to the service, it's important that any errors returned by Request are orberrors.
	Request(ctx context.Context, infos client.RequestInfos, req any, result any, opts *client.CallOptions) error

	// Stream opens a bidirectional stream to the service endpoint.
	// It handles streaming communication with the service.
	Stream(ctx context.Context, infos client.RequestInfos, opts *client.CallOptions) (client.StreamIface[any, any], error)
}

// TransportType is the type returned by NewTransportFunc.
type TransportType struct {
	Transport
}

// TransportFactory creates a transport instance for an orb client.
type TransportFactory = func(log.Logger, *Config) (TransportType, error)

// TransportRegistry is an instance-scoped, thread-safe registry of orb client transports.
type TransportRegistry struct {
	mu         sync.RWMutex
	transports map[string]TransportFactory
}

// NewTransportRegistry creates a new isolated TransportRegistry.
func NewTransportRegistry() *TransportRegistry {
	return &TransportRegistry{
		transports: make(map[string]TransportFactory),
	}
}

// Register registers a transport factory by name. Returns false if already registered.
func (r *TransportRegistry) Register(name string, factory TransportFactory) bool {
	if r == nil || factory == nil {
		return false
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.transports[name]; exists {
		return false
	}

	r.transports[name] = factory

	return true
}

// Get returns the transport factory registered under name.
func (r *TransportRegistry) Get(name string) (TransportFactory, bool) {
	if r == nil {
		return nil, false
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	f, ok := r.transports[name]

	return f, ok
}

// Range iterates over all registered transports.
func (r *TransportRegistry) Range(fn func(name string, factory TransportFactory) bool) {
	if r == nil {
		return
	}

	r.mu.RLock()
	snapshot := make(map[string]TransportFactory, len(r.transports))
	for k, v := range r.transports {
		snapshot[k] = v
	}
	r.mu.RUnlock()

	for k, v := range snapshot {
		if !fn(k, v) {
			return
		}
	}
}
