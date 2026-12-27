// Package sitetheme 管理代理站的页面风格：内容过滤、风格包导入导出，以及草稿到线上的发布流程。
package sitetheme

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/dujiao-next/internal/cache"
	"github.com/dujiao-next/internal/constants"
	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"
	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"
	uploadcontract "github.com/dujiao-next/internal/modules/upload/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

const (
	maxCSSSize   = 64 << 10
	maxBlockSize = 32 << 10
)

var (
	hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

	allowedBases = []string{
		"", constants.StorefrontTemplateClassic, constants.StorefrontTemplateVault, constants.StorefrontTemplateAtelier,
		constants.StorefrontTemplateMarket, constants.StorefrontTemplateArcade,
	}
	allowedColorModes = []string{"", constants.SiteThemeLight, constants.SiteThemeDark, constants.SiteThemeSystem}
	allowedRadii      = []string{"", "sharp", "soft", "round"}
	allowedFonts      = []string{"", "system", "serif", "rounded", "mono"}
)

// ImageStore 保存风格包内的图片并返回站内地址。
type ImageStore interface {
	SaveContent(filename string, content []byte, scene string) (*uploadcontract.Result, error)
}

// Service 是代理在工作台维护自己店铺页面风格的用例。
type Service struct {
	repo   resellercontract.SiteThemeRepository
	images ImageStore
}

// NewService 创建页面风格服务。
func NewService(repo resellercontract.SiteThemeRepository, images ImageStore) *Service {
	if repo == nil || images == nil {
		panic("reseller site theme service: required dependency is nil")
	}
	return &Service{repo: repo, images: images}
}

// Snapshot 是工作台编辑页需要的风格状态。
type Snapshot struct {
	CanEdit        bool                      `json:"can_edit"`
	Draft          resellerdomain.SiteTheme  `json:"draft"`
	Published      *resellerdomain.SiteTheme `json:"published"`
	PublishedAt    *time.Time                `json:"published_at"`
	HasUnpublished bool                      `json:"has_unpublished"`
	HasPrevious    bool                      `json:"has_previous"`
	// Removed 是过滤时去掉的标签、属性或外部图片；Ignored 是风格包里用不上的文件。
	Removed []string `json:"removed,omitempty"`
	Ignored []string `json:"ignored,omitempty"`
}

// Get 返回当前代理的风格状态。
func (s *Service) Get(userID uint) (*Snapshot, error) {
	profile, state, err := s.load(userID)
	if err != nil {
		return nil, err
	}
	return newSnapshot(profile, state), nil
}

// SaveDraft 过滤并保存草稿，不影响线上店铺。
func (s *Service) SaveDraft(userID uint, theme resellerdomain.SiteTheme) (*Snapshot, error) {
	profile, state, err := s.loadEditable(userID)
	if err != nil {
		return nil, err
	}
	cleaned, removed, err := normalizeTheme(theme, newImageResolver(nil))
	if err != nil {
		return nil, err
	}
	state.Draft = &cleaned
	return s.save(profile, state, removed, nil)
}

// ImportPackage 解析风格包并写入草稿。包里没有的部分沿用现有草稿。
func (s *Service) ImportPackage(userID uint, data []byte) (*Snapshot, error) {
	profile, state, err := s.loadEditable(userID)
	if err != nil {
		return nil, err
	}
	pkg, err := parsePackage(data)
	if err != nil {
		return nil, err
	}
	theme := pkg.applyTo(currentDraft(state))

	// 先完整校验一遍再落盘图片，避免校验失败时留下没人引用的文件。
	referenced := map[string]struct{}{}
	if _, _, err := normalizeTheme(theme, newImageResolver(func(name string) (string, bool) {
		_, ok := pkg.images[name]
		if ok {
			referenced[name] = struct{}{}
		}
		return "/uploads/pending", ok
	})); err != nil {
		return nil, err
	}

	urls := make(map[string]string, len(referenced))
	for name := range referenced {
		result, err := s.images.SaveContent(path.Base(name), pkg.images[name], "reseller")
		if err != nil {
			var rejected *uploadcontract.ValidationError
			if errors.As(err, &rejected) {
				return nil, invalid("error.reseller_theme_image_invalid", name, rejected.Message)
			}
			return nil, err
		}
		urls[name] = result.URL
	}
	cleaned, removed, err := normalizeTheme(theme, newImageResolver(func(name string) (string, bool) {
		url, ok := urls[name]
		return url, ok
	}))
	if err != nil {
		return nil, err
	}

	ignored := pkg.ignored
	for name := range pkg.images {
		if _, used := referenced[name]; !used {
			ignored = append(ignored, name)
		}
	}
	sort.Strings(ignored)
	state.Draft = &cleaned
	return s.save(profile, state, removed, ignored)
}

// ExportPackage 把当前草稿打包成 ZIP，供代理在本地修改后重新上传。
func (s *Service) ExportPackage(userID uint) ([]byte, error) {
	_, state, err := s.load(userID)
	if err != nil {
		return nil, err
	}
	return buildPackage(currentDraft(state))
}

// Publish 让草稿在店铺生效，并把当前线上版本留作可回退的上一版。
func (s *Service) Publish(ctx context.Context, userID uint) (*Snapshot, error) {
	profile, state, err := s.loadEditable(userID)
	if err != nil {
		return nil, err
	}
	// 没有未发布的改动时直接返回，避免重复点击把上一版冲掉。
	if !hasUnpublished(state) {
		return newSnapshot(profile, state), nil
	}
	previous := resellerdomain.SiteTheme{}
	if state.Published != nil {
		previous = *state.Published
	}
	published := *state.Draft
	state.Previous, state.Published = &previous, &published
	return s.saveLive(ctx, profile, state)
}

// Rollback 在线上版本与上一版之间互换，再次执行即可换回来。
func (s *Service) Rollback(ctx context.Context, userID uint) (*Snapshot, error) {
	profile, state, err := s.loadEditable(userID)
	if err != nil {
		return nil, err
	}
	if state.Previous == nil || state.Published == nil {
		return nil, ErrNothingToRollback
	}
	// 还有未发布的改动时保留草稿，只切换线上版本。
	if !hasUnpublished(state) {
		draft := *state.Previous
		state.Draft = &draft
	}
	state.Previous, state.Published = state.Published, state.Previous
	return s.saveLive(ctx, profile, state)
}

// ApplyToPublicConfig 把已发布的风格写入代理站的公开配置。
func ApplyToPublicConfig(out map[string]interface{}, raw jsonmap.JSON) error {
	state, err := decodeState(raw)
	if err != nil {
		return err
	}
	if state.Published == nil {
		return nil
	}
	if state.Published.Base != "" {
		// 保留主站当前的模板，工作台预览「跟随主站」时要用
		out["site_storefront_template"] = out[constants.SettingFieldStorefrontTemplate]
		out[constants.SettingFieldStorefrontTemplate] = state.Published.Base
	}
	if state.Published.ColorMode != "" {
		out[constants.SettingFieldSiteDefaultTheme] = state.Published.ColorMode
	}
	out["storefront_theme"] = state.Published
	return nil
}

func (s *Service) load(userID uint) (*resellerdomain.Profile, *resellerdomain.SiteThemeState, error) {
	profile, err := s.repo.GetProfileByUserID(userID)
	if err != nil {
		return nil, nil, err
	}
	if profile == nil {
		return nil, nil, resellercontract.ErrNotOpened
	}
	config, err := s.repo.GetSiteConfigByResellerID(profile.ID)
	if err != nil {
		return nil, nil, err
	}
	if config == nil {
		return profile, &resellerdomain.SiteThemeState{}, nil
	}
	state, err := decodeState(config.ThemeJSON)
	return profile, state, err
}

func (s *Service) loadEditable(userID uint) (*resellerdomain.Profile, *resellerdomain.SiteThemeState, error) {
	profile, state, err := s.load(userID)
	if err != nil {
		return nil, nil, err
	}
	if profile.Status != resellerdomain.ProfileStatusActive {
		return nil, nil, resellercontract.ErrProfileInactive
	}
	return profile, state, nil
}

func (s *Service) save(profile *resellerdomain.Profile, state *resellerdomain.SiteThemeState, removed, ignored []string) (*Snapshot, error) {
	encoded, err := encodeState(state)
	if err != nil {
		return nil, err
	}
	if err := s.repo.SaveSiteTheme(profile.ID, encoded); err != nil {
		return nil, err
	}
	snapshot := newSnapshot(profile, state)
	snapshot.Removed, snapshot.Ignored = removed, ignored
	return snapshot, nil
}

func (s *Service) saveLive(ctx context.Context, profile *resellerdomain.Profile, state *resellerdomain.SiteThemeState) (*Snapshot, error) {
	now := time.Now()
	state.PublishedAt = &now
	snapshot, err := s.save(profile, state, nil, nil)
	if err != nil {
		return nil, err
	}
	// 缓存清理失败时最多延迟一个 TTL 生效，不影响已保存的结果
	_ = cache.Del(ctx, cache.PublicConfigCacheKey(&profile.ID))
	return snapshot, nil
}

func newSnapshot(profile *resellerdomain.Profile, state *resellerdomain.SiteThemeState) *Snapshot {
	return &Snapshot{
		CanEdit:        profile.Status == resellerdomain.ProfileStatusActive,
		Draft:          currentDraft(state),
		Published:      state.Published,
		PublishedAt:    state.PublishedAt,
		HasUnpublished: hasUnpublished(state),
		HasPrevious:    state.Previous != nil,
	}
}

func currentDraft(state *resellerdomain.SiteThemeState) resellerdomain.SiteTheme {
	if state.Draft != nil {
		return *state.Draft
	}
	if state.Published != nil {
		return *state.Published
	}
	return resellerdomain.SiteTheme{}
}

func hasUnpublished(state *resellerdomain.SiteThemeState) bool {
	if state.Draft == nil {
		return false
	}
	live := resellerdomain.SiteTheme{}
	if state.Published != nil {
		live = *state.Published
	}
	return *state.Draft != live
}

func normalizeTheme(theme resellerdomain.SiteTheme, resolve imageResolver) (resellerdomain.SiteTheme, []string, error) {
	fail := func(err error) (resellerdomain.SiteTheme, []string, error) {
		return resellerdomain.SiteTheme{}, nil, err
	}
	for _, option := range []struct {
		value   *string
		allowed []string
	}{
		{&theme.Base, allowedBases},
		{&theme.ColorMode, allowedColorModes},
		{&theme.Radius, allowedRadii},
		{&theme.Font, allowedFonts},
	} {
		*option.value = strings.ToLower(strings.TrimSpace(*option.value))
		if !slices.Contains(option.allowed, *option.value) {
			return fail(invalid("error.reseller_theme_option_invalid", shorten(*option.value)))
		}
	}
	for _, color := range []*string{
		&theme.Light.Accent, &theme.Light.Page, &theme.Light.Surface, &theme.Light.Text,
		&theme.Dark.Accent, &theme.Dark.Page, &theme.Dark.Surface, &theme.Dark.Text,
	} {
		*color = strings.ToLower(strings.TrimSpace(*color))
		if *color != "" && !hexColor.MatchString(*color) {
			return fail(invalid("error.reseller_theme_color_invalid", shorten(*color)))
		}
	}

	if len(theme.CSS) > maxCSSSize {
		return fail(invalid("error.reseller_theme_css_too_large", maxCSSSize>>10))
	}
	css, err := sanitizeCSS(theme.CSS, resolve)
	if err != nil {
		return fail(err)
	}
	theme.CSS = css

	sanitizer := &htmlSanitizer{resolve: resolve, removed: map[string]struct{}{}}
	for _, block := range []*string{&theme.Blocks.HomeTop, &theme.Blocks.HomeBottom, &theme.Blocks.Footer} {
		if len(*block) > maxBlockSize {
			return fail(invalid("error.reseller_theme_block_too_large", maxBlockSize>>10))
		}
		cleaned, err := sanitizer.sanitize(*block)
		if err != nil {
			return fail(err)
		}
		*block = cleaned
	}
	removed := make([]string, 0, len(sanitizer.removed))
	for item := range sanitizer.removed {
		removed = append(removed, item)
	}
	sort.Strings(removed)
	return theme, removed, nil
}

func decodeState(raw jsonmap.JSON) (*resellerdomain.SiteThemeState, error) {
	state := &resellerdomain.SiteThemeState{}
	if len(raw) == 0 {
		return state, nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	return state, json.Unmarshal(encoded, state)
}

func encodeState(state *resellerdomain.SiteThemeState) (jsonmap.JSON, error) {
	encoded, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	out := jsonmap.JSON{}
	return out, json.Unmarshal(encoded, &out)
}
