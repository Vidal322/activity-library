import { ApiError } from '../api'

function describe(detail: string): string {
  if (detail.includes('block')) return 'Escreve as regras do jogo.'
  if (detail.includes('category')) return 'Escolhe pelo menos uma etiqueta no passo 1.'
  if (detail.includes('description')) return 'Falta a descrição curta no passo 1.'
  return detail
}

export function publishProblems(error: unknown): string[] {
  if (error instanceof ApiError && error.details.length > 0) return error.details.map(describe)
  if (error instanceof ApiError && error.status === 403)
    return ['Só quem escreveu o jogo o pode alterar.']
  return ['Não foi possível guardar. Tenta outra vez.']
}
