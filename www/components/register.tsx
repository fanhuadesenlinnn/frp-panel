import { ZodEmailSchema, ZodStringSchema } from '@/lib/consts'
import { zodResolver } from '@hookform/resolvers/zod'
import { useForm } from 'react-hook-form'
import * as z from 'zod'
import { Form, FormControl, FormField, FormItem, FormMessage, FormLabel } from '@/components/ui/form'
import { Input } from './ui/input'
import { register } from '@/api/auth'
import { Button } from './ui/button'

import { ExclamationTriangleIcon } from '@radix-ui/react-icons'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { useState } from 'react'
import { RespCode } from '@/lib/pb/common'
import { useRouter } from 'next/router'
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner'

export const RegisterSchema = z.object({
  username: ZodStringSchema,
  password: ZodStringSchema,
  email: ZodEmailSchema,
})

export function RegisterComponent() {
  const { t } = useTranslation();
  const form = useForm<z.infer<typeof RegisterSchema>>({
    resolver: zodResolver(RegisterSchema),
    defaultValues: {
      username: '',
      email: '',
      password: '',
    },
  })
  const router = useRouter()

  const [registerAlert, setRegisterAlert] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  const onSubmit = async (values: z.infer<typeof RegisterSchema>) => {
    if (submitting) return
    setSubmitting(true)
    try {
      const res = await register({ ...values })
      if (res.status?.code === RespCode.SUCCESS) {
        toast.success(t('auth.registerSuccess'))
        setRegisterAlert(false)
        router.push('/login')
      } else {
        toast.error(t('auth.registerFailed'), {
          description: res.status?.message
        })
        setRegisterAlert(true)
      }
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e || '')
      toast.error(t('auth.registerFailed'), {
        description: msg
      })
      setRegisterAlert(true)
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="w-full flex flex-col gap-6">
      <Form {...form}>
        <form onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-4">
          <FormField
            control={form.control}
            name="username"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('auth.usernamePlaceholder')}</FormLabel>
                <FormControl>
                  <Input type="text" placeholder={t('auth.usernamePlaceholder')} {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name="email"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('auth.emailPlaceholder')}</FormLabel>
                <FormControl>
                  <Input type="email" placeholder={t('auth.emailPlaceholder')} {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name="password"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('auth.password')}</FormLabel>
                <FormControl>
                  <Input type="password" placeholder={t('auth.passwordPlaceholder')} {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          {registerAlert && (
            <Alert variant="destructive">
              <ExclamationTriangleIcon className="h-4 w-4" />
              <AlertTitle>{t('auth.error')}</AlertTitle>
              <AlertDescription>{t('auth.registerFailed')}</AlertDescription>
            </Alert>
          )}
          <Button type="submit" disabled={submitting}>
            {submitting ? t('auth.registering') : t('common.register')}
          </Button>
        </form>
      </Form>
    </div>
  )
}
