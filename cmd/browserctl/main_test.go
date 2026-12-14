package main

import (
	"bytes"
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCheckRecipe(t *testing.T) {
	root := filepath.Join("..", "..")
	var out bytes.Buffer
	if err := run(context.Background(), []string{"check-recipe", root}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "recipe ok") {
		t.Fatalf("unexpected output: %q", out.String())
	}

	files, err := checkRecipe(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"components/safe_browsing/core/browser/web_ui/web_ui_info_singleton.h",
		"chrome/browser/notifications/persistent_notification_handler.cc",
		"chrome/browser/notifications/notification_platform_bridge_android.cc",
		"chrome/browser/notifications/platform_notification_service_impl.cc",
		"chrome/browser/enterprise/connectors/analysis/content_analysis_delegate.cc",
		"chrome/browser/enterprise/connectors/analysis/files_request_handler.cc",
		"chrome/browser/enterprise/connectors/referrer_cache_utils.cc",
		"chrome/browser/enterprise/connectors/analysis/content_analysis_info.cc",
		"chrome/browser/glic/host/glic_web_client_handler.cc",
		"chrome/browser/interstitials/enterprise_util.cc",
		"chrome/browser/interstitials/chrome_settings_page_helper.cc",
		"chrome/browser/download/chrome_download_manager_delegate.cc",
		"skia/BUILD.gn",
		"components/safe_browsing/android/BUILD.gn",
		"components/safe_browsing/android/remote_database_manager.cc",
		"android_webview/renderer/BUILD.gn",
		"android_webview/renderer/aw_url_loader_throttle_provider.cc",
		"chrome/browser/component_updater/BUILD.gn",
		"chrome/browser/component_updater/registration.cc",
		"chrome/browser/safe_browsing/android/BUILD.gn",
		"chrome/browser/safe_browsing/android/safe_browsing_bridge.cc",
		"chrome/browser/password_manager/BUILD.gn",
		"chrome/browser/password_manager/android/all_passwords_bottom_sheet_controller.cc",
		"chrome/browser/ui/android/safe_browsing/BUILD.gn",
		"chrome/browser/ui/android/safe_browsing/suspicious_site_dialog_view_android.cc",
		"chrome/browser/ui/android/safe_browsing/password_protection/password_reuse_dialog_view_android.cc",
	} {
		if !slices.Contains(files, want) {
			t.Fatalf("patched files %v missing %q", files, want)
		}
	}
}
