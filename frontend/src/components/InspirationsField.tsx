import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { api } from '../api'

export interface Inspiration {
  id: string
  title: string
}

export function InspirationsField({
  gameId,
  value,
  onChange,
}: {
  gameId: string | null
  value: Inspiration[]
  onChange: (value: Inspiration[]) => void
}) {
  const [draft, setDraft] = useState('')
  const [query, setQuery] = useState('')

  const results = useQuery({
    queryKey: ['inspiration-search', query],
    queryFn: () => api.games({ query, categories: [], locations: [], sort: 'relevance' }),
    enabled: query !== '',
  })

  const taken = new Set([gameId, ...value.map((v) => v.id)])
  const found = (results.data?.games ?? []).filter(
    (g) => g.original_id === null && !taken.has(g.id),
  )

  function search() {
    setQuery(draft.trim())
  }

  return (
    <fieldset className="step-group inspirations">
      <legend>Este jogo veio de</legend>
      <p className="hint">Os jogos em que te inspiraste ficam creditados na página deste.</p>
      {value.length > 0 && (
        <ul className="inspiration-rows">
          {value.map((v) => (
            <li key={v.id}>
              <span>{v.title}</span>
              <button
                type="button"
                className="button quiet"
                aria-label={`Remover ${v.title}`}
                onClick={() => onChange(value.filter((x) => x.id !== v.id))}
              >
                Remover
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="inspiration-search" role="search">
        <input
          aria-label="Procurar um jogo de inspiração"
          className="input"
          type="search"
          placeholder="Nome ou palavra do jogo"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={(e) => {
            if (e.key !== 'Enter') return
            e.preventDefault()
            search()
          }}
        />
        <button type="button" className="button" onClick={search}>
          Procurar
        </button>
      </div>
      {results.isError && (
        <p className="error-text" role="alert">
          Não foi possível procurar. Tenta outra vez.
        </p>
      )}
      {query !== '' && results.isSuccess && found.length === 0 && (
        <p className="hint">Nenhum outro jogo com essa palavra.</p>
      )}
      {found.length > 0 && (
        <ul className="inspiration-rows">
          {found.map((g) => (
            <li key={g.id}>
              <span>{g.title}</span>
              <button
                type="button"
                className="button"
                aria-label={`Juntar ${g.title}`}
                onClick={() => onChange([...value, { id: g.id, title: g.title }])}
              >
                Juntar
              </button>
            </li>
          ))}
        </ul>
      )}
    </fieldset>
  )
}
