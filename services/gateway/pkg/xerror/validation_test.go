package xerror

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

type requiredInput struct {
	Username string `json:"username" validate:"required"`
}

type minStringInput struct {
	Password string `json:"password" validate:"min=6"`
}

type maxStringInput struct {
	Bio string `json:"bio" validate:"max=10"`
}

type oneofInput struct {
	Role string `json:"role" validate:"oneof=admin accountant viewer"`
}

type minNumberInput struct {
	Age int `json:"age" validate:"min=18"`
}

type minSliceInput struct {
	Tags []string `json:"tags" validate:"min=1"`
}

type unknownTagInput struct {
	Email string `json:"email" validate:"email"`
}

type nestedAddress struct {
	City string `json:"city" validate:"required"`
}

type nestedInput struct {
	Address nestedAddress `json:"address"`
}

type multiInput struct {
	Username string `json:"username" validate:"required"`
	Password string `json:"password" validate:"required,min=6"`
}

func TestFromValidationMessages(t *testing.T) {
	v := NewValidator()

	cases := []struct {
		name      string
		input     any
		wantField string
		wantMsg   string
	}{
		{
			name:      "required",
			input:     requiredInput{},
			wantField: "username",
			wantMsg:   "این فیلد الزامی است.",
		},
		{
			name:      "min string",
			input:     minStringInput{Password: "123"},
			wantField: "password",
			wantMsg:   "طول این فیلد نباید کمتر از 6 کاراکتر باشد.",
		},
		{
			name:      "max string",
			input:     maxStringInput{Bio: strings.Repeat("a", 11)},
			wantField: "bio",
			wantMsg:   "طول این فیلد نباید بیشتر از 10 کاراکتر باشد.",
		},
		{
			name:      "oneof",
			input:     oneofInput{Role: "owner"},
			wantField: "role",
			wantMsg:   "مقدار این فیلد باید یکی از مقادیر مجاز (admin، accountant، viewer) باشد.",
		},
		{
			name:      "min number",
			input:     minNumberInput{Age: 17},
			wantField: "age",
			wantMsg:   "مقدار این فیلد نباید کمتر از 18 باشد.",
		},
		{
			name:      "min slice",
			input:     minSliceInput{Tags: nil},
			wantField: "tags",
			wantMsg:   "تعداد آیتم‌های این فیلد نباید کمتر از 1 باشد.",
		},
		{
			name:      "unknown tag uses Persian fallback",
			input:     unknownTagInput{Email: "not-an-email"},
			wantField: "email",
			wantMsg:   defaultValidationMsg,
		},
		{
			name:      "nested field uses json path",
			input:     nestedInput{},
			wantField: "address.city",
			wantMsg:   "این فیلد الزامی است.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := v.Struct(tc.input)
			if err == nil {
				t.Fatal("expected validation error")
			}

			xe := FromValidation(err)
			if xe == nil {
				t.Fatal("expected non-nil xerror")
			}
			if xe.Code != CodeValidation {
				t.Fatalf("expected code %q, got %q", CodeValidation, xe.Code)
			}
			if xe.Status != http.StatusBadRequest {
				t.Fatalf("expected status 400, got %d", xe.Status)
			}
			if xe.Message != Message(CodeValidation) {
				t.Fatalf("expected catalog message %q, got %q", Message(CodeValidation), xe.Message)
			}
			if len(xe.Fields) != 1 {
				t.Fatalf("expected 1 field, got %d: %v", len(xe.Fields), xe.Fields)
			}
			got, ok := xe.Fields[tc.wantField]
			if !ok {
				t.Fatalf("expected field %q, got %v", tc.wantField, xe.Fields)
			}
			if got != tc.wantMsg {
				t.Fatalf("expected message %q, got %q", tc.wantMsg, got)
			}
			if xe.Unwrap() == nil {
				t.Fatal("expected wrapped validation error")
			}
		})
	}
}

func TestFromValidationMultipleFields(t *testing.T) {
	err := NewValidator().Struct(multiInput{})
	xe := FromValidation(err)
	if len(xe.Fields) != 2 {
		t.Fatalf("expected 2 fields, got %d: %v", len(xe.Fields), xe.Fields)
	}
	if xe.Fields["username"] != "این فیلد الزامی است." {
		t.Fatalf("unexpected username message: %q", xe.Fields["username"])
	}
	if xe.Fields["password"] != "این فیلد الزامی است." {
		t.Fatalf("unexpected password message: %q", xe.Fields["password"])
	}
}

func TestFromValidationNilAndNonValidationError(t *testing.T) {
	if got := FromValidation(nil); got != nil {
		t.Fatalf("expected nil for nil error, got %v", got)
	}

	cause := errors.New("boom: raw detail")
	xe := FromValidation(cause)
	if xe == nil {
		t.Fatal("expected non-nil xerror")
	}
	if xe.Code != CodeInternal {
		t.Fatalf("expected internal code, got %q", xe.Code)
	}
	if !errors.Is(xe, cause) {
		t.Fatal("expected internal error to wrap the cause")
	}
	if len(xe.Fields) != 0 {
		t.Fatalf("expected no fields, got %v", xe.Fields)
	}
}
