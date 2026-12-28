import { useId } from 'react'
import { useOaCompanies } from '../api/oa'

/** Company name with suggestions from the OA index; any other name is fine too. */
export function CompanyInput({
  label = 'Company',
  value,
  onChange,
  placeholder,
}: {
  label?: string
  value: string
  onChange: (v: string) => void
  placeholder?: string
}) {
  const id = useId()
  const companies = useOaCompanies()
  return (
    <label className="field">
      <span className="field-label">{label}</span>
      <input
        type="search"
        list={id}
        maxLength={200}
        value={value}
        placeholder={placeholder}
        onChange={(e) => onChange(e.target.value)}
      />
      <datalist id={id}>
        {(companies.data ?? []).map((c) => (
          <option key={c.name} value={c.name} />
        ))}
      </datalist>
    </label>
  )
}
