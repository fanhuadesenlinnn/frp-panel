import { Button } from './ui/button'
import { useStore } from '@nanostores/react'
import { useRouter } from 'next/router'
import { $platformInfo, $userInfo, $statusOnline, $token } from '@/store/user'
import { getUserInfo } from '@/api/user'
import { useQuery } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { getPlatformInfo } from '@/api/platform'
import { useTranslation } from 'react-i18next'
import { LanguageSwitcher } from './language-switcher'

export const Header = ({ title }: { title?: string }) => {
  const router = useRouter()
  const isOnline = useStore($statusOnline)
  const token = useStore($token)
  const currentPath = router.pathname

  const { data: userInfoData, isPending, isError } = useQuery({
    queryKey: ['userInfo', currentPath],
    queryFn: getUserInfo,
    retry: false,
  })

  useEffect(() => {
    if (userInfoData?.userInfo) {
      $userInfo.set(userInfoData.userInfo)
      $statusOnline.set(true)
    } else if (isError) {
      $userInfo.set(undefined)
      $statusOnline.set(false)
    }
  }, [userInfoData, isError])

  useEffect(() => {
    // 只有在初始化完成后才进行状态检查和跳转
    if (!isPending) {
      const isAuthPage = ['/login', '/register'].includes(currentPath)
      const authed = Boolean(userInfoData?.userInfo) || (Boolean(token) && isOnline)
      if (!authed && !isAuthPage) {
        router.push('/login')
      }
    }
  }, [token, isOnline, userInfoData, router, isPending, currentPath])

  return (
    <div className="flex w-full justify-between items-center gap-2">
      {title && <p className="font-bold">{title}</p>}
      {!title && <p></p>}
      <LanguageSwitcher />
    </div>
  )
}

export const RegisterAndLogin = () => {
  const router = useRouter()
  const userInfo = useStore($userInfo)
  const { t } = useTranslation()

  const platformInfo = useQuery({
    queryKey: ['platformInfo'],
    queryFn: getPlatformInfo,
  })

  useEffect(() => {
    $platformInfo.set(platformInfo.data)
  }, [platformInfo])

  const { data: userInfoQuery } = useQuery({
    queryKey: ['userInfo'],
    queryFn: getUserInfo,
  })

  useEffect(() => {
    $userInfo.set(userInfoQuery?.userInfo)
    $statusOnline.set(!!userInfoQuery?.userInfo)
  }, [userInfoQuery])

  return (
    <>
      {!userInfo && (
        <Button variant="ghost" size="sm" onClick={() => router.push('/login')}>
          {t('common.login')}
        </Button>
      )}
      {!userInfo && (
        <Button variant="ghost" size="sm" onClick={() => router.push('/register')}>
          {t('common.register')}
        </Button>
      )}
    </>
  )
}
