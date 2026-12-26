package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

//go:embed index.html checks.html compare.html consolidate.html gemini-vs-deepinfra.html errors.html mongo.html
var content embed.FS

const (
	cookieName     = "llmdash_session"
	oauthStateCook = "llmdash_oauth_state"
	defaultAllowed = "info@deliverypilot.net"
)

// Credentials, Azure Entra ID settings, and signing key come from the environment (Fly secrets in prod).
type config struct {
	user        string
	pass        string
	secret      string
	azureTenant string
	azureClient string
	azureSecret string
	allowedUser string
	store       Store
}

func (c config) azureEnabled() bool {
	return c.azureTenant != "" && c.azureClient != "" && c.azureSecret != ""
}

func (c config) isAllowedUser(email string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return false
	}
	allow := c.allowedUser
	if allow == "" {
		allow = defaultAllowed
	}
	for _, entry := range strings.Split(allow, ",") {
		if strings.ToLower(strings.TrimSpace(entry)) == email {
			return true
		}
	}
	return false
}

func main() {
	allowed := os.Getenv("ALLOWED_USER")
	if allowed == "" {
		allowed = defaultAllowed
	}
	cfg := config{
		user:        os.Getenv("DASH_USER"),
		pass:        os.Getenv("DASH_PASS"),
		secret:      os.Getenv("SESSION_SECRET"),
		azureTenant: os.Getenv("AZURE_TENANT_ID"),
		azureClient: os.Getenv("AZURE_CLIENT_ID"),
		azureSecret: os.Getenv("AZURE_CLIENT_SECRET"),
		allowedUser: allowed,
		store:       newStore(),
	}
	if cfg.azureEnabled() {
		log.Printf("Azure Entra ID SSO enabled (tenant=%s, allowed=%s)", cfg.azureTenant, cfg.allowedUser)
	} else {
		log.Println("Azure Entra ID SSO not configured (AZURE_TENANT_ID / AZURE_CLIENT_ID / AZURE_CLIENT_SECRET)")
	}
	if !cfg.azureEnabled() && (cfg.user == "" || cfg.pass == "") {
		log.Println("WARNING: Neither Azure SSO nor DASH_USER / DASH_PASS set — login will reject everyone")
	}
	if cfg.secret == "" {
		cfg.secret = "dev-insecure-secret-change-me"
		log.Println("WARNING: SESSION_SECRET not set — using insecure dev secret")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/auth/login", cfg.azureLoginHandler)
	mux.HandleFunc("/auth/callback", cfg.azureCallbackHandler)
	mux.HandleFunc("/api/config", cfg.configHandler)
	mux.HandleFunc("/api/login", cfg.loginHandler)
	mux.HandleFunc("/api/logout", logoutHandler)
	mux.HandleFunc("/api/me", cfg.meHandler)
	mux.HandleFunc("/api/settings", cfg.settingsHandler)
	mux.HandleFunc("/api/usage", cfg.usageHandler)
	mux.HandleFunc("/api/today", cfg.todayHandler)
	mux.HandleFunc("/api/dbstatus", cfg.dbStatusHandler)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("/", staticHandler)

	log.Printf("LLM usage dashboard listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

// ---------- Azure Entra ID (OIDC) handlers ----------

func (c config) configHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"azureEnabled":    c.azureEnabled(),
		"passwordEnabled": c.user != "" && c.pass != "",
		"allowedUser":     c.allowedUser,
	})
}

func (c config) redirectURI(r *http.Request) string {
	scheme := "http"
	if isHTTPS(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/auth/callback"
}

func randomState() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (c config) azureLoginHandler(w http.ResponseWriter, r *http.Request) {
	if !c.azureEnabled() {
		http.Error(w, "Azure login is not configured", http.StatusServiceUnavailable)
		return
	}
	state, err := randomState()
	if err != nil {
		http.Error(w, "failed to generate state", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCook,
		Value:    state,
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600,
	})
	primaryUser := strings.TrimSpace(strings.Split(c.allowedUser, ",")[0])
	q := url.Values{}
	q.Set("client_id", c.azureClient)
	q.Set("response_type", "code")
	q.Set("redirect_uri", c.redirectURI(r))
	q.Set("response_mode", "query")
	q.Set("scope", "openid profile email")
	q.Set("state", state)
	if primaryUser != "" {
		q.Set("login_hint", primaryUser)
	}
	authURL := fmt.Sprintf("https://login.microsoftonline.com/%s/oauth2/v2.0/authorize?%s",
		url.PathEscape(c.azureTenant), q.Encode())
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (c config) azureCallbackHandler(w http.ResponseWriter, r *http.Request) {
	if !c.azureEnabled() {
		http.Error(w, "Azure login is not configured", http.StatusServiceUnavailable)
		return
	}
	if errMsg := r.URL.Query().Get("error"); errMsg != "" {
		desc := r.URL.Query().Get("error_description")
		http.Redirect(w, r, "/?auth_error="+url.QueryEscape(errMsg+": "+desc), http.StatusFound)
		return
	}
	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	ck, err := r.Cookie(oauthStateCook)
	if err != nil || state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(ck.Value)) != 1 {
		http.Redirect(w, r, "/?auth_error="+url.QueryEscape("Invalid OAuth state. Please try again."), http.StatusFound)
		return
	}
	// Clear state cookie
	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCook,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})

	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	tokenURL := fmt.Sprintf("https://login.microsoftonline.com/%s/oauth2/v2.0/token", url.PathEscape(c.azureTenant))
	form := url.Values{}
	form.Set("client_id", c.azureClient)
	form.Set("client_secret", c.azureSecret)
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", c.redirectURI(r))
	form.Set("scope", "openid profile email")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		http.Redirect(w, r, "/?auth_error="+url.QueryEscape("Token request error"), http.StatusFound)
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		http.Redirect(w, r, "/?auth_error="+url.QueryEscape("Azure token exchange failed"), http.StatusFound)
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		log.Printf("azure token exchange failed: HTTP %d: %s", resp.StatusCode, string(body))
		http.Redirect(w, r, "/?auth_error="+url.QueryEscape(fmt.Sprintf("Azure token error (HTTP %d)", resp.StatusCode)), http.StatusFound)
		return
	}

	var tok struct {
		IDToken string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &tok); err != nil || tok.IDToken == "" {
		http.Redirect(w, r, "/?auth_error="+url.QueryEscape("Missing ID token from Azure"), http.StatusFound)
		return
	}

	email, err := extractIDTokenUser(tok.IDToken)
	if err != nil {
		http.Redirect(w, r, "/?auth_error="+url.QueryEscape("Could not read Azure user identity"), http.StatusFound)
		return
	}
	if !c.isAllowedUser(email) {
		log.Printf("azure login denied for %q (allowed=%q)", email, c.allowedUser)
		http.Redirect(w, r, "/?auth_error="+url.QueryEscape(fmt.Sprintf("Account %s is not authorized. Sign in as %s.", email, c.allowedUser)), http.StatusFound)
		return
	}

	normalized := strings.ToLower(strings.TrimSpace(email))
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    makeToken(normalized, c.secret),
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   60 * 60 * 24 * 365, // 1 year
	})
	http.Redirect(w, r, "/", http.StatusFound)
}

func extractIDTokenUser(idToken string) (string, error) {
	parts := strings.Split(idToken, ".")
	if len(parts) < 2 {
		return "", fmt.Errorf("invalid jwt")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", err
	}
	var claims struct {
		PreferredUsername string `json:"preferred_username"`
		Email             string `json:"email"`
		UPN               string `json:"upn"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return "", err
	}
	for _, candidate := range []string{claims.PreferredUsername, claims.Email, claims.UPN} {
		if strings.TrimSpace(candidate) != "" {
			return strings.TrimSpace(candidate), nil
		}
	}
	return "", fmt.Errorf("no username claim")
}

// ---------- Password login fallback ----------

func (c config) loginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		User string `json:"user"`
		Pass string `json:"pass"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	userOK := c.user != "" && subtle.ConstantTimeCompare([]byte(strings.ToLower(strings.TrimSpace(body.User))), []byte(strings.ToLower(strings.TrimSpace(c.user)))) == 1
	passOK := c.pass != "" && subtle.ConstantTimeCompare([]byte(body.Pass), []byte(c.pass)) == 1
	if !userOK || !passOK {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid credentials"})
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    makeToken(strings.ToLower(strings.TrimSpace(c.user)), c.secret),
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   60 * 60 * 24 * 365, // 1 year
	})
	writeJSON(w, http.StatusOK, map[string]string{"user": c.user})
}

func logoutHandler(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func (c config) meHandler(w http.ResponseWriter, r *http.Request) {
	ck, err := r.Cookie(cookieName)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if user, ok := verifyToken(ck.Value, c.secret); ok {
		writeJSON(w, http.StatusOK, map[string]string{"user": user})
		return
	}
	w.WriteHeader(http.StatusUnauthorized)
}

func staticHandler(w http.ResponseWriter, r *http.Request) {
	var file string
	switch r.URL.Path {
	case "/", "/index.html":
		file = "index.html"
	case "/checks", "/checks.html":
		file = "checks.html"
	case "/compare", "/compare.html":
		file = "compare.html"
	case "/consolidate", "/consolidate.html":
		file = "consolidate.html"
	case "/gemini-vs-deepinfra", "/gemini-vs-deepinfra.html":
		file = "gemini-vs-deepinfra.html"
	case "/errors", "/errors.html":
		file = "errors.html"
	case "/mongo", "/mongo.html":
		file = "mongo.html"
	default:
		http.NotFound(w, r)
		return
	}
	b, err := content.ReadFile(file)
	if err != nil {
		http.Error(w, "not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(b)
}

// ---------- helpers ----------

func makeToken(user, secret string) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(user))
	return payload + "." + sign(payload, secret)
}

func verifyToken(token, secret string) (string, bool) {
	parts := strings.SplitN(token, ".", 2)
	if len(parts) != 2 {
		return "", false
	}
	if !hmac.Equal([]byte(sign(parts[0], secret)), []byte(parts[1])) {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", false
	}
	return string(raw), true
}

func sign(value, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(value))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (c config) currentUser(r *http.Request) (string, bool) {
	ck, err := r.Cookie(cookieName)
	if err != nil {
		return "", false
	}
	return verifyToken(ck.Value, c.secret)
}

// ---------- settings (stored in MongoDB Atlas) ----------

func (c config) settingsHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := c.currentUser(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	switch r.Method {
	case http.MethodGet:
		c.seedFromVault(ctx, user)
		data, err := c.store.Get(ctx, user)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if data == nil {
			data = map[string]any{}
		}
		writeJSON(w, http.StatusOK, data)
	case http.MethodPost:
		var data map[string]any
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := c.store.Set(ctx, user, data); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (c config) dbStatusHandler(w http.ResponseWriter, r *http.Request) {
	if _, ok := c.currentUser(r); !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	db := os.Getenv("MONGODB_DB")
	if db == "" {
		db = "llmdash"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"backend":         c.store.Kind(),
		"connected":       c.store.Kind() == "mongodb",
		"database":        db,
		"collection":      "settings",
		"uriConfigured":   os.Getenv("MONGODB_URI") != "",
		"cacheTTLSeconds": int(usageCacheTTL().Seconds()),
	})
}

// seedFromVault populates the user's stored provider API keys from environment
// variables (Fly secrets, originally sourced from the Azure dp-kv-deliverypilot Key Vault).
func (c config) seedFromVault(ctx context.Context, user string) {
	data, err := c.store.Get(ctx, user)
	if err != nil {
		return
	}
	if data == nil {
		data = map[string]any{}
	}
	keys, _ := data["keys"].(map[string]any)
	if keys == nil {
		keys = map[string]any{}
		data["keys"] = keys
	}
	changed := false
	seed := func(field, env string) {
		if cur, _ := keys[field].(string); cur == "" {
			if v := os.Getenv(env); v != "" {
				keys[field] = v
				changed = true
			}
		}
	}
	seed("gemini", "GEMINI_API_KEY")
	seed("claude", "ANTHROPIC_API_KEY")
	seed("deepinfra", "DEEPINFRA_API_KEY")
	seed("openrouter", "OPENROUTER_API_KEY")
	seed("fal", "FAL_API_KEY")
	seed("runpod", "RUNPOD_API_KEY")
	if changed {
		if err := c.store.Set(ctx, user, data); err != nil {
			log.Printf("seedFromVault save failed: %v", err)
		}
	}
}

// usageHandler pulls live usage & leftover credits server-side for DeepInfra, OpenRouter,
// fal.ai, and RunPod using keys saved in Atlas/secrets.
// Pass ?force=1 to bypass cache. Cache TTL is USAGE_CACHE_TTL seconds (default 1h).
func (c config) usageHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := c.currentUser(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	c.seedFromVault(ctx, user)
	data, err := c.store.Get(ctx, user)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if data == nil {
		data = map[string]any{}
	}

	force := r.URL.Query().Get("force") == "1"
	ttl := usageCacheTTL()
	out := map[string]any{"cached": false}
	dirty := false

	// Helper to fetch a provider with caching & stale fallback
	pull := func(name string, fetchFn func(string) (map[string]any, error)) {
		if !force {
			if cached, _, ok := readCache(data, name, ttl); ok {
				out[name] = cached
				return
			}
		}
		key := nestedString(data, "keys", name)
		if key == "" {
			out[name] = nil
			return
		}
		val, ferr := fetchFn(key)
		if ferr != nil {
			if cached, _, ok := readCache(data, name, 0); ok {
				out[name] = cached
			} else {
				out[name] = nil
			}
			out[name+"Error"] = ferr.Error()
			return
		}
		out[name] = val
		writeCache(data, name, val)
		dirty = true
		if cost, ok := val["cost"].(float64); ok && cost > 0 {
			if _, derr := c.store.RecordDaily(ctx, user, today(), name, cost); derr != nil {
				log.Printf("record daily %s failed: %v", name, derr)
			}
		}
	}

	pull("deepinfra", func(key string) (map[string]any, error) {
		cost, requests, tokens, ferr := fetchDeepInfraUsage(ctx, key)
		if ferr != nil {
			return nil, ferr
		}
		return map[string]any{"cost": cost, "requests": requests, "tokens": tokens}, nil
	})
	pull("openrouter", func(key string) (map[string]any, error) {
		return fetchOpenRouterUsage(ctx, key)
	})
	pull("fal", func(key string) (map[string]any, error) {
		return fetchFalCredits(ctx, key)
	})
	pull("runpod", func(key string) (map[string]any, error) {
		return fetchRunPodCredits(ctx, key)
	})

	if dirty {
		if serr := c.store.Set(ctx, user, data); serr != nil {
			log.Printf("usage cache save failed: %v", serr)
		}
	}

	out["today"] = c.todaySpend(ctx, user)
	writeJSON(w, http.StatusOK, out)
}

func (c config) todayHandler(w http.ResponseWriter, r *http.Request) {
	user, ok := c.currentUser(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, map[string]any{"date": today(), "today": c.todaySpend(ctx, user)})
}

func today() string { return time.Now().UTC().Format("2006-01-02") }

func (c config) todaySpend(ctx context.Context, user string) map[string]float64 {
	out := map[string]float64{}
	entries, err := c.store.GetDaily(ctx, user, today())
	if err != nil {
		log.Printf("get daily failed: %v", err)
		return out
	}
	for _, e := range entries {
		out[e.Provider] = e.Last - e.Opening
	}
	return out
}

const defaultUsageCacheTTL = time.Hour

func usageCacheTTL() time.Duration {
	if s := os.Getenv("USAGE_CACHE_TTL"); s != "" {
		if secs, err := strconv.Atoi(s); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
	}
	return defaultUsageCacheTTL
}

func readCache(data map[string]any, provider string, ttl time.Duration) (map[string]any, time.Duration, bool) {
	cache, ok := data["cache"].(map[string]any)
	if !ok {
		return nil, 0, false
	}
	entry, ok := cache[provider].(map[string]any)
	if !ok {
		return nil, 0, false
	}
	tsRaw, ok := entry["fetchedAt"].(string)
	if !ok {
		return nil, 0, false
	}
	ts, err := time.Parse(time.RFC3339, tsRaw)
	if err != nil {
		return nil, 0, false
	}
	val, ok := entry["value"].(map[string]any)
	if !ok {
		return nil, 0, false
	}
	age := time.Since(ts)
	if ttl > 0 && age > ttl {
		return nil, age, false
	}
	return val, age, true
}

func writeCache(data map[string]any, provider string, value map[string]any) {
	cache, ok := data["cache"].(map[string]any)
	if !ok {
		cache = map[string]any{}
		data["cache"] = cache
	}
	cache[provider] = map[string]any{
		"value":     value,
		"fetchedAt": time.Now().UTC().Format(time.RFC3339),
	}
}

// fetchDeepInfraUsage calls DeepInfra's billing usage endpoint (requires 'billing:read' scope).
func fetchDeepInfraUsage(ctx context.Context, key string) (cost float64, requests int64, tokens int64, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.deepinfra.com/payment/usage?from=current", nil)
	if err != nil {
		return 0, 0, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, 0, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusForbidden {
		return 0, 0, 0, fmt.Errorf("deepinfra HTTP 403: API key missing 'billing:read' scope")
	}
	if resp.StatusCode != http.StatusOK {
		return 0, 0, 0, fmt.Errorf("deepinfra HTTP %d", resp.StatusCode)
	}

	// Parse flexibly across DeepInfra's payment/usage JSON format
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return 0, 0, 0, err
	}
	// If total_cost / total_usd is present at top level
	if v, ok := raw["total"].(float64); ok {
		cost = v
	} else if v, ok := raw["total_cost"].(float64); ok {
		cost = v
	} else if items, ok := raw["usage"].([]any); ok {
		for _, it := range items {
			m, _ := it.(map[string]any)
			if m == nil {
				continue
			}
			if c, ok := m["cost"].(float64); ok {
				cost += c
			}
			if r, ok := m["requests"].(float64); ok {
				requests += int64(r)
			}
			if t, ok := m["tokens"].(float64); ok {
				tokens += int64(t)
			}
		}
	}
	return cost, requests, tokens, nil
}

// fetchOpenRouterUsage pulls key usage + account credits left from OpenRouter.
func fetchOpenRouterUsage(ctx context.Context, key string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://openrouter.ai/api/v1/credits", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("openrouter HTTP %d", resp.StatusCode)
	}
	var out struct {
		Data struct {
			TotalCredits float64 `json:"total_credits"`
			TotalUsage   float64 `json:"total_usage"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	left := out.Data.TotalCredits - out.Data.TotalUsage
	if left < 0 {
		left = 0
	}
	return map[string]any{
		"cost":        out.Data.TotalUsage,
		"creditsLeft": left,
	}, nil
}

// fetchFalCredits pulls remaining credit balance from fal.ai (requires BILLING/READONLY key).
func fetchFalCredits(ctx context.Context, key string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.fal.ai/v1/account/billing?expand=credits", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Key "+key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("fal.ai HTTP 403: key lacks 'billing:usage:read' permission")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fal.ai HTTP %d", resp.StatusCode)
	}
	var out struct {
		Credits struct {
			CurrentBalance float64 `json:"current_balance"`
		} `json:"credits"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return map[string]any{"creditsLeft": out.Credits.CurrentBalance}, nil
}

// fetchRunPodCredits pulls remaining clientBalance and currentSpendPerHr from RunPod GraphQL.
func fetchRunPodCredits(ctx context.Context, key string) (map[string]any, error) {
	payload := strings.NewReader(`{"query":"query { myself { email clientBalance currentSpendPerHr } }"}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.runpod.io/graphql", payload)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("runpod HTTP %d", resp.StatusCode)
	}
	var out struct {
		Data struct {
			Myself struct {
				Email             string  `json:"email"`
				ClientBalance     float64 `json:"clientBalance"`
				CurrentSpendPerHr float64 `json:"currentSpendPerHr"`
			} `json:"myself"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return map[string]any{
		"creditsLeft": out.Data.Myself.ClientBalance,
		"spendPerHr":  out.Data.Myself.CurrentSpendPerHr,
		"email":       out.Data.Myself.Email,
	}, nil
}

func nestedString(data map[string]any, a, b string) string {
	if data == nil {
		return ""
	}
	inner, ok := data[a].(map[string]any)
	if !ok {
		return ""
	}
	s, _ := inner[b].(string)
	return s
}
