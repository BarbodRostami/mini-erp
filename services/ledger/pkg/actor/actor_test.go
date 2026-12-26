package actor

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"google.golang.org/grpc/metadata"
)

func TestNormalize(t *testing.T) {
	if got := Normalize(""); got != Default {
		t.Fatalf("Normalize empty = %q, want %q", got, Default)
	}
	if got := Normalize("   "); got != Default {
		t.Fatalf("Normalize spaces = %q, want %q", got, Default)
	}
	if got := Normalize("  alice  "); got != "alice" {
		t.Fatalf("Normalize trim = %q, want alice", got)
	}
	long := strings.Repeat("ب", MaxLength+20)
	got := Normalize(long)
	if utf8.RuneCountInString(got) != MaxLength {
		t.Fatalf("Normalize long length = %d, want %d", utf8.RuneCountInString(got), MaxLength)
	}
	if !strings.HasPrefix(long, got) {
		t.Fatal("Normalize long should keep prefix")
	}
}

func TestFromContext(t *testing.T) {
	if got := FromContext(context.Background()); got != Default {
		t.Fatalf("background actor = %q, want %q", got, Default)
	}

	md := metadata.Pairs(MetadataKey, "  alice  ")
	ctx := metadata.NewIncomingContext(context.Background(), md)
	if got := FromContext(ctx); got != "alice" {
		t.Fatalf("metadata actor = %q, want alice", got)
	}

	emptyCtx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(MetadataKey, "   "))
	if got := FromContext(emptyCtx); got != Default {
		t.Fatalf("empty metadata actor = %q, want %q", got, Default)
	}

	long := strings.Repeat("x", MaxLength+50)
	longCtx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(MetadataKey, long))
	if got := FromContext(longCtx); got != long[:MaxLength] {
		t.Fatalf("long metadata actor length = %d, want %d", len(got), MaxLength)
	}
}
