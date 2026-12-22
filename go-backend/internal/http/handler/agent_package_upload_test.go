package handler

import (
	"bytes"
	"debug/elf"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func buildMultipartUploadReq(t *testing.T, filename string, payload []byte, expectedSHA string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := part.Write(payload); err != nil {
		t.Fatalf("Write file: %v", err)
	}
	if expectedSHA != "" {
		_ = mw.WriteField("sha256", expectedSHA)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("mw.Close: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/node/agent-package/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func TestNodeAgentPackageUploadValidateListAndDelete(t *testing.T) {
	h := &Handler{agentCacheDir: t.TempDir()}
	elfBin := buildMinimalELF64(elf.EM_X86_64)
	tarBytes, tarSum := buildTestReleaseTarball(t, "dev-20261219-abc1234", elfBin, false, false)

	// 1. Reject non-.tar.gz file
	rrBadExt := httptest.NewRecorder()
	h.nodeAgentPackageUpload(rrBadExt, buildMultipartUploadReq(t, "evil.sh", []byte("echo hi"), ""))
	if !strings.Contains(rrBadExt.Body.String(), ".tar.gz") {
		t.Fatalf("expected extension rejection, got %s", rrBadExt.Body.String())
	}

	// 2. Reject mismatched optional SHA256
	rrBadSum := httptest.NewRecorder()
	h.nodeAgentPackageUpload(rrBadSum, buildMultipartUploadReq(t, "dx-3fv-dev-20261219-abc1234.tar.gz", tarBytes, strings.Repeat("a", 64)))
	if !strings.Contains(rrBadSum.Body.String(), "SHA256") {
		t.Fatalf("expected sha256 mismatch rejection, got %s", rrBadSum.Body.String())
	}

	// 3. Reject path traversal tarball
	travTar, _ := buildTestReleaseTarball(t, "dev-20261219-bad", elfBin, false, true)
	rrTrav := httptest.NewRecorder()
	h.nodeAgentPackageUpload(rrTrav, buildMultipartUploadReq(t, "dx-3fv-dev-20261219-bad.tar.gz", travTar, ""))
	if !strings.Contains(rrTrav.Body.String(), "路径遍历") {
		t.Fatalf("expected path traversal rejection, got %s", rrTrav.Body.String())
	}

	// 4. Valid official tarball uploads cleanly into cache
	rrOK := httptest.NewRecorder()
	h.nodeAgentPackageUpload(rrOK, buildMultipartUploadReq(t, "dx-3fv-dev-20261219-abc1234.tar.gz", tarBytes, tarSum))
	var okResp struct {
		Code int                    `json:"code"`
		Data cachedAgentPackageMeta `json:"data"`
	}
	if err := json.Unmarshal(rrOK.Body.Bytes(), &okResp); err != nil || okResp.Code != 0 {
		t.Fatalf("valid upload failed: %s", rrOK.Body.String())
	}
	if okResp.Data.Version != "dev-20261219-abc1234" || okResp.Data.Arch != "amd64" || okResp.Data.Source != agentPackageSourceUpload || !okResp.Data.IntegrityOK {
		t.Fatalf("unexpected upload meta: %+v", okResp.Data)
	}

	// 5. List returns uploaded cached package
	rrList := httptest.NewRecorder()
	h.nodeAgentPackageList(rrList, httptest.NewRequest(http.MethodPost, "/api/v1/node/agent-package/list", nil))
	if !strings.Contains(rrList.Body.String(), "dev-20261219-abc1234") {
		t.Fatalf("expected uploaded package in list, got %s", rrList.Body.String())
	}

	// 6. Delete removes cached package cleanly
	rrDel := httptest.NewRecorder()
	h.nodeAgentPackageDelete(rrDel, httptest.NewRequest(http.MethodPost, "/api/v1/node/agent-package/delete", strings.NewReader(`{"version":"dev-20261219-abc1234","arch":"amd64"}`)))
	if !strings.Contains(rrDel.Body.String(), `"code":0`) {
		t.Fatalf("delete failed: %s", rrDel.Body.String())
	}
	if len(h.listCachedAgentPackages()) != 0 {
		t.Fatalf("expected empty cache after delete")
	}
}
