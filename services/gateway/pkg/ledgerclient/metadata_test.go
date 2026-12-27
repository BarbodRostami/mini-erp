package ledgerclient

import (
	"context"
	"testing"

	"google.golang.org/grpc/metadata"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
)

func TestActorMetadataKey(t *testing.T) {
	if ActorMetadataKey != "x-actor-id" {
		t.Fatalf("ActorMetadataKey = %q, want x-actor-id", ActorMetadataKey)
	}
}

func TestWithActorAddsOutgoingMetadata(t *testing.T) {
	base := context.Background()
	ctx := WithActor(base, "user-42")

	md, ok := metadata.FromOutgoingContext(ctx)
	if !ok {
		t.Fatal("expected outgoing metadata on context")
	}
	got := md.Get(ActorMetadataKey)
	if len(got) != 1 || got[0] != "user-42" {
		t.Fatalf("actor metadata = %v, want [user-42]", got)
	}
	if baseMD, ok := metadata.FromOutgoingContext(base); ok && len(baseMD.Get(ActorMetadataKey)) != 0 {
		t.Fatalf("base context unexpectedly modified: %v", baseMD)
	}
}

func TestWithActorEmptyIsNoop(t *testing.T) {
	t.Run("background context", func(t *testing.T) {
		ctx := WithActor(context.Background(), "")
		if md, ok := metadata.FromOutgoingContext(ctx); ok && len(md.Get(ActorMetadataKey)) != 0 {
			t.Fatalf("unexpected actor metadata %v", md.Get(ActorMetadataKey))
		}
	})

	t.Run("existing metadata preserved", func(t *testing.T) {
		base := metadata.AppendToOutgoingContext(context.Background(), "x-request-id", "req-1")
		ctx := WithActor(base, "")

		md, ok := metadata.FromOutgoingContext(ctx)
		if !ok {
			t.Fatal("expected outgoing metadata on context")
		}
		if got := md.Get(ActorMetadataKey); len(got) != 0 {
			t.Fatalf("unexpected actor metadata %v", got)
		}
		if got := md.Get("x-request-id"); len(got) != 1 || got[0] != "req-1" {
			t.Fatalf("x-request-id = %v, want [req-1]", got)
		}
	})
}

func TestWithActorPreservesExistingMetadata(t *testing.T) {
	base := metadata.AppendToOutgoingContext(context.Background(), "x-request-id", "req-7")
	ctx := WithActor(base, "user-7")

	md, ok := metadata.FromOutgoingContext(ctx)
	if !ok {
		t.Fatal("expected outgoing metadata on context")
	}
	if got := md.Get(ActorMetadataKey); len(got) != 1 || got[0] != "user-7" {
		t.Fatalf("actor metadata = %v, want [user-7]", got)
	}
	if got := md.Get("x-request-id"); len(got) != 1 || got[0] != "req-7" {
		t.Fatalf("x-request-id = %v, want [req-7]", got)
	}
	if baseMD, _ := metadata.FromOutgoingContext(base); len(baseMD.Get(ActorMetadataKey)) != 0 {
		t.Fatalf("base context unexpectedly modified: %v", baseMD)
	}
}

type actorCaptureServer struct {
	ledgerv1.UnimplementedLedgerServiceServer
	received chan []string
}

func (s *actorCaptureServer) GetAccount(ctx context.Context, req *ledgerv1.GetAccountRequest) (*ledgerv1.GetAccountResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	values := append([]string(nil), md.Get(ActorMetadataKey)...)
	s.received <- values
	return &ledgerv1.GetAccountResponse{Account: &ledgerv1.Account{
		Id:       req.GetId(),
		Code:     "1000",
		Name:     "Cash",
		Type:     ledgerv1.AccountType_ACCOUNT_TYPE_ASSET,
		IsActive: true,
	}}, nil
}

func TestWithActorPropagatesToLedger(t *testing.T) {
	srv := &actorCaptureServer{received: make(chan []string, 2)}
	addr := startFakeLedger(t, srv)
	client, err := New(addr, testCallTimeout, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})

	ctx := WithActor(context.Background(), "actor-99")
	resp, err := client.GetAccount(ctx, &ledgerv1.GetAccountRequest{Id: "acc-1"})
	if err != nil {
		t.Fatalf("GetAccount() error = %v", err)
	}
	if resp.GetAccount().GetId() != "acc-1" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if got := <-srv.received; len(got) != 1 || got[0] != "actor-99" {
		t.Fatalf("ledger received actor metadata %v, want [actor-99]", got)
	}

	if _, err := client.GetAccount(context.Background(), &ledgerv1.GetAccountRequest{Id: "acc-1"}); err != nil {
		t.Fatalf("GetAccount() without actor error = %v", err)
	}
	if got := <-srv.received; len(got) != 0 {
		t.Fatalf("ledger received unexpected actor metadata %v", got)
	}
}
