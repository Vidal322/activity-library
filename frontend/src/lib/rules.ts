import type { BlockType, GameBlock, GameDetail } from '../api'

export interface Section {
  key: string
  type: BlockType
  content: string
}

let counter = 0

export function newKey(): string {
  counter += 1
  return `s${Date.now().toString(36)}${counter}`
}

export function fromBlocks(blocks: GameBlock[]): Section[] {
  return [...blocks]
    .sort((a, b) => a.position - b.position)
    .map((b) => ({ key: b.id, type: b.type, content: b.content }))
}

export function lineItems(content: string): string[] {
  return content.split('\n')
}

export function parseTable(content: string): string[][] {
  const rows = content
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)
    .map((l) => l.split('|').map((c) => c.trim()))
  return rows.length > 0
    ? rows
    : [
        ['', ''],
        ['', ''],
      ]
}

export function serializeTable(rows: string[][]): string {
  const clean = (c: string) => c.replace(/[|\n]/g, ' ').trim()
  return rows.map((r) => r.map(clean).join(' | ')).join('\n')
}

export function isBlank(section: Section): boolean {
  if (section.type === 'table')
    return parseTable(section.content).every((r) => r.every((c) => c === ''))
  return section.content.trim() === ''
}

export function toBlocks(sections: Section[]): { type: BlockType; content: string }[] {
  return sections
    .filter((s) => !isBlank(s))
    .map((s) => {
      if (s.type === 'steps' || s.type === 'bullet_points') {
        const items = s.content
          .split('\n')
          .map((l) => l.trim())
          .filter(Boolean)
        return { type: s.type, content: items.join('\n') }
      }
      if (s.type === 'table')
        return { type: s.type, content: serializeTable(parseTable(s.content)) }
      return { type: s.type, content: s.content.trim() }
    })
}

export interface Prefix {
  type: BlockType
  rest: string
  message: string
}

export function detectPrefix(value: string): Prefix | null {
  let m = /^\d+\.\s(.*)$/s.exec(value)
  if (m) return { type: 'steps', rest: m[1] ?? '', message: 'Passou a lista numerada.' }
  m = /^[-*•]\s(.*)$/s.exec(value)
  if (m) return { type: 'bullet_points', rest: m[1] ?? '', message: 'Passou a lista com marcas.' }
  m = /^#\s(.*)$/s.exec(value)
  if (m)
    return { type: 'heading', rest: (m[1] ?? '').replace(/\n/g, ' '), message: 'Passou a título.' }
  m = /^!\s(.*)$/s.exec(value)
  if (m) return { type: 'note', rest: m[1] ?? '', message: 'Passou a nota.' }
  return null
}

export function convert(section: Section, type: BlockType): Section {
  const target = section.type === type ? 'paragraph' : type
  const listy = (t: BlockType) => t === 'steps' || t === 'bullet_points'
  let content = section.content
  if (!listy(target) && listy(section.type)) content = content.split('\n').join(' ')
  if (target === 'heading') content = content.replace(/\n/g, ' ')
  return { ...section, type: target, content }
}

export function initialSections(game: GameDetail | null): Section[] {
  const list = game ? fromBlocks(game.blocks) : []
  return list.length > 0 ? list : [{ key: newKey(), type: 'paragraph', content: '' }]
}

export function canEdit(game: GameDetail, userId: string | undefined): boolean {
  return !!userId && game.authors.some((a) => a.id === userId)
}
