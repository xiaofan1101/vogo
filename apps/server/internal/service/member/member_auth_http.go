package member

import (
	"context"
	"net/url"
	"strings"
)

// ValidateHTTPBoundary is shared by public controllers; tenant headers never select an identity domain.
func (s *MemberAuthService) ValidateHTTPBoundary(ctx context.Context, origin string, central, write bool) error {
	if central {
		expected, err := memberLoginOrigin(ctx)
		if err != nil {
			return err
		}
		u, _ := url.Parse(expected)
		if !strings.EqualFold(memberRequestHost(ctx), u.Host) || (write && origin != expected) {
			return memberAuthError("member_auth.invalid_member_origin")
		}
		return nil
	}
	tenant, err := memberPublicTenant(ctx)
	if err != nil {
		return err
	}
	if write {
		return memberValidateOrigin(ctx, origin, tenant)
	}
	return nil
}

func (s *MemberAuthService) JSAPICode(ctx context.Context, entry, code, browser string) (string, error) {
	cfg, state, err := s.JSAPIEntry(ctx, entry, browser)
	if err != nil {
		return "", err
	}
	loc, err := memberGetRoute(ctx, "entry", entry)
	if err != nil {
		return "", err
	}
	// The application reference is resolved from the stored flow, never from the browser.
	return s.exchangeFlow(ctx, loc, cfg.Provider, 0, "started", state, code, browser)
}

func (s *MemberAuthService) ValidateMemberSite(ctx context.Context, tenant string) error {
	current, err := memberPublicTenant(ctx)
	if err != nil {
		return err
	}
	if current != tenant {
		return memberAuthError("member_auth.invalid_member_origin")
	}
	return nil
}
