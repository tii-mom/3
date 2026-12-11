package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// CodexModels serves the Codex models manifest for Codex clients.
//
// Codex CLI and the Codex desktop app refresh their model picker from
// GET {base_url}/models?client_version=... (custom provider mode) or
// GET /backend-api/codex/models (chatgpt_base_url mode). Both routes land
// here. The manifest is proxied verbatim from the selected account's ChatGPT
// backend or custom API key upstream, except that client_version is raised to
// the gateway's own declared Codex version: upstream hides models whose
// minimal_client_version exceeds the requested version (GPT-6.3 Astra needs
// 0.177.x, while the ChatGPT desktop app bundles 0.177.0-alpha.x and would
// otherwise keep showing only up to 6.2). API key manifests use a short-lived,
// asynchronously revalidated cache to tolerate canceled client requests.
func (h *OpenAIGatewayHandler) CodexModels(c *gin.Context) {
	if c.Request.Context().Err() != nil {
		return
	}
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey.Group == nil {
		h.errorResponse(c, http.StatusUnauthorized, "invalid_request_error", "API key group is required")
		return
	}
	if apiKey.Group.Platform != service.PlatformOpenAI {
		h.errorResponse(c, http.StatusNotFound, "not_found_error", "Codex models manifest is only available for OpenAI groups")
		return
	}

	maxAccountSwitches := h.maxAccountSwitches
	if maxAccountSwitches <= 0 {
		maxAccountSwitches = 3
	}
	failedAccountIDs := make(map[int64]struct{})
	switchCount := 0
	var lastUpstreamErr error
	clientETag := c.GetHeader("If-None-Match")

	for {
		account, err := h.gatewayService.SelectAccountForModelWithExclusions(c.Request.Context(), apiKey.GroupID, "", "", failedAccountIDs)
		if err != nil {
			if c.Request.Context().Err() != nil {
				return
			}
			if lastUpstreamErr != nil {
				h.errorResponse(c, infraerrors.Code(lastUpstreamErr), "upstream_error", infraerrors.Message(lastUpstreamErr))
				return
			}
			h.errorResponse(c, http.StatusServiceUnavailable, "upstream_error", "No available OpenAI accounts")
			return
		}

		imageGenerationAllowed := service.GroupAllowsImageGeneration(apiKey.Group)
		if imageGenerationAllowed {
			// The injected model has a gateway-owned ETag. Do not let the
			// upstream ETag produce a 304 before we can augment the body.
			c.Request.Header.Del("If-None-Match")
		}
		manifest, err := h.gatewayService.FetchCodexModelsManifest(c.Request.Context(), account, c.Query("client_version"), c.GetHeader("If-None-Match"))
		if err != nil {
			if c.Request.Context().Err() != nil {
				return
			}
			if service.IsRetryableCodexModelsManifestError(err) && switchCount < maxAccountSwitches {
				failedAccountIDs[account.ID] = struct{}{}
				switchCount++
				lastUpstreamErr = err
				continue
			}
			h.errorResponse(c, infraerrors.Code(err), "upstream_error", infraerrors.Message(err))
			return
		}
		if c.Request.Context().Err() != nil {
			return
		}

		if manifest.NotModified {
			c.Status(http.StatusNotModified)
			return
		}
		if imageGenerationAllowed {
			augmentedBody, augmentedETag, augmentErr := service.InjectCodexImageGenerationModel(manifest.Body, manifest.ETag)
			if augmentErr != nil {
				h.errorResponse(c, http.StatusBadGateway, "upstream_error", augmentErr.Error())
				return
			}
			manifest.Body = augmentedBody
			manifest.ETag = augmentedETag
			if service.CodexModelsManifestETagMatches(clientETag, manifest.ETag) {
				c.Header("ETag", manifest.ETag)
				c.Status(http.StatusNotModified)
				return
			}
		}
		if manifest.ETag != "" {
			c.Header("ETag", manifest.ETag)
		}
		c.Data(http.StatusOK, "application/json", manifest.Body)
		return
	}
}
