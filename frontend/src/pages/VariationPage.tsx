import { useMemo, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, api, type GameDetail, type GameMaterial, type GameDraftInput } from '../api'
import { RulesEditor } from '../components/RulesEditor'
import { MaterialsField } from '../components/MaterialsField'
import { materialsToText, parseMaterialsText, resolveMaterialInputs } from '../lib/materialsText'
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

function toggled(list: string[], id: string): string[] {
  return list.includes(id) ? list.filter((x) => x !== id) : [...list, id]
}

function materialLine(m: GameMaterial): string {
  const count = m.quantity_per_participant > 0 ? m.quantity_per_participant : m.quantity_base
  const rule = m.quantity_per_participant > 0 ? ' por criança' : ''
  return `${count} ${m.name}${rule}${m.optional ? ' (opcional)' : ''}`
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
  const [overrideDuration, setOverrideDuration] = useState(
    game !== null && (game.own.duration_min !== null || game.own.duration_max !== null),
  )
  const [overrideGroup, setOverrideGroup] = useState(
    game !== null && (game.own.min_participants !== null || game.own.max_participants !== null),
  )
  const [overridePlaces, setOverridePlaces] = useState(game !== null && game.locations.length > 0)
  const [overrideTags, setOverrideTags] = useState(game !== null && game.categories.length > 0)
  const [durationMin, setDurationMin] = useState(
    text(game?.own.duration_min ?? original.duration_min),
  )
  const [durationMax, setDurationMax] = useState(
    text(game?.own.duration_max ?? original.duration_max),
  )
  const [groupMin, setGroupMin] = useState(
    text(game?.own.min_participants ?? original.min_participants),
  )
  const [groupMax, setGroupMax] = useState(
    text(game?.own.max_participants ?? original.max_participants),
  )
  const [places, setPlaces] = useState<string[]>(
    (game && game.locations.length > 0 ? game.locations : original.locations).map((l) => l.id),
  )
  const [tags, setTags] = useState<string[]>(
    (game && game.categories.length > 0 ? game.categories : original.categories).map((c) => c.id),
  )
  const [materialsText, setMaterialsText] = useState(materialsToText(game?.materials ?? []))
  const categories = useQuery({
    queryKey: ['categories'],
    queryFn: api.categories,
    staleTime: Infinity,
  })
  const locations = useQuery({
    queryKey: ['locations'],
    queryFn: api.locations,
    staleTime: Infinity,
  })
  const materials = useQuery({ queryKey: ['materials'], queryFn: api.materials })
  const rows = useMemo(
    () => parseMaterialsText(materialsText, materials.data?.materials ?? []),
    [materialsText, materials.data],
  )
  const [sections, setSections] = useState(() => initialSections(game))
  const [errors, setErrors] = useState<Partial<Record<'title' | 'duration' | 'group', string>>>({})
  const [problems, setProblems] = useState<string[]>([])
  const [createdId, setCreatedId] = useState<string | null>(null)

  const inheritedDuration = span(original.duration_min, original.duration_max)
  const inheritedGroup = span(original.min_participants, original.max_participants)

  const save = useMutation({
    mutationFn: async (publish: boolean) => {
      const duration = overrideDuration
        ? band(durationMin, durationMax, 'minutos')
        : { min: null, max: null }
      const group = overrideGroup ? band(groupMin, groupMax, 'crianças') : { min: null, max: null }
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
      const inputs = await resolveMaterialInputs(rows)
      await api.setCategories(saved.id, overrideTags ? tags : [])
      await api.setLocations(saved.id, overridePlaces ? places : [])
      await api.setMaterials(saved.id, inputs)
      await api.setBlocks(saved.id, toBlocks(sections))
      if (publish) await api.publish(saved.id)
      return saved.id
    },
    onSuccess: async (id) => {
      await queryClient.invalidateQueries({ queryKey: ['games'] })
      await queryClient.invalidateQueries({ queryKey: ['game'] })
      await queryClient.invalidateQueries({ queryKey: ['materials'] })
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
          <legend>Muda alguma coisa no essencial? Marca só o que muda.</legend>

          <div className="override">
            <label className="check">
              <input
                type="checkbox"
                checked={overrideDuration}
                onChange={(e) => setOverrideDuration(e.target.checked)}
              />
              Quanto tempo dura
            </label>
            {overrideDuration ? (
              <div className="field">
                <div className="variation-range" role="group" aria-label="Quanto tempo dura">
                  <input
                    aria-label="Duração mínima em minutos"
                    className="input"
                    inputMode="numeric"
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
            ) : (
              <p className="override-inherited">
                {inheritedDuration
                  ? `Igual ao original: ${inheritedDuration} min`
                  : 'Igual ao original'}
              </p>
            )}
          </div>

          <div className="override">
            <label className="check">
              <input
                type="checkbox"
                checked={overrideGroup}
                onChange={(e) => setOverrideGroup(e.target.checked)}
              />
              Quantas crianças
            </label>
            {overrideGroup ? (
              <div className="field">
                <div className="variation-range" role="group" aria-label="Quantas crianças">
                  <input
                    aria-label="Mínimo de crianças"
                    className="input"
                    inputMode="numeric"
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
            ) : (
              <p className="override-inherited">
                {inheritedGroup
                  ? `Igual ao original: ${inheritedGroup} crianças`
                  : 'Igual ao original'}
              </p>
            )}
          </div>

          <div className="override">
            <label className="check">
              <input
                type="checkbox"
                checked={overridePlaces}
                onChange={(e) => setOverridePlaces(e.target.checked)}
              />
              Onde se joga
            </label>
            {overridePlaces ? (
              <div className="variation-chips">
                {locations.data?.locations.map((l) => (
                  <button
                    key={l.id}
                    type="button"
                    className="chip"
                    aria-pressed={places.includes(l.id)}
                    onClick={() => setPlaces(toggled(places, l.id))}
                  >
                    {l.name}
                  </button>
                ))}
              </div>
            ) : (
              <p className="override-inherited">
                {original.locations.length > 0
                  ? `Igual ao original: ${original.locations.map((l) => l.name).join(', ')}`
                  : 'Igual ao original'}
              </p>
            )}
          </div>

          <div className="override">
            <label className="check">
              <input
                type="checkbox"
                checked={overrideTags}
                onChange={(e) => setOverrideTags(e.target.checked)}
              />
              Categorias
            </label>
            {overrideTags ? (
              categories.data?.families.map((family) => (
                <div key={family.id} className="variation-family">
                  <span className="variation-label">{family.name}</span>
                  <div className="variation-chips">
                    {family.categories.map((c) => (
                      <button
                        key={c.id}
                        type="button"
                        className="chip"
                        aria-pressed={tags.includes(c.id)}
                        onClick={() => setTags(toggled(tags, c.id))}
                      >
                        {c.name}
                      </button>
                    ))}
                  </div>
                </div>
              ))
            ) : (
              <p className="override-inherited">
                {original.categories.length > 0
                  ? `Igual ao original: ${original.categories.map((c) => c.name).join(', ')}`
                  : 'Igual ao original'}
              </p>
            )}
          </div>
        </fieldset>

        <div className="variation-rules">
          <h2>O que muda</h2>
          <RulesEditor label="O que muda" value={sections} onChange={setSections} />
        </div>

        <MaterialsField
          id="v-materials"
          label="Também é preciso"
          hint="Só o que se junta ao material do original: 2 pulseiras luminosas, uma venda por criança."
          value={materialsText}
          rows={rows}
          known={materials.data?.materials}
          onChange={setMaterialsText}
        />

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
          {!original.no_materials && original.materials.length > 0 && (
            <>
              <h3>O que é preciso</h3>
              <ul className="variation-kit">
                {original.materials.map((m) => (
                  <li key={m.id}>{materialLine(m)}</li>
                ))}
              </ul>
            </>
          )}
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
