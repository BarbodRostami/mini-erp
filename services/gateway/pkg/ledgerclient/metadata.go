package ledgerclient

import (
	"context"

	"google.golang.org/grpc/metadata"
)

// ActorMetadataKey کلید metadata خروجی gRPC است که شناسه actor را به ledger
// منتقل می‌کند.
const ActorMetadataKey = "x-actor-id"

// WithActor شناسه actor غیرخالی را با metadata.AppendToOutgoingContext به
// context خروجی gRPC اضافه می‌کند. برای actorID خالی، ctx بدون تغییر
// برگردانده می‌شود.
func WithActor(ctx context.Context, actorID string) context.Context {
	if actorID == "" {
		return ctx
	}
	return metadata.AppendToOutgoingContext(ctx, ActorMetadataKey, actorID)
}
