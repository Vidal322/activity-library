import type { Material } from '../api'
import type { MaterialRow } from '../lib/materialsText'

export function MaterialsField({
  id,
  label,
  hint,
  value,
  rows,
  known,
  disabled,
  onChange,
}: {
  id: string
  label: string
  hint: string
  value: string
  rows: MaterialRow[]
  known: Material[] | undefined
  disabled?: boolean
  onChange: (value: string) => void
}) {
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <textarea
        id={id}
        className="input step-textarea"
        rows={2}
        disabled={disabled}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
      <p className="hint">{hint}</p>
      {!disabled && rows.length > 0 && (
        <ul className="material-rows" aria-label="Material reconhecido">
          {rows.map((row, i) => (
            <li key={i}>
              <span className="material-qty">
                {row.quantityPerParticipant > 0 ? row.quantityPerParticipant : row.quantityBase}
              </span>
              <span className="material-name">{row.name}</span>
              {row.quantityPerParticipant > 0 && <span className="pill">por criança</span>}
              {row.optional && <span className="pill">opcional</span>}
              {!row.materialId && known && <span className="pill pill-new">novo material</span>}
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
