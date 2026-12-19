package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vilk/robin2api/internal/oauth"
)

// loadConfiguredSecret reads a secret from its direct environment variable first,
// then from a file path variable (Render Secret Files are mounted as files).
func loadConfiguredSecret(valueEnv, fileEnv string) string {
	if v := strings.TrimSpace(os.Getenv(valueEnv)); v != "" {
		return v
	}
	path := strings.TrimSpace(os.Getenv(fileEnv))
	if path == "" {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	buf, err := io.ReadAll(io.LimitReader(f, 16*1024+1))
	if err != nil || len(buf) > 16*1024 {
		return ""
	}
	return strings.TrimSpace(string(buf))
}

func loadConfiguredCallback() string {
	if v := strings.TrimSpace(os.Getenv("ROBIN_OAUTH_CALLBACK_URL")); v != "" {
		return v
	}
	path := strings.TrimSpace(os.Getenv("ROBIN_OAUTH_CALLBACK_FILE"))
	if path == "" {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	buf, err := io.ReadAll(io.LimitReader(f, 8193))
	if err != nil || len(buf) > 8192 {
		return ""
	}
	return strings.TrimSpace(string(buf))
}

type oauthCallbackMetadata struct {
	FlowID          string `json:"flow_id"`
	TargetAccountID string `json:"target_account_id,omitempty"`
	AcceptTerms     bool   `json:"accept_terms,omitempty"`
}

func (s *Server) oauthConfig(metadata string, forceConsent bool) oauth.Config {
	stCfg := s.Engine.Store.Settings()
	return oauth.Config{
		ClientID:      stCfg.OAuthClientID,
		ClientSecret:  stCfg.OAuthClientSecret,
		ForceConsent:  forceConsent,
		Timeout:       15 * time.Minute,
		TokenURL:      s.Engine.TokenURL,
		UserInfoURL:   s.UserInfoURL,
		HTTPClient:    s.Engine.HTTPClient,
		StateSecret:   s.OAuthStateSecret,
		StateMetadata: metadata,
	}
}

// StartConfiguredOAuthCallback imports the one-time Google callback URL from
// environment variables or a Render Secret File, without requiring console login.
// The callback is intentionally not cleared from Render automatically; remove it
// after a successful import because Google authorization codes are single-use.
func (s *Server) StartConfiguredOAuthCallback(ctx context.Context) {
	if s == nil || (strings.TrimSpace(os.Getenv("ROBIN_OAUTH_CALLBACK_URL")) == "" && strings.TrimSpace(os.Getenv("ROBIN_OAUTH_CALLBACK_FILE")) == "") {
		return
	}
	go func() {
		t := time.NewTimer(3 * time.Second)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.processConfiguredOAuthCallback(ctx)
		}
	}()
}

func (s *Server) processConfiguredOAuthCallback(ctx context.Context) {
	s.callbackMu.Lock()
	defer s.callbackMu.Unlock()

	callback := loadConfiguredCallback()
	if callback == "" {
		return
	}
	if len(callback) > 8192 {
		s.logWarn("OAuth", "环境变量/Secret File 中的回调 URL 超过 8 KiB，已跳过")
		return
	}
	sum := sha256.Sum256([]byte(callback))
	callbackHash := hex.EncodeToString(sum[:])
	if s.Engine != nil && s.Engine.Store != nil {
		marker := filepath.Join(s.Engine.Store.DataDir(), ".oauth_callback_consumed")
		if raw, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(raw)) == callbackHash {
			return
		}
	}

	var mf *managedOAuthFlow
	// Prefer reconstructing the exact flow encoded in state. This avoids accidentally
	// consuming a callback with a different pending flow after a second authorization.
	if s.OAuthStateSecret != "" {
		flow, metadataRaw, err := oauth.RestoreManualFlowFromCallback(ctx, s.oauthConfig("", false), callback, s.OAuthStateSecret)
		if err != nil {
			// Decryption/configuration failures do not consume Google's one-time code.
			// Do not persist a consumed marker, so correcting the secret can be retried.
			s.logWarn("OAuth", "无法从回调 URL 恢复 OAuth 会话：%v", err)
			return
		}
		var meta oauthCallbackMetadata
		if err := json.Unmarshal([]byte(metadataRaw), &meta); err != nil || strings.TrimSpace(meta.FlowID) == "" {
			flow.Close("ROBIN_OAUTH_STATE_INVALID")
			s.logWarn("OAuth", "回调 state 中缺少有效的流程元数据，已拒绝导入")
			return
		}
		mf = &managedOAuthFlow{
			ID:              meta.FlowID,
			TargetAccountID: meta.TargetAccountID,
			AcceptTerms:     meta.AcceptTerms,
			Flow:            flow,
			CreatedAt:       time.Now(),
			Status:          "pending",
		}
	} else {
		// Backward-compatible path for callbacks completed before a process restart.
		s.flowMu.Lock()
		for _, candidate := range s.flows {
			if candidate == nil {
				continue
			}
			candidate.mu.Lock()
			pending := candidate.Status == "pending"
			candidate.mu.Unlock()
			if pending && (mf == nil || candidate.CreatedAt.After(mf.CreatedAt)) {
				mf = candidate
			}
		}
		s.flowMu.Unlock()
		if mf == nil {
			s.logWarn("OAuth", "检测到已配置回调 URL，但没有可恢复的授权会话；请设置稳定的 ROBIN_API_KEY 或 ROBIN_OAUTH_STATE_SECRET 后重新授权")
			return
		}
	}

	toks, err := mf.Flow.CompleteCallbackURL(callback)
	if err != nil {
		mf.mu.Lock()
		mf.Status = "failed"
		mf.ErrorCode = "ROBIN_OAUTH_CALLBACK_IMPORT_FAILED"
		mf.ErrorMsg = err.Error()
		mf.mu.Unlock()
		s.logWarn("OAuth", "环境变量/Secret File 回调自动导入失败：%v", err)
		s.markConfiguredCallbackConsumed(callbackHash)
		return
	}

	finCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	pub, errCode, finErr := s.finalizeOAuthTokens(finCtx, mf, toks)
	if finErr != nil {
		mf.mu.Lock()
		mf.Status = "failed"
		mf.ErrorCode = errCode
		mf.ErrorMsg = finErr.Error()
		mf.mu.Unlock()
		s.logError("OAuth", "环境变量/Secret File 回调已完成令牌交换，但账号入池失败 (%s)：%v", errCode, finErr)
		s.markConfiguredCallbackConsumed(callbackHash)
		return
	}
	mf.mu.Lock()
	mf.Status = "completed"
	mf.Account = pub
	mf.mu.Unlock()
	s.flowMu.Lock()
	s.flows[mf.ID] = mf
	s.flowMu.Unlock()
	s.markConfiguredCallbackConsumed(callbackHash)
	s.logInfo("OAuth", "已从环境变量/Secret File 自动导入 Google 账号：%s", pub.Email)
}

func (s *Server) markConfiguredCallbackConsumed(hash string) {
	if s == nil || s.Engine == nil || s.Engine.Store == nil {
		return
	}
	path := filepath.Join(s.Engine.Store.DataDir(), ".oauth_callback_consumed")
	_ = os.WriteFile(path, []byte(hash), 0o600)
}

// validateConfiguredAPIKey returns the configured environment/Secret File API key.
func validateConfiguredAPIKey(key string) error {
	if key != "" && len(key) < 16 {
		return errors.New("ROBIN_API_KEY must contain at least 16 characters")
	}
	return nil
}

func validateOAuthStateSecret(secret string) error {
	if secret != "" && len(secret) < 16 {
		return errors.New("ROBIN_OAUTH_STATE_SECRET must contain at least 16 characters")
	}
	return nil
}
