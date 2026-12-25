package auth

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// ListPendingInvites returns unused invite tokens, optionally filtered by email.
func (s *Service) ListPendingInvites(ctx context.Context, email string) ([]InviteView, error) {
	invites, err := s.store.ListPendingInvites(ctx, strings.TrimSpace(strings.ToLower(email)))
	if err != nil {
		return nil, fmt.Errorf("list invites: %w", err)
	}

	return inviteViews(invites, time.Now().UTC()), nil
}

// ListUserInvites returns every invite token for a user, newest first.
func (s *Service) ListUserInvites(ctx context.Context, userID string) ([]InviteView, error) {
	_, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}

	invites, err := s.store.ListInviteTokensByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list user invites: %w", err)
	}

	return inviteViews(invites, time.Now().UTC()), nil
}

// DefaultInviteTTL returns configured invite TTL in hours (from runtime env config).
func (s *Service) DefaultInviteTTL() int {
	return s.config.InviteTTLHours
}

// ResendInvite emails a new invite and leaves earlier unused invites unchanged.
func (s *Service) ResendInvite(
	ctx context.Context,
	tokenID, invitedBy string,
	expiresIn time.Duration,
) error {
	token, err := s.store.GetAuthTokenByID(ctx, tokenID)
	if err != nil {
		return fmt.Errorf("load invite token: %w", err)
	}
	if token.Purpose != TokenPurposeInvite {
		return ErrInvalidToken
	}

	if expiresIn <= 0 {
		expiresIn = s.inviteTTL()
	}

	return s.CreateInvite(ctx, token.Email, token.Role, invitedBy, expiresIn)
}

// ResendUserInvite emails a new invite for an invited stub user.
func (s *Service) ResendUserInvite(
	ctx context.Context,
	userID, invitedBy string,
	expiresIn time.Duration,
) error {
	user, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("get user: %w", err)
	}
	if user.Enabled || user.Role == RoleTV {
		return ErrInvalidToken
	}

	pending, err := s.store.ListPendingInvites(ctx, user.Email)
	if err != nil {
		return fmt.Errorf("list pending invites: %w", err)
	}
	if len(pending) == 0 {
		return ErrInvalidToken
	}

	role := pending[0].Role
	if role == "" {
		role = user.Role
	}
	if expiresIn <= 0 {
		expiresIn = s.inviteTTL()
	}

	return s.CreateInvite(ctx, user.Email, role, invitedBy, expiresIn)
}

// RevokeInvite deletes a pending invite so its link can no longer be accepted.
func (s *Service) RevokeInvite(ctx context.Context, tokenID string) error {
	return s.expireInvite(ctx, "", tokenID)
}

// ExpireUserInvite deletes one pending invite that belongs to userID.
func (s *Service) ExpireUserInvite(ctx context.Context, userID, tokenID string) error {
	return s.expireInvite(ctx, userID, tokenID)
}

func (s *Service) expireInvite(ctx context.Context, userID, tokenID string) error {
	token, err := s.store.GetAuthTokenByID(ctx, tokenID)
	if err != nil {
		return ErrInvalidToken
	}
	if token.Purpose != TokenPurposeInvite {
		return ErrInvalidToken
	}
	if userID != "" && token.UserID != userID {
		return ErrInvalidToken
	}
	if token.UsedAt != nil {
		return ErrInvalidToken
	}
	if time.Now().UTC().After(token.ExpiresAt) {
		return ErrInvalidToken
	}

	err = s.store.DeleteAuthToken(ctx, token.ID)
	if err != nil {
		return fmt.Errorf("delete invite token: %w", err)
	}

	return nil
}

func inviteViews(invites []Token, now time.Time) []InviteView {
	views := make([]InviteView, 0, len(invites))
	for _, invite := range invites {
		views = append(views, inviteViewFromToken(invite, now))
	}

	return views
}

func inviteViewFromToken(invite Token, now time.Time) InviteView {
	used := invite.UsedAt != nil
	expired := !used && now.After(invite.ExpiresAt)
	status := InviteStatusPending
	if used {
		status = InviteStatusUsed
	} else if expired {
		status = InviteStatusExpired
	}

	return InviteView{
		ID:        invite.ID,
		Email:     invite.Email,
		Role:      invite.Role,
		ExpiresAt: invite.ExpiresAt,
		CreatedAt: invite.CreatedAt,
		Expired:   expired,
		Used:      used,
		Status:    status,
	}
}

func expiredInviteForResend(pending []Token) *Token {
	now := time.Now().UTC()
	var expired *Token
	for i := range pending {
		invite := pending[i]
		if !now.After(invite.ExpiresAt) {
			return nil
		}
		if expired == nil {
			expired = &pending[i]
		}
	}

	return expired
}
