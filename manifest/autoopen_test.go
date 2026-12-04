package manifest

import (
	"strings"
	"testing"
)

func autoOpenManifest() Manifest {
	item := baseManifest()
	item.Agent.Tools[0].Handler = Handler{
		Kind:   HandlerUI,
		Method: "chart.select",
		Target: TargetAny,
	}
	item.Agent.Tools[0].AutoOpen = true
	item.Permissions.Popups = true
	return item
}

func TestAutoOpenRequiresUIHandler(t *testing.T) {
	item := baseManifest()
	item.Agent.Tools[0].AutoOpen = true
	err := item.Validate()
	if err == nil || !strings.Contains(err.Error(), "autoOpen is only valid for ui handlers") {
		t.Fatalf("want ui-handler error, got %v", err)
	}
}

func TestAutoOpenRequiresPopupsPermission(t *testing.T) {
	item := autoOpenManifest()
	item.Permissions.Popups = false
	err := item.Validate()
	if err == nil || !strings.Contains(err.Error(), "autoOpen requires permissions.popups") {
		t.Fatalf("want popups error, got %v", err)
	}
}

func TestAutoOpenRequiresUIOpenRequirement(t *testing.T) {
	item := autoOpenManifest()
	disabled := false
	item.Agent.Tools[0].RequiresUIOpen = &disabled
	err := item.Validate()
	if err == nil || !strings.Contains(err.Error(), "autoOpen requires requiresUiOpen") {
		t.Fatalf("want requiresUiOpen error, got %v", err)
	}
}

func TestAutoOpenValidManifest(t *testing.T) {
	item := autoOpenManifest()
	if err := item.Validate(); err != nil {
		t.Fatalf("want valid manifest, got %v", err)
	}
}
