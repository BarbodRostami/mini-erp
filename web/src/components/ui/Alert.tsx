import type { HTMLAttributes, ReactNode } from 'react'
import { cn } from '@/lib/cn'

export type AlertVariant = 'info' | 'success' | 'warning' | 'danger'

export interface AlertProps extends Omit<HTMLAttributes<HTMLDivElement>, 'title'> {
  variant?: AlertVariant
  title?: ReactNode
  children?: ReactNode
}

const variantClasses: Record<AlertVariant, string> = {
  info: 'border-info-border border-s-info bg-info-soft text-info',
  success: 'border-success-border border-s-success bg-success-soft text-success',
  warning: 'border-warning-border border-s-warning bg-warning-soft text-warning',
  danger: 'border-danger-border border-s-danger bg-danger-soft text-danger',
}

export default function Alert({ variant = 'info', title, className, children, role, ...props }: AlertProps) {
  return (
    <div
      role={role ?? (variant === 'danger' ? 'alert' : 'status')}
      className={cn('rounded-lg border border-s-4 p-3 text-sm', variantClasses[variant], className)}
      {...props}
    >
      {title ? <p className="font-semibold">{title}</p> : null}
      {children ? <div className={cn(title ? 'mt-1' : undefined)}>{children}</div> : null}
    </div>
  )
}
