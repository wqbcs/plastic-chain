package handler

import (
	"fmt"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// OpenHandler exposes the read-only OPEN API endpoints under /api/v1/open
// (FE-6 / SP-4). Every route is guarded by middleware.APIKeyAuth plus the
// shared carbonLimiter; the whole surface is GET-only and never writes.
//
// Endpoints:
//   - GET /open/leaderboard/team       -> TeamLeaderboard  (E1)
//   - GET /open/carbon/:user_id        -> UserCarbon       (E2)
//   - GET /open/cert/verify/:cert_no   -> VerifyCert       (E3)
//   - GET /open/carbon                 -> PublicCarbon alias (T2, reuses CertHandler)
type OpenHandler struct {
	teamService service.TeamService
	certSvc     service.CertService
}

// NewOpenHandler builds an OpenHandler.
func NewOpenHandler(teamService service.TeamService, certSvc service.CertService) *OpenHandler {
	return &OpenHandler{teamService: teamService, certSvc: certSvc}
}

// TeamLeaderboard returns the team ranking (E1). scope / metric / limit come
// from query params; invalid or missing values fall back to safe defaults
// inside teamService.GetTeamLeaderboard (all / carbon / 50).
func (h *OpenHandler) TeamLeaderboard(c *gin.Context) {
	scope := c.DefaultQuery("scope", "all")
	metric := c.DefaultQuery("metric", "carbon")
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))

	entries, err := h.teamService.GetTeamLeaderboard(scope, metric, limit, false)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	response.Success(c, entries)
}

// UserCarbon returns the read-only carbon-wellbeing view for a user (E2).
// user_id is a path param; an optional team_id query param switches to the
// team aggregation path. A non-existent user returns a zero-value view (no 404).
func (h *OpenHandler) UserCarbon(c *gin.Context) {
	userID, perr := strconv.ParseUint(c.Param("user_id"), 10, 64)
	if perr != nil {
		response.BadRequest(c, "invalid user_id")
		return
	}
	teamID, _ := strconv.ParseUint(c.DefaultQuery("team_id", "0"), 10, 64)

	view, err := h.certSvc.GetPublicView(userID, teamID)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	response.Success(c, view)
}

// VerifyCert verifies a certificate's tamper-evidence (E3).
func (h *OpenHandler) VerifyCert(c *gin.Context) {
	certNo := c.Param("cert_no")
	if certNo == "" {
		response.BadRequest(c, "missing cert_no")
		return
	}
	result, err := h.certSvc.VerifyCert(certNo)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	response.Success(c, result)
}

// VerifyChain walks the whole certificate hash chain and reports integrity.
func (h *OpenHandler) VerifyChain(c *gin.Context) {
	result, err := h.certSvc.VerifyChain()
	if err != nil {
		response.InternalError(c, fmt.Sprintf("chain verify failed: %v", err))
		return
	}
	response.Success(c, result)
}

// Checkpoint returns the current chain head for external anchoring.
func (h *OpenHandler) Checkpoint(c *gin.Context) {
	result, err := h.certSvc.Checkpoint()
	if err != nil {
		response.InternalError(c, fmt.Sprintf("checkpoint failed: %v", err))
		return
	}
	response.Success(c, result)
}

// MerkleRoot returns the SHA-256 root hash of the certificate chain Merkle tree.
func (h *OpenHandler) MerkleRoot(c *gin.Context) {
	result, err := h.certSvc.MerkleRoot()
	if err != nil {
		response.InternalError(c, fmt.Sprintf("merkle root failed: %v", err))
		return
	}
	response.Success(c, result)
}
