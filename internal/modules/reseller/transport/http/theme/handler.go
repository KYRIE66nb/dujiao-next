// Package themehttp 提供代理工作台「页面风格」的 HTTP 接口。
package themehttp

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/dujiao-next/internal/i18n"
	"github.com/dujiao-next/internal/modules/reseller/application/sitetheme"
	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"
	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

// 草稿 JSON 的请求体上限，略大于样式与各区块上限之和（含 JSON 转义开销）。
const maxDraftBodyBytes = 1 << 20

// ThemeService 是接口层依赖的页面风格用例。
type ThemeService interface {
	Get(userID uint) (*sitetheme.Snapshot, error)
	SaveDraft(userID uint, revision string, theme resellerdomain.SiteTheme) (*sitetheme.Snapshot, error)
	ImportPackage(userID uint, revision string, data []byte) (*sitetheme.Snapshot, error)
	ExportPackage(userID uint) ([]byte, error)
	Publish(ctx context.Context, userID uint, revision string) (*sitetheme.Snapshot, error)
	Rollback(ctx context.Context, userID uint, revision string) (*sitetheme.Snapshot, error)
}

// revisionInput 是编辑页看到的版本，见 sitetheme.Snapshot.Revision。
type revisionInput struct {
	Revision string `json:"revision"`
}

// Handler 处理当前登录代理对自己店铺风格的读写。
type Handler struct {
	themes ThemeService
}

// NewHandler 创建页面风格处理器。
func NewHandler(themes ThemeService) *Handler {
	if themes == nil {
		panic("reseller theme handler: service is nil")
	}
	return &Handler{themes: themes}
}

// RegisterRoutes 注册页面风格路由。调用方必须传入已挂载登录鉴权的 RouterGroup。
func RegisterRoutes(console gin.IRoutes, handler *Handler) {
	if console == nil || handler == nil {
		panic("reseller theme routes: required dependency is nil")
	}
	console.GET("/theme", handler.Get)
	console.PUT("/theme/draft", handler.SaveDraft)
	console.GET("/theme/package", handler.ExportPackage)
	console.POST("/theme/package", handler.ImportPackage)
	console.POST("/theme/publish", handler.Publish)
	console.POST("/theme/rollback", handler.Rollback)
}

// Get 返回草稿、线上版本与发布状态。
func (h *Handler) Get(c *gin.Context) {
	h.respond(c, "error.user_fetch_failed", h.themes.Get)
}

// SaveDraft 保存草稿。
func (h *Handler) SaveDraft(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxDraftBodyBytes)
	var input struct {
		revisionInput
		resellerdomain.SiteTheme
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	h.respond(c, "error.save_failed", func(userID uint) (*sitetheme.Snapshot, error) {
		return h.themes.SaveDraft(userID, input.Revision, input.SiteTheme)
	})
}

// ImportPackage 上传风格包并写入草稿。
func (h *Handler) ImportPackage(c *gin.Context) {
	// 多留 1MB 给 multipart 自身的开销
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, sitetheme.MaxPackageSize+1<<20)
	file, err := c.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			respondThemeError(c, &sitetheme.ValidationError{
				Key: "error.reseller_theme_package_too_large", Args: []interface{}{sitetheme.MaxPackageSize >> 20},
			}, "")
			return
		}
		ginutil.RespondError(c, response.CodeBadRequest, "error.file_missing", nil)
		return
	}
	source, err := file.Open()
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.upload_failed", err)
		return
	}
	defer source.Close()
	data, err := io.ReadAll(source)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.upload_failed", err)
		return
	}
	h.respond(c, "error.upload_failed", func(userID uint) (*sitetheme.Snapshot, error) {
		return h.themes.ImportPackage(userID, c.PostForm("revision"), data)
	})
}

// ExportPackage 下载当前草稿的风格包。
func (h *Handler) ExportPackage(c *gin.Context) {
	userID, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	data, err := h.themes.ExportPackage(userID)
	if err != nil {
		respondThemeError(c, err, "error.user_fetch_failed")
		return
	}
	c.Header("Content-Disposition", `attachment; filename="theme.zip"`)
	c.Data(http.StatusOK, "application/zip", data)
}

// Publish 发布草稿。
func (h *Handler) Publish(c *gin.Context) {
	h.respondLive(c, h.themes.Publish)
}

// Rollback 回退到上一版。
func (h *Handler) Rollback(c *gin.Context) {
	h.respondLive(c, h.themes.Rollback)
}

func (h *Handler) respondLive(c *gin.Context, action func(ctx context.Context, userID uint, revision string) (*sitetheme.Snapshot, error)) {
	var input revisionInput
	if err := c.ShouldBindJSON(&input); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	h.respond(c, "error.save_failed", func(userID uint) (*sitetheme.Snapshot, error) {
		return action(c.Request.Context(), userID, input.Revision)
	})
}

func (h *Handler) respond(c *gin.Context, fallbackKey string, action func(userID uint) (*sitetheme.Snapshot, error)) {
	userID, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	snapshot, err := action(userID)
	if err != nil {
		respondThemeError(c, err, fallbackKey)
		return
	}
	response.Success(c, snapshot)
}

func respondThemeError(c *gin.Context, err error, fallbackKey string) {
	var validation *sitetheme.ValidationError
	switch {
	case errors.As(err, &validation):
		message := i18n.T(i18n.ResolveLocale(c), validation.Key)
		if len(validation.Args) > 0 {
			message = i18n.Sprintf(i18n.ResolveLocale(c), validation.Key, validation.Args...)
		}
		ginutil.RespondErrorWithMsg(c, response.CodeBadRequest, message, nil)
	case errors.Is(err, sitetheme.ErrRevisionConflict):
		ginutil.RespondError(c, response.CodeConflict, "error.reseller_theme_conflict", nil)
	case errors.Is(err, sitetheme.ErrNothingToRollback):
		ginutil.RespondError(c, response.CodeBadRequest, "error.reseller_theme_nothing_to_rollback", nil)
	case errors.Is(err, resellercontract.ErrNotOpened):
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
	case errors.Is(err, resellercontract.ErrProfileInactive):
		ginutil.RespondError(c, response.CodeForbidden, "error.forbidden", nil)
	default:
		ginutil.RespondError(c, response.CodeInternal, fallbackKey, err)
	}
}
