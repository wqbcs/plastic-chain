package errcode

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSentinelErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		sentinel   error
		wantEquals bool
	}{
		{"ErrNotFound", ErrNotFound, errors.New("resource not found"), true},
		{"ErrInvalidCredentials", ErrInvalidCredentials, errors.New("invalid username or password"), true},
		{"ErrTokenInvalid", ErrTokenInvalid, errors.New("invalid or expired token"), true},
		{"ErrInvalidParam", ErrInvalidParam, errors.New("invalid parameter"), true},
		{"ErrAIService", ErrAIService, errors.New("AI service error"), true},
		{"ErrVerifyCodeExpired", ErrVerifyCodeExpired, errors.New("verification code expired"), true},
		{"ErrOrderAlreadyVerified", ErrOrderAlreadyVerified, errors.New("order already verified"), true},
		{"ErrVerifyCodeInvalid", ErrVerifyCodeInvalid, errors.New("verification code invalid"), true},
		{"ErrAlreadyInTeam", ErrAlreadyInTeam, errors.New("user already belongs to a team"), true},
		{"ErrNotInTeam", ErrNotInTeam, errors.New("user not in any team"), true},
		{"ErrTeamInviteCodeTaken", ErrTeamInviteCodeTaken, errors.New("team invite code already taken"), true},
		{"ErrOrgNotFound", ErrOrgNotFound, errors.New("organization not found"), true},
		{"ErrContestNotFound", ErrContestNotFound, errors.New("contest template not found"), true},
		{"ErrContestOrgTaken", ErrContestOrgTaken, errors.New("contest organization binding already exists"), true},
		{"ErrBatchNotFound", ErrBatchNotFound, errors.New("production batch not found"), true},
		{"ErrBatchInvalidTransition", ErrBatchInvalidTransition, errors.New("invalid batch status transition"), true},
		{"ErrCertNotFound", ErrCertNotFound, errors.New("certificate not found"), true},
		{"ErrApiKeyInvalid", ErrApiKeyInvalid, errors.New("invalid or missing api key"), true},
		{"ErrShopNotBound", ErrShopNotBound, errors.New("operator not bound to a processing shop"), true},
		{"ErrNoAvailableRecoveryPoint", ErrNoAvailableRecoveryPoint, errors.New("no available recovery point near origin"), true},
		{"ErrForbiddenAccess", ErrForbiddenAccess, errors.New("forbidden access"), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.sentinel.Error(), tt.err.Error())
		})
	}
}

func TestGetMessage(t *testing.T) {
	tests := []struct {
		code     int
		expected string
	}{
		{Success, "success"},
		{NotFound, "resource not found"},
		{LowConfidence, "recognition confidence too low, manual review needed"},
		{InsufficientStock, "insufficient stock"},
		{InsufficientPoints, "insufficient points"},
		{PickupExpired, "pickup code expired"},
		{MissingToken, "authentication required"},
		{TokenExpired, "token expired, please refresh"},
		{TokenInvalid, "invalid token signature"},
		{RefreshTokenInvalid, "invalid refresh token"},
		{AccountFrozen, "account is frozen"},
		{InvalidCredentials, "invalid username or password"},
		{ForbiddenAccess, "access forbidden"},
		{NoPermission, "permission denied"},
		{NotAdmin, "admin access required"},
		{ManagerScopeLimit, "can only view own recovery point data"},
		{BadRequestParam, "bad request parameter"},
		{MissingParam, "missing required parameter"},
		{InviteCodeInvalid, "invite code is invalid or expired"},
		{InviteSelf, "cannot use your own invite code"},
		{VerifyCodeExpired, "verification code has expired, please resubmit"},
		{OrderAlreadyVerified, "order has already been verified or rejected"},
		{VerifyCodeInvalid, "verification code is invalid"},
		{BatchNotFound, "production batch not found"},
		{BatchInvalidTransition, "invalid batch status transition"},
		{CertNotFound, "certificate not found"},
		{ShopNotBound, "operator not bound to a processing shop"},
		{NoAvailableRecoveryPoint, "附近暂无可接收点"},
		{APIKeyInvalid, "invalid or missing api key"},
		{DatabaseError, "database error"},
		{AIServiceError, "AI service error"},
		{QueueError, "message queue error"},
	}

	for _, tt := range tests {
		t.Run(string(rune(tt.code)), func(t *testing.T) {
			assert.Equal(t, tt.expected, GetMessage(tt.code))
		})
	}
}

func TestGetMessage_UnknownCode(t *testing.T) {
	assert.Equal(t, "unknown error", GetMessage(9999))
	assert.Equal(t, "unknown error", GetMessage(-1))
}

func TestErrorCodes_AreDistinct(t *testing.T) {
	codes := map[int]bool{}
	allCodes := []int{
		Success, NotFound, LowConfidence, InsufficientStock, InsufficientPoints, PickupExpired,
		MissingToken, TokenExpired, TokenInvalid, RefreshTokenInvalid, AccountFrozen, InvalidCredentials, ForbiddenAccess, APIKeyInvalid,
		NoPermission, NotAdmin, ManagerScopeLimit,
		BadRequestParam, MissingParam, InviteCodeInvalid, InviteSelf,
		VerifyCodeExpired, OrderAlreadyVerified, VerifyCodeInvalid,
		BatchNotFound, BatchInvalidTransition, CertNotFound, ShopNotBound, NoAvailableRecoveryPoint,
		DatabaseError, AIServiceError, QueueError,
	}
	for _, c := range allCodes {
		if codes[c] {
			t.Fatalf("duplicate error code: %d", c)
		}
		codes[c] = true
	}
}
