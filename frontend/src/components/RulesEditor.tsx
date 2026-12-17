import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from 'react'
import {
  DndContext,
  KeyboardSensor,
  PointerSensor,
  TouchSensor,
  closestCenter,
  useSensor,
  useSensors,
  type Announcements,
  type DragEndEvent,
} from '@dnd-kit/core'
import {
  SortableContext,
  arrayMove,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import type { BlockType } from '../api'
import {
  convert,
  detectPrefix,
  lineItems,
  newKey,
  parseTable,
  serializeTable,
  type Section,
} from '../lib/rules'
import { PhotoPicker } from './PhotoPicker'
import './RulesEditor.css'

interface Props {
  value: Section[]
  onChange: (next: Section[]) => void
  label: string
}

interface Toast {
  id: number
  message: string
  undo: () => void
}

interface FocusRequest {
  key: string
  index: number
  end: boolean
}

const labels: Record<BlockType, string> = {
  paragraph: 'Texto',
  heading: 'Título',
  steps: 'Lista numerada',
  bullet_points: 'Lista com marcas',
  note: 'Nota',
  table: 'Tabela',
  image: 'Foto',
}

const shortcuts: { type: BlockType; text: string; name: string }[] = [
  { type: 'steps', text: '1.', name: 'Lista numerada' },
  { type: 'bullet_points', text: '-', name: 'Lista com marcas' },
  { type: 'heading', text: '#', name: 'Título' },
  { type: 'note', text: '!', name: 'Nota' },
]

function isSingleLine(type: BlockType): boolean {
  return type === 'heading'
}

const dragHint =
  'Prime espaço para pegar na secção, usa as setas para a mover e prime espaço para a largar.'

function position(over: { id: string | number } | null, keys: string[]) {
  const at = over ? keys.indexOf(String(over.id)) : -1
  return at < 0 ? null : at + 1
}

function makeAnnouncements(keys: string[]): Announcements {
  const place = (id: string | number) => keys.indexOf(String(id)) + 1
  return {
    onDragStart: ({ active }) => `Secção ${place(active.id)} levantada.`,
    onDragOver: ({ active, over }) => {
      const to = position(over, keys)
      return to === null ? undefined : `Secção ${place(active.id)} sobre a posição ${to}.`
    },
    onDragEnd: ({ active, over }) => {
      const to = position(over, keys)
      return to === null
        ? `Secção ${place(active.id)} largada.`
        : `Secção ${place(active.id)} movida para a posição ${to}.`
    },
    onDragCancel: ({ active }) =>
      `Movimento cancelado. Secção ${place(active.id)} ficou onde estava.`,
  }
}

function SortableSection({
  id,
  className,
  onFocus,
  children,
}: {
  id: string
  className: string
  onFocus: () => void
  children: ReactNode
}) {
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id })
  const calm = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  return (
    <section
      ref={setNodeRef}
      className={`${className}${isDragging ? ' is-dragging' : ''}`}
      style={{
        transform: CSS.Translate.toString(transform),
        transition: calm ? undefined : transition,
      }}
      onFocus={onFocus}
    >
      <button
        type="button"
        ref={setActivatorNodeRef}
        className="rule-grip"
        aria-label="Arrastar para mudar a ordem"
        {...attributes}
        {...listeners}
      >
        <svg viewBox="0 0 16 24" width="16" height="24" aria-hidden="true" focusable="false">
          <circle cx="5" cy="6" r="1.7" />
          <circle cx="11" cy="6" r="1.7" />
          <circle cx="5" cy="12" r="1.7" />
          <circle cx="11" cy="12" r="1.7" />
          <circle cx="5" cy="18" r="1.7" />
          <circle cx="11" cy="18" r="1.7" />
        </svg>
      </button>
      {children}
    </section>
  )
}

function AutoText({
  value,
  onChange,
  onKeyDown,
  className,
  label,
  innerRef,
  placeholder,
}: {
  value: string
  onChange: (value: string) => void
  onKeyDown: (event: KeyboardEvent<HTMLTextAreaElement>) => void
  className: string
  label: string
  innerRef: (el: HTMLElement | null) => void
  placeholder?: string
}) {
  const el = useRef<HTMLTextAreaElement | null>(null)
  useLayoutEffect(() => {
    const node = el.current
    if (!node) return
    node.style.height = 'auto'
    node.style.height = `${node.scrollHeight}px`
  }, [value])
  return (
    <textarea
      ref={(node) => {
        el.current = node
        innerRef(node)
      }}
      rows={1}
      className={className}
      aria-label={label}
      placeholder={placeholder}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      onKeyDown={onKeyDown}
    />
  )
}

export function RulesEditor({ value, onChange, label }: Props) {
  const [toast, setToast] = useState<Toast | null>(null)
  const [focusedKey, setFocusedKey] = useState<string | null>(null)
  const [inside, setInside] = useState(false)
  const [menuOpen, setMenuOpen] = useState(false)
  const [keyboard, setKeyboard] = useState(0)
  const refs = useRef(new Map<string, HTMLElement>())
  const pending = useRef<FocusRequest | null>(null)
  const valueRef = useRef(value)
  const toastId = useRef(0)

  useEffect(() => {
    valueRef.current = value
  })

  useLayoutEffect(() => {
    const request = pending.current
    if (!request) return
    pending.current = null
    const node = refs.current.get(`${request.key}:${request.index}`)
    if (!node) return
    node.focus()
    if (request.end && 'setSelectionRange' in node) {
      const input = node as HTMLInputElement
      input.setSelectionRange(input.value.length, input.value.length)
    }
  })

  useEffect(() => {
    if (!toast) return
    const timer = window.setTimeout(() => setToast(null), 8000)
    return () => window.clearTimeout(timer)
  }, [toast])

  useEffect(() => {
    const viewport = window.visualViewport
    if (!viewport) return
    const update = () =>
      setKeyboard(Math.max(0, window.innerHeight - viewport.height - viewport.offsetTop))
    update()
    viewport.addEventListener('resize', update)
    viewport.addEventListener('scroll', update)
    return () => {
      viewport.removeEventListener('resize', update)
      viewport.removeEventListener('scroll', update)
    }
  }, [])

  function ref(key: string, index: number | string) {
    return (el: HTMLElement | null) => {
      const id = `${key}:${index}`
      if (el) refs.current.set(id, el)
      else refs.current.delete(id)
    }
  }

  function focusOn(key: string, index = 0, end = true) {
    pending.current = { key, index, end }
  }

  function update(key: string, patch: Partial<Section>) {
    onChange(valueRef.current.map((s) => (s.key === key ? { ...s, ...patch } : s)))
  }

  function insertAfter(key: string | null, section: Section) {
    const list = valueRef.current
    const at = key === null ? list.length : list.findIndex((s) => s.key === key) + 1
    onChange([...list.slice(0, at), section, ...list.slice(at)])
  }

  function remove(key: string) {
    onChange(valueRef.current.filter((s) => s.key !== key))
  }

  function move(key: string, delta: number) {
    const list = [...valueRef.current]
    const from = list.findIndex((s) => s.key === key)
    const to = from + delta
    if (from < 0 || to < 0 || to >= list.length) return
    const [item] = list.splice(from, 1)
    if (item) list.splice(to, 0, item)
    onChange(list)
    window.setTimeout(() => refs.current.get(`${key}:move`)?.focus(), 0)
  }

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 150, tolerance: 8 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )

  function dropped({ active, over }: DragEndEvent) {
    if (!over || active.id === over.id) return
    const list = valueRef.current
    const from = list.findIndex((s) => s.key === active.id)
    const to = list.findIndex((s) => s.key === over.id)
    if (from < 0 || to < 0) return
    onChange(arrayMove(list, from, to))
  }

  function announce(message: string, undo: () => void) {
    toastId.current += 1
    setToast({ id: toastId.current, message, undo })
  }

  function typed(section: Section, text: string) {
    if (section.type !== 'paragraph') {
      update(section.key, { content: isSingleLine(section.type) ? text.replace(/\n/g, ' ') : text })
      return
    }
    const hit = detectPrefix(text)
    if (!hit) {
      update(section.key, { content: text })
      return
    }
    update(section.key, { type: hit.type, content: hit.rest })
    focusOn(section.key, 0)
    announce(hit.message, () => {
      update(section.key, { type: 'paragraph', content: text })
      focusOn(section.key, 0)
      setToast(null)
    })
  }

  function textKey(section: Section, event: KeyboardEvent<HTMLTextAreaElement>) {
    const area = event.currentTarget
    if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
      event.preventDefault()
      const fresh = { key: newKey(), type: 'paragraph' as const, content: '' }
      insertAfter(section.key, fresh)
      focusOn(fresh.key)
      return
    }
    if (event.key === 'Backspace' && area.value === '') {
      event.preventDefault()
      if (section.type !== 'paragraph') {
        update(section.key, { type: 'paragraph' })
        focusOn(section.key)
        return
      }
      const list = valueRef.current
      const at = list.findIndex((s) => s.key === section.key)
      if (list.length > 1) {
        remove(section.key)
        const before = list[at - 1] ?? list[at + 1]
        if (before) focusOn(before.key, Math.max(0, lineItems(before.content).length - 1))
      }
    }
  }

  function setItem(section: Section, index: number, text: string) {
    const items = lineItems(section.content)
    items[index] = text.replace(/\n/g, ' ')
    update(section.key, { content: items.join('\n') })
  }

  function itemKey(section: Section, index: number, event: KeyboardEvent<HTMLInputElement>) {
    const items = lineItems(section.content)
    if (event.key === 'Enter' && !event.nativeEvent.isComposing) {
      event.preventDefault()
      if ((items[index] ?? '').trim() === '' && (index > 0 || items.length > 1)) {
        items.splice(index, 1)
        const fresh = { key: newKey(), type: 'paragraph' as const, content: '' }
        const list = valueRef.current
        const at = list.findIndex((s) => s.key === section.key) + 1
        onChange([
          ...list.slice(0, at - 1),
          { ...section, content: items.join('\n') },
          fresh,
          ...list.slice(at),
        ])
        focusOn(fresh.key)
        return
      }
      items.splice(index + 1, 0, '')
      update(section.key, { content: items.join('\n') })
      focusOn(section.key, index + 1)
      return
    }
    if (event.key === 'Backspace' && items[index] === '') {
      event.preventDefault()
      if (items.length === 1) {
        update(section.key, { type: 'paragraph', content: '' })
        focusOn(section.key)
        return
      }
      items.splice(index, 1)
      update(section.key, { content: items.join('\n') })
      focusOn(section.key, Math.max(0, index - 1))
    }
  }

  function add(type: 'image' | 'table') {
    const fresh: Section = {
      key: newKey(),
      type,
      content:
        type === 'table'
          ? serializeTable([
              ['', ''],
              ['', ''],
            ])
          : '',
    }
    insertAfter(focusedKey, fresh)
    focusOn(fresh.key, 0, false)
    setMenuOpen(false)
  }

  function shortcut(type: BlockType) {
    const target = value.find((s) => s.key === focusedKey) ?? value[value.length - 1]
    if (!target || target.type === 'table' || target.type === 'image') return
    update(target.key, convert(target, type))
    focusOn(target.key, 0)
  }

  function setCell(section: Section, row: number, col: number, text: string) {
    const rows = parseTable(section.content).map((r) => [...r])
    const target = rows[row]
    if (target) target[col] = text
    update(section.key, { content: rows.map((r) => r.join('|')).join('\n') })
  }

  function tableShape(section: Section, change: (rows: string[][]) => string[][]) {
    const rows = change(parseTable(section.content).map((r) => [...r]))
    update(section.key, { content: rows.map((r) => r.join('|')).join('\n') })
  }

  function renderBody(section: Section, index: number) {
    const name = labels[section.type]
    switch (section.type) {
      case 'steps':
      case 'bullet_points': {
        const items = lineItems(section.content)
        const Tag = section.type === 'steps' ? 'ol' : 'ul'
        return (
          <Tag
            className={section.type === 'steps' ? 'rule-list rule-steps' : 'rule-list rule-points'}
            aria-label={name}
          >
            {items.map((item, i) => (
              <li key={i}>
                <input
                  ref={ref(section.key, i)}
                  className="rule-item"
                  aria-label={`${name}, item ${i + 1}`}
                  value={item}
                  onChange={(e) => setItem(section, i, e.target.value)}
                  onKeyDown={(e) => itemKey(section, i, e)}
                />
              </li>
            ))}
          </Tag>
        )
      }
      case 'table': {
        const rows = parseTable(section.content)
        return (
          <div className="rule-table">
            <div className="rule-table-scroll">
              <table>
                <tbody>
                  {rows.map((row, r) => (
                    <tr key={r}>
                      {row.map((cell, c) => (
                        <td key={c}>
                          <input
                            ref={ref(section.key, r === 0 && c === 0 ? 0 : `cell-${r}-${c}`)}
                            className="rule-cell"
                            aria-label={
                              r === 0 ? `Cabeçalho, coluna ${c + 1}` : `Linha ${r}, coluna ${c + 1}`
                            }
                            value={cell}
                            onChange={(e) => setCell(section, r, c, e.target.value)}
                          />
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="rule-table-tools">
              <button
                type="button"
                className="button quiet"
                onClick={() => tableShape(section, (rs) => [...rs, (rs[0] ?? []).map(() => '')])}
              >
                Mais uma linha
              </button>
              <button
                type="button"
                className="button quiet"
                onClick={() => tableShape(section, (rs) => rs.map((r) => [...r, '']))}
              >
                Mais uma coluna
              </button>
              <button
                type="button"
                className="button quiet"
                disabled={rows.length <= 2}
                onClick={() => tableShape(section, (rs) => rs.slice(0, -1))}
              >
                Menos uma linha
              </button>
              <button
                type="button"
                className="button quiet"
                disabled={(rows[0]?.length ?? 0) <= 1}
                onClick={() => tableShape(section, (rs) => rs.map((r) => r.slice(0, -1)))}
              >
                Menos uma coluna
              </button>
            </div>
          </div>
        )
      }
      case 'image':
        return (
          <PhotoPicker
            label="Foto"
            value={section.content}
            inputRef={ref(section.key, 0)}
            onChange={(next) => update(section.key, { content: next })}
          />
        )
      default:
        return (
          <AutoText
            innerRef={ref(section.key, 0)}
            className={`rule-text rule-${section.type}`}
            label={name}
            value={section.content}
            placeholder={
              index === 0 && value.length === 1
                ? 'Escreve como se joga. Começa uma linha com 1. para passos, - para pontos, # para título ou ! para nota.'
                : undefined
            }
            onChange={(text) => typed(section, text)}
            onKeyDown={(e) => textKey(section, e)}
          />
        )
    }
  }

  return (
    <div
      className="rules-editor"
      onFocus={() => setInside(true)}
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setInside(false)
      }}
      onKeyDown={(e) => {
        if (e.key === 'Escape') setMenuOpen(false)
      }}
    >
      <DndContext
        sensors={sensors}
        collisionDetection={closestCenter}
        onDragEnd={dropped}
        accessibility={{
          announcements: makeAnnouncements(value.map((s) => s.key)),
          screenReaderInstructions: { draggable: dragHint },
        }}
      >
        <SortableContext items={value.map((s) => s.key)} strategy={verticalListSortingStrategy}>
          <div role="group" aria-label={label} className="rule-sections">
            {value.map((section, i) => (
              <SortableSection
                key={section.key}
                id={section.key}
                className={`rule-section rule-kind-${section.type}`}
                onFocus={() => setFocusedKey(section.key)}
              >
                <div className="rule-body">{renderBody(section, i)}</div>
                <div className="rule-tools">
                  <span className="rule-name">{labels[section.type]}</span>
                  <button
                    type="button"
                    className="button quiet"
                    ref={ref(section.key, 'move')}
                    disabled={i === 0}
                    onClick={() => move(section.key, -1)}
                  >
                    Subir
                  </button>
                  <button
                    type="button"
                    className="button quiet"
                    disabled={i === value.length - 1}
                    onClick={() => move(section.key, 1)}
                  >
                    Descer
                  </button>
                  <button
                    type="button"
                    className="button quiet"
                    onClick={() => {
                      const before = value[i - 1] ?? value[i + 1]
                      remove(section.key)
                      if (before) focusOn(before.key, 0, false)
                    }}
                  >
                    Apagar
                  </button>
                </div>
              </SortableSection>
            ))}
          </div>
        </SortableContext>
      </DndContext>

      <div className="rule-add">
        <button
          type="button"
          className="button"
          aria-expanded={menuOpen}
          aria-controls="rule-insert"
          onClick={() => setMenuOpen(!menuOpen)}
        >
          ＋ Adicionar
        </button>
        {menuOpen && (
          <div id="rule-insert" className="rule-insert" role="group" aria-label="Adicionar">
            <button type="button" className="button" onClick={() => add('image')}>
              Foto
            </button>
            <button type="button" className="button" onClick={() => add('table')}>
              Tabela
            </button>
            <button
              type="button"
              className="button quiet"
              onClick={() => {
                const fresh = { key: newKey(), type: 'paragraph' as const, content: '' }
                insertAfter(focusedKey, fresh)
                focusOn(fresh.key)
                setMenuOpen(false)
              }}
            >
              Texto
            </button>
          </div>
        )}
      </div>

      <div className="rule-toast-slot" role="status" aria-live="polite">
        {toast && (
          <p className="rule-toast" key={toast.id}>
            <span>{toast.message}</span>
            <button type="button" className="button quiet" onClick={toast.undo}>
              Anular
            </button>
          </p>
        )}
      </div>

      {inside && (
        <div
          className="rule-shortcuts"
          role="toolbar"
          aria-label="Atalhos de escrita"
          style={{ bottom: keyboard }}
          onMouseDown={(e) => e.preventDefault()}
        >
          {shortcuts.map((s) => (
            <button
              key={s.type}
              type="button"
              className="button"
              aria-label={s.name}
              onClick={() => shortcut(s.type)}
            >
              {s.text}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
