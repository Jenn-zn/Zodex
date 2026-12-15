// 轻量数据获取 hook：useApi + invalidate 事件总线
// 原型阶段替代 React Query；切换/编辑成功后调用 invalidate() 精确刷新

import { useCallback, useEffect, useRef, useState } from 'react'

const listeners = new Map<string, Set<() => void>>()

export function invalidate(...keys: string[]) {
  for (const key of keys) {
    listeners.get(key)?.forEach(fn => fn())
  }
}

interface Options { pollMs?: number }

export function useApi<T>(key: string, fetcher: () => Promise<T>, opts?: Options) {
  const [data, setData] = useState<T | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<Error | null>(null)
  const fetcherRef = useRef(fetcher)
  fetcherRef.current = fetcher

  const load = useCallback(async (silent = false) => {
    if (!silent) setLoading(true)
    try {
      const result = await fetcherRef.current()
      setData(result)
      setError(null)
    } catch (e) {
      setError(e as Error)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
    if (!listeners.has(key)) listeners.set(key, new Set())
    const set = listeners.get(key)!
    const handler = () => load(true)
    set.add(handler)
    let timer: ReturnType<typeof setInterval> | undefined
    if (opts?.pollMs && opts.pollMs > 0) timer = setInterval(handler, opts.pollMs)
    return () => { set.delete(handler); if (timer) clearInterval(timer) }
  }, [key, load, opts?.pollMs])

  return { data, loading, error, refetch: load }
}
