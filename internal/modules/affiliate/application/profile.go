package application

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	affiliatedomain "github.com/dujiao-next/internal/modules/affiliate/domain"

	"github.com/dujiao-next/internal/constants"
)

// UpdateAffiliateProfileStatus 管理端更新返利用户状态
func (s *Service) UpdateAffiliateProfileStatus(profileID uint, rawStatus string) (*affiliatedomain.Profile, error) {
	if profileID == 0 || s.repo == nil {
		return nil, ErrNotFound
	}
	nextStatus := strings.TrimSpace(rawStatus)
	if nextStatus != constants.AffiliateProfileStatusActive && nextStatus != constants.AffiliateProfileStatusDisabled {
		return nil, ErrProfileStatusInvalid
	}

	profile, err := s.repo.GetProfileByID(profileID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, ErrNotFound
	}
	if profile.Status != constants.AffiliateProfileStatusActive && profile.Status != constants.AffiliateProfileStatusDisabled {
		return nil, ErrApplicationChanged
	}
	if strings.TrimSpace(profile.Status) == nextStatus {
		return profile, nil
	}
	if err := s.repo.UpdateProfileStatus(profileID, nextStatus, time.Now()); err != nil {
		return nil, err
	}
	return s.repo.GetProfileByID(profileID)
}

// BatchUpdateAffiliateProfileStatus 管理端批量更新返利用户状态
func (s *Service) BatchUpdateAffiliateProfileStatus(profileIDs []uint, rawStatus string) (int64, error) {
	if s.repo == nil {
		return 0, ErrNotFound
	}
	nextStatus := strings.TrimSpace(rawStatus)
	if nextStatus != constants.AffiliateProfileStatusActive && nextStatus != constants.AffiliateProfileStatusDisabled {
		return 0, ErrProfileStatusInvalid
	}
	normalizedIDs := normalizeAffiliateProfileIDs(profileIDs)
	if len(normalizedIDs) == 0 {
		return 0, nil
	}
	return s.repo.BatchUpdateProfileStatus(normalizedIDs, nextStatus, time.Now())
}

// OpenAffiliate 兼容原开通入口，提交后需管理员审核。旧渠道客户端允许不附说明。
func (s *Service) OpenAffiliate(userID uint, reason string) (*affiliatedomain.Profile, error) {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > 500 {
		return nil, ErrApplicationInvalid
	}
	if userID == 0 {
		return nil, ErrUserDisabled
	}
	if s.repo == nil || s.userRepo == nil {
		return nil, ErrNotFound
	}
	setting, err := s.settings.GetAffiliateSetting()
	if err != nil {
		return nil, err
	}
	if !setting.Enabled {
		return nil, ErrDisabled
	}

	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrNotFound
	}
	if strings.TrimSpace(user.Status) == constants.UserStatusDisabled {
		return nil, ErrUserDisabled
	}

	existing, err := s.repo.GetProfileByUserID(userID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		// 旧表要求推广码非空且唯一；申请期间只占位，真正的推广码在审核通过时生成。
		profile := &affiliatedomain.Profile{
			UserID: userID, AffiliateCode: fmt.Sprintf("pending:%d", userID),
			Status: constants.AffiliateProfileStatusPendingReview, ApplyReason: reason, ApplicationVersion: 1,
		}
		if err := s.repo.CreateProfile(profile); err != nil && !isUniqueViolation(err) {
			return nil, err
		}
	} else if existing.Status == constants.AffiliateProfileStatusRejected {
		updated, err := s.repo.ResubmitProfile(existing.ID, existing.ApplicationVersion, reason)
		if err != nil {
			return nil, err
		}
		if !updated {
			return nil, ErrApplicationChanged
		}
	} else if existing.Status == constants.AffiliateProfileStatusDisabled {
		return nil, ErrNotOpened
	}
	profile, err := s.repo.GetProfileByUserID(userID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, ErrNotFound
	}
	if profile.Status != constants.AffiliateProfileStatusActive {
		profile.AffiliateCode = ""
	}
	return profile, nil
}

// ReviewAffiliateApplication 只审核管理员看到的那一版申请。
func (s *Service) ReviewAffiliateApplication(adminID, profileID, version uint, status, reason string) error {
	if s.repo == nil || adminID == 0 || profileID == 0 || version == 0 {
		return ErrApplicationInvalid
	}
	reason = strings.TrimSpace(reason)
	switch status {
	case constants.AffiliateProfileStatusRejected:
		if reason == "" || utf8.RuneCountInString(reason) > 500 {
			return ErrApplicationInvalid
		}
	case constants.AffiliateProfileStatusActive:
		reason = ""
		profile, err := s.repo.GetProfileByID(profileID)
		if err != nil {
			return err
		}
		if profile == nil {
			return ErrNotFound
		}
		if profile.User.Status != constants.UserStatusActive {
			return ErrUserDisabled
		}
	default:
		return ErrProfileStatusInvalid
	}
	for range 8 {
		var code string
		if status == constants.AffiliateProfileStatusActive {
			var err error
			code, err = generateAffiliateCode()
			if err != nil {
				return err
			}
		}
		updated, err := s.repo.ReviewProfile(profileID, version, adminID, status, code, reason)
		if err != nil {
			if isUniqueViolation(err) {
				continue
			}
			return err
		}
		if !updated {
			return ErrApplicationChanged
		}
		return nil
	}
	return ErrCodeInvalid
}

func normalizeAffiliateProfileIDs(ids []uint) []uint {
	if len(ids) == 0 {
		return []uint{}
	}
	seen := make(map[uint]struct{}, len(ids))
	result := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

func generateAffiliateCode() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	var builder strings.Builder
	builder.Grow(affiliateCodeLength)
	max := big.NewInt(int64(len(alphabet)))
	for i := 0; i < affiliateCodeLength; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		builder.WriteByte(alphabet[n.Int64()])
	}
	return builder.String(), nil
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate")
}
