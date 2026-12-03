package main

import "testing"

func TestAppVersionFallsBack(t *testing.T) {
	if appVersion == "" {
		t.Fatal("appVersion 不能为空，默认应为 0.0.0-dev")
	}
}
