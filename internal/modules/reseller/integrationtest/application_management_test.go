package integrationtest

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	resellergormstore "github.com/dujiao-next/internal/modules/reseller/infrastructure/gormstore"

	resellerapplication "github.com/dujiao-next/internal/modules/reseller/application"
	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"
	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"
	"github.com/dujiao-next/internal/shared/money"

	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"

	"github.com/dujiao-next/internal/config"
	admindomain "github.com/dujiao-next/internal/modules/identity/admin/domain"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func openResellerManagementServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:reseller_management_%d?mode=memory&cache=shared", uniqueResellerTestSeq())), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db failed: %v", err)
	}
	if err := db.AutoMigrate(&userdomain.User{}, &admindomain.Admin{}, &resellerdomain.Profile{}, &resellerdomain.Domain{}, &resellerdomain.SiteConfig{}); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}
	return db
}

func seedResellerManagementUser(t *testing.T, db *gorm.DB, email string) userdomain.User {
	t.Helper()
	user := userdomain.User{Email: email, PasswordHash: "hash", DisplayName: email}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user failed: %v", err)
	}
	return user
}

func newResellerManagementServiceForTest(db *gorm.DB) *ResellerManagementService {
	return NewResellerManagementService(resellergormstore.New(db), config.ResellerConfig{
		Enabled:          true,
		SelfApplyEnabled: true,
		SubdomainBase:    "shop.example.test",
		MainHosts:        []string{"main.example.test"},
	})
}

func TestStoreEnrollmentRequiresCurrentAuthorizedParent(t *testing.T) {
	db := openResellerManagementServiceTestDB(t)
	s := newResellerManagementServiceForTest(db)
	parent := seedResellerAccountingProfile(t, db)
	other := seedResellerAccountingProfile(t, db)
	member := seedResellerManagementUser(t, db, "member@example.test")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	bind := func(p resellerdomain.Profile, host string) context.Context {
		must(db.Create(&resellerdomain.Domain{ResellerID: p.ID, Domain: host, Type: "custom", Status: "active", VerificationStatus: "verified"}).Error)
		return resellercontract.WithTenantContext(t.Context(), resellercontract.ResellerTenantContext(host, p.ID, p.UserID, host))
	}
	grant := func(id uint, enabled bool) {
		_, err := s.UpdateProfileOperationalConfig(1, id, ResellerProfileUpdateInput{CanRecruit: &enabled})
		must(err)
	}
	deny := func(ctx context.Context, uid uint) {
		t.Helper()
		if err := s.ApplyStoreEnrollment(ctx, uid, ""); !errors.Is(err, resellercontract.ErrTeamInvalid) {
			t.Fatal("invalid enrollment accepted", err)
		}
	}
	shop := bind(parent, "alpha.example.test")
	second := bind(other, "beta.example.test")
	deny(t.Context(), member.ID)
	deny(shop, member.ID)
	grant(parent.ID, true)
	grant(other.ID, true)
	deny(shop, parent.UserID)
	deny(resellercontract.WithTenantContext(t.Context(), resellercontract.ResellerTenantContext("beta.example.test", parent.ID, parent.UserID, "")), member.ID)
	state, err := s.GetStoreEnrollment(shop, member.ID)
	must(err)
	if !state.Visible || !state.CanApply || state.ConsoleURL != "" {
		t.Fatal("missing enrollment", state)
	}
	must(s.ApplyStoreEnrollment(shop, member.ID, "first"))
	must(s.ApplyStoreEnrollment(shop, member.ID, "duplicate"))
	child, err := resellergormstore.New(db).GetProfileByUserID(member.ID)
	must(err)
	if child == nil || child.ParentResellerID != parent.ID || child.Status != "pending_review" || child.ApplyReason != "first" || child.CanRecruit {
		t.Fatal("wrong parent or approval state")
	}
	teamAppliedAt := func() time.Time {
		t.Helper()
		rows, total, err := s.Team(parent.UserID, 1)
		must(err)
		if total != 1 || len(rows) != 1 || rows[0].ID != child.ID {
			t.Fatal("wrong applicant", rows)
		}
		return rows[0].AppliedAt
	}
	legacyDate := child.CreatedAt.AddDate(0, 0, -7)
	must(db.Model(child).UpdateColumns(map[string]any{"created_at": legacyDate, "applied_at": nil}).Error)
	if !teamAppliedAt().Equal(legacyDate) {
		t.Fatal("legacy application did not use creation time")
	}
	deny(second, member.ID)
	_, err = s.RejectProfile(1, child.ID, "needs details")
	must(err)
	deny(second, member.ID)
	state, err = s.GetStoreEnrollment(second, member.ID)
	must(err)
	if state.Visible || state.RejectReason != "" {
		t.Fatal("showed another store's application")
	}
	state, err = s.GetStoreEnrollment(shop, member.ID)
	must(err)
	if !state.CanApply || state.RejectReason != "needs details" {
		t.Fatal("cannot reapply")
	}
	grant(parent.ID, false)
	deny(shop, member.ID)
	grant(parent.ID, true)
	beforeRetry := time.Now()
	must(s.ApplyStoreEnrollment(shop, member.ID, "second"))
	reappliedAt := teamAppliedAt()
	if reappliedAt.Before(beforeRetry) || reappliedAt.After(time.Now()) {
		t.Fatal("application time not refreshed on retry", reappliedAt)
	}
	must(s.ApplyStoreEnrollment(shop, member.ID, "duplicate"))
	approved, err := s.ApproveProfile(t.Context(), 1, child.ID, ResellerApproveInput{})
	must(err)
	if !teamAppliedAt().Equal(reappliedAt) {
		t.Fatal("duplicate submission or approval changed application time")
	}
	deny(second, member.ID)
	state, err = s.GetStoreEnrollment(shop, member.ID)
	must(err)
	if state.CanApply || state.Status != "active" || state.ConsoleURL != "https://main.example.test/reseller" {
		t.Fatal("bad console link", state)
	}
	third := seedResellerManagementUser(t, db, "third@example.test")
	thirdShop := bind(*approved.Profile, "third.example.test")
	must(s.ApplyStoreEnrollment(thirdShop, third.ID, "third"))
	p, err := resellergormstore.New(db).GetProfileByUserID(third.ID)
	must(err)
	if p.ParentResellerID != child.ID || p.Status != "pending_review" {
		t.Fatal("wrong direct superior")
	}
	if err = s.ReviewChild(shop, parent.UserID, p.ID, "approve", ""); !errors.Is(err, resellercontract.ErrTeamInvalid) {
		t.Fatal("ancestor approved indirect applicant")
	}
	must(s.ReviewChild(shop, member.ID, p.ID, "reject", "retry"))
	must(s.ApplyStoreEnrollment(thirdShop, third.ID, "retry"))
	must(s.ReviewChild(shop, member.ID, p.ID, "approve", ""))
	approvedChild, err := resellergormstore.New(db).GetProfileByID(p.ID)
	must(err)
	edited, err := s.UpdateProfileOperationalConfig(1, p.ID, ResellerProfileUpdateInput{DefaultMarkupPercent: decimal.NewFromInt(5)})
	must(err)
	if edited.ReviewedByParentID != child.ID || edited.ReviewedBy != nil || !edited.ReviewedAt.Equal(*approvedChild.ReviewedAt) || !edited.CanRecruit {
		t.Fatal("admin pricing edit replaced the direct review or recruitment state")
	}
	must(s.ReviewChild(shop, member.ID, p.ID, "disable", "pause"))
	must(s.ReviewChild(shop, member.ID, p.ID, "restore", ""))
	must(s.ReviewChild(shop, member.ID, p.ID, "disable", "pause again"))
	_, err = s.DisableProfile(1, p.ID, "platform")
	must(err)
	if err = s.ReviewChild(shop, member.ID, p.ID, "restore", ""); !errors.Is(err, resellercontract.ErrTeamInvalid) {
		t.Fatal("platform suspension bypassed")
	}
	must(db.Model(&resellerdomain.Domain{}).Where("reseller_id = ?", parent.ID).Update("status", "disabled").Error)
	fresh := seedResellerManagementUser(t, db, "fresh@example.test")
	deny(shop, fresh.ID)
}

func TestTeamRequiresConsentApprovalAndDirectOwnership(t *testing.T) {
	db := openResellerManagementServiceTestDB(t)
	s := newResellerManagementServiceForTest(db)
	parent := seedResellerAccountingProfile(t, db)
	child := seedResellerManagementUser(t, db, "applicant@example.test")
	other := seedResellerAccountingProfile(t, db)
	grant := func(id uint, v bool) (*resellerdomain.Profile, error) {
		return s.UpdateProfileOperationalConfig(1, id, ResellerProfileUpdateInput{CanRecruit: &v})
	}
	if _, err := s.ApplyUserReseller(child.ID, ResellerApplyInput{InviteCode: "invalid"}); !errors.Is(err, resellercontract.ErrTeamInvalid) {
		t.Fatal("invalid code fell back to direct")
	}
	p, err := grant(parent.ID, true)
	if err != nil || p.InviteCode == nil {
		t.Fatal("cannot invite", err)
	}
	in := ResellerApplyInput{InviteCode: *p.InviteCode}
	c, err := s.ApplyUserReseller(child.ID, in)
	if err != nil || c.Status != "pending_review" || c.ParentResellerID != parent.ID {
		t.Fatal("unexpected invitation", err, c)
	}
	if _, err = grant(parent.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ApproveProfile(t.Context(), 1, c.ID, ResellerApproveInput{}); !errors.Is(err, resellercontract.ErrTeamInvalid) {
		t.Fatal("revoked invitation approved")
	}
	if _, err = grant(parent.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ApproveProfile(t.Context(), 1, c.ID, ResellerApproveInput{}); err != nil {
		t.Fatal(err)
	}
	if _, err = grant(c.ID, true); err != nil {
		t.Fatal("platform cannot manage third tier", err)
	}
	if _, err = grant(other.ID, true); err != nil {
		t.Fatal(err)
	}
	paused := true
	if err = s.SetChildSupply(other.UserID, c.ID, resellerapplication.SupplyChange{Paused: &paused}); !errors.Is(err, resellercontract.ErrTeamInvalid) {
		t.Fatal("another team changed supply", err)
	}
	if err = s.SetChildSupply(parent.UserID, c.ID, resellerapplication.SupplyChange{Paused: &paused}); err != nil {
		t.Fatal(err)
	}
	rows, total, err := s.Team(parent.UserID, 1)
	if err != nil || total != 1 || len(rows) != 1 || !rows[0].Paused || rows[0].ID != c.ID {
		t.Fatal("wrong team", rows, err)
	}
}

func TestResellerManagementUpdateUserDefaultMarkup(t *testing.T) {
	db := openResellerManagementServiceTestDB(t)
	svc := newResellerManagementServiceForTest(db)
	owner := seedResellerManagementUser(t, db, "markup-owner@example.test")
	other := seedResellerManagementUser(t, db, "markup-other@example.test")
	pending := seedResellerManagementUser(t, db, "markup-pending@example.test")
	reviewer := uint(17)
	profiles := []resellerdomain.Profile{
		{UserID: owner.ID, Status: resellerdomain.ProfileStatusActive, MaxMarkupPercent: money.FromDecimal(decimal.NewFromInt(25)), SettlementStatus: resellerdomain.SettlementStatusFrozen, ReviewedBy: &reviewer},
		{UserID: other.ID, Status: resellerdomain.ProfileStatusActive, DefaultMarkupPercent: money.FromDecimal(decimal.NewFromInt(7))},
		{UserID: pending.ID, Status: resellerdomain.ProfileStatusPendingReview},
	}
	if err := db.Create(&profiles).Error; err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		userID uint
		value  string
		want   error
	}{
		{owner.ID, "25.01", resellercontract.ErrMarkupExceeded},
		{owner.ID, "-1", resellercontract.ErrDefaultMarkupInvalid},
		{owner.ID, "2.123", resellercontract.ErrDefaultMarkupInvalid},
		{owner.ID, "1e3", resellercontract.ErrDefaultMarkupInvalid},
		{owner.ID, "100000000", resellercontract.ErrDefaultMarkupInvalid},
		{pending.ID, "20", resellercontract.ErrProfileInactive},
		{pending.ID + 1, "20", resellercontract.ErrNotOpened},
	} {
		if _, err := svc.UpdateUserDefaultMarkup(tc.userID, tc.value); !errors.Is(err, tc.want) {
			t.Fatalf("user %d markup %q: got %v, want %v", tc.userID, tc.value, err, tc.want)
		}
	}

	profile, err := svc.UpdateUserDefaultMarkup(owner.ID, "25.00")
	if err != nil {
		t.Fatal(err)
	}
	if profile.DefaultMarkupPercent.String() != "25.00" || profile.MaxMarkupPercent.String() != "25.00" ||
		profile.SettlementStatus != resellerdomain.SettlementStatusFrozen || profile.ReviewedBy == nil || *profile.ReviewedBy != reviewer {
		t.Fatalf("unexpected updated profile: %+v", profile)
	}
	unit, _, err := resellerapplication.ResolveUnitAmount(profile, nil, nil, decimal.NewFromInt(100))
	if err != nil || !unit.Equal(decimal.NewFromInt(125)) {
		t.Fatalf("expected updated default to price at 125, got %s, %v", unit, err)
	}
	otherProfile, err := resellergormstore.New(db).GetProfileByUserID(other.ID)
	if err != nil || otherProfile.DefaultMarkupPercent.String() != "7.00" {
		t.Fatalf("other reseller was affected: %+v, %v", otherProfile, err)
	}
	if profile, err := svc.UpdateUserDefaultMarkup(other.ID, "42.75"); err != nil || profile.DefaultMarkupPercent.String() != "42.75" {
		t.Fatalf("zero cap should allow a positive markup: %+v, %v", profile, err)
	}
	if profile, err := svc.UpdateUserDefaultMarkup(owner.ID, "0"); err != nil || profile.DefaultMarkupPercent.String() != "0.00" {
		t.Fatalf("zero should reset markup: %+v, %v", profile, err)
	}
}

func TestResellerManagementApplyCreatesPendingAndReapplyRejected(t *testing.T) {
	db := openResellerManagementServiceTestDB(t)
	user := seedResellerManagementUser(t, db, "apply-reseller@example.test")
	svc := newResellerManagementServiceForTest(db)

	profile, err := svc.ApplyUserReseller(user.ID, ResellerApplyInput{Reason: "first application"})
	if err != nil {
		t.Fatalf("ApplyUserReseller failed: %v", err)
	}
	if profile.Status != resellerdomain.ProfileStatusPendingReview || profile.ApplyReason != "first application" {
		t.Fatalf("unexpected created profile: %+v", profile)
	}

	profile.Status = resellerdomain.ProfileStatusRejected
	profile.RejectReason = "missing info"
	reviewer := uint(7)
	now := time.Now()
	profile.ReviewedBy = &reviewer
	profile.ReviewedAt = &now
	if err := db.Save(profile).Error; err != nil {
		t.Fatalf("save rejected profile failed: %v", err)
	}

	reapplied, err := svc.ApplyUserReseller(user.ID, ResellerApplyInput{Reason: "second application"})
	if err != nil {
		t.Fatalf("reapply failed: %v", err)
	}
	if reapplied.Status != resellerdomain.ProfileStatusPendingReview || reapplied.ApplyReason != "second application" || reapplied.RejectReason != "" || reapplied.ReviewedBy != nil || reapplied.ReviewedAt != nil {
		t.Fatalf("unexpected reapplied profile: %+v", reapplied)
	}
}

func TestResellerManagementApplyDisabledConfigRejects(t *testing.T) {
	db := openResellerManagementServiceTestDB(t)
	user := seedResellerManagementUser(t, db, "apply-disabled@example.test")
	svc := NewResellerManagementService(resellergormstore.New(db), config.ResellerConfig{Enabled: false, SelfApplyEnabled: true})

	_, err := svc.ApplyUserReseller(user.ID, ResellerApplyInput{Reason: "want access"})
	if !errors.Is(err, ErrResellerApplyDisabled) {
		t.Fatalf("expected ErrResellerApplyDisabled, got %v", err)
	}
}

func TestResellerManagementApproveActivatesProfileWithoutAutoSubdomain(t *testing.T) {
	db := openResellerManagementServiceTestDB(t)
	user := seedResellerManagementUser(t, db, "approve-reseller@example.test")
	svc := newResellerManagementServiceForTest(db)
	profile, err := svc.ApplyUserReseller(user.ID, ResellerApplyInput{Reason: "approve me"})
	if err != nil {
		t.Fatalf("apply failed: %v", err)
	}

	approved, err := svc.ApproveProfile(context.Background(), 9, profile.ID, ResellerApproveInput{
		DefaultMarkupPercent: decimal.NewFromInt(12),
		MaxMarkupPercent:     decimal.NewFromInt(45),
	})
	if err != nil {
		t.Fatalf("ApproveProfile failed: %v", err)
	}
	if approved.Profile.Status != resellerdomain.ProfileStatusActive || approved.Profile.ReviewedBy == nil || *approved.Profile.ReviewedBy != 9 {
		t.Fatalf("unexpected approved profile: %+v", approved.Profile)
	}
	if approved.SystemDomain != nil {
		t.Fatalf("expected approval to skip automatic system domain, got %+v", approved.SystemDomain)
	}
	var count int64
	if err := db.Model(&resellerdomain.Domain{}).Where("reseller_id = ?", profile.ID).Count(&count).Error; err != nil {
		t.Fatalf("count domains failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected no domains after approval, got %d", count)
	}
}

func TestResellerManagementRejectsDefaultMarkupAboveMaxMarkup(t *testing.T) {
	db := openResellerManagementServiceTestDB(t)
	user := seedResellerManagementUser(t, db, "markup-limit@example.test")
	svc := newResellerManagementServiceForTest(db)
	profile, err := svc.ApplyUserReseller(user.ID, ResellerApplyInput{Reason: "approve me"})
	if err != nil {
		t.Fatalf("apply failed: %v", err)
	}

	_, err = svc.ApproveProfile(context.Background(), 9, profile.ID, ResellerApproveInput{
		DefaultMarkupPercent: decimal.NewFromInt(30),
		MaxMarkupPercent:     decimal.NewFromInt(10),
	})
	if !errors.Is(err, ErrResellerProfileStatusInvalid) {
		t.Fatalf("expected ErrResellerProfileStatusInvalid on approve, got %v", err)
	}

	approved, err := svc.ApproveProfile(context.Background(), 9, profile.ID, ResellerApproveInput{
		DefaultMarkupPercent: decimal.NewFromInt(10),
		MaxMarkupPercent:     decimal.NewFromInt(30),
	})
	if err != nil {
		t.Fatalf("approve valid profile failed: %v", err)
	}
	_, err = svc.UpdateProfileOperationalConfig(9, approved.Profile.ID, ResellerProfileUpdateInput{
		DefaultMarkupPercent: decimal.NewFromInt(40),
		MaxMarkupPercent:     decimal.NewFromInt(30),
		SettlementStatus:     resellerdomain.SettlementStatusNormal,
	})
	if !errors.Is(err, ErrResellerProfileStatusInvalid) {
		t.Fatalf("expected ErrResellerProfileStatusInvalid on update, got %v", err)
	}
}

func TestResellerManagementAssignSystemSubdomainCreatesAndEditsReadableDomain(t *testing.T) {
	db := openResellerManagementServiceTestDB(t)
	user := seedResellerManagementUser(t, db, "assign-subdomain@example.test")
	svc := newResellerManagementServiceForTest(db)
	profile, err := svc.ApplyUserReseller(user.ID, ResellerApplyInput{Reason: "approve me"})
	if err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	if _, err := svc.ApproveProfile(context.Background(), 9, profile.ID, ResellerApproveInput{}); err != nil {
		t.Fatalf("approve profile failed: %v", err)
	}

	created, err := svc.AssignSystemSubdomain(context.Background(), 9, profile.ID, ResellerSystemDomainInput{Subdomain: "Hello"})
	if err != nil {
		t.Fatalf("AssignSystemSubdomain create failed: %v", err)
	}
	if created.Domain != "hello.shop.example.test" || created.Type != resellerdomain.DomainTypeSubdomain || created.Status != resellerdomain.DomainStatusActive || created.VerificationStatus != resellerdomain.DomainVerificationVerified || !created.IsPrimary || created.VerifiedAt == nil {
		t.Fatalf("unexpected created system domain: %+v", created)
	}

	updated, err := svc.AssignSystemSubdomain(context.Background(), 9, profile.ID, ResellerSystemDomainInput{Subdomain: "brand.shop.example.test"})
	if err != nil {
		t.Fatalf("AssignSystemSubdomain update failed: %v", err)
	}
	if updated.ID != created.ID || updated.Domain != "brand.shop.example.test" || !updated.IsPrimary {
		t.Fatalf("unexpected updated system domain: created=%+v updated=%+v", created, updated)
	}
	var domains []resellerdomain.Domain
	if err := db.Where("reseller_id = ? AND type = ?", profile.ID, resellerdomain.DomainTypeSubdomain).Find(&domains).Error; err != nil {
		t.Fatalf("list system domains failed: %v", err)
	}
	if len(domains) != 1 {
		t.Fatalf("expected one editable system domain, got %+v", domains)
	}
}

func TestResellerManagementSubmitCustomDomainRequiresActiveProfile(t *testing.T) {
	db := openResellerManagementServiceTestDB(t)
	user := seedResellerManagementUser(t, db, "custom-domain@example.test")
	svc := newResellerManagementServiceForTest(db)
	if _, err := svc.ApplyUserReseller(user.ID, ResellerApplyInput{Reason: "pending"}); err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	_, err := svc.SubmitUserCustomDomain(user.ID, "shop.customer.example")
	if !errors.Is(err, ErrResellerProfileInactive) {
		t.Fatalf("expected ErrResellerProfileInactive, got %v", err)
	}
}

func TestResellerManagementSubmitAndApproveCustomDomain(t *testing.T) {
	db := openResellerManagementServiceTestDB(t)
	user := seedResellerManagementUser(t, db, "domain-approve@example.test")
	svc := newResellerManagementServiceForTest(db)
	profile, err := svc.ApplyUserReseller(user.ID, ResellerApplyInput{Reason: "approve me"})
	if err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	if _, err := svc.ApproveProfile(context.Background(), 9, profile.ID, ResellerApproveInput{}); err != nil {
		t.Fatalf("approve profile failed: %v", err)
	}

	domain, err := svc.SubmitUserCustomDomain(user.ID, "Shop.Customer.Example:443")
	if err != nil {
		t.Fatalf("SubmitUserCustomDomain failed: %v", err)
	}
	if domain.Domain != "shop.customer.example" || domain.Type != resellerdomain.DomainTypeCustom || domain.VerificationStatus != resellerdomain.DomainVerificationPending || domain.Status != resellerdomain.DomainStatusPendingReview || domain.VerificationToken != "" {
		t.Fatalf("unexpected submitted domain: %+v", domain)
	}

	approved, err := svc.ApproveDomain(context.Background(), 9, domain.ID)
	if err != nil {
		t.Fatalf("ApproveDomain failed: %v", err)
	}
	if approved.Status != resellerdomain.DomainStatusActive || approved.VerificationStatus != resellerdomain.DomainVerificationVerified || approved.VerifiedAt == nil {
		t.Fatalf("unexpected approved domain: %+v", approved)
	}
}

func TestResellerManagementDisablePrimaryDomainPromotesNextActiveVerifiedDomain(t *testing.T) {
	db := openResellerManagementServiceTestDB(t)
	user := seedResellerManagementUser(t, db, "disable-primary@example.test")
	svc := newResellerManagementServiceForTest(db)
	profile, err := svc.ApplyUserReseller(user.ID, ResellerApplyInput{Reason: "approve me"})
	if err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	approved, err := svc.ApproveProfile(context.Background(), 9, profile.ID, ResellerApproveInput{})
	if err != nil {
		t.Fatalf("approve profile failed: %v", err)
	}
	now := time.Now()
	primary := resellerdomain.Domain{
		ResellerID:         approved.Profile.ID,
		Domain:             "primary.shop.example.test",
		Type:               resellerdomain.DomainTypeSubdomain,
		Status:             resellerdomain.DomainStatusActive,
		VerificationStatus: resellerdomain.DomainVerificationVerified,
		IsPrimary:          true,
		VerifiedAt:         &now,
	}
	secondary := resellerdomain.Domain{
		ResellerID:         approved.Profile.ID,
		Domain:             "secondary.shop.example.test",
		Type:               resellerdomain.DomainTypeSubdomain,
		Status:             resellerdomain.DomainStatusActive,
		VerificationStatus: resellerdomain.DomainVerificationVerified,
		IsPrimary:          false,
		VerifiedAt:         &now,
	}
	if err := db.Create(&primary).Error; err != nil {
		t.Fatalf("create primary domain failed: %v", err)
	}
	if err := db.Create(&secondary).Error; err != nil {
		t.Fatalf("create secondary domain failed: %v", err)
	}

	disabled, err := svc.DisableDomain(context.Background(), 9, primary.ID)
	if err != nil {
		t.Fatalf("disable primary domain failed: %v", err)
	}
	if disabled.IsPrimary {
		t.Fatalf("disabled domain should not remain primary: %+v", disabled)
	}
	var loadedSecondary resellerdomain.Domain
	if err := db.First(&loadedSecondary, secondary.ID).Error; err != nil {
		t.Fatalf("load secondary domain failed: %v", err)
	}
	if !loadedSecondary.IsPrimary {
		t.Fatalf("expected active verified secondary domain to become primary: %+v", loadedSecondary)
	}
}
