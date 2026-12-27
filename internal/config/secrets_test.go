package config

import "testing"

func TestMaskSecretsHidesBrowserCredentialsAndCertificateMaterial(t *testing.T) {
	cfg := Default()
	cfg.Sources.Bilibili.Cookie = "bilibili-cookie"
	cfg.Sources.Bilibili.IdentityCode = "bilibili-identity"
	cfg.Sources.Kuaishou.Cookie = "kuaishou-cookie"
	cfg.Sources.Kuaishou.RelayToken = "kuaishou-relay-token"
	cfg.Sources.AcFun.Cookie = "acfun-cookie"
	cfg.Sources.YouTube.APIKey = "youtube-key"
	cfg.Sources.Twitch.ClientSecret = "twitch-secret"
	cfg.Sources.Twitch.AccessToken = "twitch-access"
	cfg.Sources.Twitch.RefreshToken = "twitch-refresh"
	cfg.Server.TLSCertPEM = "certificate"
	cfg.Server.TLSKeyPEM = "private-key"
	cfg.Consumers.VTS.AuthenticationToken = "vts-token"
	cfg.Consumers.Webhook.Rules = []WebhookRule{{
		ID: "hook", Name: "hook", Kind: "gift", URL: "https://example.com/hook?token=hook-token",
	}}

	masked := cfg.MaskSecrets()
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"bilibili cookie", masked.Sources.Bilibili.Cookie, SecretMarker},
		{"bilibili identity code", masked.Sources.Bilibili.IdentityCode, SecretMarker},
		{"kuaishou cookie", masked.Sources.Kuaishou.Cookie, SecretMarker},
		{"kuaishou relay token", masked.Sources.Kuaishou.RelayToken, SecretMarker},
		{"acfun cookie", masked.Sources.AcFun.Cookie, SecretMarker},
		{"youtube api key", masked.Sources.YouTube.APIKey, SecretMarker},
		{"twitch client secret", masked.Sources.Twitch.ClientSecret, SecretMarker},
		{"twitch access token", masked.Sources.Twitch.AccessToken, SecretMarker},
		{"twitch refresh token", masked.Sources.Twitch.RefreshToken, SecretMarker},
		{"tls private key", masked.Server.TLSKeyPEM, SecretMarker},
		{"vts token", masked.Consumers.VTS.AuthenticationToken, SecretMarker},
		{"tls certificate", masked.Server.TLSCertPEM, SecretMarker},
		{"webhook url", masked.Consumers.Webhook.Rules[0].URL, "https://example.com/hook?token=hook-token"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.got != test.want {
				t.Fatalf("masked value = %q, want %q", test.got, test.want)
			}
		})
	}
	if cfg.Sources.Bilibili.Cookie != "bilibili-cookie" || cfg.Server.TLSKeyPEM != "private-key" {
		t.Fatal("MaskSecrets changed the stored configuration")
	}
}

func TestMaskSecretsHidesCertificateAndKeyFromCombinedPEM(t *testing.T) {
	cert, key := testCertificate(t, "example.com")
	cfg := Default()
	// A single PEM file can contain both the public certificate and the key.
	cfg.Server.TLSCertPEM = cert + key
	cfg.Server.TLSKeyPEM = key
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}

	masked := cfg.MaskSecrets()
	if masked.Server.TLSCertPEM != SecretMarker || masked.Server.TLSKeyPEM != SecretMarker {
		t.Fatalf("certificate material was not masked: cert=%q key=%q", masked.Server.TLSCertPEM, masked.Server.TLSKeyPEM)
	}
}

func TestPreserveMaskedSecretsKeepsOnlyMarkers(t *testing.T) {
	previous := Default()
	previous.Sources.Bilibili.Cookie = "stored-cookie"
	previous.Server.TLSCertPEM = "stored-certificate"
	previous.Server.TLSKeyPEM = "stored-key"
	previous.Consumers.VTS.AuthenticationToken = "stored-token"

	next := Default()
	next.Sources.Bilibili.Cookie = SecretMarker
	next.Server.TLSCertPEM = SecretMarker
	next.Server.TLSKeyPEM = "replacement-key"
	next.Consumers.VTS.AuthenticationToken = ""
	next.PreserveMaskedSecrets(previous)

	if next.Sources.Bilibili.Cookie != "stored-cookie" {
		t.Fatalf("masked cookie did not keep the stored value: %q", next.Sources.Bilibili.Cookie)
	}
	if next.Server.TLSKeyPEM != "replacement-key" {
		t.Fatalf("replacement key was overwritten: %q", next.Server.TLSKeyPEM)
	}
	if next.Server.TLSCertPEM != "stored-certificate" {
		t.Fatalf("masked certificate did not keep the stored value: %q", next.Server.TLSCertPEM)
	}
	if next.Consumers.VTS.AuthenticationToken != "" {
		t.Fatalf("empty token should clear the credential: %q", next.Consumers.VTS.AuthenticationToken)
	}
}
