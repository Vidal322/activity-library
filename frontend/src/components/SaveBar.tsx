import { Link } from 'react-router-dom'

export function SaveBar({
  published,
  pending,
  onSave,
  cancelTo,
  problems,
}: {
  published: boolean
  pending: boolean
  onSave: (publish: boolean) => void
  cancelTo: string
  problems: string[]
}) {
  return (
    <>
      {problems.length > 0 && (
        <ul className="rules-problems error-text" role="alert">
          {problems.map((p) => (
            <li key={p}>{p}</li>
          ))}
        </ul>
      )}
      <div className="rules-actions">
        {published ? (
          <button
            type="button"
            className="button primary"
            disabled={pending}
            onClick={() => onSave(false)}
          >
            {pending ? 'A guardar…' : 'Guardar alterações'}
          </button>
        ) : (
          <>
            <button
              type="button"
              className="button primary"
              disabled={pending}
              onClick={() => onSave(true)}
            >
              {pending ? 'A guardar…' : 'Publicar'}
            </button>
            <button
              type="button"
              className="button"
              disabled={pending}
              onClick={() => onSave(false)}
            >
              Guardar rascunho
            </button>
          </>
        )}
        <Link to={cancelTo} className="button quiet">
          Cancelar
        </Link>
      </div>
    </>
  )
}
