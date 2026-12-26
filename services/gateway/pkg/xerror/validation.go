package xerror

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
)

// NewValidator returns a validator configured to report JSON field names
// (falling back to the Go struct field name) in field errors and namespaces.
func NewValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "" || name == "-" {
			return fld.Name
		}
		return name
	})
	return v
}

// FromValidation converts go-playground/validator errors into a validation
// *Error with Persian per-field messages. It returns nil for a nil error.
// Errors that are not validator.ValidationErrors become internal errors.
func FromValidation(err error) *Error {
	if err == nil {
		return nil
	}
	var verrs validator.ValidationErrors
	if !errors.As(err, &verrs) {
		return Internal(err)
	}

	fields := make(map[string]string, len(verrs))
	for _, fe := range verrs {
		fields[fieldPath(fe)] = validationMessage(fe)
	}
	e := Validation(fields)
	e.cause = err
	return e
}

func fieldPath(fe validator.FieldError) string {
	ns := fe.Namespace()
	if i := strings.IndexByte(ns, '.'); i >= 0 && i+1 < len(ns) {
		return ns[i+1:]
	}
	if fe.Field() != "" {
		return fe.Field()
	}
	return ns
}

func validationMessage(fe validator.FieldError) string {
	tag := fe.Tag()
	msg, ok := validationTagMessages[tag]
	if !ok {
		return defaultValidationMsg
	}

	switch tag {
	case "min", "max":
		switch fe.Kind() {
		case reflect.String:
			if tag == "min" {
				return fmt.Sprintf(validationMinString, fe.Param())
			}
			return fmt.Sprintf(validationMaxString, fe.Param())
		case reflect.Slice, reflect.Array, reflect.Map:
			if tag == "min" {
				return fmt.Sprintf(validationMinItems, fe.Param())
			}
			return fmt.Sprintf(validationMaxItems, fe.Param())
		default:
			return fmt.Sprintf(msg, fe.Param())
		}
	case "oneof":
		allowed := strings.Join(strings.Fields(fe.Param()), "، ")
		return fmt.Sprintf(msg, allowed)
	default:
		if strings.Contains(msg, "%s") {
			return fmt.Sprintf(msg, fe.Param())
		}
		return msg
	}
}
