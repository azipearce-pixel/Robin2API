package store

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/vilk/robin2api/internal/oauth"
)

const (
	RecoveryBundleFormat  = "robin2api-account-recovery"
	RecoveryBundleVersion = 1
	maxRecoveryFileSize   = 1 << 20 // Render Secret Files support files up to 1 MB.
)

// RecoveryBundle contains only the long-lived credentials and account metadata
// required to reconstruct the Google account pool after an ephemeral restart.
// Access tokens are intentionally omitted: they are short-lived and are renewed
// from RefreshToken on first use after restore.
type RecoveryBundle struct {
	Format            string            `json:"format"`
	Version           int               `json:"version"`
	GeneratedAt       string            `json:"generated_at"`
	OAuthClientID     string            `json:"oauth_client_id,omitempty"`
	OAuthClientSecret string            `json:"oauth_client_secret,omitempty"`
	Accounts          []RecoveryAccount `json:"accounts"`
}

type RecoveryAccount struct {
	ID           string                 `json:"id,omitempty"`
	Email        string                 `json:"email"`
	Subject      string                 `json:"subject,omitempty"`
	Label        string                 `json:"label,omitempty"`
	Enabled      bool                   `json:"enabled"`
	RefreshToken string                 `json:"refresh_token"`
	CreatedAt    string                 `json:"created_at,omitempty"`
	Subscription oauth.SubscriptionInfo `json:"subscription,omitempty"`
	Terms        oauth.TermsInfo        `json:"terms,omitempty"`
	Quota        oauth.QuotaInfo        `json:"quota,omitempty"`
}

type RecoveryImportResult struct {
	Added          int `json:"added"`
	TokensRestored int `json:"tokens_restored"`
	AlreadyPresent int `json:"already_present"`
}

// ExportRecoveryBundle returns a portable backup. It must be treated like a
// password because Refresh Tokens can be used to renew Google access tokens.
func (s *Store) ExportRecoveryBundle() (RecoveryBundle, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	bundle := RecoveryBundle{
		Format:            RecoveryBundleFormat,
		Version:           RecoveryBundleVersion,
		GeneratedAt:       time.Now().UTC().Format(time.RFC3339),
		OAuthClientID:     strings.TrimSpace(s.state.Settings.OAuthClientID),
		OAuthClientSecret: strings.TrimSpace(s.state.Settings.OAuthClientSecret),
		Accounts:          make([]RecoveryAccount, 0, len(s.state.Accounts)),
	}
	for _, acc := range s.state.Accounts {
		if acc == nil || strings.TrimSpace(acc.RefreshToken) == "" {
			continue
		}
		bundle.Accounts = append(bundle.Accounts, RecoveryAccount{
			ID:           acc.ID,
			Email:        acc.Email,
			Subject:      acc.Subject,
			Label:        acc.Label,
			Enabled:      acc.Enabled,
			RefreshToken: acc.RefreshToken,
			CreatedAt:    acc.CreatedAt,
			Subscription: acc.Subscription,
			Terms:        acc.Terms,
			Quota:        acc.Quota,
		})
	}
	if len(bundle.Accounts) == 0 {
		return RecoveryBundle{}, errors.New("store: 没有可导出的 Google Refresh Token；请先完成至少一个账号的 OAuth 授权")
	}
	return bundle, nil
}

// ImportRecoveryBundle merges a recovery file into the current store. Existing
// local credentials always win; the bundle only fills missing accounts or a
// missing Refresh Token. This makes startup restoration safe and idempotent.
func (s *Store) ImportRecoveryBundle(bundle RecoveryBundle) (RecoveryImportResult, error) {
	if err := validateRecoveryBundle(bundle); err != nil {
		return RecoveryImportResult{}, err
	}

	var result RecoveryImportResult
	s.mu.Lock()
	defer s.mu.Unlock()

	changed := false
	if strings.TrimSpace(s.state.Settings.OAuthClientID) == "" && strings.TrimSpace(bundle.OAuthClientID) != "" {
		s.state.Settings.OAuthClientID = strings.TrimSpace(bundle.OAuthClientID)
		changed = true
	}
	if strings.TrimSpace(s.state.Settings.OAuthClientSecret) == "" && strings.TrimSpace(bundle.OAuthClientSecret) != "" {
		s.state.Settings.OAuthClientSecret = strings.TrimSpace(bundle.OAuthClientSecret)
		changed = true
	}

	for _, saved := range bundle.Accounts {
		var existing *AccountRecord
		if saved.ID != "" {
			existing = s.state.Accounts[saved.ID]
		}
		if existing == nil && saved.Subject != "" {
			for _, current := range s.state.Accounts {
				if current != nil && current.Subject == saved.Subject {
					existing = current
					break
				}
			}
		}
		if existing == nil && saved.Email != "" {
			for _, current := range s.state.Accounts {
				if current != nil && strings.EqualFold(current.Email, saved.Email) {
					existing = current
					break
				}
			}
		}

		if existing != nil {
			filled := false
			if strings.TrimSpace(existing.RefreshToken) == "" {
				existing.RefreshToken = saved.RefreshToken
				// Force one refresh using the recovered long-lived credential. An
				// old access token without a reliable expiry must not be treated as
				// valid forever by EnsureValidAccessToken.
				existing.AccessToken = ""
				existing.ExpiresAt = 0
				existing.LastErrorCode = ""
				existing.LastErrorModel = ""
				existing.LastErrorAt = 0
				existing.Subscription.Status = "unqueried"
				existing.Quota.Status = "unqueried"
				filled = true
			}
			if existing.Subject == "" && saved.Subject != "" {
				existing.Subject = saved.Subject
				filled = true
			}
			if existing.Email == "" && saved.Email != "" {
				existing.Email = saved.Email
				filled = true
			}
			if existing.Label == "" && saved.Label != "" {
				existing.Label = saved.Label
				filled = true
			}
			if filled {
				existing.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
				result.TokensRestored++
				changed = true
			} else {
				result.AlreadyPresent++
			}
			continue
		}

		id := strings.TrimSpace(saved.ID)
		if id == "" {
			id = "acc_" + randomHex(6)
		}
		if _, collision := s.state.Accounts[id]; collision {
			id = "acc_" + randomHex(8)
		}
		label := strings.TrimSpace(saved.Label)
		if label == "" {
			label = saved.Email
		}
		createdAt := strings.TrimSpace(saved.CreatedAt)
		if createdAt == "" {
			createdAt = time.Now().UTC().Format(time.RFC3339)
		}
		sub := saved.Subscription
		// Recheck the account's current tier after each ephemeral restore; the
		// backup's tier is useful metadata but may have changed while offline.
		sub.Status = "unqueried"
		if strings.TrimSpace(sub.Tier) == "" {
			sub = oauth.SubscriptionInfo{Source: "unknown", Status: "unqueried", Tier: "unknown"}
		}
		terms := saved.Terms
		if terms.Status == "" {
			terms = oauth.TermsInfo{Status: "unknown"}
		}
		quota := saved.Quota
		quota.Status = "unqueried"
		if quota.Provider == "" {
			quota = oauth.QuotaInfo{Source: "unknown", Provider: "robin-native", Status: "unqueried"}
		}
		s.state.Accounts[id] = &AccountRecord{
			ID:           id,
			Email:        strings.TrimSpace(saved.Email),
			Subject:      strings.TrimSpace(saved.Subject),
			Label:        label,
			Enabled:      saved.Enabled,
			RefreshToken: strings.TrimSpace(saved.RefreshToken),
			CreatedAt:    createdAt,
			UpdatedAt:    time.Now().UTC().Format(time.RFC3339),
			Subscription: sub,
			Terms:        terms,
			Quota:        quota,
			ModelStates:  make(map[string]ModelVerification),
		}
		result.Added++
		changed = true
	}

	if changed {
		s.appendAuditLocked("account.recovery_imported", "", fmt.Sprintf("added=%d tokens_restored=%d", result.Added, result.TokensRestored))
		if err := s.saveLocked(); err != nil {
			return RecoveryImportResult{}, err
		}
	}
	return result, nil
}

// LoadRecoveryBundleFromEnv reads a recovery bundle from a Render Secret File
// path, raw JSON environment variable, or base64 environment variable.
// The Secret File path has precedence over inline environment variables.
func LoadRecoveryBundleFromEnv() (*RecoveryBundle, string, error) {
	path := strings.TrimSpace(os.Getenv("ROBIN_ACCOUNTS_FILE"))
	if path != "" {
		raw, err := os.ReadFile(path)
		if err == nil {
			bundle, parseErr := ParseRecoveryBundle(raw)
			return &bundle, path, parseErr
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, path, fmt.Errorf("store: read ROBIN_ACCOUNTS_FILE: %w", err)
		}
		// Allow the environment-variable alternatives to work when the default
		// Secret File path is configured but no file has been uploaded yet.
	}

	if rawJSON := strings.TrimSpace(os.Getenv("ROBIN_ACCOUNTS_JSON")); rawJSON != "" {
		bundle, err := ParseRecoveryBundle([]byte(rawJSON))
		return &bundle, "ROBIN_ACCOUNTS_JSON", err
	}
	if encoded := strings.TrimSpace(os.Getenv("ROBIN_ACCOUNTS_B64")); encoded != "" {
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, "ROBIN_ACCOUNTS_B64", fmt.Errorf("store: decode ROBIN_ACCOUNTS_B64: %w", err)
		}
		bundle, err := ParseRecoveryBundle(raw)
		return &bundle, "ROBIN_ACCOUNTS_B64", err
	}
	if path != "" {
		return nil, path, nil // First deployment: upload the Secret File after initial OAuth.
	}
	return nil, "", nil
}

// ParseRecoveryBundle parses and validates a recovery JSON document.
func ParseRecoveryBundle(raw []byte) (RecoveryBundle, error) {
	if len(raw) == 0 || len(raw) > maxRecoveryFileSize {
		return RecoveryBundle{}, fmt.Errorf("store: recovery file must be between 1 byte and %d bytes", maxRecoveryFileSize)
	}
	var bundle RecoveryBundle
	if err := json.Unmarshal(raw, &bundle); err != nil {
		return RecoveryBundle{}, fmt.Errorf("store: decode recovery file: %w", err)
	}
	if err := validateRecoveryBundle(bundle); err != nil {
		return RecoveryBundle{}, err
	}
	return bundle, nil
}

func validateRecoveryBundle(bundle RecoveryBundle) error {
	if bundle.Format != RecoveryBundleFormat {
		return errors.New("store: recovery file format is not recognized")
	}
	if bundle.Version != RecoveryBundleVersion {
		return fmt.Errorf("store: unsupported recovery file version %d", bundle.Version)
	}
	if len(bundle.Accounts) == 0 || len(bundle.Accounts) > 100 {
		return errors.New("store: recovery file must contain 1-100 accounts")
	}
	seenIDs := make(map[string]struct{}, len(bundle.Accounts))
	seenSubjects := make(map[string]struct{}, len(bundle.Accounts))
	for i, acc := range bundle.Accounts {
		if strings.TrimSpace(acc.RefreshToken) == "" {
			return fmt.Errorf("store: recovery account %d is missing refresh_token", i+1)
		}
		if strings.TrimSpace(acc.Email) == "" && strings.TrimSpace(acc.Subject) == "" {
			return fmt.Errorf("store: recovery account %d needs email or subject", i+1)
		}
		if id := strings.TrimSpace(acc.ID); id != "" {
			if _, ok := seenIDs[id]; ok {
				return fmt.Errorf("store: duplicate recovery account id at entry %d", i+1)
			}
			seenIDs[id] = struct{}{}
		}
		if subject := strings.TrimSpace(acc.Subject); subject != "" {
			if _, ok := seenSubjects[subject]; ok {
				return fmt.Errorf("store: duplicate recovery account subject at entry %d", i+1)
			}
			seenSubjects[subject] = struct{}{}
		}
	}
	return nil
}
