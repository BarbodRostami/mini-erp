// Package ledgerclient کلاینت gRPC سرویس ledger را برای gateway فراهم می‌کند.
package ledgerclient

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
)

const (
	// DefaultAddr وقتی آدرس ledger خالی باشد استفاده می‌شود.
	DefaultAddr = "localhost:18081"
	// DefaultTimeout وقتی timeout مثبت نباشد استفاده می‌شود.
	DefaultTimeout = 5 * time.Second
)

// API قرارداد کلاینت ledger است؛ هر متد هم‌نام RPC متناظر در LedgerService است.
type API interface {
	CreateAccount(ctx context.Context, req *ledgerv1.CreateAccountRequest) (*ledgerv1.CreateAccountResponse, error)
	GetAccount(ctx context.Context, req *ledgerv1.GetAccountRequest) (*ledgerv1.GetAccountResponse, error)
	ListAccounts(ctx context.Context, req *ledgerv1.ListAccountsRequest) (*ledgerv1.ListAccountsResponse, error)
	DeactivateAccount(ctx context.Context, req *ledgerv1.DeactivateAccountRequest) (*ledgerv1.DeactivateAccountResponse, error)
	PostJournal(ctx context.Context, req *ledgerv1.PostJournalRequest) (*ledgerv1.PostJournalResponse, error)
	ReverseJournal(ctx context.Context, req *ledgerv1.ReverseJournalRequest) (*ledgerv1.ReverseJournalResponse, error)
	GetJournal(ctx context.Context, req *ledgerv1.GetJournalRequest) (*ledgerv1.GetJournalResponse, error)
	ListJournals(ctx context.Context, req *ledgerv1.ListJournalsRequest) (*ledgerv1.ListJournalsResponse, error)
	LockPeriod(ctx context.Context, req *ledgerv1.LockPeriodRequest) (*ledgerv1.LockPeriodResponse, error)
	ListPeriodLocks(ctx context.Context, req *ledgerv1.ListPeriodLocksRequest) (*ledgerv1.ListPeriodLocksResponse, error)
	GetTrialBalance(ctx context.Context, req *ledgerv1.GetTrialBalanceRequest) (*ledgerv1.GetTrialBalanceResponse, error)
	GetAccountLedger(ctx context.Context, req *ledgerv1.GetAccountLedgerRequest) (*ledgerv1.GetAccountLedgerResponse, error)
}

var _ API = (*Client)(nil)

// Client کلاینت gRPC سرویس ledger است که روی هر فراخوانی مهلت ثابتی اعمال می‌کند.
type Client struct {
	conn    *grpc.ClientConn
	rpc     ledgerv1.LedgerServiceClient
	timeout time.Duration
}

// New یک Client برای اتصال insecure به addr می‌سازد. addr خالی به DefaultAddr و
// timeout غیرمثبت به DefaultTimeout تبدیل می‌شود. اتصال به‌صورت lazy برقرار می‌شود.
func New(addr string, timeout time.Duration, logger *slog.Logger) (*Client, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		addr = DefaultAddr
	}
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if logger == nil {
		logger = slog.Default()
	}

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("ledgerclient: create connection to %q: %w", addr, err)
	}

	logger.Debug("ledger gRPC client initialized", "addr", addr, "timeout", timeout)

	return &Client{
		conn:    conn,
		rpc:     ledgerv1.NewLedgerServiceClient(conn),
		timeout: timeout,
	}, nil
}

// Close اتصال gRPC را می‌بندد.
func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// CreateAccount حساب جدیدی در ledger می‌سازد.
func (c *Client) CreateAccount(ctx context.Context, req *ledgerv1.CreateAccountRequest) (*ledgerv1.CreateAccountResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.rpc.CreateAccount(ctx, req)
}

// GetAccount یک حساب را با شناسه برمی‌گرداند.
func (c *Client) GetAccount(ctx context.Context, req *ledgerv1.GetAccountRequest) (*ledgerv1.GetAccountResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.rpc.GetAccount(ctx, req)
}

// ListAccounts فهرست حساب‌ها را برمی‌گرداند.
func (c *Client) ListAccounts(ctx context.Context, req *ledgerv1.ListAccountsRequest) (*ledgerv1.ListAccountsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.rpc.ListAccounts(ctx, req)
}

// DeactivateAccount یک حساب را غیرفعال می‌کند.
func (c *Client) DeactivateAccount(ctx context.Context, req *ledgerv1.DeactivateAccountRequest) (*ledgerv1.DeactivateAccountResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.rpc.DeactivateAccount(ctx, req)
}

// PostJournal یک سند حسابداری ثبت می‌کند.
func (c *Client) PostJournal(ctx context.Context, req *ledgerv1.PostJournalRequest) (*ledgerv1.PostJournalResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.rpc.PostJournal(ctx, req)
}

// ReverseJournal یک سند حسابداری را برمی‌گرداند.
func (c *Client) ReverseJournal(ctx context.Context, req *ledgerv1.ReverseJournalRequest) (*ledgerv1.ReverseJournalResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.rpc.ReverseJournal(ctx, req)
}

// GetJournal یک سند حسابداری را با شناسه برمی‌گرداند.
func (c *Client) GetJournal(ctx context.Context, req *ledgerv1.GetJournalRequest) (*ledgerv1.GetJournalResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.rpc.GetJournal(ctx, req)
}

// ListJournals فهرست اسناد حسابداری را برمی‌گرداند.
func (c *Client) ListJournals(ctx context.Context, req *ledgerv1.ListJournalsRequest) (*ledgerv1.ListJournalsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.rpc.ListJournals(ctx, req)
}

// LockPeriod یک دوره حسابداری را قفل می‌کند.
func (c *Client) LockPeriod(ctx context.Context, req *ledgerv1.LockPeriodRequest) (*ledgerv1.LockPeriodResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.rpc.LockPeriod(ctx, req)
}

// ListPeriodLocks فهرست دوره‌های قفل‌شده را برمی‌گرداند.
func (c *Client) ListPeriodLocks(ctx context.Context, req *ledgerv1.ListPeriodLocksRequest) (*ledgerv1.ListPeriodLocksResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.rpc.ListPeriodLocks(ctx, req)
}

// GetTrialBalance تراز آزمایشی را برمی‌گرداند.
func (c *Client) GetTrialBalance(ctx context.Context, req *ledgerv1.GetTrialBalanceRequest) (*ledgerv1.GetTrialBalanceResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.rpc.GetTrialBalance(ctx, req)
}

// GetAccountLedger دفتر کل یک حساب را برمی‌گرداند.
func (c *Client) GetAccountLedger(ctx context.Context, req *ledgerv1.GetAccountLedgerRequest) (*ledgerv1.GetAccountLedgerResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.rpc.GetAccountLedger(ctx, req)
}
