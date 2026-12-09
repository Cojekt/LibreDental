//go:build server

package services_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LibreDental/libredental/internal/services"
)

// In LAN server mode the backend runs on the clinic's server, so desktop settings
// and host actions (window, config file, opening the data folder) must be refused
// rather than applied to the server machine on behalf of a remote client.
func TestSystemSettingsService_HostActionsRefusedInServerMode(t *testing.T) {
	dir := t.TempDir()
	service := services.NewSystemSettingsService(dir)

	if err := service.SetTheme("dark"); err == nil {
		t.Errorf("SetTheme in server mode succeeded, want refusal")
	}
	if err := service.SetLanguage("fr"); err == nil {
		t.Errorf("SetLanguage in server mode succeeded, want refusal")
	}
	if err := service.SetWindowMode("fullscreen"); err == nil {
		t.Errorf("SetWindowMode in server mode succeeded, want refusal")
	}
	if err := service.SaveWindowSize(1600, 900); err == nil {
		t.Errorf("SaveWindowSize in server mode succeeded, want refusal")
	}
	if err := service.FlushConfig(); err == nil {
		t.Errorf("FlushConfig in server mode succeeded, want refusal")
	}
	if err := service.OpenDataDir(); err == nil {
		t.Errorf("OpenDataDir in server mode succeeded, want refusal")
	}

	if _, err := os.Stat(filepath.Join(dir, "config.json")); !os.IsNotExist(err) {
		t.Errorf("server-mode setters wrote config.json (stat err = %v)", err)
	}
	if theme, _ := service.GetTheme(); theme != "system" {
		t.Errorf("theme after refused SetTheme = %q, want \"system\"", theme)
	}

	// Locale resolution and mode detection stay available to browser clients.
	if _, err := service.GetEffectiveLocaleFromTag("fr", []string{"en", "fr"}); err != nil {
		t.Errorf("GetEffectiveLocaleFromTag in server mode: %v", err)
	}
	if isDesktop, err := service.IsDesktopMode(); err != nil || isDesktop {
		t.Errorf("IsDesktopMode in server mode = %v (err %v), want false, nil", isDesktop, err)
	}
}
