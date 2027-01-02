package service

import "testing"

func TestCleanReviewFields(t *testing.T) {
	got, err := cleanReviewFields([]string{"marketing", "profile_photo", "marketing"}, "Indonesia")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "profile_photo" || got[1] != "marketing" {
		t.Fatalf("fields = %#v", got)
	}
	if _, err := cleanReviewFields(nil, "Indonesia"); err == nil {
		t.Fatal("expected empty fields to fail")
	}
	if _, err := cleanReviewFields([]string{"passport"}, "Indonesia"); err == nil {
		t.Fatal("expected passport to fail for Indonesia")
	}
	if _, err := cleanReviewFields([]string{"unknown"}, "Japan"); err == nil {
		t.Fatal("expected unknown field to fail")
	}
}

func TestCleanReviewNote(t *testing.T) {
	got, err := cleanReviewNote("  Fix the bank account name.  ")
	if err != nil {
		t.Fatal(err)
	}
	if got != "Fix the bank account name." {
		t.Fatalf("note = %q", got)
	}
	if _, err := cleanReviewNote("   "); err == nil {
		t.Fatal("expected empty description to fail")
	}
}
