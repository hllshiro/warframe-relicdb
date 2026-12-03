package main

import "testing"

func TestAppVersionFallsBack(t *testing.T) {
	if appVersion != "0.0.0-dev" {
		t.Fatalf("默认版本号应为 0.0.0-dev，实际 %q", appVersion)
	}
}
