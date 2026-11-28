package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	// Server
	ServerPort string
	ServerEnv  string
	ServerHost string // Swagger host 설정용

	// Database
	DatabaseURL string
	// DBAutoMigrate GORM AutoMigrate 실행 여부 (기본 false)
	// 운영 스키마는 Django 시절 생성 + server/migrations/*.sql 수동 적용으로 관리되며,
	// 모델과 실제 스키마(제약 이름, go-scraper 소유 캐시 테이블 등)가 달라 AutoMigrate가 위험한 DDL을 시도한다.
	DBAutoMigrate bool

	// JWT
	JWTSecretKey              string
	JWTAccessTokenExpireMin   int
	JWTRefreshTokenExpireDays int

	// Firebase
	FirebaseCredentialsPath string

	// Kakao
	KakaoRESTAPIKey string

	// Google
	GoogleClientIDIOS     string
	GoogleClientIDAndroid string
	GoogleClientIDWeb     string

	// Apple
	AppleTeamID   string
	AppleKeyID    string
	AppleClientID string // Bundle ID for Apple Sign In (APPLE_CLIENT_ID or APPLE_BUNDLE_ID)

	// SigNoz
	SigNozEndpoint string

	// Internal API
	InternalAPIKey string

	// Email (SMTP)
	EmailHost         string
	EmailPort         int
	EmailHostUser     string
	EmailHostPassword string
	EmailUseTLS       bool
	DefaultFromEmail  string

	// Admin console (/admin/v1, admin.review-maps.com)
	// ADMIN_ORIGIN이 비어 있으면 관리자 API를 등록하지 않음
	AdminOrigin         string
	AdminEmails         string // 쉼표로 구분한 관리자 Google 계정 (GSM)
	AdminGoogleClientID string // 관리자 콘솔용 Google OAuth 웹 클라이언트 ID
	AdminLoginID        string // 예비 아이디/비밀번호 로그인 (비우면 끔)
	AdminPasswordHash   string // bcrypt
	AdminDevEmail       string // 로컬 개발 전용 (SERVER_ENV=local일 때만 사용)
	PrometheusURL       string // 관리자 화면의 상세 수집 상태 조회 (비우면 끔)
}

func Load() *Config {
	return &Config{
		// Server
		ServerPort: getEnv("SERVER_PORT", "3000"),
		ServerEnv:  getEnv("SERVER_ENV", "development"),
		ServerHost: getEnv("SERVER_HOST", "localhost:3000"),

		// Database - DATABASE_URL 우선, 없으면 개별 환경변수로 구성
		DatabaseURL:   getDatabaseURL(),
		DBAutoMigrate: getEnv("DB_AUTO_MIGRATE", "false") == "true",

		// JWT
		JWTSecretKey:              getEnv("JWT_SECRET_KEY", ""),
		JWTAccessTokenExpireMin:   getEnvAsInt("JWT_ACCESS_TOKEN_EXPIRE_MINUTES", 15),
		JWTRefreshTokenExpireDays: getEnvAsInt("JWT_REFRESH_TOKEN_EXPIRE_DAYS", 7),

		// Firebase
		FirebaseCredentialsPath: getEnv("FIREBASE_CREDENTIALS_PATH", ""),

		// Kakao
		KakaoRESTAPIKey: getEnv("KAKAO_REST_API_KEY", ""),

		// Google
		GoogleClientIDIOS:     getEnv("GOOGLE_CLIENT_ID_IOS", ""),
		GoogleClientIDAndroid: getEnv("GOOGLE_CLIENT_ID_ANDROID", ""),
		GoogleClientIDWeb:     getEnv("GOOGLE_CLIENT_ID_WEB", ""),

		// Apple (APPLE_CLIENT_ID 우선, APPLE_BUNDLE_ID fallback - k8s secret 호환)
		AppleTeamID:   getEnv("APPLE_TEAM_ID", ""),
		AppleKeyID:    getEnv("APPLE_KEY_ID", ""),
		AppleClientID: getEnvWithFallback("APPLE_CLIENT_ID", "APPLE_BUNDLE_ID", ""),

		// SigNoz
		SigNozEndpoint: getEnv("SIGNOZ_ENDPOINT", ""),

		// Internal API (Scraper → Server 통신용, API_SECRET_KEY 재사용)
		InternalAPIKey: getEnvWithFallback("INTERNAL_API_KEY", "API_SECRET_KEY", ""),

		// Email (SMTP)
		EmailHost:         getEnv("EMAIL_HOST", "smtp.gmail.com"),
		EmailPort:         getEnvAsInt("EMAIL_PORT", 587),
		EmailHostUser:     getEnv("EMAIL_HOST_USER", ""),
		EmailHostPassword: getEnv("EMAIL_HOST_PASSWORD", ""),
		EmailUseTLS:       getEnvAsBool("EMAIL_USE_TLS", true),
		DefaultFromEmail:  getEnv("DEFAULT_FROM_EMAIL", ""),

		// Admin console
		AdminOrigin:         getEnv("ADMIN_ORIGIN", ""),
		AdminEmails:         getEnv("ADMIN_EMAILS", ""),
		AdminGoogleClientID: getEnv("ADMIN_GOOGLE_CLIENT_ID", ""),
		AdminLoginID:        getEnv("ADMIN_LOGIN_ID", ""),
		AdminPasswordHash:   getEnv("ADMIN_PASSWORD_HASH", ""),
		AdminDevEmail:       getEnv("ADMIN_DEV_EMAIL", ""),
		PrometheusURL:       getEnv("PROMETHEUS_URL", ""),
	}
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

// getEnvWithFallback tries primary key first, then fallback key
func getEnvWithFallback(primary, fallback, defaultValue string) string {
	if value, exists := os.LookupEnv(primary); exists && value != "" {
		return value
	}
	if value, exists := os.LookupEnv(fallback); exists && value != "" {
		return value
	}
	return defaultValue
}

func getEnvAsInt(key string, defaultValue int) int {
	if value, exists := os.LookupEnv(key); exists {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

func getEnvAsBool(key string, defaultValue bool) bool {
	if value, exists := os.LookupEnv(key); exists {
		if boolValue, err := strconv.ParseBool(value); err == nil {
			return boolValue
		}
	}
	return defaultValue
}

// getDatabaseURL returns DATABASE_URL or builds it from individual env vars
func getDatabaseURL() string {
	// 1. DATABASE_URL이 있으면 그대로 사용
	if url := os.Getenv("DATABASE_URL"); url != "" {
		return url
	}

	// 2. 개별 환경변수로 구성 (k8s secret 키 이름과 일치)
	host := getEnv("POSTGRES_HOST", "localhost")
	port := getEnv("POSTGRES_PORT", "5432")
	user := getEnv("POSTGRES_USER", "postgres")
	password := getEnv("POSTGRES_PASSWORD", "")
	dbname := getEnv("POSTGRES_DB", "reviewmaps")
	sslmode := getEnv("POSTGRES_SSLMODE", "disable")

	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
		user, password, host, port, dbname, sslmode)
}
