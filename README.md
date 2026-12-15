# MiniERP

MiniERP یک monorepo برای یک Mini ERP رزومه‌ای است که با Go microservices، gRPC، Postgres و React (RTL) ساخته می‌شود. سرویس `gateway` تنها سطح HTTP عمومی پروژه است.

## ساختار پوشه‌ها

- `proto/` — تعریف قراردادهای gRPC
- `services/` — سرویس‌های Go (شامل `services/gateway`)
- `web/` — رابط کاربری React
- `deploy/` — فایل‌ها و پیکربندی استقرار
- `docs/adr/` — تصمیم‌های معماری

## اجرای gateway

```bash
cd services/gateway
go run ./cmd/gateway
```

آدرس HTTP با متغیر محیطی `GATEWAY_HTTP_ADDR` قابل تنظیم است (پیش‌فرض `:18080`).
