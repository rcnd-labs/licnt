// /v1 호출. 오류는 코드와 요청 ID 를 담은 ApiError 로 던진다.
export class ApiError extends Error {
  constructor(
    readonly code: string,
    readonly status: number,
    readonly requestId = '',
    readonly detail = '',
  ) {
    super(code)
  }
}

let onUnauthorized = () => {}

/** 세션이 없거나 끝났을 때 할 일을 등록한다. */
export function setUnauthorizedHandler(fn: () => void) {
  onUnauthorized = fn
}

export async function request<T>(method: string, url: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch(url, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError('NETWORK', 0)
  }
  if (!res.ok) {
    const e = await res.json().catch(() => ({}))
    // 로그인 요청의 401 은 비밀번호가 틀린 것이므로 이동하지 않는다.
    if (res.status === 401 && url !== '/v1/auth/login') onUnauthorized()
    throw new ApiError(e.code ?? 'INTERNAL_ERROR', res.status, e.request_id ?? '', e.message ?? '')
  }
  return (res.status === 204 ? undefined : await res.json()) as T
}

/** 오류를 화면에 보일 문구로 바꾼다. */
export function errorText(err: unknown): string {
  const e = err instanceof ApiError ? err : new ApiError('INTERNAL_ERROR', 0)
  switch (e.code) {
    case 'UNAUTHORIZED':
      return '로그인이 필요합니다'
    case 'RATE_LIMITED':
      return '요청이 많습니다. 잠시 후 다시 시도하세요'
    case 'SITE_NOT_FOUND':
      return '찾을 수 없습니다'
    case 'NOT_WRITER':
      return '서버가 교체되는 중이라 저장하지 못했습니다. 잠시 후 다시 시도하세요'
    case 'REPLICATION_FAILED':
      return '저장을 확정하지 못했습니다. 목록을 확인한 뒤 다시 시도하세요'
    case 'STORE_UNAVAILABLE':
      return '데이터를 읽을 수 없습니다'
    case 'BAD_REQUEST':
      return `입력한 값을 확인하세요 (${e.detail})`
    case 'NETWORK':
      return '서버에 연결하지 못했습니다'
    default:
      return e.requestId ? `처리하지 못했습니다 · 요청 ID ${e.requestId}` : '처리하지 못했습니다'
  }
}
