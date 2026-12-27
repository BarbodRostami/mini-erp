package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authtoken"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/ledgerclient"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
)

type fakeAppJournalLedger struct {
	ledgerclient.API
	journal         *ledgerv1.Journal
	postActors      []string
	idempotencyKeys []string
	postCalls       int
}

var _ ledgerclient.API = (*fakeAppJournalLedger)(nil)

func (f *fakeAppJournalLedger) actor(ctx context.Context) string {
	md, _ := metadata.FromOutgoingContext(ctx)
	values := md.Get(ledgerclient.ActorMetadataKey)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func (f *fakeAppJournalLedger) PostJournal(ctx context.Context, req *ledgerv1.PostJournalRequest) (*ledgerv1.PostJournalResponse, error) {
	f.postCalls++
	f.postActors = append(f.postActors, f.actor(ctx))
	f.idempotencyKeys = append(f.idempotencyKeys, req.GetIdempotencyKey())
	return &ledgerv1.PostJournalResponse{Journal: f.journal, IdempotentReplay: req.GetIdempotencyKey() == "replay"}, nil
}

func (f *fakeAppJournalLedger) GetJournal(_ context.Context, _ *ledgerv1.GetJournalRequest) (*ledgerv1.GetJournalResponse, error) {
	return &ledgerv1.GetJournalResponse{Journal: f.journal}, nil
}

func (f *fakeAppJournalLedger) ListJournals(_ context.Context, _ *ledgerv1.ListJournalsRequest) (*ledgerv1.ListJournalsResponse, error) {
	return &ledgerv1.ListJournalsResponse{Journals: []*ledgerv1.Journal{f.journal}}, nil
}

func TestJournalsRoutesWiringAndRBAC(t *testing.T) {
	key, err := authtoken.GenerateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	signer, err := auth.NewSigner(key, auth.DefaultAccessTokenTTL)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}

	now := time.Now().UTC()
	admin := authstore.User{ID: uuid.New(), Username: "admin", PasswordHash: "hash", DisplayName: "Admin", Role: authstore.RoleAdmin, IsActive: true, CreatedAt: now, UpdatedAt: now}
	viewer := authstore.User{ID: uuid.New(), Username: "viewer", PasswordHash: "hash", DisplayName: "Viewer", Role: authstore.RoleViewer, IsActive: true, CreatedAt: now, UpdatedAt: now}
	store := newFakeAuthStore()
	store.users[admin.ID] = admin
	store.users[viewer.ID] = viewer

	tokens := make(map[uuid.UUID]string, 2)
	for _, user := range []authstore.User{admin, viewer} {
		session := authstore.Session{
			ID:               uuid.New(),
			UserID:           user.ID,
			RefreshTokenHash: "refresh-" + user.Username,
			ExpiresAt:        now.Add(time.Hour),
			CreatedAt:        now,
		}
		store.sessions[session.ID] = session
		store.sessionsByHash[session.RefreshTokenHash] = session.ID
		token, err := signer.IssueAccessToken(user, session.ID)
		if err != nil {
			t.Fatalf("issue token: %v", err)
		}
		tokens[user.ID] = token
	}

	journal := &ledgerv1.Journal{
		Id:               uuid.NewString(),
		Number:           7,
		PostingDate:      "2026-03-15",
		Description:      "Opening entry",
		Currency:         "USD",
		TotalDebitMinor:  1000,
		TotalCreditMinor: 1000,
		IdempotencyKey:   "replay",
		CreatedAt:        timestamppb.New(now),
		Lines: []*ledgerv1.JournalLine{
			{Id: "line-1", AccountId: uuid.NewString(), Side: ledgerv1.EntrySide_ENTRY_SIDE_DEBIT, AmountMinor: 1000, LineNo: 1},
			{Id: "line-2", AccountId: uuid.NewString(), Side: ledgerv1.EntrySide_ENTRY_SIDE_CREDIT, AmountMinor: 1000, LineNo: 2},
		},
	}
	ledger := &fakeAppJournalLedger{journal: journal}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a, err := New(Config{}, store, signer, ledger, logger)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	handler := a.Handler()

	createBody := `{"posting_date":"2026-03-15","currency":"usd","lines":[{"account_id":"11111111-1111-1111-1111-111111111111","side":"debit","amount_minor":1000},{"account_id":"22222222-2222-2222-2222-222222222222","side":"credit","amount_minor":1000}]}`

	rec := doJSONRequest(t, handler, http.MethodGet, "/v1/journals", "", "", "journals-list-noauth")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("list without token status = %d, want 401: %s", rec.Code, rec.Body.String())
	}
	body := decodeEnvelope(t, rec)
	if body.Success || body.Code != http.StatusUnauthorized || body.RequestID != "journals-list-noauth" {
		t.Fatalf("unexpected unauthenticated envelope: %+v", body)
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/journals", createBody, tokens[viewer.ID], "journals-post-viewer")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("post as viewer status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	body = decodeEnvelope(t, rec)
	if body.Success || body.Code != http.StatusForbidden || body.Message != xerror.Message(xerror.CodeForbidden) {
		t.Fatalf("unexpected forbidden envelope: %+v", body)
	}
	if ledger.postCalls != 0 {
		t.Fatalf("ledger unexpectedly called for viewer post: %d", ledger.postCalls)
	}

	req := httptest.NewRequest(http.MethodPost, "/v1/journals", strings.NewReader(createBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tokens[admin.ID])
	req.Header.Set("Idempotency-Key", "  create-key  ")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("post as admin status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Journal struct {
			ID string `json:"id"`
		} `json:"journal"`
		IdempotentReplay bool `json:"idempotent_replay"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created journal: %v", err)
	}
	if created.Journal.ID != journal.GetId() || created.IdempotentReplay {
		t.Fatalf("unexpected created journal: %+v", created)
	}
	if ledger.postCalls != 1 || len(ledger.postActors) != 1 || ledger.postActors[0] != admin.ID.String() {
		t.Fatalf("unexpected post calls/actors: calls=%d actors=%v", ledger.postCalls, ledger.postActors)
	}
	if len(ledger.idempotencyKeys) != 1 || ledger.idempotencyKeys[0] != "create-key" {
		t.Fatalf("idempotency keys = %v, want [create-key]", ledger.idempotencyKeys)
	}

	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/journals/"+journal.GetId(), "", tokens[viewer.ID], "journals-get-viewer")
	if rec.Code != http.StatusOK {
		t.Fatalf("get as viewer status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var gotJournal struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &gotJournal); err != nil {
		t.Fatalf("decode get journal: %v", err)
	}
	if gotJournal.ID != journal.GetId() {
		t.Fatalf("get journal id = %q, want %q", gotJournal.ID, journal.GetId())
	}

	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/journals", "", tokens[viewer.ID], "journals-list-viewer")
	if rec.Code != http.StatusOK {
		t.Fatalf("list as viewer status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var list struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list journals: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != journal.GetId() {
		t.Fatalf("unexpected list items: %+v", list.Items)
	}

	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/journals?from_date=bad", "", tokens[viewer.ID], "journals-list-bad-date")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("list invalid date status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/journals/not-a-uuid", "", tokens[viewer.ID], "journals-get-bad-id")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("get invalid id status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}
