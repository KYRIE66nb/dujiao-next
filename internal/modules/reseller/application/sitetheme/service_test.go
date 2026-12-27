package sitetheme

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"
	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"
	uploadcontract "github.com/dujiao-next/internal/modules/upload/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

type memoryRepo struct {
	status string
	theme  jsonmap.JSON
	saves  int
}

func (r *memoryRepo) GetProfileByUserID(uint) (*resellerdomain.Profile, error) {
	if r.status == "" {
		return nil, nil
	}
	return &resellerdomain.Profile{ID: 7, Status: r.status}, nil
}

func (r *memoryRepo) GetSiteConfigByResellerID(uint) (*resellerdomain.SiteConfig, error) {
	if r.theme == nil {
		return nil, nil
	}
	return &resellerdomain.SiteConfig{ResellerID: 7, ThemeJSON: r.theme}, nil
}

func (r *memoryRepo) SaveSiteTheme(_ uint, theme jsonmap.JSON) error {
	r.theme = theme
	r.saves++
	return nil
}

type memoryImages struct{ saved []string }

func (m *memoryImages) SaveContent(filename string, content []byte, scene string) (*uploadcontract.Result, error) {
	if string(content) == "bad" {
		return nil, &uploadcontract.ValidationError{Message: "文件类型不被允许"}
	}
	m.saved = append(m.saved, filename)
	return &uploadcontract.Result{URL: fmt.Sprintf("/uploads/%s/%d.png", scene, len(m.saved))}, nil
}

func newTestService(status string) (*Service, *memoryRepo, *memoryImages) {
	repo, images := &memoryRepo{status: status}, &memoryImages{}
	return NewService(repo, images), repo, images
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, content := range files {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func validationKey(err error) string {
	var validation *ValidationError
	if errors.As(err, &validation) {
		return validation.Key
	}
	return ""
}

func TestThemeRequiresActiveReseller(t *testing.T) {
	service, _, _ := newTestService("")
	if _, err := service.Get(1); !errors.Is(err, resellercontract.ErrNotOpened) {
		t.Fatalf("expected not opened, got %v", err)
	}
	service, repo, _ := newTestService(resellerdomain.ProfileStatusDisabled)
	if snapshot, err := service.Get(1); err != nil || snapshot.CanEdit {
		t.Fatalf("disabled reseller may read but not edit: %+v %v", snapshot, err)
	}
	for name, action := range map[string]func() error{
		"draft":    func() error { _, err := service.SaveDraft(1, resellerdomain.SiteTheme{}); return err },
		"import":   func() error { _, err := service.ImportPackage(1, nil); return err },
		"publish":  func() error { _, err := service.Publish(context.Background(), 1); return err },
		"rollback": func() error { _, err := service.Rollback(context.Background(), 1); return err },
	} {
		if err := action(); !errors.Is(err, resellercontract.ErrProfileInactive) {
			t.Errorf("%s: expected inactive error, got %v", name, err)
		}
	}
	if repo.saves != 0 {
		t.Fatalf("inactive reseller must not write, got %d saves", repo.saves)
	}
}

func TestThemeDraftPublishAndRollback(t *testing.T) {
	ctx := context.Background()
	service, repo, _ := newTestService(resellerdomain.ProfileStatusActive)
	publicConfig := func() map[string]interface{} {
		out := map[string]interface{}{"storefront_template": "vault", "default_theme": "light"}
		if err := ApplyToPublicConfig(out, repo.theme); err != nil {
			t.Fatal(err)
		}
		return out
	}

	snapshot, err := service.SaveDraft(1, resellerdomain.SiteTheme{Base: "market", CSS: ".a{color:red}"})
	if err != nil || !snapshot.HasUnpublished {
		t.Fatalf("draft should be pending: %+v %v", snapshot, err)
	}
	if got := publicConfig(); got["storefront_template"] != "vault" || got["storefront_theme"] != nil {
		t.Fatalf("draft must not leak to the storefront: %+v", got)
	}

	if _, err := service.Publish(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if got := publicConfig(); got["storefront_template"] != "market" || got["storefront_theme"] == nil || got["site_storefront_template"] != "vault" {
		t.Fatalf("published theme should be live: %+v", got)
	}

	if _, err := service.SaveDraft(1, resellerdomain.SiteTheme{Base: "arcade", ColorMode: "dark"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Publish(ctx, 1); err != nil {
		t.Fatal(err)
	}
	// 重复点击发布不能把上一版冲掉
	if _, err := service.Publish(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if got := publicConfig(); got["storefront_template"] != "arcade" || got["default_theme"] != "dark" {
		t.Fatalf("second theme should be live: %+v", got)
	}

	snapshot, err = service.Rollback(ctx, 1)
	if err != nil || snapshot.Published.Base != "market" || snapshot.Draft.Base != "market" || snapshot.HasUnpublished {
		t.Fatalf("rollback should restore the first theme: %+v %v", snapshot, err)
	}

	if _, err := service.SaveDraft(1, resellerdomain.SiteTheme{Base: "classic"}); err != nil {
		t.Fatal(err)
	}
	snapshot, err = service.Rollback(ctx, 1)
	if err != nil || snapshot.Published.Base != "arcade" || snapshot.Draft.Base != "classic" {
		t.Fatalf("rollback must keep unpublished edits: %+v %v", snapshot, err)
	}
}

func TestThemeRollbackNeedsPreviousVersion(t *testing.T) {
	service, _, _ := newTestService(resellerdomain.ProfileStatusActive)
	if _, err := service.Rollback(context.Background(), 1); !errors.Is(err, ErrNothingToRollback) {
		t.Fatalf("expected nothing to rollback, got %v", err)
	}
}

func TestSaveDraftValidatesFields(t *testing.T) {
	service, repo, _ := newTestService(resellerdomain.ProfileStatusActive)
	for name, item := range map[string]struct {
		theme resellerdomain.SiteTheme
		key   string
	}{
		"base":        {resellerdomain.SiteTheme{Base: "../evil"}, "error.reseller_theme_option_invalid"},
		"radius":      {resellerdomain.SiteTheme{Radius: "9px;}"}, "error.reseller_theme_option_invalid"},
		"color":       {resellerdomain.SiteTheme{Light: resellerdomain.ThemePalette{Accent: "red;}body{x:y"}}, "error.reseller_theme_color_invalid"},
		"css size":    {resellerdomain.SiteTheme{CSS: strings.Repeat("a", maxCSSSize+1)}, "error.reseller_theme_css_too_large"},
		"block size":  {resellerdomain.SiteTheme{Blocks: resellerdomain.ThemeBlocks{Footer: strings.Repeat("a", maxBlockSize+1)}}, "error.reseller_theme_block_too_large"},
		"local image": {resellerdomain.SiteTheme{CSS: "a{background:url(images/a.png)}"}, "error.reseller_theme_image_missing"},
	} {
		if _, err := service.SaveDraft(1, item.theme); validationKey(err) != item.key {
			t.Errorf("%s: expected %s, got %v", name, item.key, err)
		}
	}
	if repo.saves != 0 {
		t.Fatalf("rejected drafts must not be saved")
	}
}

func TestImportPackageRewritesImagesAndReportsRemovals(t *testing.T) {
	service, _, images := newTestService(resellerdomain.ProfileStatusActive)
	if _, err := service.SaveDraft(1, resellerdomain.SiteTheme{Base: "vault", Blocks: resellerdomain.ThemeBlocks{Footer: "<p>保留</p>"}}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := service.ImportPackage(1, zipOf(t, map[string]string{
		"我的风格/theme.json":           `{"base":"arcade","color_mode":"dark","dark":{"accent":"#FFD23F"}}`,
		"我的风格/style.css":            `.hero { background: url("./images/BG.png") }`,
		"我的风格/blocks/home-top.html": `<img src="../images/bg.png"><script>alert(1)</script>`,
		"我的风格/images/bg.png":        "png",
		"我的风格/images/unused.png":    "png",
		"我的风格/app.js":               "alert(1)",
		"__MACOSX/我的风格/._style.css": "junk",
		"我的风格/.DS_Store":            "junk",
	}))
	if err != nil {
		t.Fatalf("import failed: %v", err)
	}
	draft := snapshot.Draft
	if draft.Base != "arcade" || draft.Dark.Accent != "#ffd23f" {
		t.Errorf("manifest not applied: %+v", draft)
	}
	if draft.CSS != `.hero { background: url("/uploads/reseller/1.png") }` || draft.Blocks.HomeTop != `<img src="/uploads/reseller/1.png"/>` {
		t.Errorf("images not rewritten: %q %q", draft.CSS, draft.Blocks.HomeTop)
	}
	if draft.Blocks.Footer != "<p>保留</p>" {
		t.Errorf("parts missing from the package must stay: %q", draft.Blocks.Footer)
	}
	if !slices.Equal(images.saved, []string{"bg.png"}) {
		t.Errorf("only referenced images should be stored: %v", images.saved)
	}
	if !slices.Equal(snapshot.Removed, []string{"<script>"}) || !slices.Equal(snapshot.Ignored, []string{"app.js", "images/unused.png"}) {
		t.Errorf("unexpected report removed=%v ignored=%v", snapshot.Removed, snapshot.Ignored)
	}
}

func TestImportPackageRejectsBadArchives(t *testing.T) {
	service, repo, images := newTestService(resellerdomain.ProfileStatusActive)
	for name, item := range map[string]struct {
		data []byte
		key  string
	}{
		"not zip":       {[]byte("hello"), "error.reseller_theme_package_invalid"},
		"empty":         {zipOf(t, map[string]string{"readme.txt": "x"}), "error.reseller_theme_package_empty"},
		"bad manifest":  {zipOf(t, map[string]string{"theme.json": "{"}), "error.reseller_theme_manifest_invalid"},
		"gbk":           {zipOf(t, map[string]string{"style.css": "/* \xc4\xe3 */"}), "error.reseller_theme_file_encoding"},
		"missing image": {zipOf(t, map[string]string{"style.css": "a{background:url(images/a.png)}", "images/b.png": "png"}), "error.reseller_theme_image_missing"},
		"bad image":     {zipOf(t, map[string]string{"style.css": "a{background:url(images/a.png)}", "images/a.png": "bad"}), "error.reseller_theme_image_invalid"},
		"bomb":          {zipOf(t, map[string]string{"style.css": strings.Repeat("a", maxUnpackedSize+1)}), "error.reseller_theme_package_too_large"},
	} {
		if _, err := service.ImportPackage(1, item.data); validationKey(err) != item.key {
			t.Errorf("%s: expected %s, got %v", name, item.key, err)
		}
	}
	if repo.saves != 0 || len(images.saved) != 0 {
		t.Fatalf("rejected packages must leave nothing behind: saves=%d images=%v", repo.saves, images.saved)
	}
}

func TestExportedPackageCanBeImportedAgain(t *testing.T) {
	service, _, _ := newTestService(resellerdomain.ProfileStatusActive)
	want, err := service.SaveDraft(1, resellerdomain.SiteTheme{
		Base: "market", Radius: "round", Font: "serif", Light: resellerdomain.ThemePalette{Accent: "#112233"},
		CSS: `.a { background: url("/uploads/reseller/x.png") }`, Blocks: resellerdomain.ThemeBlocks{HomeTop: "<h2>欢迎</h2>"},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := service.ExportPackage(1)
	if err != nil {
		t.Fatal(err)
	}
	other, _, _ := newTestService(resellerdomain.ProfileStatusActive)
	got, err := other.ImportPackage(1, data)
	if err != nil || got.Draft != want.Draft {
		t.Fatalf("round trip mismatch: %v\nwant %+v\ngot  %+v", err, want.Draft, got)
	}
}
