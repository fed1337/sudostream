package auth_test

import (
	"context"
	"errors"
	"sudoStream/internal/auth"
	"testing"

	"golang.org/x/crypto/bcrypt"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestPasswordLength_RejectsShortAndKeepsSpaces(t *testing.T) {
	t.Setenv("GIN_MODE", "test")

	allure.Test(t, "password shorter than 8 characters is rejected", func(a *allure.Context) {
		t := a.T()

		for _, password := range []string{"", "short", "паро"} {
			_, err := auth.HashPassword(password)
			if !errors.Is(err, auth.ErrPasswordTooShort) {
				t.Fatalf("password %q: err=%v want %v", password, err, auth.ErrPasswordTooShort)
			}
		}
	})

	allure.Test(t, "spaces count toward the 8 character minimum and are kept", func(a *allure.Context) {
		t := a.T()

		const password = "        "
		if len(password) != auth.MinPasswordLength {
			t.Fatalf("fixture length %d", len(password))
		}

		hash, err := auth.HashPassword(password)
		if err != nil {
			t.Fatalf("hash 8 spaces: %v", err)
		}

		err = bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
		if err != nil {
			t.Fatalf("stored password was not 8 spaces: %v", err)
		}

		_, err = auth.HashPassword("пароль12")
		if err != nil {
			t.Fatalf("8-character password: %v", err)
		}
	})
}

func TestPasswordPolicy_InviteResetLoginAndChange(t *testing.T) {
	ctx := context.Background()
	service, sender, store := newAuthIntegrationStore(ctx, t)

	allure.Test(t, "short invite password does not create a user or consume the token", func(a *allure.Context) {
		t := a.T()
		const email = "invite-short@example.com"

		err := service.CreateInvite(ctx, email, auth.RoleUser, "", 0)
		if err != nil {
			t.Fatalf("create invite: %v", err)
		}

		token := sender.lastToken(t)
		for _, password := range []string{"", "short"} {
			err = service.AcceptInvite(ctx, token, password)
			if !errors.Is(err, auth.ErrPasswordTooShort) {
				t.Fatalf("accept %q: err=%v want %v", password, err, auth.ErrPasswordTooShort)
			}
		}

		stub, _, err := store.GetUserByEmail(ctx, email)
		if err != nil {
			t.Fatalf("load invite stub: %v", err)
		}
		if stub.Enabled {
			t.Fatal("short invite password enabled the user")
		}

		_, err = service.Login(ctx, email, "        ", defaultSessionMeta())
		if err == nil {
			t.Fatal("login succeeded before a valid password was accepted")
		}

		const password = "        "
		err = service.AcceptInvite(ctx, token, password)
		if err != nil {
			t.Fatalf("accept 8 spaces: %v", err)
		}

		outcome, err := service.Login(ctx, email, password, defaultSessionMeta())
		if err != nil || outcome.AccessToken == "" {
			t.Fatalf("login with 8 spaces: err=%v", err)
		}

		_, err = service.Login(ctx, email, "", defaultSessionMeta())
		if !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("empty login: err=%v want %v", err, auth.ErrInvalidCredentials)
		}

		_, err = service.Login(ctx, email, "short", defaultSessionMeta())
		if !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("short login: err=%v want %v", err, auth.ErrInvalidCredentials)
		}
	})

	allure.Test(t, "stored empty password cannot log in", func(a *allure.Context) {
		t := a.T()

		member, err := service.CreateUser(ctx, auth.CreateUserInput{
			Email:    "empty-hash@example.com",
			Password: testAdminPassword,
			Role:     auth.RoleUser,
		})
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		emptyHash, err := bcrypt.GenerateFromPassword([]byte(""), bcrypt.MinCost)
		if err != nil {
			t.Fatalf("hash empty: %v", err)
		}

		err = store.UpdatePasswordHash(ctx, member.ID, string(emptyHash), false)
		if err != nil {
			t.Fatalf("plant empty hash: %v", err)
		}

		_, err = service.Login(ctx, member.Email, "", defaultSessionMeta())
		if !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("empty login against empty hash: err=%v", err)
		}
	})

	allure.Test(t, "short reset password does not consume the token", func(a *allure.Context) {
		t := a.T()

		_, err := service.CreateUser(ctx, auth.CreateUserInput{
			Email:    "reset-short@example.com",
			Password: testAdminPassword,
			Role:     auth.RoleUser,
		})
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		err = service.RequestPasswordReset(ctx, "reset-short@example.com")
		if err != nil {
			t.Fatalf("request reset: %v", err)
		}

		token := sender.lastToken(t)
		err = service.ResetPassword(ctx, token, "short")
		if !errors.Is(err, auth.ErrPasswordTooShort) {
			t.Fatalf("short reset: err=%v", err)
		}

		err = service.ResetPassword(ctx, token, testNewPassword)
		if err != nil {
			t.Fatalf("reset after short password: %v", err)
		}
	})

	allure.Test(t, "short new password is rejected and the current password still works", func(a *allure.Context) {
		t := a.T()

		member, err := service.CreateUser(ctx, auth.CreateUserInput{
			Email:    "change-short@example.com",
			Password: testAdminPassword,
			Role:     auth.RoleUser,
		})
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		_, _, _, err = service.ChangePassword(
			ctx,
			member.ID,
			testAdminPassword,
			"short",
			"",
			defaultSessionMeta(),
		)
		if !errors.Is(err, auth.ErrPasswordTooShort) {
			t.Fatalf("change to short: err=%v", err)
		}

		outcome, err := service.Login(ctx, member.Email, testAdminPassword, defaultSessionMeta())
		if err != nil || outcome.AccessToken == "" {
			t.Fatalf("login with original password: err=%v", err)
		}
	})

	allure.Test(t, "admin create rejects a short password and still rejects a missing email", func(a *allure.Context) {
		t := a.T()

		_, err := service.CreateUser(ctx, auth.CreateUserInput{
			Email:    "created-short@example.com",
			Password: "short",
			Role:     auth.RoleUser,
		})
		if !errors.Is(err, auth.ErrPasswordTooShort) {
			t.Fatalf("create short: err=%v", err)
		}

		_, err = service.CreateUser(ctx, auth.CreateUserInput{Email: "", Password: ""})
		if !errors.Is(err, auth.ErrMissingCredentials) {
			t.Fatalf("missing email: err=%v", err)
		}
	})
}
