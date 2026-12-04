package manifest

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCameraPermissionRoundTrips(t *testing.T) {
	item := baseManifest()
	item.Permissions.Camera = true

	data, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	parsed, err := Parse(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !parsed.Permissions.Camera {
		t.Fatal("camera permission was dropped")
	}
}

func TestCameraPermissionDefaultsToFalse(t *testing.T) {
	data, err := json.Marshal(baseManifest())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	parsed, err := Parse(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.Permissions.Camera {
		t.Fatal("camera must default to false")
	}
}

func TestLLMPermissionRoundTrips(t *testing.T) {
	item := baseManifest()
	item.Permissions.LLM = true

	data, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	parsed, err := Parse(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !parsed.Permissions.LLM {
		t.Fatal("llm permission was dropped")
	}
}

func TestLLMPermissionDefaultsToFalse(t *testing.T) {
	data, err := json.Marshal(baseManifest())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	parsed, err := Parse(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.Permissions.LLM {
		t.Fatal("llm must default to false")
	}
}

func TestLLMPermissionRejectsNonBoolean(t *testing.T) {
	data, err := json.Marshal(baseManifest())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	payload := strings.Replace(string(data), `"agentTools":true`, `"agentTools":true,"llm":"yes"`, 1)
	if payload == string(data) {
		t.Fatal("test fixture did not contain agentTools")
	}
	if _, err := Parse([]byte(payload)); err == nil || !strings.Contains(err.Error(), "llm") {
		t.Fatalf("want decode error mentioning llm, got %v", err)
	}
}

func TestCameraPermissionRejectsNonBoolean(t *testing.T) {
	data, err := json.Marshal(baseManifest())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	payload := strings.Replace(string(data), `"agentTools":true`, `"agentTools":true,"camera":"yes"`, 1)
	if payload == string(data) {
		t.Fatal("test fixture did not contain agentTools")
	}
	if _, err := Parse([]byte(payload)); err == nil || !strings.Contains(err.Error(), "camera") {
		t.Fatalf("want decode error mentioning camera, got %v", err)
	}
}
