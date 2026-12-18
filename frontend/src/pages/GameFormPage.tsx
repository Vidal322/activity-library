import { useMemo, useState, type FormEvent } from 'react'
import { Link, Navigate, useLocation, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  api,
  type BlockType,
  type GameDetail,
  type GameDraftInput,
  type MaterialInput,
  type ParsedGame,
} from '../api'
import { canEdit } from '../lib/rules'
import { useSession } from '../session'
import { describeError } from '../lib/errors'
import { materialsToText, parseMaterialsText } from '../lib/materialsText'
import { PhotoPicker } from '../components/PhotoPicker'
import './GameFormPage.css'

interface FormValues {
  title: string
  description: string
  durationMin: string
  durationMax: string
  groupMin: string
  groupMax: string
  categories: string[]
  locations: string[]
  materialsText: string
  noMaterials: boolean
  image: string
}

const DURATION_PRESETS = [
  { label: '10 min', min: '10', max: '10' },
  { label: '15–20 min', min: '15', max: '20' },
  { label: '20–30 min', min: '20', max: '30' },
  { label: '45 min', min: '45', max: '45' },
]

const GROUP_PRESETS = [
  { label: 'Até 10', min: '1', max: '10' },
  { label: '10–20', min: '10', max: '20' },
  { label: '20–30', min: '20', max: '30' },
  { label: 'Mais de 30', min: '30', max: '' },
]

type Errors = Partial<Record<'title' | 'duration' | 'group', string>>

const emptyValues: FormValues = {
  title: '',
  description: '',
  durationMin: '',
  durationMax: '',
  groupMin: '',
  groupMax: '',
  categories: [],
  locations: [],
  materialsText: '',
  noMaterials: false,
  image: '',
}

function text(n: number | null | undefined): string {
  return n ? String(n) : ''
}

function fromProposal(p: ParsedGame): FormValues {
  return {
    ...emptyValues,
    title: p.title,
    description: p.description,
    durationMin: text(p.duration_min),
    durationMax: text(p.duration_max),
    groupMin: text(p.min_participants),
    groupMax: text(p.max_participants),
    materialsText: materialsToText(p.materials),
  }
}

function fromGame(g: GameDetail): FormValues {
  return {
    title: g.title,
    description: g.description,
    durationMin: text(g.own.duration_min),
    durationMax: text(g.own.duration_max),
    groupMin: text(g.own.min_participants),
    groupMax: text(g.own.max_participants),
    categories: g.categories.map((c) => c.id),
    locations: g.locations.map((l) => l.id),
    materialsText: materialsToText(g.materials),
    noMaterials: g.no_materials,
    image: g.image ?? '',
  }
}

function band(
  minText: string,
  maxText: string,
  unit: string,
): { min: number | null; max: number | null; error?: string } {
  const lo = minText.trim()
  const hi = maxText.trim()
  const parse = (s: string) => (/^\d+$/.test(s) ? Number(s) : NaN)
  if (!lo && !hi) return { min: null, max: null }
  const min = parse(lo || hi)
  const max = parse(hi || lo)
  if (!(min > 0) || !(max > 0))
    return { min: null, max: null, error: `Usa números inteiros maiores que zero em ${unit}.` }
  if (min > max) return { min: null, max: null, error: 'O mínimo não pode ser maior que o máximo.' }
  return { min, max }
}

function toggled(list: string[], id: string): string[] {
  return list.includes(id) ? list.filter((x) => x !== id) : [...list, id]
}

function GameForm({
  initial,
  existingId,
  blocks,
}: {
  initial: FormValues
  existingId: string | null
  blocks: { type: BlockType; content: string }[]
}) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [values, setValues] = useState(initial)
  const [errors, setErrors] = useState<Errors>({})
  const [formError, setFormError] = useState('')
  const [savedId, setSavedId] = useState(existingId)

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
    () => parseMaterialsText(values.materialsText, materials.data?.materials ?? []),
    [values.materialsText, materials.data],
  )

  function set<K extends keyof FormValues>(key: K, value: FormValues[K]) {
    setValues((v) => ({ ...v, [key]: value }))
  }

  const save = useMutation({
    mutationFn: async (target: 'rules' | 'game') => {
      const duration = band(values.durationMin, values.durationMax, 'minutos')
      const group = band(values.groupMin, values.groupMax, 'crianças')
      const next: Errors = {}
      if (!values.title.trim()) next.title = 'Dá um nome ao jogo.'
      else if ([...values.title.trim()].length > 200)
        next.title = 'O nome pode ter até 200 caracteres.'
      if (duration.error) next.duration = duration.error
      else if (duration.min === null) next.duration = 'Indica quantos minutos dura o jogo.'
      if (group.error) next.group = group.error
      else if (group.min === null) next.group = 'Indica para quantas crianças serve.'
      setErrors(next)
      setFormError('')
      if (Object.keys(next).length > 0) throw new ValidationStop()

      const body: GameDraftInput = {
        title: values.title.trim(),
        description: values.description.trim(),
        image: values.image.trim() || null,
        min_participants: group.min,
        max_participants: group.max,
        duration_min: duration.min,
        duration_max: duration.max,
        no_materials: values.noMaterials,
      }

      const resolved = new Map<string, string>()
      const inputs: MaterialInput[] = []
      if (!values.noMaterials) {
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
      }

      let id = savedId
      if (!id) {
        id = (await api.createDraft(body)).id
        setSavedId(id)
      } else {
        if (values.noMaterials) await api.setMaterials(id, [])
        await api.editGame(id, body)
      }
      await api.setCategories(id, values.categories)
      await api.setLocations(id, values.locations)
      if (!values.noMaterials) await api.setMaterials(id, inputs)
      if (blocks.length > 0 && !existingId) await api.setBlocks(id, blocks)
      return { id, target }
    },
    onSuccess: async ({ id, target }) => {
      await queryClient.invalidateQueries({ queryKey: ['games'] })
      await queryClient.invalidateQueries({ queryKey: ['game', id] })
      await queryClient.invalidateQueries({ queryKey: ['materials'] })
      navigate(target === 'rules' ? `/jogos/${id}/regras` : `/jogos/${id}`)
    },
    onError: (error) => {
      if (error instanceof ValidationStop) return
      setFormError(describeError(error))
    },
  })

  function submit(event: FormEvent) {
    event.preventDefault()
    save.mutate('rules')
  }

  return (
    <form className="step-one" onSubmit={submit} noValidate>
      <div className="step-head">
        <h1>{existingId ? 'Dados do jogo' : 'Novo jogo'}</h1>
        <p>Passo 1 de 2: o essencial. As regras vêm a seguir.</p>
      </div>

      <div className="field">
        <label htmlFor="f-title">Nome</label>
        <input
          id="f-title"
          className="input"
          value={values.title}
          aria-invalid={!!errors.title}
          aria-describedby={errors.title ? 'f-title-error' : undefined}
          onChange={(e) => set('title', e.target.value)}
        />
        {errors.title && (
          <p id="f-title-error" className="error-text">
            {errors.title}
          </p>
        )}
      </div>

      <div className="field">
        <label htmlFor="f-description">Descrição curta</label>
        <textarea
          id="f-description"
          className="input step-textarea"
          rows={3}
          value={values.description}
          onChange={(e) => set('description', e.target.value)}
        />
        <p className="hint">Uma ou duas frases, é o que aparece no cartão do jogo.</p>
      </div>

      <PhotoPicker
        label="Foto de capa"
        value={values.image}
        onChange={(url) => set('image', url)}
      />

      <div className="step-pair">
        <fieldset className="field">
          <legend>Quanto tempo dura</legend>
          <div className="step-range">
            <input
              aria-label="Duração mínima em minutos"
              className="input"
              inputMode="numeric"
              value={values.durationMin}
              onChange={(e) => set('durationMin', e.target.value.replace(/\D/g, ''))}
            />
            <span>a</span>
            <input
              aria-label="Duração máxima em minutos"
              className="input"
              inputMode="numeric"
              value={values.durationMax}
              onChange={(e) => set('durationMax', e.target.value.replace(/\D/g, ''))}
            />
            <span>min</span>
          </div>
          <div className="step-chips">
            {DURATION_PRESETS.map((p) => (
              <button
                key={p.label}
                type="button"
                className="chip"
                aria-pressed={values.durationMin === p.min && values.durationMax === p.max}
                onClick={() => setValues((v) => ({ ...v, durationMin: p.min, durationMax: p.max }))}
              >
                {p.label}
              </button>
            ))}
          </div>
          {errors.duration && <p className="error-text">{errors.duration}</p>}
        </fieldset>

        <fieldset className="field">
          <legend>Quantas crianças</legend>
          <div className="step-range">
            <input
              aria-label="Mínimo de crianças"
              className="input"
              inputMode="numeric"
              value={values.groupMin}
              onChange={(e) => set('groupMin', e.target.value.replace(/\D/g, ''))}
            />
            <span>a</span>
            <input
              aria-label="Máximo de crianças"
              className="input"
              inputMode="numeric"
              value={values.groupMax}
              onChange={(e) => set('groupMax', e.target.value.replace(/\D/g, ''))}
            />
            <span>crianças</span>
          </div>
          <div className="step-chips">
            {GROUP_PRESETS.map((p) => (
              <button
                key={p.label}
                type="button"
                className="chip"
                aria-pressed={values.groupMin === p.min && values.groupMax === p.max}
                onClick={() => setValues((v) => ({ ...v, groupMin: p.min, groupMax: p.max }))}
              >
                {p.label}
              </button>
            ))}
          </div>
          {errors.group && <p className="error-text">{errors.group}</p>}
        </fieldset>
      </div>

      {locations.data && locations.data.locations.length > 0 && (
        <fieldset className="step-group">
          <legend>Onde se joga</legend>
          <div className="step-chips">
            {locations.data.locations.map((l) => (
              <button
                key={l.id}
                type="button"
                className="chip"
                aria-pressed={values.locations.includes(l.id)}
                onClick={() => set('locations', toggled(values.locations, l.id))}
              >
                {l.name}
              </button>
            ))}
          </div>
        </fieldset>
      )}

      {categories.data?.families.map((family) => (
        <fieldset key={family.id} className="step-group">
          <legend>{family.name}</legend>
          <div className="step-chips">
            {family.categories.map((c) => (
              <button
                key={c.id}
                type="button"
                className="chip"
                aria-pressed={values.categories.includes(c.id)}
                onClick={() => set('categories', toggled(values.categories, c.id))}
              >
                {c.name}
              </button>
            ))}
          </div>
        </fieldset>
      ))}

      <div className="field">
        <label htmlFor="f-materials">Material</label>
        <textarea
          id="f-materials"
          className="input step-textarea"
          rows={2}
          disabled={values.noMaterials}
          value={values.materialsText}
          onChange={(e) => set('materialsText', e.target.value)}
        />
        <p className="hint">
          Escreve à vontade, separado por vírgulas: 4 cordas, giz, uma venda por criança, apito
          (opcional).
        </p>
        {!values.noMaterials && rows.length > 0 && (
          <ul className="material-rows" aria-label="Material reconhecido">
            {rows.map((row, i) => (
              <li key={i}>
                <span className="material-qty">
                  {row.quantityPerParticipant > 0 ? row.quantityPerParticipant : row.quantityBase}
                </span>
                <span className="material-name">{row.name}</span>
                {row.quantityPerParticipant > 0 && <span className="pill">por criança</span>}
                {row.optional && <span className="pill">opcional</span>}
                {!row.materialId && materials.isSuccess && (
                  <span className="pill pill-new">novo material</span>
                )}
              </li>
            ))}
          </ul>
        )}
        <label className="check">
          <input
            type="checkbox"
            checked={values.noMaterials}
            onChange={(e) => set('noMaterials', e.target.checked)}
          />
          Não é preciso material
        </label>
      </div>

      {blocks.length > 0 && !existingId && (
        <p className="hint">
          O texto colado também traz as regras. Ficam guardadas com o jogo e editas no passo
          seguinte.
        </p>
      )}

      {formError && (
        <p className="error-text" role="alert">
          {formError}
        </p>
      )}

      <div className="step-actions">
        <button
          type="submit"
          className="button primary"
          disabled={save.isPending || materials.isPending}
        >
          {save.isPending ? 'A guardar…' : 'Continuar para as regras'}
        </button>
        <button
          type="button"
          className="button"
          disabled={save.isPending || materials.isPending}
          onClick={() => save.mutate('game')}
        >
          Guardar rascunho
        </button>
        <Link to={existingId ? `/jogos/${existingId}` : '/jogos/novo'} className="button quiet">
          Cancelar
        </Link>
      </div>
    </form>
  )
}

class ValidationStop extends Error {}

export function GameFormPage() {
  const { id } = useParams()
  const location = useLocation()
  const proposal = (location.state as { proposal?: ParsedGame } | null)?.proposal

  const session = useSession()
  const game = useQuery({
    queryKey: ['game', id],
    queryFn: () => api.game(id!),
    enabled: !!id,
    staleTime: 0,
  })

  if (id) {
    if (game.isError)
      return (
        <p className="error-text" role="alert">
          Não foi possível abrir este jogo.
        </p>
      )
    if (!game.data) return null
    if (!canEdit(game.data, session.data?.id))
      return <Navigate to={`/jogos/${game.data.id}`} replace />
    return <GameForm key={game.data.id} initial={fromGame(game.data)} existingId={id} blocks={[]} />
  }

  return (
    <GameForm
      initial={proposal ? fromProposal(proposal) : emptyValues}
      existingId={null}
      blocks={proposal?.blocks ?? []}
    />
  )
}
