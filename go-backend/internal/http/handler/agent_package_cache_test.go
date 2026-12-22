package handler

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go-backend/internal/store/repo"
)

func buildMinimalELF64(machine elf.Machine) []byte {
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
	buf.WriteString("dx-3fv-test-agent-payload")
	return buf.Bytes()
}

func buildTestReleaseTarball(t *testing.T, version string, binBytes []byte, tamperSum bool, injectTraversal bool) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)

	prefix := "dx-3fv-" + version
	writeEntry := func(name string, body []byte, mode int64) {
		hdr := &tar.Header{
			Name: name,
			Mode: mode,
			Size: int64(len(body)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("tar WriteHeader %s: %v", name, err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatalf("tar Write %s: %v", name, err)
		}
	}

	manifest := fmt.Sprintf("PRODUCT=DX-3FV\nVERSION=%s\nCOMMIT=abc1234\n", version)
	writeEntry(prefix+"/MANIFEST", []byte(manifest), 0o644)
	writeEntry(prefix+"/bin/dx-3fv-agent", binBytes, 0o755)

	sum := sha256.Sum256(binBytes)
	sumHex := hex.EncodeToString(sum[:])
	if tamperSum {
		sumHex = strings.Repeat("0", 64)
	}
	sumsBody := fmt.Sprintf("%s  ./bin/dx-3fv-agent\n", sumHex)
	writeEntry(prefix+"/SHA256SUMS", []byte(sumsBody), 0o644)

	if injectTraversal {
		writeEntry("../../etc/evil", []byte("bad"), 0o644)
	}

	if err := tw.Close(); err != nil {
		t.Fatalf("tw.Close: %v", err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatalf("gzw.Close: %v", err)
	}
	tarBytes := buf.Bytes()
	tarSum := sha256.Sum256(tarBytes)
	return tarBytes, hex.EncodeToString(tarSum[:])
}

func TestAgentPackageCacheDownloadVerifyReuseAndSignedEndpoint(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatalf("repo.Open: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	now := time.Now().UnixMilli()
	if err := r.DB().Exec(`INSERT INTO node(id, name, secret, server_ip, port, http, tls, socks, created_time, status, tcp_listen_addr, udp_listen_addr, inx) VALUES(1, 'GZ2', 'node-secret-1', '198.51.100.10', '10000-20000', 0, 0, 0, ?, 1, '0.0.0.0', '0.0.0.0', 0)`, now).Error; err != nil {
		t.Fatalf("insert node: %v", err)
	}

	elfBin := buildMinimalELF64(elf.EM_X86_64)
	tarBytes, tarSum := buildTestReleaseTarball(t, "v1.1.0", elfBin, false, false)

	var tarballHits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/torr9522/dx-3fv/releases/download/v1.1.0/dx-3fv-v1.1.0.tar.gz.sha256":
			_, _ = fmt.Fprintf(w, "%s  dx-3fv-v1.1.0.tar.gz\n", tarSum)
		case "/torr9522/dx-3fv/releases/download/v1.1.0/dx-3fv-v1.1.0.tar.gz":
			atomic.AddInt32(&tarballHits, 1)
			_, _ = w.Write(tarBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	t.Setenv(agentReleaseBaseURLEnv, srv.URL)
	h := New(r, "test-jwt-secret")
	h.agentCacheDir = t.TempDir()

	meta1, err := h.ensureAgentPackagePrepared("v1.1.0")
	if err != nil {
		t.Fatalf("first ensureAgentPackagePrepared: %v", err)
	}
	if meta1.Version != "v1.1.0" || meta1.Arch != "amd64" || !meta1.IntegrityOK {
		t.Fatalf("unexpected meta1: %+v", meta1)
	}
	meta2, err := h.ensureAgentPackagePrepared("v1.1.0")
	if err != nil {
		t.Fatalf("second ensureAgentPackagePrepared: %v", err)
	}
	if meta2.SHA256 != meta1.SHA256 || atomic.LoadInt32(&tarballHits) != 1 {
		t.Fatalf("expected cache hit with 1 remote hit, got hits=%d", atomic.LoadInt32(&tarballHits))
	}

	reqDummy := httptest.NewRequest(http.MethodPost, "https://panel.example.com/api/v1/node/upgrade", nil)
	dlURL, sumURL := h.buildSignedAgentUpgradeURLs(reqDummy, 1, "v1.1.0")
	dlURL = strings.ReplaceAll(dlURL, "{ARCH}", "amd64")
	sumURL = strings.ReplaceAll(sumURL, "{ARCH}", "amd64")

	rrBin := httptest.NewRecorder()
	h.agentPackageDownload(rrBin, httptest.NewRequest(http.MethodGet, dlURL, nil))
	if rrBin.Code != http.StatusOK || !bytes.Equal(rrBin.Body.Bytes(), elfBin) {
		t.Fatalf("binary download failed: code=%d len=%d", rrBin.Code, rrBin.Body.Len())
	}

	rrSum := httptest.NewRecorder()
	h.agentPackageDownload(rrSum, httptest.NewRequest(http.MethodGet, sumURL, nil))
	if rrSum.Code != http.StatusOK || !strings.Contains(rrSum.Body.String(), meta1.SHA256) {
		t.Fatalf("checksum download failed: code=%d body=%q", rrSum.Code, rrSum.Body.String())
	}

	rrBad := httptest.NewRecorder()
	h.agentPackageDownload(rrBad, httptest.NewRequest(http.MethodGet, strings.Replace(dlURL, "&sig=", "&sig=00", 1), nil))
	if rrBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for tampered sig, got %d", rrBad.Code)
	}
}

func TestAgentPackageTarballSecurityRejections(t *testing.T) {
	h := &Handler{agentCacheDir: t.TempDir()}
	elfBin := buildMinimalELF64(elf.EM_X86_64)

	badSumTar, _ := buildTestReleaseTarball(t, "v1.1.0", elfBin, true, false)
	if _, err := h.verifyAndCacheAgentTarball(badSumTar, "v1.1.0", agentPackageSourceUpload); err == nil {
		t.Fatalf("expected tampered SHA256SUMS to be rejected")
	}

	travTar, _ := buildTestReleaseTarball(t, "v1.1.0", elfBin, false, true)
	if _, err := h.verifyAndCacheAgentTarball(travTar, "v1.1.0", agentPackageSourceUpload); err == nil {
		t.Fatalf("expected path traversal tar to be rejected")
	}

	nonElfTar, _ := buildTestReleaseTarball(t, "v1.1.0", []byte("#!/bin/sh\necho not-elf\n"), false, false)
	if _, err := h.verifyAndCacheAgentTarball(nonElfTar, "v1.1.0", agentPackageSourceUpload); err == nil {
		t.Fatalf("expected non-ELF binary to be rejected")
	}

	armBin := buildMinimalELF64(elf.EM_AARCH64)
	armTar, _ := buildTestReleaseTarball(t, "v1.1.0", armBin, false, false)
	meta, err := h.verifyAndCacheAgentTarball(armTar, "v1.1.0", agentPackageSourceUpload)
	if err != nil || meta.Arch != "arm64" {
		t.Fatalf("expected arm64 ELF to cache cleanly, got meta=%+v err=%v", meta, err)
	}
}

func TestNodeUpgradeLockPreventsConcurrentSameNodeUpgrade(t *testing.T) {
	h := &Handler{}
	if !h.acquireNodeUpgradeLock(1, "v1.1.0") {
		t.Fatalf("first lock acquire failed")
	}
	if h.acquireNodeUpgradeLock(1, "v1.1.0") {
		t.Fatalf("second concurrent lock on same node must fail")
	}
	if !h.acquireNodeUpgradeLock(2, "v1.1.0") {
		t.Fatalf("different node lock must succeed")
	}
	h.releaseNodeUpgradeLock(1)
	if !h.acquireNodeUpgradeLock(1, "v1.1.0") {
		t.Fatalf("lock after release must succeed")
	}
}


func TestAgentPackageDownloadGzipAndPlainStream(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatalf("repo.Open: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	now := time.Now().UnixMilli()
	if err := r.DB().Exec(`INSERT INTO node(id, name, secret, server_ip, port, http, tls, socks, created_time, status, tcp_listen_addr, udp_listen_addr, inx) VALUES(1, 'GZ2', 'node-secret-1', '198.51.100.10', '10000-20000', 0, 0, 0, ?, 1, '0.0.0.0', '0.0.0.0', 0)`, now).Error; err != nil {
		t.Fatalf("insert node: %v", err)
	}
	h := New(r, "test-jwt-secret")
	h.agentCacheDir = t.TempDir()

	version := "dev-20261219-gzip"
	binaryBytes := append(buildMinimalELF64(elf.EM_X86_64), bytes.Repeat([]byte("DX3FV"), 16384)...)
	tarBytes, _ := buildTestReleaseTarball(t, version, binaryBytes, false, false)

	if _, err := h.verifyAndCacheAgentTarball(tarBytes, version, "upload"); err != nil {
		t.Fatalf("ingest tarball failed: %v", err)
	}

	exp := time.Now().Add(5 * time.Minute).Unix()
	sig := h.signAgentPackageDownload(1, version, exp)
	target := fmt.Sprintf("/flow/agent-package?version=%s&arch=amd64&nodeId=1&exp=%d&sig=%s&kind=binary", version, exp, sig)

	// 1. Gzip-capable Agent (default Go net/http client behavior)
	reqGz := httptest.NewRequest(http.MethodGet, target, nil)
	reqGz.Header.Set("Accept-Encoding", "gzip")
	recGz := httptest.NewRecorder()
	h.agentPackageDownload(recGz, reqGz)
	if recGz.Code != http.StatusOK {
		t.Fatalf("gzip download status = %d, body=%s", recGz.Code, recGz.Body.String())
	}
	if got := recGz.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("expected Content-Encoding=gzip, got %q", got)
	}
	gr, err := gzip.NewReader(bytes.NewReader(recGz.Body.Bytes()))
	if err != nil {
		t.Fatalf("open gzip reader: %v", err)
	}
	decompressed, err := io.ReadAll(gr)
	_ = gr.Close()
	if err != nil {
		t.Fatalf("read gzip body: %v", err)
	}
	if !bytes.Equal(decompressed, binaryBytes) {
		t.Fatalf("decompressed binary mismatch: got %d bytes want %d", len(decompressed), len(binaryBytes))
	}
	if len(recGz.Body.Bytes()) >= len(binaryBytes) {
		t.Fatalf("expected gzip stream to compress payload: compressed=%d raw=%d", len(recGz.Body.Bytes()), len(binaryBytes))
	}

	// 2. Plain client without Accept-Encoding
	reqPlain := httptest.NewRequest(http.MethodGet, target, nil)
	recPlain := httptest.NewRecorder()
	h.agentPackageDownload(recPlain, reqPlain)
	if recPlain.Code != http.StatusOK {
		t.Fatalf("plain download status = %d", recPlain.Code)
	}
	if got := recPlain.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("expected empty Content-Encoding, got %q", got)
	}
	if !bytes.Equal(recPlain.Body.Bytes(), binaryBytes) {
		t.Fatalf("plain binary mismatch")
	}
}
