// Package ledgerapi پیاده‌سازی gRPC سرویس LedgerService را ارائه می‌کند.
package ledgerapi

import (
	"context"
	"errors"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
	"github.com/BarbodRostami/minierp/services/ledger/pkg/actor"
	"github.com/BarbodRostami/minierp/services/ledger/pkg/ledger"
)

// errorDomain مقدار Domain در errdetails.ErrorInfo است.
const errorDomain = "ledger"

// Server پیاده‌سازی gRPC سرویس LedgerService است. متدهای خارج از دامنه فعلی
// از UnimplementedLedgerServiceServer به ارث می‌رسند.
type Server struct {
	ledgerv1.UnimplementedLedgerServiceServer
	service ledger.Service
}

// New یک Server روی سرویس دامنه داده‌شده می‌سازد.
func New(service ledger.Service) *Server {
	return &Server{service: service}
}

// CreateAccount حساب جدید می‌سازد.
func (s *Server) CreateAccount(ctx context.Context, req *ledgerv1.CreateAccountRequest) (*ledgerv1.CreateAccountResponse, error) {
	account, err := s.service.CreateAccount(ctx, ledger.CreateAccountInput{
		Code: req.GetCode(),
		Name: req.GetName(),
		Type: accountTypeFromProto(req.GetType()),
	}, actor.FromContext(ctx))
	if err != nil {
		return nil, toStatus(err)
	}
	return &ledgerv1.CreateAccountResponse{Account: accountToProto(account)}, nil
}

// GetAccount حساب را با شناسه برمی‌گرداند.
func (s *Server) GetAccount(ctx context.Context, req *ledgerv1.GetAccountRequest) (*ledgerv1.GetAccountResponse, error) {
	account, err := s.service.GetAccount(ctx, req.GetId())
	if err != nil {
		return nil, toStatus(err)
	}
	return &ledgerv1.GetAccountResponse{Account: accountToProto(account)}, nil
}

// ListAccounts فهرست حساب‌ها را با صفحه‌بندی برمی‌گرداند.
func (s *Server) ListAccounts(ctx context.Context, req *ledgerv1.ListAccountsRequest) (*ledgerv1.ListAccountsResponse, error) {
	accounts, err := s.service.ListAccounts(ctx, ledger.ListAccountsInput{
		Limit:           int(req.GetLimit()),
		Offset:          int(req.GetOffset()),
		IncludeInactive: req.GetIncludeInactive(),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	out := make([]*ledgerv1.Account, 0, len(accounts))
	for _, account := range accounts {
		out = append(out, accountToProto(account))
	}
	return &ledgerv1.ListAccountsResponse{Accounts: out}, nil
}

// DeactivateAccount حساب را غیرفعال می‌کند.
func (s *Server) DeactivateAccount(ctx context.Context, req *ledgerv1.DeactivateAccountRequest) (*ledgerv1.DeactivateAccountResponse, error) {
	account, err := s.service.DeactivateAccount(ctx, req.GetId(), actor.FromContext(ctx))
	if err != nil {
		return nil, toStatus(err)
	}
	return &ledgerv1.DeactivateAccountResponse{Account: accountToProto(account)}, nil
}

func accountToProto(account ledger.Account) *ledgerv1.Account {
	return &ledgerv1.Account{
		Id:        account.ID.String(),
		Code:      account.Code,
		Name:      account.Name,
		Type:      accountTypeToProto(account.Type),
		IsActive:  account.IsActive,
		CreatedAt: timestampOrNil(account.CreatedAt),
		UpdatedAt: timestampOrNil(account.UpdatedAt),
	}
}

func accountTypeFromProto(value ledgerv1.AccountType) ledger.AccountType {
	switch value {
	case ledgerv1.AccountType_ACCOUNT_TYPE_ASSET:
		return ledger.AccountTypeAsset
	case ledgerv1.AccountType_ACCOUNT_TYPE_LIABILITY:
		return ledger.AccountTypeLiability
	case ledgerv1.AccountType_ACCOUNT_TYPE_EQUITY:
		return ledger.AccountTypeEquity
	case ledgerv1.AccountType_ACCOUNT_TYPE_INCOME:
		return ledger.AccountTypeIncome
	case ledgerv1.AccountType_ACCOUNT_TYPE_EXPENSE:
		return ledger.AccountTypeExpense
	default:
		return ledger.AccountTypeUnspecified
	}
}

func accountTypeToProto(value ledger.AccountType) ledgerv1.AccountType {
	switch value {
	case ledger.AccountTypeAsset:
		return ledgerv1.AccountType_ACCOUNT_TYPE_ASSET
	case ledger.AccountTypeLiability:
		return ledgerv1.AccountType_ACCOUNT_TYPE_LIABILITY
	case ledger.AccountTypeEquity:
		return ledgerv1.AccountType_ACCOUNT_TYPE_EQUITY
	case ledger.AccountTypeIncome:
		return ledgerv1.AccountType_ACCOUNT_TYPE_INCOME
	case ledger.AccountTypeExpense:
		return ledgerv1.AccountType_ACCOUNT_TYPE_EXPENSE
	default:
		return ledgerv1.AccountType_ACCOUNT_TYPE_UNSPECIFIED
	}
}

func timestampOrNil(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

func toStatus(err error) error {
	var domainErr *ledger.Error
	if !errors.As(err, &domainErr) || domainErr == nil {
		return status.Error(codes.Internal, "internal error")
	}

	code := codes.Internal
	message := domainErr.Message
	switch domainErr.Kind {
	case ledger.KindInvalidArgument:
		code = codes.InvalidArgument
	case ledger.KindNotFound:
		code = codes.NotFound
	case ledger.KindAlreadyExists:
		code = codes.AlreadyExists
	case ledger.KindFailedPrecondition:
		code = codes.FailedPrecondition
	case ledger.KindConflict:
		code = codes.Aborted
	default:
		message = "internal error"
	}
	if message == "" {
		message = code.String()
	}

	st := status.New(code, message)
	if domainErr.Reason != "" {
		if detailed, detailsErr := st.WithDetails(&errdetails.ErrorInfo{
			Reason: string(domainErr.Reason),
			Domain: errorDomain,
		}); detailsErr == nil {
			return detailed.Err()
		}
	}
	return st.Err()
}
