package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"go-backend/internal/http/response"
)

func (h *Handler) nodeAgentPackageUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	// Extend read/write deadlines so WAN admin uploads of ~40 MiB tarballs do not hit ReadTimeout (30s).
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(10 * time.Minute))
	_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Minute))

	// Hard cap request body to prevent memory exhaustion on upload.
	r.Body = http.MaxBytesReader(w, r.Body, maxAgentTarballBytes+(2<<20))
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		response.WriteJSON(w, response.ErrDefault(fmt.Sprintf("解析上传文件失败（大小限制 %d MiB）: %v", maxAgentTarballBytes>>20, err)))
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		response.WriteJSON(w, response.ErrDefault("请上传官方升级包 (.tar.gz)"))
		return
	}
	defer file.Close()

	filename := strings.TrimSpace(header.Filename)
	if !strings.HasSuffix(strings.ToLower(filename), ".tar.gz") {
		response.WriteJSON(w, response.ErrDefault("仅允许上传 DX-3FV 官方 .tar.gz 升级包"))
		return
	}

	expectedTarSum := strings.TrimSpace(r.FormValue("sha256"))
	if expectedTarSum != "" {
		parsed, sumErr := parseSHA256Text([]byte(expectedTarSum))
		if sumErr != nil {
			response.WriteJSON(w, response.ErrDefault("提供的 SHA256 校验值格式无效"))
			return
		}
		expectedTarSum = parsed
	}

	tarBytes, err := io.ReadAll(io.LimitReader(file, maxAgentTarballBytes+1))
	if err != nil {
		response.WriteJSON(w, response.ErrDefault(fmt.Sprintf("读取上传文件失败: %v", err)))
		return
	}
	if len(tarBytes) == 0 {
		response.WriteJSON(w, response.ErrDefault("上传文件为空"))
		return
	}
	if int64(len(tarBytes)) > maxAgentTarballBytes {
		response.WriteJSON(w, response.ErrDefault(fmt.Sprintf("上传文件超过大小限制 (%d MiB)", maxAgentTarballBytes>>20)))
		return
	}

	if expectedTarSum != "" {
		actualSum := sha256.Sum256(tarBytes)
		actualHex := hex.EncodeToString(actualSum[:])
		if !strings.EqualFold(expectedTarSum, actualHex) {
			response.WriteJSON(w, response.ErrDefault(fmt.Sprintf("上传包 SHA256 不匹配: 期望 %s, 实际 %s", expectedTarSum, actualHex)))
			return
		}
	}

	h.agentCacheMu.Lock()
	meta, err := h.verifyAndCacheAgentTarball(tarBytes, "", agentPackageSourceUpload)
	h.agentCacheMu.Unlock()
	if err != nil {
		response.WriteJSON(w, response.ErrDefault(fmt.Sprintf("升级包校验失败: %v", err)))
		return
	}

	response.WriteJSON(w, response.OK(meta))
}

func (h *Handler) nodeAgentPackageList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	response.WriteJSON(w, response.OK(h.listCachedAgentPackages()))
}

func (h *Handler) nodeAgentPackageDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	var req struct {
		Version string `json:"version"`
		Arch    string `json:"arch"`
	}
	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}
	dir, err := h.agentPackageDir(req.Version, req.Arch)
	if err != nil {
		response.WriteJSON(w, response.ErrDefault(err.Error()))
		return
	}
	h.agentCacheMu.Lock()
	rmErr := os.RemoveAll(dir)
	h.agentCacheMu.Unlock()
	if rmErr != nil {
		response.WriteJSON(w, response.Err(-2, fmt.Sprintf("删除缓存包失败: %v", rmErr)))
		return
	}
	response.WriteJSON(w, response.OKEmpty())
}
