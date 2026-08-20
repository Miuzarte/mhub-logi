package mhublogi

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestButtonMapping(t *testing.T) {
	buttons := []int{6, 7, 8, 9, 10, 11}
	for _, logical := range buttons {
		bit, ok := buttonBit(logical)
		if !ok {
			t.Fatalf("buttonBit(%d) not found", logical)
		}
		got, ok := bitButton(bit)
		if !ok || got != logical {
			t.Fatalf("bit %d maps to %d, want %d", bit, got, logical)
		}
	}
	// 标准键 1..5 由钩子 (XButton) 派发, 扩展不应映射, 避免双发
	for _, b := range []int{1, 2, 3, 4, 5} {
		if _, ok := buttonBit(b); ok {
			t.Fatalf("buttonBit(%d) should not be mapped", b)
		}
	}
	if _, ok := bitButton(0x0B); ok {
		t.Fatal("bitButton(11) should not be mapped")
	}
}

func TestNewExtensionSettings(t *testing.T) {
	ext, err := newExtension(json.RawMessage(`{"pid":50495}`), nil)
	if err != nil {
		t.Fatalf("newExtension: %v", err)
	}
	if got := ext.(*logitechExt).pid; got != 50495 {
		t.Fatalf("pid = %d, want 50495", got)
	}
	if _, err := newExtension(json.RawMessage(`{bad`), nil); err == nil {
		t.Fatal("invalid settings should fail")
	}
}

func TestNewExtensionEmptySettings(t *testing.T) {
	ext, err := newExtension(nil, nil)
	if err != nil {
		t.Fatalf("newExtension: %v", err)
	}
	if got := ext.(*logitechExt).pid; got != 0 {
		t.Fatalf("pid = %d, want 0", got)
	}
}

func TestNewExtensionBadLogf(t *testing.T) {
	ext, err := newExtension(nil, nil)
	if err != nil {
		t.Fatalf("newExtension: %v", err)
	}
	le := ext.(*logitechExt)
	le.logf("no panic: %v", strings.NewReader(""))
}
