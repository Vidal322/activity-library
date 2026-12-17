import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, api, type GameDetail, type GameDraftInput } from '../api'
import { RulesEditor } from '../components/RulesEditor'
import { initialSections, toBlocks } from '../lib/rules'
import { publishProblems } from '../lib/publish'
import { Blocks } from './GamePage'
import { SaveBar } from '../components/SaveBar'
import './VariationPage.css'

function span(min: number | null, max: number | null): string {
  if (min === null && max === null) return ''
  if (min === null || max === null || min === max) return String(min ?? max)
  return `${min}–${max}`
}

function text(n: number | null): string {
  return n ? String(n) : ''
}

function band(
  minText: string,
  maxText: string,
  unit: string,
): { min: number | null; max: number | null; error?: string } {
  const lo = minText.trim()
  const hi = maxText.trim()
  if (!lo && !hi) return { min: null, max: null }
  const min = Number(lo || hi)
  const max = Number(hi || lo)
  if (!(min > 0) || !(max > 0))
    return { min: null, max: null, error: `Usa números inteiros em ${unit}.` }
  if (min > max) return { min: null, max: null, error: 'O mínimo não pode ser maior que o máximo.' }
  return { min, max }
}

export function VariationEditor({
  original,
  game,
}: {
  original: GameDetail
  game: GameDetail | null
}) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [title, setTitle] = useState(game?.title ?? '')
  const [description, setDescription] = useState(game?.description ?? '')
  const [durationMin, setDurationMin] = useState(text(game?.own.duration_min ?? null))
  const [durationMax, setDurationMax] = useState(text(game?.own.duration_max ?? null))
  const [groupMin, setGroupMin] = useState(text(game?.own.min_participants ?? null))
  const [groupMax, setGroupMax] = useState(text(game?.own.max_participants ?? null))
  const [sections, setSections] = useState(() => initialSections(game))
  const [errors, setErrors] = useState<Partial<Record<'title' | 'duration' | 'group', string>>>({})
  const [problems, setProblems] = useState<string[]>([])
  const [createdId, setCreatedId] = useState<string | null>(null)

  const inheritedDuration = span(original.duration_min, original.duration_max)
  const inheritedGroup = span(original.min_participants, original.max_participants)

  const save = useMutation({
    mutationFn: async (publish: boolean) => {
      const duration = band(durationMin, durationMax, 'minutos')
      const group = band(groupMin, groupMax, 'crianças')
      const next: typeof errors = {}
      if (!title.trim()) next.title = 'Dá um nome à variação.'
      if (duration.error) next.duration = duration.error
      if (group.error) next.group = group.error
      setErrors(next)
      if (Object.keys(next).length > 0) throw new Stop()

      const body: GameDraftInput = {
        title: title.trim(),
        description: description.trim(),
        min_participants: group.min,
        max_participants: group.max,
        duration_min: duration.min,
        duration_max: duration.max,
        no_materials: game?.no_materials ?? false,
      }
      const existing = game?.id ?? createdId
      const saved = existing
        ? await api.editGame(existing, body)
        : await api.createVariation(original.id, body)
      setCreatedId(saved.id)
      await api.setBlocks(saved.id, toBlocks(sections))
      if (publish) await api.publish(saved.id)
      return saved.id
    },
    onSuccess: async (id) => {
      await queryClient.invalidateQueries({ queryKey: ['games'] })
      await queryClient.invalidateQueries({ queryKey: ['game'] })
      navigate(`/jogos/${id}`)
    },
    onError: (error) => {
      if (error instanceof Stop) return
      setProblems(
        error instanceof ApiError && error.status === 422 && error.details.length === 0
          ? ['Confirma o nome e os números.']
          : publishProblems(error),
      )
    },
  })

  return (
    <div className="variation">
      <div className="variation-form rules-page">
        <div className="rules-head">
          <h1>{game ? 'Editar variação' : 'Nova variação'}</h1>
          <p>
            Uma variação de <Link to={`/jogos/${original.id}`}>{original.title}</Link>. Escreve só o
            que muda.
          </p>
        </div>

        <div className="field">
          <label htmlFor="v-title">Como se chama</label>
          <input
            id="v-title"
            className="input"
            value={title}
            aria-invalid={!!errors.title}
            aria-describedby={errors.title ? 'v-title-error' : undefined}
            onChange={(e) => setTitle(e.target.value)}
          />
          {errors.title && (
            <p id="v-title-error" className="error-text">
              {errors.title}
            </p>
          )}
        </div>

        <div className="field">
          <label htmlFor="v-description">Descrição curta</label>
          <textarea
            id="v-description"
            className="input variation-textarea"
            rows={2}
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />
        </div>

        <fieldset className="variation-spine">
          <legend>Muda alguma coisa nos números? Deixa em branco para manter.</legend>
          <div className="variation-pair">
            <div className="field">
              <span className="variation-label" id="v-duration">
                Quanto tempo dura
              </span>
              <div className="variation-range" role="group" aria-labelledby="v-duration">
                <input
                  aria-label="Duração mínima em minutos"
                  className="input"
                  inputMode="numeric"
                  placeholder={inheritedDuration ? `herdado: ${inheritedDuration} min` : ''}
                  value={durationMin}
                  onChange={(e) => setDurationMin(e.target.value.replace(/\D/g, ''))}
                />
                <span>a</span>
                <input
                  aria-label="Duração máxima em minutos"
                  className="input"
                  inputMode="numeric"
                  value={durationMax}
                  onChange={(e) => setDurationMax(e.target.value.replace(/\D/g, ''))}
                />
                <span>min</span>
              </div>
              {errors.duration && <p className="error-text">{errors.duration}</p>}
            </div>
            <div className="field">
              <span className="variation-label" id="v-group">
                Quantas crianças
              </span>
              <div className="variation-range" role="group" aria-labelledby="v-group">
                <input
                  aria-label="Mínimo de crianças"
                  className="input"
                  inputMode="numeric"
                  placeholder={inheritedGroup ? `herdado: ${inheritedGroup}` : ''}
                  value={groupMin}
                  onChange={(e) => setGroupMin(e.target.value.replace(/\D/g, ''))}
                />
                <span>a</span>
                <input
                  aria-label="Máximo de crianças"
                  className="input"
                  inputMode="numeric"
                  value={groupMax}
                  onChange={(e) => setGroupMax(e.target.value.replace(/\D/g, ''))}
                />
                <span>crianças</span>
              </div>
              {errors.group && <p className="error-text">{errors.group}</p>}
            </div>
          </div>
        </fieldset>

        <div className="variation-rules">
          <h2>O que muda</h2>
          <RulesEditor label="O que muda" value={sections} onChange={setSections} />
        </div>

        <SaveBar
          published={game?.publish_state === 'published'}
          pending={save.isPending}
          problems={problems}
          cancelTo={game ? `/jogos/${game.id}` : `/jogos/${original.id}`}
          onSave={(publish) => {
            setProblems([])
            save.mutate(publish)
          }}
        />
      </div>

      <aside className="variation-original" aria-labelledby="v-original">
        <h2 id="v-original">O original: {original.title}</h2>
        <div className="dimmed">
          {original.description && <p>{original.description}</p>}
          <p className="variation-original-numbers">
            {inheritedDuration && `${inheritedDuration} min`}
            {inheritedDuration && inheritedGroup && ', '}
            {inheritedGroup && `${inheritedGroup} crianças`}
          </p>
          <Blocks blocks={original.blocks} />
        </div>
      </aside>
    </div>
  )
}

class Stop extends Error {}

export function NewVariationPage() {
  const { id = '' } = useParams()
  const original = useQuery({ queryKey: ['game', id], queryFn: () => api.game(id) })
  if (original.isError)
    return (
      <p className="error-text" role="alert">
        Não foi possível abrir o jogo original.
      </p>
    )
  if (!original.data) return null
  return <VariationEditor key={original.data.id} original={original.data} game={null} />
}
