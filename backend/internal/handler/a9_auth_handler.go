package handler

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const a9AttemptCookie = "a9_login_attempt"

func (h *AuthHandler) setA9AttemptCookie(c *gin.Context, attempt string, maxAge int) {
	secure := h.authCookieSecure(c)
	http.SetCookie(c.Writer, &http.Cookie{
		Name: a9AttemptCookie, Value: attempt, Path: "/api/v1/auth/a9",
		MaxAge: maxAge, HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
	})
}

func (h *AuthHandler) A9Config(c *gin.Context) {
	response.Success(c, h.a9Auth.PublicConfig())
}

func (h *AuthHandler) A9Manifest(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, h.a9Auth.Manifest())
}

func (h *AuthHandler) issueA9Challenge(c *gin.Context, purpose string, userID int64) {
	challenge, err := h.a9Auth.IssueChallenge(c.Request.Context(), purpose, userID, time.Now())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	h.setA9AttemptCookie(c, challenge.AttemptToken, int(service.A9ChallengeTTL.Seconds()))
	response.Success(c, challenge)
}

func (h *AuthHandler) A9Challenge(c *gin.Context) {
	h.issueA9Challenge(c, "login", 0)
}

func (h *AuthHandler) A9BindChallenge(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	h.issueA9Challenge(c, "bind", subject.UserID)
}

func (h *AuthHandler) parseA9VerifyRequest(c *gin.Context) (service.A9WalletVerifyRequest, bool) {
	var req service.A9WalletVerifyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return req, false
	}
	return req, true
}

func (h *AuthHandler) A9Verify(c *gin.Context) {
	req, ok := h.parseA9VerifyRequest(c)
	if !ok {
		return
	}
	attempt, _ := c.Cookie(a9AttemptCookie)
	result, err := h.a9Auth.VerifyLogin(c.Request.Context(), attempt, req, time.Now())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	h.setA9AttemptCookie(c, "", -1)
	h.completeA9Login(c, result.User)
}

// A verified wallet is the first factor. Only a completed login may mint
// access/refresh tokens, set session cookies or record login success.
func (h *AuthHandler) completeA9Login(c *gin.Context, user *service.User) {
	ctx := c.Request.Context()
	if err := ensureLoginUserActive(user); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if err := h.ensureBackendModeAllowsUser(ctx, user); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	required, err := h.loginRequiresTOTP(ctx, user)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if required {
		pending, err := h.totpService.CreateLoginSession(ctx, user.ID, user.Email)
		if err != nil {
			response.InternalError(c, "Failed to create 2FA session")
			return
		}
		response.Success(c, TotpLoginResponse{Requires2FA: true, TempToken: pending, UserEmailMasked: service.MaskEmail(user.Email)})
		return
	}
	pair, err := h.authService.GenerateTokenPair(ctx, user, "")
	if err != nil {
		response.InternalError(c, "Failed to create wallet login session")
		return
	}
	h.authService.RecordSuccessfulLogin(ctx, user.ID)
	h.respondWithExistingTokenPair(c, user, pair)
}

func (h *AuthHandler) A9BindVerify(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	req, ok := h.parseA9VerifyRequest(c)
	if !ok {
		return
	}
	attempt, _ := c.Cookie(a9AttemptCookie)
	binding, err := h.a9Auth.BindWallet(c.Request.Context(), subject.UserID, attempt, req, time.Now())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	h.setA9AttemptCookie(c, "", -1)
	response.Success(c, gin.H{"bound": true, "wallet": binding})
}

func (h *AuthHandler) A9Wallet(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	binding, err := h.a9Auth.GetWallet(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if binding == nil {
		response.Success(c, gin.H{"bound": false})
		return
	}
	response.Success(c, gin.H{"bound": true, "wallet": binding})
}

func (h *AuthHandler) respondWithExistingTokenPair(c *gin.Context, user *service.User, tokenPair *service.TokenPair) {
	if err := ensureLoginUserActive(user); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if tokenPair == nil {
		slog.Error("missing A9 wallet login token pair")
		response.ErrorFrom(c, infraerrors.ServiceUnavailable("A9_LOGIN_FAILED", "failed to create login session"))
		return
	}
	result := AuthResponse{
		AccessToken: tokenPair.AccessToken, RefreshToken: tokenPair.RefreshToken,
		ExpiresIn: tokenPair.ExpiresIn, TokenType: "Bearer", User: dto.UserFromService(user),
	}
	if cookieAuthRequested(c) {
		csrfToken, err := h.setBrowserAuthCookies(c, tokenPair.RefreshToken)
		if err != nil {
			response.ErrorFrom(c, infraerrors.ServiceUnavailable("A9_LOGIN_FAILED", "failed to create browser session"))
			return
		}
		result.RefreshToken = ""
		result.CSRFToken = csrfToken
	}
	response.Success(c, result)
}
