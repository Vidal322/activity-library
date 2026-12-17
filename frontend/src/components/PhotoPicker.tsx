import { useId, useRef, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { api } from '../api'
import { describeError } from '../lib/errors'
import './PhotoPicker.css'

interface Props {
  value: string
  onChange: (url: string) => void
  label: string
  inputRef?: (el: HTMLInputElement | null) => void
}

export function PhotoPicker({ value, onChange, label, inputRef }: Props) {
  const id = useId()
  const fileRef = useRef<HTMLInputElement>(null)
  const [pasting, setPasting] = useState(false)
  const url = value.trim()
  const shows = /^(https?:\/\/|\/)/.test(url)

  const upload = useMutation({
    mutationFn: (file: File) => api.uploadImage(file),
    onSuccess: ({ url: uploaded }) => {
      onChange(uploaded)
      setPasting(false)
    },
  })

  function picked(files: FileList | null) {
    const file = files?.[0]
    if (file) upload.mutate(file)
    if (fileRef.current) fileRef.current.value = ''
  }

  return (
    <div className="photo-picker">
      <span className="photo-label">{label}</span>
      {shows && <img className="photo-preview" src={url} alt="" />}
      <div className="photo-actions">
        <input
          ref={fileRef}
          id={`${id}-file`}
          className="photo-file"
          type="file"
          accept="image/jpeg,image/png,image/webp"
          tabIndex={-1}
          onChange={(e) => picked(e.target.files)}
        />
        <button
          type="button"
          className="button"
          disabled={upload.isPending}
          onClick={() => fileRef.current?.click()}
        >
          {upload.isPending ? 'A enviar…' : shows ? 'Trocar foto' : 'Escolher foto'}
        </button>
        {shows && (
          <button type="button" className="button quiet" onClick={() => onChange('')}>
            Retirar foto
          </button>
        )}
        <button
          type="button"
          className="button quiet"
          aria-expanded={pasting}
          aria-controls={`${id}-url`}
          onClick={() => setPasting(!pasting)}
        >
          ou colar um endereço
        </button>
      </div>
      {upload.isError && (
        <p className="error-text" role="alert">
          {describeError(upload.error)}
        </p>
      )}
      {pasting && (
        <input
          id={`${id}-url`}
          ref={inputRef}
          className="input"
          inputMode="url"
          placeholder="https://"
          aria-label={`${label}: endereço`}
          value={value}
          onChange={(e) => onChange(e.target.value)}
        />
      )}
    </div>
  )
}
