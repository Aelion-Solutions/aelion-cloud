'use client'

import { useEffect, useMemo, useState } from 'react'
import { toast } from 'sonner'
import {
  getImportantPropertyValues,
  mergePropertiesContent,
  parseProperties,
  propertiesRequestsOnlineModeTrue,
  type ImportantServerPropertyKey,
} from '@/lib/server-config'
import {
  ConfigActionBar,
  ConfigFileNotices,
  RawEditorPanel,
  useServerConfigFile,
} from './config-file-helpers'
import { PROPERTY_SECTIONS, PropertyField } from './property-field'

interface PropertiesEditorProps {
  serverId: string
  isRunning?: boolean
  behindProxy?: boolean
  editMode: 'form' | 'raw'
}

export function PropertiesEditor({
  serverId,
  isRunning,
  behindProxy = false,
  editMode,
}: PropertiesEditorProps) {
  const file = useServerConfigFile({ serverId, path: 'server.properties' })
  const [draft, setDraft] = useState<Record<ImportantServerPropertyKey, string>>(() =>
    getImportantPropertyValues({}),
  )
  const [baselineDraft, setBaselineDraft] = useState<Record<ImportantServerPropertyKey, string>>(
    () => getImportantPropertyValues({}),
  )
  const [rawDraft, setRawDraft] = useState('')
  const [baselineRaw, setBaselineRaw] = useState('')

  useEffect(() => {
    if (file.loading) return
    const values = getImportantPropertyValues(parseProperties(file.rawContent))
    if (behindProxy) {
      values['online-mode'] = 'false'
    }
    setDraft(values)
    setBaselineDraft(values)
    setRawDraft(file.rawContent)
    setBaselineRaw(file.rawContent)
  }, [file.rawContent, file.loading, behindProxy])

  const dirty = useMemo(() => {
    if (editMode === 'raw') return rawDraft !== baselineRaw
    return (Object.keys(draft) as ImportantServerPropertyKey[]).some(
      (key) => draft[key] !== baselineDraft[key],
    )
  }, [editMode, rawDraft, baselineRaw, draft, baselineDraft])

  const setField = (key: ImportantServerPropertyKey, value: string) => {
    if (key === 'online-mode' && behindProxy && value === 'true') {
      toast.error('online-mode must stay false while this server is behind a proxy')
      return
    }
    setDraft((prev) => ({ ...prev, [key]: value }))
  }

  const assertOnlineModeAllowed = (content: string): boolean => {
    if (behindProxy && propertiesRequestsOnlineModeTrue(content)) {
      toast.error(
        'Cannot set online-mode=true while this server is behind a proxy. Detach it from the proxy first.',
      )
      return false
    }
    return true
  }

  const handleReset = () => {
    setDraft(baselineDraft)
    setRawDraft(baselineRaw)
  }

  const handleSave = async () => {
    if (editMode === 'raw') {
      if (!assertOnlineModeAllowed(rawDraft)) return
      const ok = await file.save(rawDraft)
      if (ok) {
        const values = getImportantPropertyValues(parseProperties(rawDraft))
        if (behindProxy) values['online-mode'] = 'false'
        setDraft(values)
        setBaselineDraft(values)
        setBaselineRaw(rawDraft)
      }
      return
    }

    const edits = behindProxy ? { ...draft, 'online-mode': 'false' } : draft
    const next = mergePropertiesContent(baselineRaw, edits)
    if (!assertOnlineModeAllowed(next)) return
    const ok = await file.save(next)
    if (ok) {
      setRawDraft(next)
      setBaselineRaw(next)
      setBaselineDraft(edits)
      setDraft(edits)
    }
  }

  if (file.loading) {
    return (
      <p className="py-8 text-[0.8125rem] text-[var(--ae-text-muted)]">
        Loading server.properties
      </p>
    )
  }

  if (file.error) {
    return <p className="py-8 text-[0.8125rem] text-[var(--ae-status-fault)]">{file.error}</p>
  }

  return (
    <div className="space-y-4">
      <ConfigFileNotices
        existed={file.existed}
        filename="server.properties"
        extra={
          behindProxy ? 'Behind a proxy - online-mode stays false until you detach' : undefined
        }
      />

      {editMode === 'raw' ? (
        <RawEditorPanel
          content={rawDraft}
          onContentChange={setRawDraft}
          filename="server.properties"
        />
      ) : (
        <div className="space-y-6">
          {PROPERTY_SECTIONS.map((section) => (
            <section key={section.id} className="space-y-3">
              <div className="border-b border-[var(--ae-border-subtle)] pb-1.5">
                <h3 className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
                  {section.title}
                </h3>
              </div>

              <div className="space-y-2.5">
                {section.keys.map((key) => (
                  <PropertyField
                    key={key}
                    fieldKey={key}
                    value={draft[key]}
                    behindProxy={behindProxy}
                    onChange={setField}
                  />
                ))}
              </div>
            </section>
          ))}
        </div>
      )}

      <ConfigActionBar
        dirty={dirty}
        saving={file.saving}
        isRunning={isRunning}
        onReset={handleReset}
        onSave={() => void handleSave()}
      />
    </div>
  )
}
