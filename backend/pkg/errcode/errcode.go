package errcode

import "errors"

// Sentinel errors used by the service and repository layers for sentinel
// comparisons (err == errcode.ErrNotFound). These mirror the integer codes
// above but are suitable for use as Go error values.
var (
	// ErrNotFound indicates the requested resource does not exist.
	ErrNotFound = errors.New("resource not found")
	// ErrInvalidCredentials indicates supplied credentials were wrong.
	ErrInvalidCredentials = errors.New("invalid username or password")
	// ErrTokenInvalid indicates a token was malformed, expired, of the wrong
	// type, or failed refresh-token rotation / reuse checks.
	ErrTokenInvalid = errors.New("invalid or expired token")
	// ErrInvalidParam indicates a required parameter was missing or malformed.
	ErrInvalidParam = errors.New("invalid parameter")
	// ErrInviteCodeInvalid indicates a supplied invite code does not resolve to a user.
	ErrInviteCodeInvalid = errors.New("invite code is invalid")
	// ErrInviteSelf indicates a user attempted to use their own invite code.
	ErrInviteSelf = errors.New("cannot use your own invite code")
	// ErrAIService indicates the AI material-recognition service was
	// unreachable or returned a failure; mirrors the AIServiceError code.
	ErrAIService = errors.New("AI service error")

	// ErrVerifyCodeExpired indicates the order's verification code is past its
	// expiry window (FE-1 verify state machine).
	ErrVerifyCodeExpired = errors.New("verification code expired")
	// ErrOrderAlreadyVerified indicates the order has already been verified or
	// rejected (FE-1 idempotency / state guard).
	ErrOrderAlreadyVerified = errors.New("order already verified")
	// ErrVerifyCodeInvalid indicates the supplied verification code does not
	// resolve to any pending order.
	ErrVerifyCodeInvalid = errors.New("verification code invalid")

	// ErrAlreadyInTeam indicates the user is already a member of a team.
	ErrAlreadyInTeam = errors.New("user already belongs to a team")
	// ErrNotInTeam indicates the user does not belong to any team.
	ErrNotInTeam = errors.New("user not in any team")
	// ErrTeamInviteCodeTaken indicates the supplied team invite code is already used.
	ErrTeamInviteCodeTaken = errors.New("team invite code already taken")

	// ErrOrgNotFound indicates the requested organization does not exist (SP-3).
	ErrOrgNotFound = errors.New("organization not found")
	// ErrContestNotFound indicates the requested contest template does not exist (SP-5).
	ErrContestNotFound = errors.New("contest template not found")
	// ErrContestOrgTaken indicates a contest↔organization binding already exists (SP-5).
	ErrContestOrgTaken = errors.New("contest organization binding already exists")

	// ErrBatchNotFound indicates the requested production batch does not exist (R12 第三波 FE-2).
	ErrBatchNotFound = errors.New("production batch not found")
	// ErrBatchInvalidTransition indicates a forbidden batch state-machine move (R12 第三波 FE-2).
	ErrBatchInvalidTransition = errors.New("invalid batch status transition")
	// ErrCertNotFound indicates the requested certificate record does not exist (R12 第三波 FE-5).
	ErrCertNotFound = errors.New("certificate not found")
	// ErrApiKeyInvalid indicates a missing/invalid X-Api-Key on the carbon public endpoint (R12 第三波 FE-5).
	ErrApiKeyInvalid = errors.New("invalid or missing api key")
	// ErrShopNotBound indicates an operator has no shop.operator.<id> SysConfig binding (R12 第三波 FE-2).
	ErrShopNotBound = errors.New("operator not bound to a processing shop")
	// ErrNoAvailableRecoveryPoint indicates no capacity-available recovery point
	// was found near the submit origin (R12 FE-4). The order is NOT created.
	ErrNoAvailableRecoveryPoint = errors.New("no available recovery point near origin")
	// ErrForbiddenAccess indicates the caller lacks permission for the action (e.g. non-captain issuing a TEAM cert).
	ErrForbiddenAccess = errors.New("forbidden access")
	// ErrRecoveryPointNotFound indicates the client declared a recovery_point_id
	// that does not exist (S8). Deliberately a hard rejection rather than a
	// silent downgrade to "unattributed": recovery_point_id carries no foreign
	// key in the schema, so accepting an arbitrary client-supplied integer lets
	// a caller inject coverage into any point — including one never visited.
	ErrRecoveryPointNotFound = errors.New("recovery point not found")
)

// Error codes following the convention:
// 0 = success
// 1xxx = business errors
// 2xxx = auth errors
// 3xxx = permission errors
// 4xxx = parameter errors
// 5xxx = system errors

const (
	Success            = 0
	NotFound           = 1001
	LowConfidence      = 1002
	InsufficientStock  = 1003
	InsufficientPoints = 1004
	PickupExpired      = 1005

	// Auth errors
	MissingToken        = 2001
	TokenExpired        = 2002
	TokenInvalid        = 2003
	RefreshTokenInvalid = 2004
	AccountFrozen       = 2005
	InvalidCredentials  = 2006 // New: for invalid username/password
	ForbiddenAccess     = 2007 // New: permission denied after auth
	APIKeyInvalid       = 2008 // New: missing/invalid X-Api-Key on carbon public endpoint
	ShareTokenInvalid   = 2009 // New: missing/invalid/expired share token on consumer carbon endpoint

	// Permission errors
	NoPermission      = 3001
	NotAdmin          = 3002
	ManagerScopeLimit = 3003

	// Parameter errors
	BadRequestParam   = 4001
	MissingParam      = 4002
	InviteCodeInvalid = 4003 // invite code does not resolve to a user
	InviteSelf        = 4004 // user tried to use their own invite code

	// FE-1 verification state machine codes
	VerifyCodeExpired    = 4006 // verification code is past its expiry window
	OrderAlreadyVerified = 4007 // order has already been verified/rejected
	VerifyCodeInvalid    = 4008 // verification code does not resolve to any order

	// R12 第三波 (FE-2 / FE-5) parameter codes
	BatchNotFound          = 4009 // production batch does not exist
	BatchInvalidTransition = 4010 // forbidden batch status transition
	CertNotFound           = 4011 // certificate record does not exist
	ShopNotBound           = 4012 // operator has no processing-shop binding
	// NoAvailableRecoveryPoint is returned when no capacity-available recovery
	// point exists near the submit origin (R12 FE-4). NOTE: 4012 was already
	// reserved for ShopNotBound, so this new code uses 4013.
	NoAvailableRecoveryPoint = 4013 // no capacity-available recovery point near origin

	// System errors
	DatabaseError  = 5001
	AIServiceError = 5002
	QueueError     = 5003
)

var messages = map[int]string{ // #nosec G101 -- 表内是错误提示文案，非硬编码凭证；key 名含 token/credential 仅为语义标识
	Success:            "success",
	NotFound:           "resource not found",
	LowConfidence:      "recognition confidence too low, manual review needed",
	InsufficientStock:  "insufficient stock",
	InsufficientPoints: "insufficient points",
	PickupExpired:      "pickup code expired",

	MissingToken:        "authentication required",
	TokenExpired:        "token expired, please refresh",
	TokenInvalid:        "invalid token signature",
	RefreshTokenInvalid: "invalid refresh token",
	AccountFrozen:       "account is frozen",
	InvalidCredentials:  "invalid username or password", // New message for auth errors
	ForbiddenAccess:     "access forbidden",             // New message

	NoPermission:      "permission denied",
	NotAdmin:          "admin access required",
	ManagerScopeLimit: "can only view own recovery point data",

	BadRequestParam:   "bad request parameter",
	MissingParam:      "missing required parameter",
	InviteCodeInvalid: "invite code is invalid or expired",
	InviteSelf:        "cannot use your own invite code",

	VerifyCodeExpired:    "verification code has expired, please resubmit",
	OrderAlreadyVerified: "order has already been verified or rejected",
	VerifyCodeInvalid:    "verification code is invalid",

	BatchNotFound:            "production batch not found",
	BatchInvalidTransition:   "invalid batch status transition",
	CertNotFound:             "certificate not found",
	ShopNotBound:             "operator not bound to a processing shop",
	NoAvailableRecoveryPoint: "附近暂无可接收点",
	APIKeyInvalid:            "invalid or missing api key",
	ShareTokenInvalid:        "invalid or expired share token",

	DatabaseError:  "database error",
	AIServiceError: "AI service error",
	QueueError:     "message queue error",
}

// GetMessage returns the human-readable message for an error code
func GetMessage(code int) string {
	if msg, ok := messages[code]; ok {
		return msg
	}
	return "unknown error"
}
