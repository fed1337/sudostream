package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sudoStream/internal/auth"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
	"github.com/gin-gonic/gin"
)

func TestAdmin_UserInvitesListResendExpire(t *testing.T) {
	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	allure.Test(t, "admin lists, resends, and expires invites on the user", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)
		ctx := context.Background()

		mail := &captureSender{}
		router := newAuthTestRouterWithMail(t, mail)
		adminToken := adminAccessToken(ctx, t, router)

		inviteBody := []byte(`{"email":"user-invites@hpserver.lan","role":"user"}`)
		inviteRecorder := httptest.NewRecorder()
		inviteRequest := httptest.NewRequestWithContext(
			ctx,
			http.MethodPost,
			"/api/admin/invites",
			bytes.NewReader(inviteBody),
		)
		inviteRequest.Header.Set("Content-Type", "application/json")
		setBearerAuth(inviteRequest, adminToken)
		router.ServeHTTP(inviteRecorder, inviteRequest)
		if inviteRecorder.Code != http.StatusNoContent {
			t.Fatalf("create invite: %d %s", inviteRecorder.Code, inviteRecorder.Body.String())
		}
		firstToken := extractTokenFromEmail(mail.lastBody)

		userID := invitedUserIDByEmail(ctx, t, router, adminToken, "user-invites@hpserver.lan")

		listRecorder := httptest.NewRecorder()
		listRequest := httptest.NewRequestWithContext(
			ctx,
			http.MethodGet,
			"/api/admin/users/"+userID+"/invites",
			nil,
		)
		setBearerAuth(listRequest, adminToken)
		router.ServeHTTP(listRecorder, listRequest)
		if listRecorder.Code != http.StatusOK {
			t.Fatalf("list user invites: %d %s", listRecorder.Code, listRecorder.Body.String())
		}

		var listed struct {
			Invites []auth.InviteView `json:"invites"`
		}
		err := json.NewDecoder(listRecorder.Body).Decode(&listed)
		if err != nil {
			t.Fatalf("decode user invites: %v", err)
		}
		if len(listed.Invites) != 1 || listed.Invites[0].Status != auth.InviteStatusPending {
			t.Fatalf("expected one pending invite, got %#v", listed.Invites)
		}
		olderID := listed.Invites[0].ID

		resendRecorder := httptest.NewRecorder()
		resendRequest := httptest.NewRequestWithContext(
			ctx,
			http.MethodPost,
			"/api/admin/users/"+userID+"/invites",
			nil,
		)
		setBearerAuth(resendRequest, adminToken)
		router.ServeHTTP(resendRecorder, resendRequest)
		if resendRecorder.Code != http.StatusNoContent {
			t.Fatalf("resend user invite: %d %s", resendRecorder.Code, resendRecorder.Body.String())
		}
		secondToken := extractTokenFromEmail(mail.lastBody)
		if secondToken == "" || secondToken == firstToken {
			t.Fatal("expected a new invite token after resend")
		}

		listAfterResend := httptest.NewRecorder()
		listAfterResendRequest := httptest.NewRequestWithContext(
			ctx,
			http.MethodGet,
			"/api/admin/users/"+userID+"/invites",
			nil,
		)
		setBearerAuth(listAfterResendRequest, adminToken)
		router.ServeHTTP(listAfterResend, listAfterResendRequest)
		err = json.NewDecoder(listAfterResend.Body).Decode(&listed)
		if err != nil {
			t.Fatalf("decode invites after resend: %v", err)
		}
		if len(listed.Invites) != 2 {
			t.Fatalf("expected two invites after resend, got %d", len(listed.Invites))
		}

		expireRecorder := httptest.NewRecorder()
		expireRequest := httptest.NewRequestWithContext(
			ctx,
			http.MethodDelete,
			"/api/admin/users/"+userID+"/invites/"+olderID,
			nil,
		)
		setBearerAuth(expireRequest, adminToken)
		router.ServeHTTP(expireRecorder, expireRequest)
		if expireRecorder.Code != http.StatusNoContent {
			t.Fatalf("expire invite: %d %s", expireRecorder.Code, expireRecorder.Body.String())
		}

		acceptExpired := httptest.NewRecorder()
		acceptExpiredRequest := httptest.NewRequestWithContext(
			ctx,
			http.MethodPost,
			"/api/auth/accept-invite",
			bytes.NewReader([]byte(`{"token":"`+firstToken+`","password":"secret-pass"}`)),
		)
		acceptExpiredRequest.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(acceptExpired, acceptExpiredRequest)
		if acceptExpired.Code != http.StatusBadRequest {
			t.Fatalf("accept expired invite: %d %s", acceptExpired.Code, acceptExpired.Body.String())
		}

		acceptLive := httptest.NewRecorder()
		acceptLiveRequest := httptest.NewRequestWithContext(
			ctx,
			http.MethodPost,
			"/api/auth/accept-invite",
			bytes.NewReader([]byte(`{"token":"`+secondToken+`","password":"secret-pass"}`)),
		)
		acceptLiveRequest.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(acceptLive, acceptLiveRequest)
		if acceptLive.Code != http.StatusNoContent {
			t.Fatalf("accept remaining invite: %d %s", acceptLive.Code, acceptLive.Body.String())
		}

		missingList := httptest.NewRecorder()
		missingListRequest := httptest.NewRequestWithContext(
			ctx,
			http.MethodGet,
			"/api/admin/users/00000000-0000-0000-0000-000000000099/invites",
			nil,
		)
		setBearerAuth(missingListRequest, adminToken)
		router.ServeHTTP(missingList, missingListRequest)
		if missingList.Code != http.StatusNotFound {
			t.Fatalf("list missing user invites: %d", missingList.Code)
		}

		badExpire := httptest.NewRecorder()
		badExpireRequest := httptest.NewRequestWithContext(
			ctx,
			http.MethodDelete,
			"/api/admin/users/"+userID+"/invites/00000000-0000-0000-0000-000000000098",
			nil,
		)
		setBearerAuth(badExpireRequest, adminToken)
		router.ServeHTTP(badExpire, badExpireRequest)
		if badExpire.Code != http.StatusBadRequest {
			t.Fatalf("expire missing invite: %d", badExpire.Code)
		}

		resendActive := httptest.NewRecorder()
		resendActiveRequest := httptest.NewRequestWithContext(
			ctx,
			http.MethodPost,
			"/api/admin/users/"+userID+"/invites",
			nil,
		)
		setBearerAuth(resendActiveRequest, adminToken)
		router.ServeHTTP(resendActive, resendActiveRequest)
		if resendActive.Code != http.StatusBadRequest {
			t.Fatalf("resend invite for active user: %d", resendActive.Code)
		}
	})
}

func invitedUserIDByEmail(
	ctx context.Context,
	t *testing.T,
	router *gin.Engine,
	adminToken, email string,
) string {
	t.Helper()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/admin/users", nil)
	setBearerAuth(request, adminToken)
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("list users: %d", recorder.Code)
	}

	var usersResponse struct {
		Users []auth.AdminUser `json:"users"`
	}
	err := json.NewDecoder(recorder.Body).Decode(&usersResponse)
	if err != nil {
		t.Fatalf("decode users: %v", err)
	}
	for _, user := range usersResponse.Users {
		if user.Email == email {
			return user.ID
		}
	}

	t.Fatalf("invited user %q not found", email)

	return ""
}
