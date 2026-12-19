package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vilk/robin2api/internal/oauth"
)

func TestRecoveryBundleExportOmitsAccessToken(t *testing.T) {
	s, err := Open(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpsertAccount(&AccountRecord{
		ID: "acc_one", Email: "one@example.com", Subject: "subject-one", Enabled: true,
		AccessToken: "short-lived-access", RefreshToken: "long-lived-refresh",
		Subscription: oauth.SubscriptionInfo{Status: "ok", Tier: "pro"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpdateSettings(func(cfg *Settings) error {
		cfg.OAuthClientID = "custom-client-id"
		cfg.OAuthClientSecret = "custom-client-secret"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	bundle, err := s.ExportRecoveryBundle()
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Accounts) != 1 || bundle.Accounts[0].RefreshToken != "long-lived-refresh" {
		t.Fatalf("unexpected recovery account: %+v", bundle.Accounts)
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "short-lived-access") || strings.Contains(string(raw), "access_token") {
		t.Fatalf("recovery bundle must not include access tokens: %s", raw)
	}
	if !strings.Contains(string(raw), "custom-client-secret") {
		t.Fatal("custom OAuth client secret should be included so custom clients can refresh the account")
	}
}

func TestRecoveryBundleImportIsIdempotentAndDoesNotOverwriteLocalRefreshToken(t *testing.T) {
	s, err := Open(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpsertAccount(&AccountRecord{
		ID: "acc_local", Email: "local@example.com", Subject: "subject-local", Enabled: true,
		AccessToken: "local-access", RefreshToken: "newer-local-refresh",
	})
	if err != nil {
		t.Fatal(err)
	}

	bundle := RecoveryBundle{
		Format: RecoveryBundleFormat, Version: RecoveryBundleVersion,
		OAuthClientID: "bundle-client-id", OAuthClientSecret: "bundle-client-secret",
		Accounts: []RecoveryAccount{
			{ID: "acc_local", Email: "local@example.com", Subject: "subject-local", Enabled: true, RefreshToken: "older-backup-refresh"},
			{ID: "acc_restore", Email: "restore@example.com", Subject: "subject-restore", Enabled: true, RefreshToken: "restore-refresh", Subscription: oauth.SubscriptionInfo{Status: "ok", Tier: "pro"}},
		},
	}
	first, err := s.ImportRecoveryBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if first.Added != 1 || first.AlreadyPresent != 1 {
		t.Fatalf("unexpected first import result: %+v", first)
	}
	local, ok := s.GetAccount("acc_local")
	if !ok || local.RefreshToken != "newer-local-refresh" {
		t.Fatalf("existing local token was overwritten: %+v", local)
	}
	restored, ok := s.GetAccount("acc_restore")
	if !ok || restored.AccessToken != "" || restored.RefreshToken != "restore-refresh" || restored.Subscription.Status != "unqueried" {
		t.Fatalf("new account not restored as expected: %+v", restored)
	}
	if cfg := s.Settings(); cfg.OAuthClientID != "bundle-client-id" || cfg.OAuthClientSecret != "bundle-client-secret" {
		t.Fatalf("OAuth client config not restored: %+v", cfg)
	}

	second, err := s.ImportRecoveryBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if second.Added != 0 || second.TokensRestored != 0 || second.AlreadyPresent != 2 {
		t.Fatalf("repeated import should be idempotent: %+v", second)
	}
}

func TestRecoveryBundleFillsOnlyMissingRefreshToken(t *testing.T) {
	s, err := Open(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpsertAccount(&AccountRecord{ID: "acc_1", Email: "a@example.com", Subject: "sub-1", Enabled: true, AccessToken: "access-without-refresh"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.ImportRecoveryBundle(RecoveryBundle{
		Format: RecoveryBundleFormat, Version: RecoveryBundleVersion,
		Accounts: []RecoveryAccount{{ID: "acc_1", Email: "a@example.com", Subject: "sub-1", Enabled: true, RefreshToken: "restored-refresh"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	acc, _ := s.GetAccount("acc_1")
	if result.TokensRestored != 1 || acc.RefreshToken != "restored-refresh" || acc.AccessToken != "" || acc.ExpiresAt != 0 {
		t.Fatalf("unexpected missing-token repair: result=%+v account=%+v", result, acc)
	}
}

func TestLoadRecoveryBundleFromEnvFileAndBase64(t *testing.T) {
	bundle := RecoveryBundle{
		Format: RecoveryBundleFormat, Version: RecoveryBundleVersion,
		Accounts: []RecoveryAccount{{Email: "a@example.com", RefreshToken: "rt"}},
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "robin_accounts.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ROBIN_ACCOUNTS_FILE", path)
	t.Setenv("ROBIN_ACCOUNTS_JSON", "")
	t.Setenv("ROBIN_ACCOUNTS_B64", "")
	loaded, source, err := LoadRecoveryBundleFromEnv()
	if err != nil || loaded == nil || source != path || loaded.Accounts[0].RefreshToken != "rt" {
		t.Fatalf("file load failed: bundle=%+v source=%q err=%v", loaded, source, err)
	}

	t.Setenv("ROBIN_ACCOUNTS_FILE", "")
	t.Setenv("ROBIN_ACCOUNTS_B64", "eyJmb3JtYXQiOiJyb2JpbjJhcGktYWNjb3VudC1yZWNvdmVyeSIsInZlcnNpb24iOjEsImFjY291bnRzIjpbeyJlbWFpbCI6ImFAZXhhbXBsZS5jb20iLCJyZWZyZXNoX3Rva2VuIjoicnQifV19")
	loaded, source, err = LoadRecoveryBundleFromEnv()
	if err != nil || loaded == nil || source != "ROBIN_ACCOUNTS_B64" {
		t.Fatalf("base64 env load failed: bundle=%+v source=%q err=%v", loaded, source, err)
	}
	t.Setenv("ROBIN_ACCOUNTS_FILE", filepath.Join(t.TempDir(), "not-uploaded-yet.json"))
	loaded, source, err = LoadRecoveryBundleFromEnv()
	if err != nil || loaded == nil || source != "ROBIN_ACCOUNTS_B64" {
		t.Fatalf("base64 fallback with default missing Secret File failed: bundle=%+v source=%q err=%v", loaded, source, err)
	}
}

func TestRecoveryBundleRejectsInvalidAndDuplicateEntries(t *testing.T) {
	_, err := ParseRecoveryBundle([]byte(`{"format":"wrong","version":1,"accounts":[{"email":"a@example.com","refresh_token":"rt"}]}`))
	if err == nil {
		t.Fatal("expected invalid format to fail")
	}
	_, err = ParseRecoveryBundle([]byte(`{"format":"robin2api-account-recovery","version":1,"accounts":[{"id":"a","email":"a@example.com","refresh_token":"rt"},{"id":"a","email":"b@example.com","refresh_token":"rt2"}]}`))
	if err == nil {
		t.Fatal("expected duplicate account id to fail")
	}
}
