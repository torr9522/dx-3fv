package socket

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func buildTestELF64ForMachine(machine elf.Machine) []byte {
	var hdr elf.Header64
	copy(hdr.Ident[:4], elf.ELFMAG)
	hdr.Ident[elf.EI_CLASS] = byte(elf.ELFCLASS64)
	hdr.Ident[elf.EI_DATA] = byte(elf.ELFDATA2LSB)
	hdr.Ident[elf.EI_VERSION] = byte(elf.EV_CURRENT)
	hdr.Type = uint16(elf.ET_EXEC)
	hdr.Machine = uint16(machine)
	hdr.Version = uint32(elf.EV_CURRENT)
	hdr.Ehsize = 64
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, &hdr)
	buf.WriteString("dx-3fv-agent-elf")
	return buf.Bytes()
}

func TestValidateAgentBinaryELFForCurrentArch(t *testing.T) {
	dir := t.TempDir()

	// 1. Non-ELF HTML/text is rejected
	nonELF := filepath.Join(dir, "not-elf")
	if err := os.WriteFile(nonELF, []byte("<html>404 Not Found</html>"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := validateAgentBinaryELFForCurrentArch(nonELF); err == nil {
		t.Fatalf("expected non-ELF file to be rejected")
	}

	// 2. Wrong architecture ELF is rejected
	wrongMachine := elf.EM_AARCH64
	goodMachine := elf.EM_X86_64
	if runtime.GOARCH == "arm64" {
		wrongMachine = elf.EM_X86_64
		goodMachine = elf.EM_AARCH64
	}
	wrongArch := filepath.Join(dir, "wrong-arch")
	if err := os.WriteFile(wrongArch, buildTestELF64ForMachine(wrongMachine), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := validateAgentBinaryELFForCurrentArch(wrongArch); err == nil {
		t.Fatalf("expected wrong-architecture ELF to be rejected")
	}

	// 3. Matching architecture ELF64 is accepted
	goodArch := filepath.Join(dir, "good-arch")
	if err := os.WriteFile(goodArch, buildTestELF64ForMachine(goodMachine), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := validateAgentBinaryELFForCurrentArch(goodArch); err != nil {
		t.Fatalf("expected matching-architecture ELF to pass, got %v", err)
	}
}

func TestHandleUpgradeAgentRejectsInvalidELFBeforeTouchingBackup(t *testing.T) {
	dir := t.TempDir()
	binPath := filepath.Join(dir, "dx-3fv-agent")
	origBackup := "original-good-backup"
	if err := os.WriteFile(binPath, []byte("current-bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binPath+".old", []byte(origBackup), 0o755); err != nil {
		t.Fatal(err)
	}

	badPayload := []byte("not-an-elf-binary")
	badSum := sha256.Sum256(badPayload)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bin":
			_, _ = w.Write(badPayload)
		case "/sum":
			_, _ = fmt.Fprintf(w, "%s  dx-3fv-agent\n", hex.EncodeToString(badSum[:]))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	restarted := false
	w := &WebSocketReporter{
		ctx:                   context.Background(),
		upgradeBinaryPath:     binPath,
		validateUpgradeBinary: validateAgentBinaryELFForCurrentArch,
		startUpgradeRestart: func(_, _ string) error {
			restarted = true
			return nil
		},
	}
	err := w.handleUpgradeAgent(map[string]interface{}{
		"downloadUrl": srv.URL + "/bin",
		"checksumUrl": srv.URL + "/sum",
	})
	if err == nil || !strings.Contains(err.Error(), "ELF") {
		t.Fatalf("expected ELF validation error, got %v", err)
	}
	if restarted {
		t.Fatalf("restart must not be launched for invalid ELF")
	}
	gotBackup, _ := os.ReadFile(binPath + ".old")
	if string(gotBackup) != origBackup {
		t.Fatalf("existing .old backup must remain untouched, got %q", string(gotBackup))
	}
}

func TestSystemdUpgradeRestartScriptIncludesAutoRollback(t *testing.T) {
	mgr := agentServiceManager{kind: "systemd", control: "systemctl", runner: "systemd-run"}
	upgradeScript := buildManagedAgentRestartScript(mgr, "/opt/dx-3fv-agent/current/dx-3fv-agent.new", "/opt/dx-3fv-agent/current/dx-3fv-agent", true)
	if !strings.Contains(upgradeScript, "is-active --quiet dx-3fv-agent") || !strings.Contains(upgradeScript, ".old") {
		t.Fatalf("expected systemd upgrade script to contain active health check and .old auto-rollback: %s", upgradeScript)
	}
	rollbackScript := buildManagedAgentRestartScript(mgr, "/opt/dx-3fv-agent/current/.staged", "/opt/dx-3fv-agent/current/dx-3fv-agent", false)
	if strings.Contains(rollbackScript, "is-active --quiet") {
		t.Fatalf("rollback script should not recursively auto-rollback")
	}
}
