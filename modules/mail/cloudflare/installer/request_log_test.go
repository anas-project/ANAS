package installer

import "testing"

func TestRedactPathDropsIdentifiers(t *testing.T) {
	got := redactPath("aa7aa9753a4fffabb1d6536bcf62fb95/workers/workers/19ab1dd02d58449c858ab626721f7c41/versions/9901bba7-a217-4efa-afe6-d8cf1ad4abdf?deploy=true")
	if want := ":id/workers/workers/:id/versions/:id"; got != want {
		t.Fatalf("redactPath = %q, want %q", got, want)
	}
}
