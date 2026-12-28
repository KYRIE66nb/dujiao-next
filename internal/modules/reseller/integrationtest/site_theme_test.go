package integrationtest

import (
	"context"
	"testing"

	"github.com/dujiao-next/internal/modules/reseller/application/sitetheme"
	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"
	resellergormstore "github.com/dujiao-next/internal/modules/reseller/infrastructure/gormstore"
	uploadcontract "github.com/dujiao-next/internal/modules/upload/contract"
)

type noImages struct{}

func (noImages) SaveContent(string, []byte, string) (*uploadcontract.Result, error) {
	panic("unexpected image upload")
}

func TestSiteThemeSurvivesSiteConfigSavesAndClearsOnReset(t *testing.T) {
	ctx := context.Background()
	db := openResellerManagementServiceTestDB(t)
	repo := resellergormstore.New(db)
	user := seedResellerManagementUser(t, db, "site-theme@example.test")
	profile := resellerdomain.Profile{UserID: user.ID, Status: resellerdomain.ProfileStatusActive, SettlementStatus: resellerdomain.SettlementStatusNormal}
	if err := db.Create(&profile).Error; err != nil {
		t.Fatalf("create profile failed: %v", err)
	}
	configs := NewResellerSiteConfigService(repo)
	themes := sitetheme.NewService(repo, noImages{})
	tenant := ResellerTenantContext("theme.example.test", profile.ID, user.ID, "theme.example.test")
	template := func() interface{} {
		t.Helper()
		out, err := configs.ApplyPublicConfigOverlay(ctx, tenant, map[string]interface{}{"storefront_template": "classic"})
		if err != nil {
			t.Fatalf("overlay failed: %v", err)
		}
		return out["storefront_template"]
	}

	// 还没有站点配置时也能先发布风格
	opened, err := themes.Get(user.ID)
	if err != nil {
		t.Fatalf("open theme failed: %v", err)
	}
	draft, err := themes.SaveDraft(user.ID, opened.Revision, resellerdomain.SiteTheme{Base: "arcade"})
	if err != nil {
		t.Fatalf("save draft failed: %v", err)
	}
	if got := template(); got != "classic" {
		t.Fatalf("draft must not be live, got %v", got)
	}
	if _, err := themes.Publish(ctx, user.ID, draft.Revision); err != nil {
		t.Fatalf("publish failed: %v", err)
	}
	if got := template(); got != "arcade" {
		t.Fatalf("published theme should be live, got %v", got)
	}

	if _, err := configs.UpdateUserSiteConfig(ctx, user.ID, ResellerSiteConfigInput{SiteName: "Theme Store"}); err != nil {
		t.Fatalf("update site config failed: %v", err)
	}
	if got := template(); got != "arcade" {
		t.Fatalf("saving the site config must keep the theme, got %v", got)
	}
	row, err := repo.GetSiteConfigByResellerID(profile.ID)
	if err != nil || row.SiteName != "Theme Store" {
		t.Fatalf("site config should be saved alongside the theme: %+v %v", row, err)
	}

	if err := configs.ResetAdminSiteConfig(ctx, profile.ID); err != nil {
		t.Fatalf("reset failed: %v", err)
	}
	if _, err := configs.UpdateAdminSiteConfig(ctx, profile.ID, ResellerSiteConfigInput{SiteName: "Again"}); err != nil {
		t.Fatalf("recreate failed: %v", err)
	}
	if got := template(); got != "classic" {
		t.Fatalf("a reset config must not bring the old theme back, got %v", got)
	}
}
