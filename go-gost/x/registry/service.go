package registry

import (
	"github.com/go-gost/core/service"
)

type serviceRegistry struct {
	registry[service.Service]
}

// SwapService atomically replaces the registered service for name without closing the previous instance.
// The caller owns closing prev after the replacement service is live and configuration is persisted.
func SwapService(name string, next service.Service) (prev service.Service) {
	if name == "" {
		return nil
	}
	sr, ok := serviceReg.(*serviceRegistry)
	if !ok {
		prev = serviceReg.Get(name)
		serviceReg.Unregister(name)
		_ = serviceReg.Register(name, next)
		return nil
	}
	if old, loaded := sr.m.Swap(name, next); loaded {
		prev, _ = old.(service.Service)
	}
	return prev
}
