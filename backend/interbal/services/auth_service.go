package services

import (
	"backend/interbal/config"
	"backend/interbal/models"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
)

type AuthService struct {
	config config.Config

	oauthConfig *oauth2.Config

	httpClient *http.Client
}

type GitHubUserInfo struct {
	Email     string `json:"email"`
	Name      string `json:"name"`
	Login     string `json:"login"`
	AvatarURL string `json:"avatar_url"`
	ID        int64  `json:"id"`
}

type GitHubEmail struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

type AuthClaims struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`

	jwt.RegisteredClaims
}

const oauthStateCookieName = "github_oauth_state"

func NewAuthService(cfg config.Config) *AuthService {
	return &AuthService{
		config: cfg,
		oauthConfig: &oauth2.Config{
			ClientID:     cfg.GitHubClientID,
			ClientSecret: cfg.GitHubClientSecret,
			RedirectURL:  cfg.GitHubRedirectURL,
			Endpoint:     github.Endpoint,
			Scopes:       []string{"read:user", "user:email"},
		},
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
}

func (s *AuthService) GenerateStateToken() (string, error) {
	buffer := make([]byte, 32)

	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("generate state token failed")
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

func (s *AuthService) SetOAuthStateCookie(c fiber.Ctx, value string) {
	c.Cookie(&fiber.Cookie{
		Name:     oauthStateCookieName,
		Value:    value,
		Path:     "/",
		HTTPOnly: true,
		Secure:   s.config.CookieSecure,
		SameSite: s.config.CookieSameSite,
		Domain:   s.config.CookieDomain,
		MaxAge:   20 * 60,
	})
}

func (s *AuthService) BuildGitHubAuthURL(state string) string {
	return s.oauthConfig.AuthCodeURL(state)
}

func (s *AuthService) IsGitHubOAuthEnabled() bool {
	return strings.TrimSpace(s.config.GitHubClientID) != "" &&
		strings.TrimSpace(s.config.GitHubClientSecret) != ""
}

func (s *AuthService) ReadOAuthStateCookie(c fiber.Ctx) string {
	return c.Cookies(oauthStateCookieName, "")
}

func (s *AuthService) SetAuthCookie(c fiber.Ctx, token string) {
	maxAge := s.config.JWTExpiresInHours * 60 * 60
	c.Cookie(&fiber.Cookie{
		Name:     s.config.AuthCookieName,
		Value:    token,
		Path:     "/",
		HTTPOnly: true,
		Secure:   s.config.CookieSecure,
		SameSite: s.config.CookieSameSite,
		Domain:   s.config.CookieDomain,
		// Expire the cookie in the past
		MaxAge: maxAge,
	})
}

func (s *AuthService) ClearOAuthStateCookie(c fiber.Ctx) {
	c.Cookie(&fiber.Cookie{
		Name:     oauthStateCookieName,
		Value:    "",
		Path:     "/",
		HTTPOnly: true,
		Secure:   s.config.CookieSecure,
		SameSite: s.config.CookieSameSite,
		Domain:   s.config.CookieDomain,
		// Expire the cookie in the past
		Expires: time.Unix(0, 0),
	})
}

func (s *AuthService) ExchangeCodeForGitHubUser(ctx context.Context, code string) (*GitHubUserInfo, error) {
	token, err := s.oauthConfig.Exchange(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("exchange auth code failed")
	}

	var userInfo GitHubUserInfo
	if err := s.fetchGitHubJSON(ctx, token.AccessToken, "https://api.github.com/user", &userInfo); err != nil {
		return nil, fmt.Errorf("fetch github user: %w", err)
	}

	userInfo.Email = strings.TrimSpace(strings.ToLower(userInfo.Email))
	userInfo.Name = strings.TrimSpace(userInfo.Name)
	userInfo.Login = strings.TrimSpace(userInfo.Login)
	userInfo.AvatarURL = strings.TrimSpace(userInfo.AvatarURL)

	if userInfo.Email == "" {
		var emails []GitHubEmail
		if err := s.fetchGitHubJSON(ctx, token.AccessToken, "https://api.github.com/user/emails", &emails); err != nil {
			return nil, fmt.Errorf("fetch github emails: %w", err)
		}
		userInfo.Email = preferredGitHubEmail(emails)
	}

	if userInfo.Email == "" {
		return nil, fmt.Errorf("github account has no verified email")
	}
	if userInfo.Name == "" {
		userInfo.Name = userInfo.Login
	}
	return &userInfo, nil
}

func (s *AuthService) fetchGitHubJSON(ctx context.Context, accessToken, url string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("create github request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "n8n-client-onboarding")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("send github request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("github returned status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return fmt.Errorf("decode github response: %w", err)
	}
	return nil
}

func preferredGitHubEmail(emails []GitHubEmail) string {
	for _, email := range emails {
		if email.Verified && email.Primary {
			return strings.TrimSpace(strings.ToLower(email.Email))
		}
	}
	for _, email := range emails {
		if email.Verified {
			return strings.TrimSpace(strings.ToLower(email.Email))
		}
	}
	return ""
}

func (s *AuthService) SignJWT(user *models.User) (string, error) {
	expiresAt := time.Now().Add(time.Duration(s.config.JWTExpiresInHours) * time.Hour)

	claims := AuthClaims{
		UserID: user.ID,
		Email:  user.Email,
		Name:   user.Name,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	signed, err := token.SignedString([]byte(s.config.JWTSecret))
	if err != nil {
		return "", fmt.Errorf("Sign jwt error")
	}

	return signed, nil
}

func (s *AuthService) ParseJWT(tokenString string) (*AuthClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &AuthClaims{}, func(token *jwt.Token) (any, error) {
		return []byte(s.config.JWTSecret), nil
	})
	if err != nil {
		return nil, fmt.Errorf("parse jwt failed: %w", err)
	}
	//convert generic claims into our custom authclaims type
	claims, ok := token.Claims.(*AuthClaims)

	if !ok || !token.Valid {
		return nil, fmt.Errorf("Invalid jwt token")
	}
	return claims, nil
}

func (s *AuthService) ClearAuthCookie(c fiber.Ctx) {
	c.Cookie(&fiber.Cookie{
		Name:     s.config.AuthCookieName,
		Value:    "",
		Path:     "/",
		HTTPOnly: true,
		Secure:   s.config.CookieSecure,
		SameSite: s.config.CookieSameSite,
		Domain:   s.config.CookieDomain,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}
