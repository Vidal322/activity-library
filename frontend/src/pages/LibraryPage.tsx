import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { api, type GameFilters, type GameSummary, type SortOrder } from '../api'
import './LibraryPage.css'

const sortFromUrl: Record<string, SortOrder> = {
  relevancia: 'relevance',
  recentes: 'newest',
  titulo: 'title',
  duracao: 'duration',
}

const sortToUrl: Record<SortOrder, string> = {
  relevance: 'relevancia',
  newest: 'recentes',
  title: 'titulo',
  duration: 'duracao',
}

function positiveInt(value: string | null): number | undefined {
  if (!value) return undefined
  const n = Number(value)
  return Number.isInteger(n) && n > 0 ? n : undefined
}

function useFilters(): [GameFilters, URLSearchParams, (next: URLSearchParams) => void] {
  const [params, setParams] = useSearchParams()
  const filters = useMemo<GameFilters>(() => {
    const query = params.get('q')?.trim() || undefined
    const fromUrl = sortFromUrl[params.get('ordem') ?? '']
    const sort =
      fromUrl && (fromUrl !== 'relevance' || query) ? fromUrl : query ? 'relevance' : 'newest'
    return {
      query,
      categories: params.getAll('categoria'),
      locations: params.getAll('local'),
      participants: positiveInt(params.get('criancas')),
      duration: positiveInt(params.get('minutos')),
      noMaterials: params.get('sem-material') === '1' || undefined,
      sort,
    }
  }, [params])
  return [filters, params, (next) => setParams(next, { replace: true })]
}

function toggled(params: URLSearchParams, key: string, value: string): URLSearchParams {
  const next = new URLSearchParams(params)
  const values = next.getAll(key)
  next.delete(key)
  const kept = values.includes(value) ? values.filter((v) => v !== value) : [...values, value]
  kept.forEach((v) => next.append(key, v))
  return next
}

function withValue(params: URLSearchParams, key: string, value: string | undefined) {
  const next = new URLSearchParams(params)
  if (value) next.set(key, value)
  else next.delete(key)
  return next
}

function GameCard({ game, search }: { game: GameSummary; search: string }) {
  return (
    <li className="card">
      <Link to={`/jogos/${game.id}`} state={{ back: search }} className="card-link">
        {game.image && <img className="card-image" src={game.image} alt="" loading="lazy" />}
        <div className="card-body">
          <h2 className="card-title">{game.title}</h2>
          {game.description && <p className="card-description">{game.description}</p>}
          {(game.categories.length > 0 || game.variation_count > 0 || game.no_materials) && (
            <ul className="card-meta" aria-label="Categorias e detalhes">
              {game.categories.slice(0, 3).map((c) => (
                <li key={c.id} className="pill">
                  {c.name}
                </li>
              ))}
              {game.categories.length > 3 && (
                <li className="pill">+{game.categories.length - 3}</li>
              )}
              {game.variation_count > 0 && (
                <li className="pill pill-solid">
                  {game.variation_count === 1 ? '1 variação' : `${game.variation_count} variações`}
                </li>
              )}
              {game.no_materials && <li className="pill pill-solid">sem material</li>}
            </ul>
          )}
        </div>
      </Link>
    </li>
  )
}

function NumberFilter({
  id,
  label,
  unit,
  presets,
  value,
  onCommit,
}: {
  id: string
  label: string
  unit: string
  presets: number[]
  value: number | undefined
  onCommit: (value: number | undefined) => void
}) {
  const [draft, setDraft] = useState(value ? String(value) : '')
  useEffect(() => {
    setDraft(value ? String(value) : '')
  }, [value])

  function commit() {
    const n = positiveInt(draft)
    if (n !== value) onCommit(n)
  }

  return (
    <fieldset className="rail-group number-filter">
      <legend>{label}</legend>
      <div className="rail-chips">
        {presets.map((n) => (
          <button
            key={n}
            type="button"
            className="chip"
            aria-pressed={value === n}
            onClick={() => onCommit(value === n ? undefined : n)}
          >
            {n} {unit}
          </button>
        ))}
      </div>
      <label htmlFor={id} className="number-filter-other">
        Outro valor
      </label>
      <div className="number-filter-row">
        <input
          id={id}
          className="input"
          inputMode="numeric"
          value={draft}
          onChange={(e) => setDraft(e.target.value.replace(/\D/g, ''))}
          onBlur={commit}
          onKeyDown={(e) => e.key === 'Enter' && commit()}
        />
        <span>{unit}</span>
      </div>
    </fieldset>
  )
}

export function LibraryPage() {
  const [filters, params, setParams] = useFilters()
  const [queryDraft, setQueryDraft] = useState(filters.query ?? '')
  useEffect(() => {
    setQueryDraft(filters.query ?? '')
  }, [filters.query])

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

  const games = useInfiniteQuery({
    queryKey: ['games', filters],
    queryFn: ({ pageParam }) => api.games(filters, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  })

  const list = games.data?.pages.flatMap((p) => p.games) ?? []

  const names = useMemo(() => {
    const map = new Map<string, string>()
    categories.data?.families.forEach((f) => f.categories.forEach((c) => map.set(c.id, c.name)))
    locations.data?.locations.forEach((l) => map.set(l.id, l.name))
    return map
  }, [categories.data, locations.data])

  const active: { key: string; value: string; label: string }[] = [
    ...filters.categories.map((id) => ({
      key: 'categoria',
      value: id,
      label: names.get(id) ?? '…',
    })),
    ...filters.locations.map((id) => ({ key: 'local', value: id, label: names.get(id) ?? '…' })),
    ...(filters.participants
      ? [{ key: 'criancas', value: '', label: `${filters.participants} crianças` }]
      : []),
    ...(filters.duration ? [{ key: 'minutos', value: '', label: `${filters.duration} min` }] : []),
    ...(filters.noMaterials
      ? [{ key: 'sem-material', value: '', label: 'Não é preciso material' }]
      : []),
  ]

  function search(event: FormEvent) {
    event.preventDefault()
    let next = withValue(params, 'q', queryDraft.trim() || undefined)
    if (!queryDraft.trim() && next.get('ordem') === 'relevancia')
      next = withValue(next, 'ordem', undefined)
    setParams(next)
  }

  function removeActive(key: string, value: string) {
    setParams(value ? toggled(params, key, value) : withValue(params, key, undefined))
  }

  function clearFilters() {
    setParams(new URLSearchParams(filters.query ? { q: filters.query } : {}))
  }

  const rail = (
    <>
      {categories.data?.families.map((family) => (
        <fieldset key={family.id} className="rail-group">
          <legend>{family.name}</legend>
          <div className="rail-chips">
            {family.categories.map((category) => (
              <button
                key={category.id}
                type="button"
                className="chip"
                aria-pressed={filters.categories.includes(category.id)}
                onClick={() => setParams(toggled(params, 'categoria', category.id))}
              >
                {category.name}
              </button>
            ))}
          </div>
        </fieldset>
      ))}
      {locations.data && locations.data.locations.length > 0 && (
        <fieldset className="rail-group">
          <legend>Onde</legend>
          <div className="rail-chips">
            {locations.data.locations.map((location) => (
              <button
                key={location.id}
                type="button"
                className="chip"
                aria-pressed={filters.locations.includes(location.id)}
                onClick={() => setParams(toggled(params, 'local', location.id))}
              >
                {location.name}
              </button>
            ))}
          </div>
        </fieldset>
      )}
      <fieldset className="rail-group">
        <legend>Material</legend>
        <div className="rail-chips">
          <button
            type="button"
            className="chip"
            aria-pressed={!!filters.noMaterials}
            onClick={() =>
              setParams(withValue(params, 'sem-material', filters.noMaterials ? undefined : '1'))
            }
          >
            Não é preciso material
          </button>
        </div>
      </fieldset>
      <NumberFilter
        id="filter-kids"
        label="Quantas crianças"
        unit="crianças"
        presets={[10, 15, 20, 30]}
        value={filters.participants}
        onCommit={(n) => setParams(withValue(params, 'criancas', n ? String(n) : undefined))}
      />
      <NumberFilter
        id="filter-minutes"
        label="Quanto tempo tens"
        unit="min"
        presets={[10, 20, 30, 45]}
        value={filters.duration}
        onCommit={(n) => setParams(withValue(params, 'minutos', n ? String(n) : undefined))}
      />
    </>
  )

  return (
    <div className="library">
      <aside className="rail" aria-label="Filtros">
        <div className="rail-body">{rail}</div>
      </aside>

      <section className="results" aria-labelledby="library-title">
        <div className="results-head">
          <h1 id="library-title">Jogos</h1>
          <form role="search" className="search" onSubmit={search}>
            <label htmlFor="search" className="visually-hidden">
              Procurar jogos
            </label>
            <input
              id="search"
              className="input"
              type="search"
              placeholder="Procurar jogos"
              value={queryDraft}
              onChange={(e) => setQueryDraft(e.target.value)}
            />
            <button className="button" type="submit">
              Procurar
            </button>
          </form>
        </div>

        <details className="rail-mobile">
          <summary className="button">Filtros{active.length > 0 && ` (${active.length})`}</summary>
          <div className="rail-body">{rail}</div>
        </details>

        <div className="results-bar">
          {active.length > 0 && (
            <ul className="active-filters" aria-label="Filtros ativos">
              {active.map((a) => (
                <li key={a.key + a.value}>
                  <button
                    type="button"
                    className="chip"
                    aria-pressed="true"
                    onClick={() => removeActive(a.key, a.value)}
                  >
                    {a.label}
                    <span aria-hidden="true">✕</span>
                    <span className="visually-hidden">, retirar filtro</span>
                  </button>
                </li>
              ))}
              <li>
                <button type="button" className="button quiet" onClick={clearFilters}>
                  Limpar filtros
                </button>
              </li>
            </ul>
          )}
          <div className="sort">
            <label htmlFor="sort">Ordenar</label>
            <select
              id="sort"
              className="input"
              value={filters.sort}
              onChange={(e) =>
                setParams(withValue(params, 'ordem', sortToUrl[e.target.value as SortOrder]))
              }
            >
              {filters.query && <option value="relevance">Mais relevantes</option>}
              <option value="newest">Mais recentes</option>
              <option value="title">Nome, de A a Z</option>
              <option value="duration">Mais curtos primeiro</option>
            </select>
          </div>
        </div>

        {games.isError && (
          <p className="error-text" role="alert">
            Não foi possível carregar os jogos. Atualiza a página para tentar outra vez.
          </p>
        )}

        {games.isSuccess && list.length === 0 && !games.hasNextPage && (
          <div className="empty">
            <h2>Nenhum jogo encaixa nestes filtros</h2>
            <p>Tira um ou dois filtros, ou procura por outra palavra.</p>
            {active.length > 0 && (
              <button type="button" className="button" onClick={clearFilters}>
                Limpar filtros
              </button>
            )}
          </div>
        )}

        <ul className="cards" aria-busy={games.isPending}>
          {list.map((game) => (
            <GameCard key={game.id} game={game} search={params.toString()} />
          ))}
        </ul>

        {games.hasNextPage && (
          <button
            type="button"
            className="button more"
            onClick={() => games.fetchNextPage()}
            disabled={games.isFetchingNextPage}
          >
            {games.isFetchingNextPage ? 'A carregar…' : 'Mostrar mais jogos'}
          </button>
        )}
      </section>
    </div>
  )
}
