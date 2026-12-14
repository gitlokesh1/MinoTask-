// Package config env se server ki setting padhta hai.
//
// Gupt mulya (ADMIN_PATH, secret, API key) sirf env se aate hain;
// code, log ya report me kabhi nahi likhe jaate.
package config

import (
	"os"
	"regexp"
	"strings"
)

type Config struct {
	Port          string
	DatabaseURL   string
	AdminPath     string // bina slash ke ek hissa; khali = admin band
	AdminEmail    string
	AdminPassHash string // bcrypt
	AdminPassword string // sirf pehle boot par hash karne ke liye
	WapixBaseURL  string
	WapixAPIKey   string
	WebhookSecret string
	WebDir        string
}

var adminPathRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{3,127}$`)

// NormalizeAdminPath env wale raaste ko ek hisse me badalta hai.
// Galat roop (beech me slash, bahut chhota, khaas akshar) ho to
// khali lautata hai — admin band rahega, aadha khula nahi.
func NormalizeAdminPath(raw string) string {
	p := strings.Trim(strings.TrimSpace(raw), "/")
	if !adminPathRe.MatchString(p) {
		return ""
	}
	// Public raaston se takraav nahi hona chahiye.
	switch strings.ToLower(p) {
	case "api", "health", "webhooks", "assets", "login", "admin":
		return ""
	}
	return p
}

func Load() Config {
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	webDir := strings.TrimSpace(os.Getenv("WEB_DIR"))
	if webDir == "" {
		webDir = "web/dist"
	}
	return Config{
		Port:          port,
		DatabaseURL:   strings.TrimSpace(os.Getenv("DATABASE_URL")),
		AdminPath:     NormalizeAdminPath(os.Getenv("ADMIN_PATH")),
		AdminEmail:    strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))),
		AdminPassHash: strings.TrimSpace(os.Getenv("ADMIN_PASSWORD_HASH")),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
		WapixBaseURL:  strings.TrimRight(strings.TrimSpace(os.Getenv("WAPIX_BASE_URL")), "/"),
		WapixAPIKey:   strings.TrimSpace(os.Getenv("WAPIX_API_KEY")),
		WebhookSecret: os.Getenv("WAPIX_WEBHOOK_SECRET"),
		WebDir:        webDir,
	}
}

// AdminEnabled batata hai ki admin panel/API chalu hai ya nahi.
// Gupt raasta aur admin pehchan dono zaroori hain.
func (c Config) AdminEnabled() bool {
	return c.AdminPath != "" && c.AdminEmail != "" &&
		(c.AdminPassHash != "" || c.AdminPassword != "")
}
