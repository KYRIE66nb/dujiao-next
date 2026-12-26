package integrationtest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	resellergormstore "github.com/dujiao-next/internal/modules/reseller/infrastructure/gormstore"

	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"

	auditlogdomain "github.com/dujiao-next/internal/modules/auditlog/domain"
	resellermodule "github.com/dujiao-next/internal/modules/reseller/application"

	"github.com/gin-gonic/gin"
)

func TestAdminResellerSiteConfigDefaultAndFirstSave(t *testing.T) {
	h, db := setupAdminResellerManagementHandlerTest(t)
	h.ResellerSiteConfigService = resellermodule.NewSiteConfigService(h.ResellerStore)
	profile := seedAdminResellerManagementProfile(t, db, resellerdomain.ProfileStatusActive)
	seedAdminResellerManagementProfile(t, db, resellerdomain.ProfileStatusPendingReview)
	api := adminResellerSiteConfigHTTP(h)
	const path = "/admin/resellers/site-configs"
	check := func(query string, configured bool, name string) {
		t.Helper()
		c, w := newAdminResellerManagementContext(http.MethodGet, path+query, nil)
		api.ListSiteConfigs(c)
		var page struct {
			Data []struct {
				ResellerID uint   `json:"reseller_id"`
				Configured *bool  `json:"configured"`
				SiteName   string `json:"site_name"`
				Profile    struct{ Status string }
			}
			Pagination struct{ Total int }
		}
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || len(page.Data) != 1 || page.Pagination.Total != 1 {
			t.Fatalf("expected one reseller for %s: %s", query, w.Body)
		}
		item := page.Data[0]
		if item.ResellerID != profile.ID || item.Profile.Status != "active" || item.Configured == nil || *item.Configured != configured || item.SiteName != name {
			t.Fatalf("unexpected site: %s", w.Body)
		}
	}
	check("", false, "")
	check(fmt.Sprintf("?reseller_id=%d", profile.ID), false, "")
	if row, err := h.ResellerStore.GetSiteConfigByResellerID(profile.ID); err != nil || row != nil {
		t.Fatalf("listing must not persist defaults: %+v, %v", row, err)
	}
	c, w := newAdminResellerManagementContext(http.MethodPut, fmt.Sprintf("%s/%d", path, profile.ID), strings.NewReader(`{"site_name":"Demo Shop"}`))
	c.Params = gin.Params{{Key: "reseller_id", Value: fmt.Sprint(profile.ID)}}
	api.UpdateSiteConfig(c)
	if w.Code != http.StatusOK {
		t.Fatalf("first edit failed: %s", w.Body)
	}
	check("?keyword=Demo", true, "Demo Shop")
	check("", true, "Demo Shop")
}

func TestAdminResellerSiteConfigSearchDomainReturnsOneRowPerProfile(t *testing.T) {
	h, db := setupAdminResellerManagementHandlerTest(t)
	h.ResellerSiteConfigService = resellermodule.NewSiteConfigService(h.ResellerStore)
	profile := seedAdminResellerManagementProfile(t, db, resellerdomain.ProfileStatusActive)
	seedAdminResellerManagementProfile(t, db, resellerdomain.ProfileStatusActive)
	for _, name := range []string{"other.shop.test", "main.shop.test"} {
		_, err := h.ResellerStore.UpsertDomain(resellerdomain.Domain{
			ResellerID: profile.ID, Domain: name, Type: resellerdomain.DomainTypeCustom, IsPrimary: name == "main.shop.test",
			Status: resellerdomain.DomainStatusActive, VerificationStatus: resellerdomain.DomainVerificationVerified, VerificationToken: "private-token",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	c, w := newAdminResellerManagementContext(http.MethodGet, "/admin/resellers/site-configs?keyword=SHOP.TEST&page_size=1", nil)
	adminResellerSiteConfigHTTP(h).ListSiteConfigs(c)
	var page struct {
		Data []struct {
			ResellerID uint `json:"reseller_id"`
			Domains    []struct {
				Domain  string
				Primary bool `json:"is_primary"`
			}
		}
		Pagination struct{ Total int }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || len(page.Data) != 1 || page.Pagination.Total != 1 || page.Data[0].ResellerID != profile.ID {
		t.Fatalf("wrong domain search or pagination: %s", w.Body)
	}
	domains := page.Data[0].Domains
	if len(domains) != 2 || domains[0].Domain != "main.shop.test" || !domains[0].Primary || domains[1].Domain != "other.shop.test" || strings.Contains(w.Body.String(), "private-token") {
		t.Fatalf("expected both domains, primary first and without tokens: %s", w.Body)
	}
}

func TestAdminResellerSiteConfigUpdateAndAudit(t *testing.T) {
	h, db := setupAdminResellerManagementHandlerTest(t)
	resellerRepo := resellergormstore.New(db)
	h.ResellerSiteConfigService = resellermodule.NewSiteConfigService(resellerRepo)
	profile := seedAdminResellerManagementProfile(t, db, resellerdomain.ProfileStatusActive)
	body := strings.NewReader(`{"site_name":"Admin Edited","support":{"telegram":"https://t.me/admin"},"legal":{"privacy":{"en-US":"Store privacy"}}}`)
	c, recorder := newAdminResellerManagementContext(http.MethodPut, fmt.Sprintf("/admin/resellers/site-configs/%d", profile.ID), body)
	c.Params = gin.Params{{Key: "reseller_id", Value: fmt.Sprintf("%d", profile.ID)}}

	adminResellerSiteConfigHTTP(h).UpdateSiteConfig(c)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", recorder.Code, recorder.Body.String())
	}
	var saved struct {
		Data struct {
			Legal resellermodule.ResellerLegalInput
		}
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &saved); err != nil || saved.Data.Legal.Privacy["en-US"] != "Store privacy" {
		t.Fatalf("unexpected saved legal content: %s", recorder.Body)
	}
	var row resellerdomain.SiteConfig
	if err := db.Where("reseller_id = ?", profile.ID).First(&row).Error; err != nil {
		t.Fatalf("expected saved config: %v", err)
	}
	if row.SiteName != "Admin Edited" {
		t.Fatalf("unexpected site name: %s", row.SiteName)
	}
	var auditCount int64
	if err := db.Model(&auditlogdomain.AuthzAuditLog{}).Where("action = ?", "reseller_site_config_update").Count(&auditCount).Error; err != nil {
		t.Fatalf("count audit failed: %v", err)
	}
	if auditCount != 1 {
		t.Fatalf("expected one audit log, got %d", auditCount)
	}
}

func TestAdminResellerSiteConfigResetAndList(t *testing.T) {
	h, db := setupAdminResellerManagementHandlerTest(t)
	resellerRepo := resellergormstore.New(db)
	h.ResellerSiteConfigService = resellermodule.NewSiteConfigService(resellerRepo)
	profile := seedAdminResellerManagementProfile(t, db, resellerdomain.ProfileStatusActive)
	if _, err := resellerRepo.UpsertSiteConfig(resellerdomain.SiteConfig{ResellerID: profile.ID, SiteName: "Reset Me"}); err != nil {
		t.Fatalf("create site config failed: %v", err)
	}

	c, recorder := newAdminResellerManagementContext(http.MethodPost, fmt.Sprintf("/admin/resellers/site-configs/%d/reset", profile.ID), strings.NewReader(`{}`))
	c.Params = gin.Params{{Key: "reseller_id", Value: fmt.Sprintf("%d", profile.ID)}}
	adminResellerSiteConfigHTTP(h).ResetSiteConfig(c)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", recorder.Code, recorder.Body.String())
	}
	loaded, err := resellerRepo.GetSiteConfigByResellerID(profile.ID)
	if err != nil {
		t.Fatalf("reload config failed: %v", err)
	}
	if loaded != nil {
		t.Fatalf("expected config reset to delete row, got %+v", loaded)
	}

	c, recorder = newAdminResellerManagementContext(http.MethodGet, "/admin/resellers/site-configs?page=1&page_size=20", nil)
	adminResellerSiteConfigHTTP(h).ListSiteConfigs(c)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"configured":false`) || strings.Contains(recorder.Body.String(), "Reset Me") {
		t.Fatalf("reset should restore the default row: %s", recorder.Body)
	}
}
