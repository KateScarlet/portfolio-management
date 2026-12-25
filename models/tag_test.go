package models

import (
	"strings"
	"testing"
	"uuid"
)

func TestValidateTagName(t *testing.T) {
	if _, err := ValidateTagName(""); err == nil {
		t.Fatal("expected error for empty name")
	}
	if _, err := ValidateTagName("   "); err == nil {
		t.Fatal("expected error for whitespace name")
	}
	got, err := ValidateTagName("  美股核心  ")
	if err != nil || got != "美股核心" {
		t.Fatalf("unexpected result: %q, %v", got, err)
	}
	tooLong := strings.Repeat("标", MaxTagNameLen+1)
	if _, err := ValidateTagName(tooLong); err == nil {
		t.Fatal("expected error for overlong name")
	}
	exactMax := strings.Repeat("标", MaxTagNameLen)
	if got, err := ValidateTagName(exactMax); err != nil || got != exactMax {
		t.Fatalf("expected max-length rune name to pass, got err=%v", err)
	}
}

func TestValidateTagGroupName(t *testing.T) {
	if got, err := ValidateTagGroupName("   "); err != nil || got != "" {
		t.Fatalf("expected empty group allowed, got %q, %v", got, err)
	}
	if got, err := ValidateTagGroupName(" 行业 "); err != nil || got != "行业" {
		t.Fatalf("unexpected group result: %q, %v", got, err)
	}
	if _, err := ValidateTagGroupName(strings.Repeat("组", MaxTagGroupLen+1)); err == nil {
		t.Fatal("expected error for overlong group name")
	}
}

func TestNormalizeTagColor(t *testing.T) {
	got, err := NormalizeTagColor(" ")
	if err != nil || got != DefaultTagColor {
		t.Fatalf("expected default color %q, got %q, %v", DefaultTagColor, got, err)
	}
	got, err = NormalizeTagColor(" #0ea5e9 ")
	if err != nil || got != "#0EA5E9" {
		t.Fatalf("expected #0EA5E9, got %q, %v", got, err)
	}
	for _, bad := range []string{"#fff", "0EA5E9", "#GGGGGG", "#1234567", "red"} {
		if _, err := NormalizeTagColor(bad); err == nil {
			t.Errorf("expected error for color %q", bad)
		}
	}
}

func TestFormatTagCSVLabel(t *testing.T) {
	if got := FormatTagCSVLabel(Tag{Name: "核心"}); got != "核心" {
		t.Fatalf("unexpected label: %q", got)
	}
	if got := FormatTagCSVLabel(Tag{GroupName: "地区", Name: "美股"}); got != "地区:美股" {
		t.Fatalf("unexpected grouped label: %q", got)
	}
}

func TestSortTags(t *testing.T) {
	idA := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	idB := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	tags := []Tag{
		{ID: idA, GroupName: "", Name: "未分组B", SortOrder: 1},
		{ID: idB, GroupName: "", Name: "未分组A", SortOrder: 0},
		{ID: idA, GroupName: "行业", Name: "科技", SortOrder: 2},
		{ID: idB, GroupName: "行业", Name: "消费", SortOrder: 1},
		{ID: idA, GroupName: "地区", Name: "美股", SortOrder: 0},
	}
	SortTags(tags)
	want := []string{"地区:美股", "行业:消费", "行业:科技", "未分组A", "未分组B"}
	for i, w := range want {
		if got := FormatTagCSVLabel(tags[i]); got != w {
			t.Fatalf("index %d: got %q, want %q", i, got, w)
		}
	}
}
