import Spinner from '@/components/ui/Spinner'

export interface FullPageSpinnerProps {
  label?: string
}

export default function FullPageSpinner({ label = 'در حال بارگذاری' }: FullPageSpinnerProps) {
  return (
    <div dir="rtl" className="flex min-h-screen items-center justify-center bg-background text-text">
      <Spinner className="h-8 w-8" label={label} />
    </div>
  )
}
