import { SET_TOKEN_HEADER, X_CLIENT_REQUEST_ID } from '@/lib/consts'
import { $statusOnline, $token, $userInfo } from '@/store/user'
import axios from 'axios'
import { v4 as uuidv4 } from 'uuid'

const instance = axios.create({})

instance.interceptors.request.use((request) => {
  const rawToken = $token.get()
  if (rawToken && rawToken !== 'undefined' && rawToken !== 'null') {
    request.headers.Authorization = 'Bearer ' + rawToken
  }
  request.headers[X_CLIENT_REQUEST_ID] = uuidv4()
  return request
})

instance.interceptors.response.use(
  (response) => {
    if (response.headers?.[SET_TOKEN_HEADER]) {
      $token.set(response.headers[SET_TOKEN_HEADER])
    }
    if (response.data.code != 200) {
      if (response.data.code === 401 && typeof window !== 'undefined') {
        $token.set(undefined)
        $userInfo.set(undefined)
        $statusOnline.set(false)
      }
      throw new Error(response.data.msg || 'Request failed')
    }
    return response
  },
  (error) => {
    if (error?.response?.status === 401 && typeof window !== 'undefined') {
      $token.set(undefined)
      $userInfo.set(undefined)
      $statusOnline.set(false)
      const pathname = window.location.pathname
      if (pathname !== '/login' && pathname !== '/register') {
        window.location.href = '/login'
      }
    }
    return Promise.reject(error)
  },
)

export default instance
