package themehttp

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dujiao-next/internal/modules/reseller/application/sitetheme"
	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"
	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"
	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

type themeStub struct {
	err      error
	draft    resellerdomain.SiteTheme
	imported []byte
	userID   uint
}

func (s *themeStub) result(userID uint) (*sitetheme.Snapshot, error) {
	s.userID = userID
	if s.err != nil {
		return nil, s.err
	}
	return &sitetheme.Snapshot{CanEdit: true, Draft: s.draft}, nil
}
func (s *themeStub) Get(userID uint) (*sitetheme.Snapshot, error) { return s.result(userID) }
func (s *themeStub) SaveDraft(userID uint, theme resellerdomain.SiteTheme) (*sitetheme.Snapshot, error) {
	s.draft = theme
	return s.result(userID)
}
func (s *themeStub) ImportPackage(userID uint, data []byte) (*sitetheme.Snapshot, error) {
	s.imported = data
	return s.result(userID)
}
func (s *themeStub) ExportPackage(uint) ([]byte, error) { return []byte("PK"), s.err }
func (s *themeStub) Publish(_ context.Context, userID uint) (*sitetheme.Snapshot, error) {
	return s.result(userID)
}
func (s *themeStub) Rollback(_ context.Context, userID uint) (*sitetheme.Snapshot, error) {
	return s.result(userID)
}

func serve(stub *themeStub, request *http.Request) (*httptest.ResponseRecorder, response.Response) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) { c.Set("user_id", uint(42)) })
	RegisterRoutes(engine, NewHandler(stub))
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	var body response.Response
	_ = json.Unmarshal(recorder.Body.Bytes(), &body)
	return recorder, body
}

func TestSaveDraftUsesCurrentUser(t *testing.T) {
	stub := &themeStub{}
	_, body := serve(stub, httptest.NewRequest(http.MethodPut, "/theme/draft", strings.NewReader(`{"base":"market","blocks":{"home_top":"<p>x</p>"}}`)))
	if body.StatusCode != response.CodeOK || stub.userID != 42 || stub.draft.Base != "market" || stub.draft.Blocks.HomeTop != "<p>x</p>" {
		t.Fatalf("unexpected result: body=%+v stub=%+v", body, stub)
	}
}

func TestThemeErrorsAreLocalized(t *testing.T) {
	stub := &themeStub{err: &sitetheme.ValidationError{Key: "error.reseller_theme_css_invalid", Args: []interface{}{3, "@import"}}}
	request := httptest.NewRequest(http.MethodPut, "/theme/draft", strings.NewReader(`{}`))
	request.Header.Set("X-Lang", "en-US")
	if _, body := serve(stub, request); body.StatusCode != response.CodeBadRequest || body.Msg != "Unsupported CSS on line 3: @import" {
		t.Fatalf("unexpected message: %+v", body)
	}
	if _, body := serve(&themeStub{err: sitetheme.ErrNothingToRollback}, httptest.NewRequest(http.MethodPost, "/theme/rollback", nil)); body.Msg != "还没有可以回退的上一版" {
		t.Fatalf("unexpected message: %+v", body)
	}
	if _, body := serve(&themeStub{err: resellercontract.ErrProfileInactive}, httptest.NewRequest(http.MethodPost, "/theme/publish", nil)); body.StatusCode != response.CodeForbidden {
		t.Fatalf("inactive reseller should be forbidden: %+v", body)
	}
}

func uploadRequest(t *testing.T, content []byte) *http.Request {
	t.Helper()
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	part, err := writer.CreateFormFile("file", "theme.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	_ = writer.Close()
	request := httptest.NewRequest(http.MethodPost, "/theme/package", &buffer)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}

func TestImportPackageReadsUploadedFile(t *testing.T) {
	stub := &themeStub{}
	if _, body := serve(stub, uploadRequest(t, []byte("zip"))); body.StatusCode != response.CodeOK || string(stub.imported) != "zip" {
		t.Fatalf("unexpected import: %+v %q", body, stub.imported)
	}
	stub = &themeStub{}
	if _, body := serve(stub, uploadRequest(t, make([]byte, sitetheme.MaxPackageSize+2<<20))); body.StatusCode != response.CodeBadRequest || stub.imported != nil || !strings.Contains(body.Msg, "10 MB") {
		t.Fatalf("oversized package must be rejected before parsing: %+v", body)
	}
	if _, body := serve(stub, httptest.NewRequest(http.MethodPost, "/theme/package", nil)); body.StatusCode != response.CodeBadRequest {
		t.Fatalf("missing file should be rejected: %+v", body)
	}
}

func TestExportPackageDownloadsZip(t *testing.T) {
	recorder, _ := serve(&themeStub{}, httptest.NewRequest(http.MethodGet, "/theme/package", nil))
	if recorder.Header().Get("Content-Type") != "application/zip" || recorder.Body.String() != "PK" {
		t.Fatalf("unexpected download: %v %q", recorder.Header(), recorder.Body.String())
	}
}
