package chatbot

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"sync"
	"time"

	"subflow/internal/application"
	"subflow/internal/domain"
)

// Config is what an adapter is built from. Outbound hosts are fixed inside
// each adapter; tests inject them through HTTPClient.
type Config struct {
	Secrets    map[string]string
	Settings   map[string]string
	HTTPClient *http.Client
}

// Descriptor registers one platform adapter.
type Descriptor struct {
	Spec domain.ChatPlatformSpec
	New  func(Config) (Platform, error)
}

// Registry is the set of adapters this build knows.
type Registry struct {
	mu          sync.RWMutex
	descriptors map[string]Descriptor
}

func NewRegistry() *Registry { return &Registry{descriptors: map[string]Descriptor{}} }

// DefaultRegistry is where adapters register themselves from init.
var DefaultRegistry = NewRegistry()

// Register adds an adapter to DefaultRegistry.
func Register(descriptor Descriptor) { DefaultRegistry.Register(descriptor) }

func (r *Registry) Register(descriptor Descriptor) {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := descriptor.Spec.Name
	if _, exists := r.descriptors[name]; exists || name == "" || descriptor.New == nil {
		panic("chatbot: invalid or duplicate platform " + name)
	}
	r.descriptors[name] = descriptor
}

func (r *Registry) descriptor(name string) (Descriptor, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	value, ok := r.descriptors[name]
	return value, ok
}

// ChatPlatforms implements application.ChatPlatformCatalog.
func (r *Registry) ChatPlatforms() []domain.ChatPlatformSpec {
	r.mu.RLock()
	defer r.mu.RUnlock()
	specs := make([]domain.ChatPlatformSpec, 0, len(r.descriptors))
	for _, value := range r.descriptors {
		specs = append(specs, value.Spec)
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].Name < specs[j].Name })
	return specs
}

type configSource interface {
	PlatformConfig(ctx context.Context, name string) (application.ChatPlatformConfig, error)
}

// Factory builds enabled adapters from the stored settings.
type Factory struct {
	Registry *Registry
	Configs  configSource
}

var outboundClient = &http.Client{Timeout: 10 * time.Second}

// Platform returns ErrDisabled for an unknown or disabled platform.
func (f Factory) Platform(ctx context.Context, name string) (Platform, map[string]string, error) {
	descriptor, ok := f.Registry.descriptor(name)
	if !ok {
		return nil, nil, ErrDisabled
	}
	config, err := f.Configs.PlatformConfig(ctx, name)
	if errors.Is(err, domain.ErrNotFound) || err == nil && !config.Enabled {
		return nil, nil, ErrDisabled
	}
	if err != nil {
		return nil, nil, err
	}
	platform, err := descriptor.New(Config{Secrets: config.Secrets, Settings: config.Settings, HTTPClient: outboundClient})
	return platform, config.Settings, err
}
