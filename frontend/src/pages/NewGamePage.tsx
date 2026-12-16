import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useMutation, useQuery } from '@tanstack/react-query'
import { ApiError, api } from '../api'
import './NewGamePage.css'

export function NewGamePage() {
  const navigate = useNavigate()
  const [queryDraft, setQueryDraft] = useState('')
  const [query, setQuery] = useState('')
  const [text, setText] = useState('')

  const results = useQuery({
    queryKey: ['door-search', query],
    queryFn: () => api.games({ query, categories: [], locations: [], sort: 'relevance' }),
    enabled: query !== '',
  })

  const duplicate = useMutation({
    mutationFn: api.duplicateGame,
    onSuccess: (game) => navigate(`/jogos/${game.id}/editar`),
  })

  const parse = useMutation({
    mutationFn: api.parseGame,
    onSuccess: (proposal) => navigate('/jogos/novo/dados', { state: { proposal } }),
  })

  function search(event: FormEvent) {
    event.preventDefault()
    setQuery(queryDraft.trim())
  }

  function paste(event: FormEvent) {
    event.preventDefault()
    if (text.trim()) parse.mutate(text)
  }

  const games = results.data?.games ?? []

  return (
    <div className="doors">
      <h1>Novo jogo</h1>
      <p className="doors-lead">
        Escolhe por onde queres começar. Nada fica guardado até carregares em guardar.
      </p>

      <section className="door" aria-labelledby="door-existing">
        <h2 id="door-existing">Partir de um jogo existente</h2>
        <p>
          Copia um jogo da biblioteca para um rascunho teu e muda o que for preciso. É o caminho
          mais rápido.
        </p>
        <form role="search" className="door-search" onSubmit={search}>
          <label htmlFor="door-query" className="visually-hidden">
            Procurar na biblioteca
          </label>
          <input
            id="door-query"
            className="input"
            type="search"
            placeholder="Nome ou palavra do jogo"
            value={queryDraft}
            onChange={(e) => setQueryDraft(e.target.value)}
          />
          <button type="submit" className="button">
            Procurar
          </button>
        </form>
        {results.isError && (
          <p className="error-text" role="alert">
            Não foi possível procurar. Tenta outra vez.
          </p>
        )}
        {query !== '' && results.isSuccess && games.length === 0 && (
          <p>Nenhum jogo com essa palavra.</p>
        )}
        {games.length > 0 && (
          <ul className="door-results">
            {games.map((game) => (
              <li key={game.id}>
                <div>
                  <strong>{game.title}</strong>
                  {game.description && <p>{game.description}</p>}
                </div>
                <button
                  type="button"
                  className="button"
                  disabled={duplicate.isPending}
                  onClick={() => duplicate.mutate(game.id)}
                >
                  Copiar este
                </button>
              </li>
            ))}
          </ul>
        )}
        {duplicate.isError && (
          <p className="error-text" role="alert">
            {duplicate.error instanceof ApiError
              ? duplicate.error.message
              : 'Não foi possível copiar o jogo.'}
          </p>
        )}
      </section>

      <section className="door" aria-labelledby="door-paste">
        <h2 id="door-paste">Colar texto</h2>
        <p>
          Já escreveste o jogo noutro sítio? Cola-o aqui e o título, a duração, o grupo e o material
          são preenchidos por ti. Podes corrigir tudo antes de guardar.
        </p>
        <form onSubmit={paste}>
          <div className="field">
            <label htmlFor="door-text">Texto do jogo</label>
            <textarea
              id="door-text"
              className="input door-text"
              rows={6}
              value={text}
              onChange={(e) => setText(e.target.value)}
            />
          </div>
          <button type="submit" className="button" disabled={!text.trim() || parse.isPending}>
            Preencher a partir do texto
          </button>
          {parse.isError && (
            <p className="error-text" role="alert">
              {parse.error instanceof ApiError
                ? parse.error.message
                : 'Não foi possível ler o texto.'}
            </p>
          )}
        </form>
      </section>

      <section className="door" aria-labelledby="door-blank">
        <h2 id="door-blank">Começar do zero</h2>
        <p>Preenches os dados do jogo à mão.</p>
        <Link to="/jogos/novo/dados" className="button">
          Começar em branco
        </Link>
      </section>
    </div>
  )
}
