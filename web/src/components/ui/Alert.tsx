import type { HTMLAttributes, ReactNode } from 'react'
import { cn } from '@/lib/cn'

export type AlertVariant = 'info' | 'success' | 'warning' | 'danger'

export interface AlertProps extends Omit<HTMLAttributes<HTMLDivElement>, 'title'> {
  variant?: AlertVariant
  title?: ReactNode
  children?: ReactNode
}

const variantClasses: Record<AlertVariant, string> = {
  info: 'border-s-info bg-info-soft text-info',
  success: 'border-s-success bg-success-soft text-success',
  warning: 'border-s-warning bg-warning-soft text-warning',
  danger: 'border-s-danger bg-danger-soft text-danger',
}

export default function Alert({ variant = 'info', title, className, children, role, ...props }: AlertProps) {
  return (
    <div
      role={role ?? (variant === 'danger' ? 'alert' : 'status')}
      className={cn('rounded-lg border-s-4 p-3 text-sm', variantClasses[variant], className)}
      {...props}
    >
      {title ? <p className="font-semibold">{title}</p> : null}
      {children ? <div className={cn(title ? 'mt-1' : undefined)}>{children}</div> : null}
    </div>
  )
}
