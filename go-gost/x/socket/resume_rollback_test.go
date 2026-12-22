package socket

import (
	"os"
	"path/filepath"
	"testing"

	"net"

	"github.com/go-gost/core/service"
	"github.com/go-gost/x/config"
	"github.com/go-gost/x/registry"
)

type noopRollbackService struct{ closed bool }
func (n *noopRollbackService) Serve() error { return nil }
func (n *noopRollbackService) Close() error { n.closed = true; return nil }
func (n *noopRollbackService) Addr() net.Addr { return nil }

func TestRollbackResumedServicesUnregistersClosedService(t *testing.T) {
	const name = "test_rollback_unregister_svc"
	dir := t.TempDir()
	prevWd, _ := os.Getwd()
	_ = os.Chdir(dir)
	defer func() { _ = os.Chdir(prevWd) }()
	_ = os.WriteFile(filepath.Join(dir, "gost.json"), []byte(`{"services":[]}`), 0600)

	stub := &noopRollbackService{}
	_ = registry.ServiceRegistry().Register(name, stub)
	rollbackResumedServices([]struct {
		name          string
		service       service.Service
		serviceConfig *config.ServiceConfig
	}{{name: name, service: stub, serviceConfig: &config.ServiceConfig{Name: name}}})
	if !stub.closed {
		t.Fatalf("expected service to be closed on rollback")
	}
	if registry.ServiceRegistry().Get(name) != nil {
		t.Fatalf("expected %s to be unregistered after rollback", name)
	}
}
