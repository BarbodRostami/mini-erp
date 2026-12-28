import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import {
  Alert,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  ConfirmDialog,
  EmptyState,
  Input,
  Select,
  Skeleton,
  Spinner,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '@/components/ui'

describe('UI primitives', () => {
  it('renders an accessible standalone Spinner', () => {
    render(<Spinner />)
    expect(screen.getByRole('status', { name: 'در حال بارگذاری' })).toBeInTheDocument()
  })

  it('disables the Button and keeps its name while loading', () => {
    const onClick = vi.fn()
    render(
      <Button loading onClick={onClick}>
        ذخیره
      </Button>,
    )
    const button = screen.getByRole('button', { name: 'ذخیره' })
    expect(button).toBeDisabled()
    expect(button).toHaveAttribute('aria-busy', 'true')
    fireEvent.click(button)
    expect(onClick).not.toHaveBeenCalled()
  })

  it('fires click when enabled and supports variants', () => {
    const onClick = vi.fn()
    render(
      <Button variant="danger" size="sm" onClick={onClick}>
        حذف
      </Button>,
    )
    const button = screen.getByRole('button', { name: 'حذف' })
    expect(button).toHaveAttribute('type', 'button')
    expect(button).toHaveClass('bg-danger')
    fireEvent.click(button)
    expect(onClick).toHaveBeenCalledTimes(1)
  })

  it('wires Input label, hint and error', () => {
    const { rerender } = render(<Input label="نام" hint="راهنمای نام" />)
    const input = screen.getByLabelText('نام')
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input).toHaveAccessibleDescription('راهنمای نام')

    rerender(<Input label="نام" error="این فیلد الزامی است." />)
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(input).toHaveAccessibleDescription('این فیلد الزامی است.')
    expect(screen.getByRole('alert')).toHaveTextContent('این فیلد الزامی است.')
  })

  it('renders Select with label and options', () => {
    render(
      <Select label="نوع حساب" defaultValue="asset">
        <option value="asset">دارایی</option>
        <option value="expense">هزینه</option>
      </Select>,
    )
    const select = screen.getByLabelText('نوع حساب')
    expect(select).toHaveValue('asset')
  })

  it('renders Card, Badge, Alert, Skeleton and EmptyState', () => {
    render(
      <Card>
        <CardHeader>
          <CardTitle>عنوان کارت</CardTitle>
        </CardHeader>
        <CardContent>
          <Badge variant="success">فعال</Badge>
          <Alert variant="warning" title="هشدار">
            متن هشدار
          </Alert>
          <Skeleton className="h-4" />
          <EmptyState title="موردی نیست" description="توضیح خالی بودن" />
        </CardContent>
      </Card>,
    )

    expect(screen.getByRole('heading', { name: 'عنوان کارت' })).toBeInTheDocument()
    expect(screen.getByText('فعال')).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('متن هشدار')
    expect(screen.getByText('موردی نیست')).toBeInTheDocument()
    expect(screen.getByText('توضیح خالی بودن')).toBeInTheDocument()
  })

  it('uses the alert role for danger Alerts', () => {
    render(<Alert variant="danger">خطای جدی</Alert>)
    expect(screen.getByRole('alert')).toHaveTextContent('خطای جدی')
  })

  it('renders semantic Table primitives', () => {
    render(
      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>کد</TableHeaderCell>
            <TableHeaderCell>نام</TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          <TableRow>
            <TableCell>1000</TableCell>
            <TableCell>صندوق</TableCell>
          </TableRow>
        </TableBody>
      </Table>,
    )

    expect(screen.getByRole('table')).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'کد' })).toBeInTheDocument()
    expect(screen.getByRole('cell', { name: 'صندوق' })).toBeInTheDocument()
  })

  it('renders ConfirmDialog when open and calls its callbacks', () => {
    const onConfirm = vi.fn()
    const onCancel = vi.fn()
    const { rerender } = render(
      <ConfirmDialog
        open
        title="حذف حساب؟"
        description="این عمل برگشت‌پذیر نیست."
        onConfirm={onConfirm}
        onCancel={onCancel}
      />,
    )

    expect(screen.getByRole('dialog', { name: 'حذف حساب؟' })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'تأیید' }))
    expect(onConfirm).toHaveBeenCalledTimes(1)

    fireEvent.click(screen.getByRole('button', { name: 'انصراف' }))
    expect(onCancel).toHaveBeenCalledTimes(1)

    fireEvent.keyDown(document, { key: 'Escape' })
    expect(onCancel).toHaveBeenCalledTimes(2)

    rerender(
      <ConfirmDialog open={false} title="حذف حساب؟" onConfirm={onConfirm} onCancel={onCancel} />,
    )
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })
})
