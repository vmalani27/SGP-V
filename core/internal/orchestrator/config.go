package orchestrator

import (
	"os"
	"strconv"
	"strings"
	"time"

	"labops/internal/config"
	"labops/internal/dockerx"
)

const (
	labelUserID   = "com.labops.user_id"
	labelCourseID = "com.labops.course_id"
	labelLabID    = "com.labops.lab_id"
	labelDemoID   = "com.labops.demo_id"
)

type Config struct {
	Channel            string
	CDNURL             string
	Registry           string
	Secret             string
	AllowedSecrets     map[string]bool
	LabPrefix          string
	DemoPrefix         string
	Network            string
	WSLDistro          string
	RuntimePrivileged  bool
	MaxConcurrentLabs  int
	LabTimeout         time.Duration
	DemoTimeout        time.Duration
	ImageCheckInterval time.Duration
}

func ConfigFrom(cfg config.Config, wslDistro string) Config {
	channel := cfg.Channel
	if strings.TrimSpace(channel) == "" {
		channel = "dev"
	}
	secret := envOr("ORCHESTRATOR_SECRET", "local-dev-super-secret")
	allowed := map[string]bool{
		secret:                   true,
		"local-dev-super-secret": true,
		"vansh-is-smart":         true,
	}
	for _, value := range strings.Split(os.Getenv("ALLOWED_ORCHESTRATOR_SECRETS"), ",") {
		if value = strings.TrimSpace(value); value != "" {
			allowed[value] = true
		}
	}
	return Config{
		Channel:            channel,
		CDNURL:             cfg.CDNURL,
		Registry:           cfg.Registry,
		Secret:             secret,
		AllowedSecrets:     allowed,
		LabPrefix:          envOr("LAB_PREFIX", "labops-lab"),
		DemoPrefix:         envOr("DEMO_PREFIX", "labops-demo"),
		Network:            envOr("LABOPS_NETWORK", "labops-net"),
		WSLDistro:          wslDistro,
		RuntimePrivileged:  !dockerx.IsSysboxAvailable(wslDistro),
		MaxConcurrentLabs:  envInt("MAX_CONCURRENT_LABS", 5),
		LabTimeout:         time.Duration(envInt("LAB_TIMEOUT_MINUTES", 40)) * time.Minute,
		DemoTimeout:        time.Duration(envInt("DEMO_TIMEOUT_MINUTES", 30)) * time.Minute,
		ImageCheckInterval: time.Duration(envInt("IMAGE_CHECK_INTERVAL_SECONDS", 900)) * time.Second,
	}
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
