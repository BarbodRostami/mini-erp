// Package actor بازیابی شناسه actor از metadata درخواست‌های gRPC را بر عهده دارد.
package actor

import (
	"context"
	"strings"

	"google.golang.org/grpc/metadata"
)

const (
	// MetadataKey کلید metadata ورودی که شناسه actor را منتقل می‌کند.
	MetadataKey = "x-actor-id"
	// Default وقتی هیچ actorی در metadata نباشد استفاده می‌شود.
	Default = "system"
	// MaxLength حداکثر تعداد کاراکتر مجاز برای شناسه actor است.
	MaxLength = 128
)

// Normalize مقدار خام actor را trim می‌کند، در صورت خالی بودن Default را
// برمی‌گرداند و طول آن را به MaxLength کاراکتر محدود می‌کند.
func Normalize(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return Default
	}
	runes := []rune(value)
	if len(runes) > MaxLength {
		value = string(runes[:MaxLength])
	}
	return value
}

// FromContext actor را از metadata ورودی gRPC با کلید x-actor-id می‌خواند.
// اگر metadata موجود نباشد یا مقدار آن خالی باشد Default برگردانده می‌شود.
func FromContext(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return Default
	}
	values := md.Get(MetadataKey)
	if len(values) == 0 {
		return Default
	}
	return Normalize(values[0])
}
