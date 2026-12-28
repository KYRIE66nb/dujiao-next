// Package sitetheme 管理代理站的页面风格：内容过滤、风格包导入导出，以及草稿到线上的发布流程。
package sitetheme

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	// Revision 标识这份内容，修改时原样带回，用来发现别处已经改过的情况。
	Revision       string                    `json:"revision"`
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
	_, raw, err := s.load(userID)
	if err != nil {
		return nil, err
	}
	return newSnapshot(raw)
}

// SaveDraft 过滤并保存草稿，不影响线上店铺。
func (s *Service) SaveDraft(userID uint, revision string, theme resellerdomain.SiteTheme) (*Snapshot, error) {
	resellerID, _, err := s.load(userID)
	if err != nil {
		return nil, err
	}
	cleaned, removed, err := normalizeTheme(theme, newImageResolver(nil))
	if err != nil {
		return nil, err
	}
	return s.saveDraft(resellerID, revision, cleaned, removed, nil)
}

// ImportPackage 解析风格包并写入草稿。包里没有的部分沿用现有草稿。
func (s *Service) ImportPackage(userID uint, revision string, data []byte) (snapshot *Snapshot, err error) {
	resellerID, raw, err := s.load(userID)
	if err != nil {
		return nil, err
	}
	// 先核对一次，避免为注定冲突的上传保存图片；写入时还会在锁内再核对。
	state, err := decodeRevision(raw, revision)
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

	// 图片先于草稿落盘。只撤销本次创建的文件，不能根据主题中的 URL 删除已有图片。
	var discard []func() error
	defer func() {
		if err != nil {
			for _, remove := range discard {
				if cleanupErr := remove(); cleanupErr != nil {
					err = errors.Join(err, cleanupErr)
				}
			}
		}
	}()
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
		discard = append(discard, result.Discard)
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
	return s.saveDraft(resellerID, revision, cleaned, removed, ignored)
}

// ExportPackage 把当前草稿打包成 ZIP，供代理在本地修改后重新上传。
func (s *Service) ExportPackage(userID uint) ([]byte, error) {
	_, raw, err := s.load(userID)
	if err != nil {
		return nil, err
	}
	state, err := decodeState(raw)
	if err != nil {
		return nil, err
	}
	return buildPackage(currentDraft(state))
}

// Publish 让草稿在店铺生效，并把当前线上版本留作可回退的上一版。
func (s *Service) Publish(ctx context.Context, userID uint, revision string) (*Snapshot, error) {
	return s.updateLive(ctx, userID, revision, func(state *resellerdomain.SiteThemeState) error {
		// 没有未发布的改动时保持原样，避免重复点击把上一版冲掉。
		if hasUnpublished(state) {
			goLive(state, *state.Draft)
		}
		return nil
	})
}

// Rollback 在线上版本与上一版之间互换，再次执行即可换回来。
func (s *Service) Rollback(ctx context.Context, userID uint, revision string) (*Snapshot, error) {
	return s.updateLive(ctx, userID, revision, func(state *resellerdomain.SiteThemeState) error {
		if state.Previous == nil || state.Published == nil {
			return ErrNothingToRollback
		}
		previous := *state.Previous
		// 还有未发布的改动时保留草稿，只切换线上版本。
		if !hasUnpublished(state) {
			state.Draft = &previous
		}
		goLive(state, previous)
		return nil
	})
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

// load 返回分销商资料 ID 和当前风格。停用的代理与工作台其他模块一致，读写都不开放。
func (s *Service) load(userID uint) (uint, jsonmap.JSON, error) {
	profile, err := s.repo.GetProfileByUserID(userID)
	if err != nil {
		return 0, nil, err
	}
	if profile == nil {
		return 0, nil, resellercontract.ErrNotOpened
	}
	if profile.Status != resellerdomain.ProfileStatusActive {
		return 0, nil, resellercontract.ErrProfileInactive
	}
	config, err := s.repo.GetSiteConfigByResellerID(profile.ID)
	if err != nil || config == nil {
		return profile.ID, nil, err
	}
	return profile.ID, config.ThemeJSON, nil
}

func (s *Service) saveDraft(resellerID uint, revision string, draft resellerdomain.SiteTheme, removed, ignored []string) (*Snapshot, error) {
	snapshot, err := s.update(resellerID, revision, func(state *resellerdomain.SiteThemeState) error {
		state.Draft = &draft
		return nil
	})
	if err != nil {
		return nil, err
	}
	snapshot.Removed, snapshot.Ignored = removed, ignored
	return snapshot, nil
}

func (s *Service) updateLive(ctx context.Context, userID uint, revision string, change func(*resellerdomain.SiteThemeState) error) (*Snapshot, error) {
	resellerID, _, err := s.load(userID)
	if err != nil {
		return nil, err
	}
	snapshot, err := s.update(resellerID, revision, change)
	if err != nil {
		return nil, err
	}
	// 缓存清理失败时最多延迟一个 TTL 生效，不影响已保存的结果
	_ = cache.Del(ctx, cache.PublicConfigCacheKey(&resellerID))
	return snapshot, nil
}

// update 在锁内核对版本后修改风格。每次都基于最新内容，旧窗口的操作不会覆盖别处的修改。
func (s *Service) update(resellerID uint, revision string, change func(*resellerdomain.SiteThemeState) error) (*Snapshot, error) {
	var saved jsonmap.JSON
	err := s.repo.UpdateSiteTheme(resellerID, func(current jsonmap.JSON) (jsonmap.JSON, error) {
		state, err := decodeRevision(current, revision)
		if err != nil {
			return nil, err
		}
		if err := change(state); err != nil {
			return nil, err
		}
		saved, err = encodeState(state)
		return saved, err
	})
	if err != nil {
		return nil, err
	}
	return newSnapshot(saved)
}

func newSnapshot(raw jsonmap.JSON) (*Snapshot, error) {
	state, err := decodeState(raw)
	if err != nil {
		return nil, err
	}
	revision, err := revisionOf(raw)
	if err != nil {
		return nil, err
	}
	return &Snapshot{
		Revision:       revision,
		Draft:          currentDraft(state),
		Published:      state.Published,
		PublishedAt:    state.PublishedAt,
		HasUnpublished: hasUnpublished(state),
		HasPrevious:    state.Previous != nil,
	}, nil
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
	return state.Draft != nil && *state.Draft != liveTheme(state)
}

func liveTheme(state *resellerdomain.SiteThemeState) resellerdomain.SiteTheme {
	if state.Published != nil {
		return *state.Published
	}
	return resellerdomain.SiteTheme{}
}

// goLive 切换线上版本，并把原来的线上版本留作上一版。
func goLive(state *resellerdomain.SiteThemeState, next resellerdomain.SiteTheme) {
	previous, now := liveTheme(state), time.Now()
	state.Previous, state.Published, state.PublishedAt = &previous, &next, &now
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

// revisionOf 用内容摘要作为版本：任何一处改动都会变化，内容相同则视为同一版本。
func revisionOf(raw jsonmap.JSON) (string, error) {
	if len(raw) == 0 {
		// 没有配置行、字段为 NULL 和空对象都表示还没装修过
		raw = nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

// decodeRevision 解析风格状态，并确认它就是编辑页看到的那一版。
func decodeRevision(raw jsonmap.JSON, revision string) (*resellerdomain.SiteThemeState, error) {
	current, err := revisionOf(raw)
	if err != nil {
		return nil, err
	}
	if revision != current {
		return nil, ErrRevisionConflict
	}
	return decodeState(raw)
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
