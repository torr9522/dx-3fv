package handler

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/hmac"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"go-backend/internal/http/response"
)

const (
	maxAgentTarballBytes      = 150 << 20 // 150 MiB
	maxAgentBinaryBytes       = 100 << 20 // 100 MiB
	maxAgentMetaFileBytes     = 1 << 20   // 1 MiB
	agentDownloadTokenTTL     = 45 * time.Minute
	agentCacheDirEnv          = "AGENT_PACKAGE_CACHE_DIR"
	agentReleaseBaseURLEnv    = "DX3FV_AGENT_RELEASE_BASE_URL"
	agentAPIBaseURLEnv        = "DX3FV_AGENT_API_BASE_URL"
	agentBinaryFilename       = "dx-3fv-agent"
	agentBinaryChecksumFile   = "dx-3fv-agent.sha256"
	agentPackageMetaFile      = "meta.json"
	agentPackageSourceRelease = "release"
	agentPackageSourceUpload  = "upload"
)

var (
	safeAgentPackageVersionRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)
	agentPackageHTTPGet       = func(client *http.Client, targetURL string) (*http.Response, error) {
		return client.Get(targetURL)
	}
)

type cachedAgentPackageMeta struct {
	Version      string `json:"version"`
	Arch         string `json:"arch"`
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size"`
	Source       string `json:"source"`
	BuildChannel string `json:"buildChannel,omitempty"`
	Commit       string `json:"commit,omitempty"`
	CachedAt     int64  `json:"cachedAt"`
	IntegrityOK  bool   `json:"integrityOk"`
}

func isValidAgentPackageArch(arch string) bool {
	switch strings.ToLower(strings.TrimSpace(arch)) {
	case "amd64", "arm64":
		return true
	default:
		return false
	}
}

func isValidAgentPackageVersion(version string) bool {
	v := strings.TrimSpace(version)
	if v == "" || strings.Contains(v, "..") || strings.ContainsAny(v, `/\`) {
		return false
	}
	return safeAgentPackageVersionRe.MatchString(v)
}

func (h *Handler) agentPackageCacheDir() string {
	if h != nil && strings.TrimSpace(h.agentCacheDir) != "" {
		return strings.TrimSpace(h.agentCacheDir)
	}
	if envDir := strings.TrimSpace(os.Getenv(agentCacheDirEnv)); envDir != "" {
		return envDir
	}
	if dbPath := strings.TrimSpace(os.Getenv("DB_PATH")); dbPath != "" {
		return filepath.Join(filepath.Dir(dbPath), "agent-cache")
	}
	return filepath.Join(os.TempDir(), "dx3fv-agent-cache")
}

func (h *Handler) agentReleaseBaseURL() string {
	if envURL := strings.TrimSpace(os.Getenv(agentReleaseBaseURLEnv)); envURL != "" {
		return strings.TrimRight(envURL, "/")
	}
	return githubHTMLBase
}

func (h *Handler) agentAPIBaseURL() string {
	if envURL := strings.TrimSpace(os.Getenv(agentAPIBaseURLEnv)); envURL != "" {
		return strings.TrimRight(envURL, "/")
	}
	return githubAPIBase
}

func (h *Handler) buildAgentReleaseDownloadURL(version, filename string) string {
	baseRoot := h.agentReleaseBaseURL()
	base := fmt.Sprintf("%s/%s/releases/download/%s/%s", baseRoot, githubRepo, version, filename)
	if baseRoot == githubHTMLBase {
		enabled, proxyURL := h.getGithubProxyConfig()
		if enabled {
			return fmt.Sprintf("%s/%s", proxyURL, base)
		}
	}
	return base
}

func (h *Handler) fetchAgentGitHubReleases(perPage int) ([]githubRelease, error) {
	if perPage <= 0 {
		perPage = 50
	}
	baseAPI := h.agentAPIBaseURL()
	targetURL := fmt.Sprintf("%s/repos/%s/releases?per_page=%d", baseAPI, githubRepo, perPage)
	if baseAPI == githubAPIBase {
		if enabled, proxyURL := h.getGithubProxyConfig(); enabled {
			targetURL = fmt.Sprintf("%s/%s", proxyURL, targetURL)
		}
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := agentPackageHTTPGet(client, targetURL)
	if err != nil {
		return nil, fmt.Errorf("请求发布版本接口失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("发布版本接口返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var releases []githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, fmt.Errorf("解析发布版本响应失败: %v", err)
	}
	return releases, nil
}

func (h *Handler) acquireNodeUpgradeLock(nodeID int64, version string) bool {
	if h == nil || nodeID <= 0 {
		return false
	}
	h.upgradeMu.Lock()
	defer h.upgradeMu.Unlock()
	if h.nodeUpgradeInFlight == nil {
		h.nodeUpgradeInFlight = make(map[int64]string)
	}
	if _, busy := h.nodeUpgradeInFlight[nodeID]; busy {
		return false
	}
	h.nodeUpgradeInFlight[nodeID] = version
	return true
}

func (h *Handler) releaseNodeUpgradeLock(nodeID int64) {
	if h == nil || nodeID <= 0 {
		return
	}
	h.upgradeMu.Lock()
	delete(h.nodeUpgradeInFlight, nodeID)
	h.upgradeMu.Unlock()
}

func (h *Handler) agentPackageDir(version, arch string) (string, error) {
	if !isValidAgentPackageVersion(version) {
		return "", fmt.Errorf("非法版本号: %q", version)
	}
	arch = strings.ToLower(strings.TrimSpace(arch))
	if !isValidAgentPackageArch(arch) {
		return "", fmt.Errorf("不支持的架构: %q", arch)
	}
	root := filepath.Clean(h.agentPackageCacheDir())
	dir := filepath.Join(root, version, arch)
	rel, err := filepath.Rel(root, dir)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", errors.New("非法缓存目录路径")
	}
	return dir, nil
}

func parseSHA256Text(data []byte) (string, error) {
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return "", errors.New("校验文件为空")
	}
	sum := strings.ToLower(strings.TrimSpace(fields[0]))
	if len(sum) != 64 {
		return "", fmt.Errorf("SHA256 长度无效: %d", len(sum))
	}
	if _, err := hex.DecodeString(sum); err != nil {
		return "", fmt.Errorf("SHA256 格式无效: %w", err)
	}
	return sum, nil
}

func detectLinuxELFArch(binaryBytes []byte) (string, error) {
	ef, err := elf.NewFile(bytes.NewReader(binaryBytes))
	if err != nil {
		return "", fmt.Errorf("非有效 Linux ELF 可执行文件: %w", err)
	}
	defer ef.Close()
	if ef.Class != elf.ELFCLASS64 {
		return "", fmt.Errorf("仅支持 64 位 ELF 二进制，当前: %s", ef.Class.String())
	}
	if ef.Type != elf.ET_EXEC && ef.Type != elf.ET_DYN {
		return "", fmt.Errorf("非可执行 ELF 类型: %s", ef.Type.String())
	}
	switch ef.Machine {
	case elf.EM_X86_64:
		return "amd64", nil
	case elf.EM_AARCH64:
		return "arm64", nil
	default:
		return "", fmt.Errorf("不支持的 ELF CPU 架构: %s", ef.Machine.String())
	}
}

func parseManifestMap(raw []byte) map[string]string {
	out := make(map[string]string)
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		out[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
	}
	return out
}

func lookupSHA256SumsEntry(raw []byte, targetRelPath string) (string, bool) {
	normTarget := strings.TrimPrefix(path.Clean(targetRelPath), "./")
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		entryPath := strings.TrimPrefix(path.Clean(strings.TrimPrefix(fields[1], "*")), "./")
		if entryPath == normTarget {
			sum, err := parseSHA256Text([]byte(fields[0]))
			if err == nil {
				return sum, true
			}
		}
	}
	return "", false
}

func sanitizeTarEntryPath(name string) (string, error) {
	if strings.ContainsRune(name, '\x00') {
		return "", errors.New("tar 条目包含空字节")
	}
	cleaned := path.Clean(strings.TrimPrefix(name, "./"))
	if cleaned == "." || cleaned == "" {
		return ".", nil
	}
	if strings.HasPrefix(cleaned, "/") || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") {
		return "", fmt.Errorf("检测到非法 tar 路径遍历: %q", name)
	}
	return cleaned, nil
}

func (h *Handler) verifyAndCacheAgentTarball(tarBytes []byte, expectedVersion string, source string) (*cachedAgentPackageMeta, error) {
	if len(tarBytes) == 0 {
		return nil, errors.New("升级包为空")
	}
	if int64(len(tarBytes)) > maxAgentTarballBytes {
		return nil, fmt.Errorf("升级包超过大小限制 (%d MiB)", maxAgentTarballBytes>>20)
	}

	gzr, err := gzip.NewReader(bytes.NewReader(tarBytes))
	if err != nil {
		return nil, fmt.Errorf("升级包不是有效的 .tar.gz 文件: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	var (
		manifestRaw []byte
		sumsRaw     []byte
		agentBin    []byte
		entryCount  int
	)
	for {
		hdr, nextErr := tr.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			return nil, fmt.Errorf("解析 tar 归档失败: %w", nextErr)
		}
		entryCount++
		if entryCount > 20000 {
			return nil, errors.New("升级包内文件数量异常")
		}
		cleanName, pathErr := sanitizeTarEntryPath(hdr.Name)
		if pathErr != nil {
			return nil, pathErr
		}
		switch hdr.Typeflag {
		case tar.TypeDir, tar.TypeXHeader, tar.TypeXGlobalHeader, tar.TypeGNULongName, tar.TypeGNULongLink:
			continue
		case tar.TypeSymlink, tar.TypeLink:
			return nil, fmt.Errorf("升级包禁止包含符号链接或硬链接: %s", hdr.Name)
		case tar.TypeReg, tar.TypeRegA:
		default:
			return nil, fmt.Errorf("升级包包含不受支持的条目类型: %s", hdr.Name)
		}

		relPath := cleanName
		if idx := strings.Index(cleanName, "/"); idx >= 0 {
			relPath = cleanName[idx+1:]
		}
		switch relPath {
		case "MANIFEST":
			if hdr.Size > maxAgentMetaFileBytes {
				return nil, errors.New("MANIFEST 文件过大")
			}
			data, rErr := io.ReadAll(io.LimitReader(tr, maxAgentMetaFileBytes+1))
			if rErr != nil || int64(len(data)) > maxAgentMetaFileBytes {
				return nil, errors.New("读取 MANIFEST 失败")
			}
			manifestRaw = data
		case "SHA256SUMS":
			if hdr.Size > maxAgentMetaFileBytes {
				return nil, errors.New("SHA256SUMS 文件过大")
			}
			data, rErr := io.ReadAll(io.LimitReader(tr, maxAgentMetaFileBytes+1))
			if rErr != nil || int64(len(data)) > maxAgentMetaFileBytes {
				return nil, errors.New("读取 SHA256SUMS 失败")
			}
			sumsRaw = data
		case "bin/dx-3fv-agent":
			if hdr.Size <= 0 || hdr.Size > maxAgentBinaryBytes {
				return nil, fmt.Errorf("bin/dx-3fv-agent 大小无效: %d", hdr.Size)
			}
			data, rErr := io.ReadAll(io.LimitReader(tr, maxAgentBinaryBytes+1))
			if rErr != nil || int64(len(data)) > maxAgentBinaryBytes {
				return nil, errors.New("读取 bin/dx-3fv-agent 失败")
			}
			agentBin = data
		}
	}

	if len(manifestRaw) == 0 {
		return nil, errors.New("升级包缺少 MANIFEST，非 DX-3FV 官方制品")
	}
	manifest := parseManifestMap(manifestRaw)
	if manifest["PRODUCT"] != "DX-3FV" {
		return nil, fmt.Errorf("MANIFEST PRODUCT 无效: %q（仅允许 DX-3FV 官方制品）", manifest["PRODUCT"])
	}
	pkgVersion := strings.TrimSpace(manifest["VERSION"])
	if !isValidAgentPackageVersion(pkgVersion) {
		return nil, fmt.Errorf("MANIFEST VERSION 无效: %q", pkgVersion)
	}
	if strings.TrimSpace(expectedVersion) != "" && pkgVersion != strings.TrimSpace(expectedVersion) {
		return nil, fmt.Errorf("升级包版本不匹配: 期望 %s, 实际 %s", expectedVersion, pkgVersion)
	}
	if len(sumsRaw) == 0 {
		return nil, errors.New("升级包缺少 SHA256SUMS 校验清单")
	}
	if len(agentBin) == 0 {
		return nil, errors.New("升级包缺少 bin/dx-3fv-agent 可执行文件")
	}

	expectedBinHash, ok := lookupSHA256SumsEntry(sumsRaw, "bin/dx-3fv-agent")
	if !ok {
		return nil, errors.New("SHA256SUMS 缺少 bin/dx-3fv-agent 校验记录")
	}
	actualSumBytes := sha256.Sum256(agentBin)
	actualBinHash := hex.EncodeToString(actualSumBytes[:])
	if !strings.EqualFold(expectedBinHash, actualBinHash) {
		return nil, fmt.Errorf("bin/dx-3fv-agent SHA256 校验不通过: 期望 %s, 实际 %s", expectedBinHash, actualBinHash)
	}

	arch, err := detectLinuxELFArch(agentBin)
	if err != nil {
		return nil, err
	}
	if manifestArch := strings.ToLower(strings.TrimSpace(manifest["ARCH"])); manifestArch != "" && manifestArch != arch {
		return nil, fmt.Errorf("MANIFEST ARCH (%s) 与二进制 ELF 架构 (%s) 不一致", manifestArch, arch)
	}

	meta := &cachedAgentPackageMeta{
		Version:      pkgVersion,
		Arch:         arch,
		SHA256:       actualBinHash,
		Size:         int64(len(agentBin)),
		Source:       source,
		BuildChannel: strings.TrimSpace(manifest["BUILD_CHANNEL"]),
		Commit:       strings.TrimSpace(manifest["COMMIT"]),
		CachedAt:     time.Now().UnixMilli(),
		IntegrityOK:  true,
	}
	if err := h.writeCachedAgentBinary(meta, agentBin); err != nil {
		return nil, err
	}
	return meta, nil
}

func atomicWriteFile(dst string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (h *Handler) writeCachedAgentBinary(meta *cachedAgentPackageMeta, binaryBytes []byte) error {
	dir, err := h.agentPackageDir(meta.Version, meta.Arch)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建缓存目录失败: %w", err)
	}
	if err := atomicWriteFile(filepath.Join(dir, agentBinaryFilename), binaryBytes, 0o755); err != nil {
		return fmt.Errorf("写入缓存二进制失败: %w", err)
	}
	checksumContent := fmt.Sprintf("%s  %s\n", meta.SHA256, agentBinaryFilename)
	if err := atomicWriteFile(filepath.Join(dir, agentBinaryChecksumFile), []byte(checksumContent), 0o644); err != nil {
		return fmt.Errorf("写入缓存校验文件失败: %w", err)
	}
	metaJSON, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	if err := atomicWriteFile(filepath.Join(dir, agentPackageMetaFile), metaJSON, 0o644); err != nil {
		return fmt.Errorf("写入缓存元数据失败: %w", err)
	}
	return nil
}

func (h *Handler) readVerifiedCachedPackage(version, arch string) (*cachedAgentPackageMeta, string, error) {
	dir, err := h.agentPackageDir(version, arch)
	if err != nil {
		return nil, "", err
	}
	binPath := filepath.Join(dir, agentBinaryFilename)
	sumPath := filepath.Join(dir, agentBinaryChecksumFile)
	metaPath := filepath.Join(dir, agentPackageMetaFile)

	sumRaw, err := os.ReadFile(sumPath)
	if err != nil {
		return nil, "", err
	}
	expectedSum, err := parseSHA256Text(sumRaw)
	if err != nil {
		return nil, "", err
	}
	f, err := os.Open(binPath)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	hasher := sha256.New()
	written, err := io.Copy(hasher, io.LimitReader(f, maxAgentBinaryBytes+1))
	if err != nil {
		return nil, "", err
	}
	if written <= 0 || written > maxAgentBinaryBytes {
		return nil, "", errors.New("缓存二进制大小异常")
	}
	actualSum := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(expectedSum, actualSum) {
		return nil, "", fmt.Errorf("缓存校验损坏: 期望 %s, 实际 %s", expectedSum, actualSum)
	}

	var meta cachedAgentPackageMeta
	if raw, readErr := os.ReadFile(metaPath); readErr == nil {
		_ = json.Unmarshal(raw, &meta)
	}
	meta.Version = version
	meta.Arch = arch
	meta.SHA256 = actualSum
	meta.Size = written
	meta.IntegrityOK = true
	if meta.Source == "" {
		meta.Source = agentPackageSourceRelease
	}
	return &meta, binPath, nil
}

func (h *Handler) listCachedAgentPackages() []cachedAgentPackageMeta {
	root := h.agentPackageCacheDir()
	versions, err := os.ReadDir(root)
	if err != nil {
		return []cachedAgentPackageMeta{}
	}
	items := make([]cachedAgentPackageMeta, 0)
	for _, verEntry := range versions {
		if !verEntry.IsDir() || !isValidAgentPackageVersion(verEntry.Name()) {
			continue
		}
		arches, err := os.ReadDir(filepath.Join(root, verEntry.Name()))
		if err != nil {
			continue
		}
		for _, archEntry := range arches {
			if !archEntry.IsDir() || !isValidAgentPackageArch(archEntry.Name()) {
				continue
			}
			meta, _, verifyErr := h.readVerifiedCachedPackage(verEntry.Name(), archEntry.Name())
			if verifyErr != nil {
				items = append(items, cachedAgentPackageMeta{
					Version:     verEntry.Name(),
					Arch:        archEntry.Name(),
					IntegrityOK: false,
				})
				continue
			}
			items = append(items, *meta)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].CachedAt != items[j].CachedAt {
			return items[i].CachedAt > items[j].CachedAt
		}
		return items[i].Version > items[j].Version
	})
	return items
}

func (h *Handler) downloadReleaseTarballAndCache(version string) (*cachedAgentPackageMeta, error) {
	if !isFormalReleaseVersion(version) {
		return nil, fmt.Errorf("仅允许从官方发布源下载正式版本号，当前: %s", version)
	}
	h.agentCacheMu.Lock()
	defer h.agentCacheMu.Unlock()

	for _, arch := range []string{"amd64", "arm64"} {
		if meta, _, err := h.readVerifiedCachedPackage(version, arch); err == nil {
			return meta, nil
		}
	}

	tarballName := fmt.Sprintf("dx-3fv-%s.tar.gz", version)
	checksumName := tarballName + ".sha256"

	client := &http.Client{Timeout: 3 * time.Minute}
	sumURL := h.buildAgentReleaseDownloadURL(version, checksumName)
	sumResp, err := agentPackageHTTPGet(client, sumURL)
	if err != nil {
		return nil, fmt.Errorf("下载发布校验文件失败: %w", err)
	}
	defer sumResp.Body.Close()
	if sumResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("发布校验文件不存在或下载失败 (HTTP %d): %s", sumResp.StatusCode, checksumName)
	}
	sumRaw, err := io.ReadAll(io.LimitReader(sumResp.Body, 4096))
	if err != nil {
		return nil, fmt.Errorf("读取发布校验文件失败: %w", err)
	}
	expectedTarSum, err := parseSHA256Text(sumRaw)
	if err != nil {
		return nil, fmt.Errorf("解析发布校验文件失败: %w", err)
	}

	tarURL := h.buildAgentReleaseDownloadURL(version, tarballName)
	tarResp, err := agentPackageHTTPGet(client, tarURL)
	if err != nil {
		return nil, fmt.Errorf("下载官方发布包失败: %w", err)
	}
	defer tarResp.Body.Close()
	if tarResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("官方发布包下载失败 (HTTP %d): %s", tarResp.StatusCode, tarballName)
	}
	tarBytes, err := io.ReadAll(io.LimitReader(tarResp.Body, maxAgentTarballBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取官方发布包失败: %w", err)
	}
	if int64(len(tarBytes)) > maxAgentTarballBytes {
		return nil, fmt.Errorf("官方发布包超过大小限制 (%d MiB)", maxAgentTarballBytes>>20)
	}
	actualTarSumBytes := sha256.Sum256(tarBytes)
	actualTarSum := hex.EncodeToString(actualTarSumBytes[:])
	if !strings.EqualFold(expectedTarSum, actualTarSum) {
		return nil, fmt.Errorf("官方发布包 SHA256 校验失败: 期望 %s, 实际 %s", expectedTarSum, actualTarSum)
	}

	return h.verifyAndCacheAgentTarball(tarBytes, version, agentPackageSourceRelease)
}

func (h *Handler) ensureAgentPackagePrepared(version string) (*cachedAgentPackageMeta, error) {
	version = strings.TrimSpace(version)
	if !isValidAgentPackageVersion(version) {
		return nil, fmt.Errorf("目标版本格式无效: %q", version)
	}
	for _, arch := range []string{"amd64", "arm64"} {
		if meta, _, err := h.readVerifiedCachedPackage(version, arch); err == nil {
			return meta, nil
		}
	}
	return h.downloadReleaseTarballAndCache(version)
}

func (h *Handler) signAgentPackageDownload(nodeID int64, version string, exp int64) string {
	mac := hmac.New(sha256.New, []byte(h.jwtSecret))
	fmt.Fprintf(mac, "agent-pkg|%d|%s|%d", nodeID, version, exp)
	return hex.EncodeToString(mac.Sum(nil))
}

func (h *Handler) verifyAgentPackageSignature(nodeID int64, version string, exp int64, sig string) bool {
	if nodeID <= 0 || !isValidAgentPackageVersion(version) || sig == "" {
		return false
	}
	if time.Now().Unix() > exp {
		return false
	}
	expected := h.signAgentPackageDownload(nodeID, version, exp)
	return hmac.Equal([]byte(strings.ToLower(expected)), []byte(strings.ToLower(strings.TrimSpace(sig))))
}

func (h *Handler) resolvePanelBaseURLForAgent(r *http.Request) string {
	if r != nil && strings.TrimSpace(r.Host) != "" {
		scheme := "https"
		if proto := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))); proto == "http" || proto == "https" {
			scheme = proto
		} else if r.TLS == nil && (strings.HasPrefix(r.Host, "127.0.0.1") || strings.HasPrefix(r.Host, "localhost") || strings.HasPrefix(r.Host, "[::1]")) {
			scheme = "http"
		}
		return fmt.Sprintf("%s://%s", scheme, strings.TrimSpace(r.Host))
	}
	if h != nil && h.repo != nil {
		for _, key := range []string{"panel_domain", "ip"} {
			if cfg, err := h.repo.GetConfigByName(key); err == nil && cfg != nil && strings.TrimSpace(cfg.Value) != "" {
				v := strings.TrimRight(strings.TrimSpace(cfg.Value), "/")
				if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
					return v
				}
				return "https://" + v
			}
		}
	}
	return "http://127.0.0.1:17365"
}

func (h *Handler) buildSignedAgentUpgradeURLs(r *http.Request, nodeID int64, version string) (downloadURL, checksumURL string) {
	baseURL := strings.TrimRight(h.resolvePanelBaseURLForAgent(r), "/")
	exp := time.Now().Add(agentDownloadTokenTTL).Unix()
	sig := h.signAgentPackageDownload(nodeID, version, exp)
	escapedVer := url.QueryEscape(version)
	common := fmt.Sprintf("version=%s&arch={ARCH}&nodeId=%d&exp=%d&sig=%s", escapedVer, nodeID, exp, sig)
	downloadURL = fmt.Sprintf("%s/flow/agent-package?%s&kind=binary", baseURL, common)
	checksumURL = fmt.Sprintf("%s/flow/agent-package?%s&kind=sha256", baseURL, common)
	return downloadURL, checksumURL
}

func (h *Handler) agentPackageDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	version := strings.TrimSpace(q.Get("version"))
	arch := strings.ToLower(strings.TrimSpace(q.Get("arch")))
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	nodeID, _ := strconv.ParseInt(strings.TrimSpace(q.Get("nodeId")), 10, 64)
	exp, _ := strconv.ParseInt(strings.TrimSpace(q.Get("exp")), 10, 64)
	sig := strings.TrimSpace(q.Get("sig"))

	if !h.verifyAgentPackageSignature(nodeID, version, exp, sig) {
		http.Error(w, "unauthorized or expired download token", http.StatusUnauthorized)
		return
	}
	if !isValidAgentPackageArch(arch) {
		http.Error(w, "unsupported arch", http.StatusBadRequest)
		return
	}
	if h.repo != nil {
		if _, err := h.repo.GetNodeSecret(nodeID); err != nil {
			http.Error(w, "unknown node", http.StatusUnauthorized)
			return
		}
	}

	meta, binPath, err := h.readVerifiedCachedPackage(version, arch)
	if err != nil {
		http.Error(w, fmt.Sprintf("cached package unavailable for %s/%s: %v", version, arch, err), http.StatusNotFound)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	switch kind {
	case "sha256":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = fmt.Fprintf(w, "%s  %s\n", meta.SHA256, agentBinaryFilename)
	case "binary":
		// Extend the server's absolute WriteTimeout so WAN nodes on slow links can finish downloading.
		rc := http.NewResponseController(w)
		_ = rc.SetWriteDeadline(time.Now().Add(agentDownloadTokenTTL))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", agentBinaryFilename))
		w.Header().Set("Vary", "Accept-Encoding")
		if strings.Contains(strings.ToLower(r.Header.Get("Accept-Encoding")), "gzip") {
			f, openErr := os.Open(binPath)
			if openErr != nil {
				http.Error(w, fmt.Sprintf("open cached package failed: %v", openErr), http.StatusInternalServerError)
				return
			}
			defer f.Close()
			w.Header().Set("Content-Encoding", "gzip")
			gz, gzErr := gzip.NewWriterLevel(w, gzip.BestSpeed)
			if gzErr != nil {
				http.Error(w, fmt.Sprintf("init gzip stream failed: %v", gzErr), http.StatusInternalServerError)
				return
			}
			buf := make([]byte, 64*1024)
			for {
				n, rErr := f.Read(buf)
				if n > 0 {
					_ = rc.SetWriteDeadline(time.Now().Add(2 * time.Minute))
					if _, wErr := gz.Write(buf[:n]); wErr != nil {
						_ = gz.Close()
						return
					}
				}
				if rErr == io.EOF {
					break
				}
				if rErr != nil {
					_ = gz.Close()
					return
				}
			}
			_ = gz.Close()
			return
		}
		http.ServeFile(w, r, binPath)
	default:
		http.Error(w, "invalid kind", http.StatusBadRequest)
	}
}

func (h *Handler) nodeVersionStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var latestFormal string
	checkStatus := "ok"
	checkError := ""
	releases, err := h.fetchAgentGitHubReleases(50)
	if err != nil {
		checkStatus = "error"
		checkError = err.Error()
	} else {
		formal := filterGitHubReleasesForChannel(releases, releaseChannelStable)
		if len(formal) > 0 {
			latestFormal = strings.TrimSpace(formal[0].TagName)
		} else {
			checkStatus = "error"
			checkError = "未获取到任何正式发布版本"
		}
	}

	response.WriteJSON(w, response.OK(map[string]interface{}{
		"latestFormalVersion": latestFormal,
		"checkStatus":         checkStatus,
		"checkError":          checkError,
		"cachedPackages":      h.listCachedAgentPackages(),
	}))
}
