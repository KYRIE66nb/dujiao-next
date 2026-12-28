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

func (r *memoryRepo) UpdateSiteTheme(_ uint, change func(jsonmap.JSON) (jsonmap.JSON, error)) error {
	theme, err := change(r.theme)
	if err != nil {
		return err
	}
	r.theme = theme
	r.saves++
	return nil
}

type memoryImages struct {
	saved     []string
	discarded []string
	// onSave 模拟上传还在处理图片时，别的窗口做了其他操作
	onSave func()
}

func (m *memoryImages) SaveContent(filename string, content []byte, scene string) (*uploadcontract.Result, error) {
	if string(content) == "bad" {
		return nil, &uploadcontract.ValidationError{Message: "文件类型不被允许"}
	}
	m.saved = append(m.saved, filename)
	if m.onSave != nil {
		m.onSave()
	}
	return &uploadcontract.Result{Discard: func() error { m.discarded = append(m.discarded, filename); return nil }, URL: fmt.Sprintf("/uploads/%s/%d.png", scene, len(m.saved))}, nil
}

func newTestService(status string) (*Service, *memoryRepo, *memoryImages) {
	repo, images := &memoryRepo{status: status}, &memoryImages{}
	return NewService(repo, images), repo, images
}

// latest 返回当前版本，相当于刚打开编辑页。
func latest(service *Service) string {
	snapshot, err := service.Get(1)
	if err != nil {
		return ""
	}
	return snapshot.Revision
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
	for name, action := range map[string]func() error{
		"get":      func() error { _, err := service.Get(1); return err },
		"export":   func() error { _, err := service.ExportPackage(1); return err },
		"draft":    func() error { _, err := service.SaveDraft(1, latest(service), resellerdomain.SiteTheme{}); return err },
		"import":   func() error { _, err := service.ImportPackage(1, latest(service), nil); return err },
		"publish":  func() error { _, err := service.Publish(context.Background(), 1, latest(service)); return err },
		"rollback": func() error { _, err := service.Rollback(context.Background(), 1, latest(service)); return err },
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

	snapshot, err := service.SaveDraft(1, latest(service), resellerdomain.SiteTheme{Base: "market", CSS: ".a{color:red}"})
	if err != nil || !snapshot.HasUnpublished {
		t.Fatalf("draft should be pending: %+v %v", snapshot, err)
	}
	if got := publicConfig(); got["storefront_template"] != "vault" || got["storefront_theme"] != nil {
		t.Fatalf("draft must not leak to the storefront: %+v", got)
	}

	if _, err := service.Publish(ctx, 1, latest(service)); err != nil {
		t.Fatal(err)
	}
	if got := publicConfig(); got["storefront_template"] != "market" || got["storefront_theme"] == nil || got["site_storefront_template"] != "vault" {
		t.Fatalf("published theme should be live: %+v", got)
	}

	if _, err := service.SaveDraft(1, latest(service), resellerdomain.SiteTheme{Base: "arcade", ColorMode: "dark"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Publish(ctx, 1, latest(service)); err != nil {
		t.Fatal(err)
	}
	// 重复点击发布不能把上一版冲掉
	if _, err := service.Publish(ctx, 1, latest(service)); err != nil {
		t.Fatal(err)
	}
	if got := publicConfig(); got["storefront_template"] != "arcade" || got["default_theme"] != "dark" {
		t.Fatalf("second theme should be live: %+v", got)
	}

	snapshot, err = service.Rollback(ctx, 1, latest(service))
	if err != nil || snapshot.Published.Base != "market" || snapshot.Draft.Base != "market" || snapshot.HasUnpublished {
		t.Fatalf("rollback should restore the first theme: %+v %v", snapshot, err)
	}

	if _, err := service.SaveDraft(1, latest(service), resellerdomain.SiteTheme{Base: "classic"}); err != nil {
		t.Fatal(err)
	}
	snapshot, err = service.Rollback(ctx, 1, latest(service))
	if err != nil || snapshot.Published.Base != "arcade" || snapshot.Draft.Base != "classic" {
		t.Fatalf("rollback must keep unpublished edits: %+v %v", snapshot, err)
	}
}

func TestStaleEditorCannotOverwriteOrPublish(t *testing.T) {
	ctx := context.Background()
	service, repo, _ := newTestService(resellerdomain.ProfileStatusActive)
	opened, err := service.SaveDraft(1, latest(service), resellerdomain.SiteTheme{Base: "market"})
	if err != nil {
		t.Fatal(err)
	}
	// 另一个窗口存了新草稿，当前窗口预览的还是 market
	if _, err := service.SaveDraft(1, opened.Revision, resellerdomain.SiteTheme{Base: "arcade"}); err != nil {
		t.Fatal(err)
	}
	saves := repo.saves
	for name, action := range map[string]func(revision string) error{
		"draft": func(revision string) error {
			_, err := service.SaveDraft(1, revision, resellerdomain.SiteTheme{Base: "vault"})
			return err
		},
		"import": func(revision string) error {
			_, err := service.ImportPackage(1, revision, zipOf(t, map[string]string{"style.css": ".a{color:red}"}))
			return err
		},
		"publish":  func(revision string) error { _, err := service.Publish(ctx, 1, revision); return err },
		"rollback": func(revision string) error { _, err := service.Rollback(ctx, 1, revision); return err },
	} {
		for _, revision := range []string{opened.Revision, ""} {
			if err := action(revision); !errors.Is(err, ErrRevisionConflict) {
				t.Errorf("%s with revision %q: expected conflict, got %v", name, revision, err)
			}
		}
	}
	snapshot, err := service.Get(1)
	if err != nil || repo.saves != saves || snapshot.Draft.Base != "arcade" || snapshot.Published != nil {
		t.Fatalf("a stale editor must not change anything: %+v %v", snapshot, err)
	}
	if snapshot, err = service.Publish(ctx, 1, snapshot.Revision); err != nil || snapshot.Published.Base != "arcade" {
		t.Fatalf("publishing the reviewed draft should work: %+v %v", snapshot, err)
	}
}

func TestSlowImportKeepsThemePublishedMeanwhile(t *testing.T) {
	ctx := context.Background()
	service, _, images := newTestService(resellerdomain.ProfileStatusActive)
	images.onSave = func() {
		if _, err := service.SaveDraft(1, latest(service), resellerdomain.SiteTheme{Base: "market"}); err != nil {
			t.Fatal(err)
		}
		if _, err := service.Publish(ctx, 1, latest(service)); err != nil {
			t.Fatal(err)
		}
	}
	_, err := service.ImportPackage(1, latest(service), zipOf(t, map[string]string{
		"style.css": "a{background:url(images/a.png)}", "images/a.png": "png",
	}))
	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	if !slices.Equal(images.discarded, []string{"a.png"}) {
		t.Fatalf("conflicting import left files behind: %v", images.discarded)
	}
	if snapshot, err := service.Get(1); err != nil || snapshot.Published == nil || snapshot.Published.Base != "market" || snapshot.Draft.CSS != "" {
		t.Fatalf("the published theme must survive: %+v %v", snapshot, err)
	}
}

func TestThemeRollbackNeedsPreviousVersion(t *testing.T) {
	service, _, _ := newTestService(resellerdomain.ProfileStatusActive)
	if _, err := service.Rollback(context.Background(), 1, latest(service)); !errors.Is(err, ErrNothingToRollback) {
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
		if _, err := service.SaveDraft(1, latest(service), item.theme); validationKey(err) != item.key {
			t.Errorf("%s: expected %s, got %v", name, item.key, err)
		}
	}
	if repo.saves != 0 {
		t.Fatalf("rejected drafts must not be saved")
	}
}

func TestImportPackageRewritesImagesAndReportsRemovals(t *testing.T) {
	service, _, images := newTestService(resellerdomain.ProfileStatusActive)
	if _, err := service.SaveDraft(1, latest(service), resellerdomain.SiteTheme{Base: "vault", Blocks: resellerdomain.ThemeBlocks{Footer: "<p>保留</p>"}}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := service.ImportPackage(1, latest(service), zipOf(t, map[string]string{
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
	if len(images.discarded) != 0 || !slices.Equal(images.saved, []string{"bg.png"}) {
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
		if _, err := service.ImportPackage(1, latest(service), item.data); validationKey(err) != item.key {
			t.Errorf("%s: expected %s, got %v", name, item.key, err)
		}
	}
	if repo.saves != 0 || len(images.saved) != 0 {
		t.Fatalf("rejected packages must leave nothing behind: saves=%d images=%v", repo.saves, images.saved)
	}
}

func TestExportedPackageCanBeImportedAgain(t *testing.T) {
	service, _, _ := newTestService(resellerdomain.ProfileStatusActive)
	want, err := service.SaveDraft(1, latest(service), resellerdomain.SiteTheme{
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
	got, err := other.ImportPackage(1, latest(other), data)
	if err != nil || got.Draft != want.Draft {
		t.Fatalf("round trip mismatch: %v\nwant %+v\ngot  %+v", err, want.Draft, got)
	}
}
