// Package idp is the OpenID Provider embedded in Scrinium (phase 1,
// docs/12-autenticazione-oidc.md). It is built on github.com/zitadel/oidc/v3
// (pkg/op): discovery, authorize, token, JWKS and end session follow the
// standard; the login step checks the password-derived auth secret (amr
// "pwd") and a TOTP code (amr "otp"), with account lockout.
//
// Only one client is registered (Scrinium's own Relying Party) and only the
// authorization code grant with PKCE S256 is accepted; ID tokens are signed
// with ES256 with a key kept in the keystore.
package idp

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/rs/cors"
	"github.com/zitadel/oidc/v3/pkg/op"
	"golang.org/x/text/language"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/users"
)

// PathPrefix is where the provider is mounted; the issuer is
// PublicURL + PathPrefix.
const PathPrefix = "/oidc"

// Deps are the dependencies of the provider.
type Deps struct {
	Store    *store.Store
	Audit    *audit.Logger
	Clock    clock.Clock
	Keystore keystore.Keystore
	Users    *users.Service
	// PublicURL is the public origin (no trailing slash).
	PublicURL string
	// ClientID and ClientSecret identify the Relying Party.
	ClientID     string
	ClientSecret string
	// Argon2 holds the configured parameters, used for fake challenges.
	Argon2 users.Argon2Params
}

// Provider is the embedded OpenID Provider.
type Provider struct {
	d           Deps
	issuer      string
	storage     *storage
	op          http.Handler
	fakeSaltKey []byte
}

// AccountIssuer is the issuer stored with the accounts of the embedded
// provider. It is not the provider's URL: the same database may be opened from
// different addresses (desktop app, server, development).
const AccountIssuer = "scrinium:embedded"

// Issuer returns the issuer URL of a provider mounted on publicURL.
func Issuer(publicURL string) string { return strings.TrimRight(publicURL, "/") + PathPrefix }

// New builds the provider, loading its signing key and fake-salt key (app.New
// creates them with a new database).
func New(d Deps) (*Provider, error) {
	key, err := loadSigningKey(d.Keystore)
	if err != nil {
		return nil, err
	}
	fakeKey, err := keystore.Require(d.Keystore, keystore.FakeSalt)
	if err != nil {
		return nil, fmt.Errorf("idp: fake salt key: %w", err)
	}
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("idp: public key: %w", err)
	}
	sum := sha256.Sum256(pub)
	keyID := base64.RawURLEncoding.EncodeToString(sum[:12])

	issuer := Issuer(d.PublicURL)
	cl := &client{id: d.ClientID, secret: d.ClientSecret, redirectURI: strings.TrimRight(d.PublicURL, "/") + "/auth/callback"}
	st := newStorage(d.Clock, cl, key, keyID)

	var cryptoKey [32]byte
	if _, err := rand.Read(cryptoKey[:]); err != nil {
		return nil, fmt.Errorf("idp: random: %w", err)
	}
	cfg := &op.Config{
		CryptoKey:          cryptoKey,
		CodeMethodS256:     true,
		SupportedUILocales: []language.Tag{language.Italian},
		SupportedScopes:    []string{"openid"},
	}
	opts := []op.Option{
		op.WithCustomTokenEndpoint(op.NewEndpoint("token")),
		// The provider is used only by Scrinium itself: no cross-origin access.
		op.WithCORSOptions(&cors.Options{AllowOriginFunc: func(string) bool { return false }}),
		op.WithLogger(slog.Default()),
	}
	if strings.HasPrefix(issuer, "http://") {
		opts = append(opts, op.WithAllowInsecure())
	}
	prov, err := op.NewProvider(cfg, st, op.StaticIssuer(issuer), opts...)
	if err != nil {
		return nil, fmt.Errorf("idp: provider: %w", err)
	}
	return &Provider{d: d, issuer: issuer, storage: st, op: prov, fakeSaltKey: fakeKey}, nil
}

// loadSigningKey returns the ES256 key from the keystore.
func loadSigningKey(ks keystore.Keystore) (*ecdsa.PrivateKey, error) {
	der, err := keystore.Require(ks, keystore.OIDCSigning)
	if err != nil {
		return nil, fmt.Errorf("idp: signing key: %w", err)
	}
	k, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, fmt.Errorf("idp: parse signing key: %w", err)
	}
	ek, ok := k.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("idp: signing key is not ECDSA")
	}
	return ek, nil
}

// NewSigningKey generates a new ES256 signing key, encoded as PKCS#8 as it is
// kept in the keystore (keystore.OIDCSigning).
func NewSigningKey() ([]byte, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("idp: generate signing key: %w", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return nil, fmt.Errorf("idp: encode signing key: %w", err)
	}
	return der, nil
}

// Routes mounts the provider's endpoints on the root router. Only the
// endpoints Scrinium needs are exposed (no userinfo, introspection,
// revocation or device flow).
func (p *Provider) Routes(r chi.Router) {
	h := p.opHandler()
	r.Get(PathPrefix+"/.well-known/openid-configuration", h)
	r.Get(PathPrefix+"/authorize", p.authorize)
	r.Get(PathPrefix+"/authorize/callback", p.authorizeCallback)
	r.Post(PathPrefix+"/token", h)
	r.Get(PathPrefix+"/keys", h)
	r.Get(PathPrefix+"/end_session", h)
	r.Post(PathPrefix+"/login/{auth_request_id}/challenge", p.challenge)
	r.Post(PathPrefix+"/login/{auth_request_id}", p.login)
}

// opHandler strips the prefix and hands the request to the library's own
// router with a fresh routing context.
func (p *Provider) opHandler() http.HandlerFunc {
	inner := http.StripPrefix(PathPrefix, p.op)
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), chi.RouteCtxKey, (*chi.Context)(nil))
		inner.ServeHTTP(w, r.WithContext(ctx))
	}
}

func (p *Provider) logError(ctx context.Context, err error) {
	slog.ErrorContext(ctx, "idp: audit write failed", "err", err)
}
