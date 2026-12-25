package auth_test

import (
	"context"
	"errors"
	"sudoStream/internal/auth"
	"testing"
	"time"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestAuthInvites_UserDetailStackExpireAndAccept(t *testing.T) {
	allure.Test(t, "user invite list stacks resend, expire deletes, and accept consumes siblings", func(a *allure.Context) {
		t := a.T()
		ctx := context.Background()
		service, sender := newAuthIntegration(ctx, t)

		err := service.CreateInvite(ctx, "stack@example.com", auth.RoleUser, "", time.Hour)
		if err != nil {
			t.Fatalf("create invite: %v", err)
		}
		firstToken := sender.lastToken(t)
		stub := findUserByEmail(ctx, t, service, "stack@example.com")

		listed, err := service.ListUserInvites(ctx, stub.ID)
		if err != nil || len(listed) != 1 || listed[0].Status != auth.InviteStatusPending {
			t.Fatalf("list user invites: %#v err=%v", listed, err)
		}

		sender.reset()
		err = service.ResendUserInvite(ctx, stub.ID, "", 0)
		if err != nil {
			t.Fatalf("resend user invite: %v", err)
		}
		secondToken := sender.lastToken(t)
		if secondToken == firstToken {
			t.Fatal("resend should issue a new invite token")
		}

		listed, err = service.ListUserInvites(ctx, stub.ID)
		if err != nil || len(listed) != 2 {
			t.Fatalf("expected 2 invites after resend, got %d (err=%v)", len(listed), err)
		}

		err = service.ExpireUserInvite(ctx, stub.ID, listed[1].ID)
		if err != nil {
			t.Fatalf("expire older invite: %v", err)
		}
		err = service.AcceptInvite(ctx, firstToken, testNewPassword)
		if !errors.Is(err, auth.ErrInvalidToken) {
			t.Fatalf("expired invite link should be rejected, got %v", err)
		}

		listed, err = service.ListUserInvites(ctx, stub.ID)
		if err != nil || len(listed) != 1 || listed[0].Status != auth.InviteStatusPending {
			t.Fatalf("expected remaining pending invite, got %#v err=%v", listed, err)
		}

		err = service.AcceptInvite(ctx, secondToken, testNewPassword)
		if err != nil {
			t.Fatalf("accept remaining invite: %v", err)
		}

		listed, err = service.ListUserInvites(ctx, stub.ID)
		if err != nil || len(listed) != 1 || listed[0].Status != auth.InviteStatusUsed {
			t.Fatalf("accepted invite should remain listed as used, got %#v err=%v", listed, err)
		}

		outcome, err := service.Login(ctx, "stack@example.com", testNewPassword, defaultSessionMeta())
		if err != nil || outcome.Status != "ok" {
			t.Fatalf("login after accept failed: status=%q err=%v", outcome.Status, err)
		}
	})
}

func TestAuthInvites_LoginResendOnlyWhenAllExpired(t *testing.T) {
	allure.Test(t, "pending invite login resends only when every unused invite is expired", func(a *allure.Context) {
		t := a.T()
		ctx := context.Background()
		service, sender := newAuthIntegration(ctx, t)

		err := service.CreateInvite(ctx, "mixed@example.com", auth.RoleUser, "", time.Millisecond)
		if err != nil {
			t.Fatalf("create short invite: %v", err)
		}
		time.Sleep(5 * time.Millisecond)

		stub := findUserByEmail(ctx, t, service, "mixed@example.com")
		err = service.ResendUserInvite(ctx, stub.ID, "", time.Hour)
		if err != nil {
			t.Fatalf("resend live invite: %v", err)
		}
		sender.reset()

		_, err = service.Login(ctx, "mixed@example.com", "any-password", defaultSessionMeta())
		if !errors.Is(err, auth.ErrInvitePending) {
			t.Fatalf("expected ErrInvitePending, got %v", err)
		}
		if len(sender.bodies) != 0 {
			t.Fatalf("live sibling invite should block auto-resend, got %d emails", len(sender.bodies))
		}
	})
}

func TestAuthInvites_ExpireRejectsDeletedLink(t *testing.T) {
	allure.Test(t, "expire deletes a pending invite and rejects the old link", func(a *allure.Context) {
		t := a.T()
		ctx := context.Background()
		service, sender := newAuthIntegration(ctx, t)

		err := service.CreateInvite(ctx, "expire-link@example.com", auth.RoleUser, "", time.Hour)
		if err != nil {
			t.Fatalf("create invite: %v", err)
		}
		raw := sender.lastToken(t)
		pending, err := service.ListPendingInvites(ctx, "expire-link@example.com")
		if err != nil || len(pending) != 1 {
			t.Fatalf("list pending: %d err=%v", len(pending), err)
		}

		err = service.RevokeInvite(ctx, pending[0].ID)
		if err != nil {
			t.Fatalf("expire invite: %v", err)
		}
		err = service.AcceptInvite(ctx, raw, testNewPassword)
		if !errors.Is(err, auth.ErrInvalidToken) {
			t.Fatalf("deleted invite link should be rejected, got %v", err)
		}
	})
}
