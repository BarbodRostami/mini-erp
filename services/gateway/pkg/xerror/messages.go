package xerror

// codeMessages پیام فارسی هر کد خطای کاتالوگ را نگه می‌دارد.
var codeMessages = map[Code]string{
	CodeBadRequest:             "درخواست نامعتبر است.",
	CodeValidation:             "اطلاعات ورودی نامعتبر است.",
	CodeInvalidCurrentPassword: "رمز عبور فعلی نادرست است.",
	CodeUnauthorized:           "احراز هویت نامعتبر یا منقضی است.",
	CodeForbidden:              "دسترسی به این عملیات مجاز نیست.",
	CodeNotFound:               "مورد درخواستی یافت نشد.",
	CodeMethodNotAllowed:       "متد درخواست برای این مسیر مجاز نیست.",
	CodeConflict:               "این مورد از قبل وجود دارد.",
	CodeInternal:               "خطای داخلی سرور رخ داد.",
	CodeAccountCodeExists:      "حسابی با این کد از قبل وجود دارد.",
	CodeAccountNotFound:        "حساب مورد نظر یافت نشد.",
	CodeAccountInactive:        "استفاده از حساب غیرفعال مجاز نیست.",
	CodePeriodLocked:           "دوره مالی قفل شده است.",
	CodeUnbalancedJournal:      "جمع بدهکار و بستانکار سند برابر نیست.",
	CodeJournalAlreadyReversed: "این سند قبلاً برگشت خورده است.",
	CodeCannotReverseReversal:  "امکان برگشت سند برگشتی وجود ندارد.",
	CodeInvalidCurrency:        "ارز سند با ارز پایه هم‌خوانی ندارد.",
	CodeIdempotencyKeyConflict: "کلید یکتایی درخواست قبلاً برای سند دیگری استفاده شده است.",
	CodeServiceUnavailable:     "سرویس حسابداری در حال حاضر در دسترس نیست.",
}

const defaultMessage = "خطای ناشناخته رخ داد."

// Message پیام فارسی کاتالوگ را برای کد برمی‌گرداند.
func Message(code Code) string {
	if msg, ok := codeMessages[code]; ok {
		return msg
	}
	return defaultMessage
}

// validationTagMessages پیام‌های فارسی تگ‌های validator را نگه می‌دارد. در صورت
// نیاز تسک‌های آینده می‌توان تگ‌های بیشتری اینجا اضافه کرد.
var validationTagMessages = map[string]string{
	"required": "این فیلد الزامی است.",
	"min":      "مقدار این فیلد نباید کمتر از %s باشد.",
	"max":      "مقدار این فیلد نباید بیشتر از %s باشد.",
	"oneof":    "مقدار این فیلد باید یکی از مقادیر مجاز (%s) باشد.",
}

const (
	validationMinString  = "طول این فیلد نباید کمتر از %s کاراکتر باشد."
	validationMaxString  = "طول این فیلد نباید بیشتر از %s کاراکتر باشد."
	validationMinItems   = "تعداد آیتم‌های این فیلد نباید کمتر از %s باشد."
	validationMaxItems   = "تعداد آیتم‌های این فیلد نباید بیشتر از %s باشد."
	defaultValidationMsg = "مقدار این فیلد نامعتبر است."
)
