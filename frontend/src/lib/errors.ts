import { ApiError } from '../api'

export function rateLimitMessage(error: ApiError): string {
  const minutes = error.retryAfter ? Math.max(1, Math.ceil(error.retryAfter / 60)) : null
  if (minutes === null) return 'Demasiadas tentativas. Tenta daqui a pouco.'
  return `Demasiadas tentativas. Tenta daqui a ${minutes} ${minutes === 1 ? 'minuto' : 'minutos'}.`
}

export function describeError(error: unknown, known: Record<number, string> = {}): string {
  if (error instanceof ApiError) {
    if (error.status === 429) return rateLimitMessage(error)
    const text = known[error.status]
    if (text) return text
  }
  return 'Não foi possível ligar ao servidor. Tenta outra vez.'
}
