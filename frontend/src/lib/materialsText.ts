import { api, type GameMaterial, type Material, type MaterialInput } from '../api'

type TextMaterial = Pick<
  GameMaterial,
  'name' | 'quantity_base' | 'quantity_per_participant' | 'optional'
>

export interface MaterialRow {
  name: string
  quantityBase: number
  quantityPerParticipant: number
  optional: boolean
  materialId: string | null
}

const optionalRe = /\(?\b(?:se houver|se tiveres|se tiver|se existir|opcional)\b\)?/gi
const perParticipantRe =
  /\bpor\s+(?:cada\s+)?(?:crian[cç]a|participante|jogador|pessoa|aluno|elemento)s?\b|\bcada\b|\bpor\s+cabe[cç]a\b/gi
const leadingNumberRe = /^(\d+)\s+/

const numberWords: Record<string, number> = {
  um: 1,
  uma: 1,
  dois: 2,
  duas: 2,
  três: 3,
  tres: 3,
  quatro: 4,
  cinco: 5,
  seis: 6,
  sete: 7,
  oito: 8,
  nove: 9,
  dez: 10,
}

function trimChars(s: string, chars: string): string {
  let start = 0
  let end = s.length
  while (start < end && chars.includes(s.charAt(start))) start++
  while (end > start && chars.includes(s.charAt(end - 1))) end--
  return s.slice(start, end)
}

function parseItem(raw: string): Omit<MaterialRow, 'materialId'> | null {
  let item = raw.trim()
  let optional = false
  let perParticipant = false

  if (new RegExp(optionalRe.source, 'i').test(item)) {
    optional = true
    item = item.replace(optionalRe, '')
  }
  if (new RegExp(perParticipantRe.source, 'i').test(item)) {
    perParticipant = true
    item = item.replace(perParticipantRe, '')
  }

  item = trimChars(item.trim(), '().-–').trim()
  let quantity = 1

  const lead = leadingNumberRe.exec(item)
  if (lead) {
    const n = Number(lead[1])
    if (n > 0) quantity = n
    item = item.slice(lead[0].length).trim()
  } else {
    const space = item.indexOf(' ')
    if (space > 0) {
      const word = numberWords[item.slice(0, space).toLowerCase()]
      if (word) {
        quantity = word
        item = item.slice(space + 1).trim()
      }
    }
  }

  item = item.startsWith('de ') ? item.slice(3).trim() : item
  if (!item) return null

  return {
    name: item,
    quantityBase: perParticipant ? 0 : quantity,
    quantityPerParticipant: perParticipant ? quantity : 0,
    optional,
  }
}

export function fold(name: string): string {
  let s = name.trim().toLowerCase()
  if (new TextEncoder().encode(s).length > 3 && s.endsWith('s')) s = s.slice(0, -1)
  return s
}

export function parseMaterialsText(text: string, known: Material[]): MaterialRow[] {
  const byName = new Map(known.map((m) => [fold(m.name), m.id]))
  const rows: MaterialRow[] = []
  for (const piece of text.split(/[,;\n]/)) {
    const item = parseItem(piece)
    if (item) rows.push({ ...item, materialId: byName.get(fold(item.name)) ?? null })
  }
  return rows
}

export function materialsToText(materials: TextMaterial[]): string {
  return materials
    .map((m) => {
      const perKid = m.quantity_per_participant > 0
      const quantity = perKid ? m.quantity_per_participant : m.quantity_base
      let line = quantity > 1 ? `${quantity} ${m.name}` : m.name
      if (perKid) line += ' por criança'
      if (m.optional) line += ' (opcional)'
      return line
    })
    .join(', ')
}

export async function resolveMaterialInputs(rows: MaterialRow[]): Promise<MaterialInput[]> {
  const resolved = new Map<string, string>()
  const inputs: MaterialInput[] = []
  for (const row of rows) {
    let id = row.materialId
    if (!id) {
      const key = row.name.trim().toLowerCase()
      id = resolved.get(key) ?? null
      if (!id) {
        id = (await api.createMaterial(row.name)).id
        resolved.set(key, id)
      }
    }
    if (inputs.some((m) => m.id === id)) continue
    inputs.push({
      id,
      quantity_base: row.quantityBase,
      quantity_per_participant: row.quantityPerParticipant,
      optional: row.optional,
    })
  }
  return inputs
}
