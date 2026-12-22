package socket

import (
	"debug/elf"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"time"
)

var (
	agentUpgradeDownloadClient = &http.Client{Timeout: 45 * time.Minute}
	agentUpgradeChecksumClient = &http.Client{Timeout: 30 * time.Second}
)

// validateAgentBinaryELFForCurrentArch verifies that the downloaded or backup
// agent binary is a 64-bit Linux ELF executable matching runtime.GOARCH before
// swapping the running binary or mutating the rollback backup.
func validateAgentBinaryELFForCurrentArch(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("无法读取二进制文件: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("升级目标不是有效的普通可执行文件: %s", path)
	}
	ef, err := elf.Open(path)
	if err != nil {
		return fmt.Errorf("二进制不是有效的 Linux ELF 文件: %w", err)
	}
	defer ef.Close()
	if ef.Class != elf.ELFCLASS64 {
		return fmt.Errorf("不支持的 ELF 位数: %s", ef.Class.String())
	}
	if ef.Type != elf.ET_EXEC && ef.Type != elf.ET_DYN {
		return fmt.Errorf("非可执行 ELF 类型: %s", ef.Type.String())
	}
	switch runtime.GOARCH {
	case "amd64":
		if ef.Machine != elf.EM_X86_64 {
			return fmt.Errorf("二进制架构不匹配: 需要 amd64 (x86_64), 实际 %s", ef.Machine.String())
		}
	case "arm64":
		if ef.Machine != elf.EM_AARCH64 {
			return fmt.Errorf("二进制架构不匹配: 需要 arm64 (aarch64), 实际 %s", ef.Machine.String())
		}
	}
	return nil
}
