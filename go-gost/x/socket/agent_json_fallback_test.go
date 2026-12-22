package socket

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-gost/core/logger"
	"github.com/go-gost/x/config"
	xlogger "github.com/go-gost/x/logger"
)

func TestDirectJSONConfigTriggersFallbackInUpdateHandlers(t *testing.T) {
	dir := t.TempDir()
	prevWd, _ := os.Getwd()
	_ = os.Chdir(dir)
	defer func() { _ = os.Chdir(prevWd) }()
	_ = os.WriteFile(filepath.Join(dir, "gost.json"), []byte(`{}`), 0600)
	config.Set(&config.Config{})
	logger.SetDefault(xlogger.Nop())

	w := &WebSocketReporter{}
	if err := w.handleUpdateChain(map[string]any{"name": "direct_chain_0107"}); err != nil && strings.Contains(err.Error(), "chain名称不能为空") {
		t.Fatalf("expected direct chain JSON to enter fallback and resolve name, got err=%v", err)
	}
	if err := w.handleUpdateLimiter(map[string]any{"name": "direct_limiter_0107", "limits": []string{}}); err != nil && strings.Contains(err.Error(), "limiter名称不能为空") {
		t.Fatalf("expected direct limiter JSON to enter fallback and resolve name, got err=%v", err)
	}
	if err := w.handleUpdateCLimiter(map[string]any{"name": "direct_climiter_0107", "limits": []string{}}); err != nil && strings.Contains(err.Error(), "limiter名称不能为空") {
		t.Fatalf("expected direct climiter JSON to enter fallback and resolve name, got err=%v", err)
	}
}
