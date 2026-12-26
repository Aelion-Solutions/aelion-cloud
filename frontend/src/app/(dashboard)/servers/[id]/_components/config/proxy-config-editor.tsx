'use client'

import { useEffect, useMemo, useState } from 'react'
import { getPrimaryConfigFile } from '@aelion/shared'
import { toast } from 'sonner'
import {
  mergeBungeeImportant,
  mergeVelocityImportant,
  parseBungeeImportant,
  parseVelocityImportant,
  type BungeeImportantValues,
  type VelocityImportantValues,
} from '@/lib/server-config'
import {
  ConfigActionBar,
  ConfigFileNotices,
  RawEditorPanel,
  useServerConfigFile,
} from './config-file-helpers'
import { BungeeConfigForm } from './bungee-config-form'
import { VelocityConfigForm } from './velocity-config-form'

interface ProxyConfigEditorProps {
  serverId: string
  software: string
  isRunning?: boolean
  editMode: 'form' | 'raw'
}

export function ProxyConfigEditor({
  serverId,
  software,
  isRunning,
  editMode,
}: ProxyConfigEditorProps) {
  const soft = software.toLowerCase()
  const isVelocity = soft === 'velocity'
  const filename = getPrimaryConfigFile(soft)
  const file = useServerConfigFile({ serverId, path: filename })
  const [rawDraft, setRawDraft] = useState('')
  const [baselineRaw, setBaselineRaw] = useState('')
  const [velocityDraft, setVelocityDraft] = useState<VelocityImportantValues>(() =>
    parseVelocityImportant(''),
  )
  const [baselineVelocity, setBaselineVelocity] = useState<VelocityImportantValues>(() =>
    parseVelocityImportant(''),
  )
  const [bungeeDraft, setBungeeDraft] = useState<BungeeImportantValues>(() =>
    parseBungeeImportant(''),
  )
  const [baselineBungee, setBaselineBungee] = useState<BungeeImportantValues>(() =>
    parseBungeeImportant(''),
  )

  useEffect(() => {
    if (file.loading) return
    setRawDraft(file.rawContent)
    setBaselineRaw(file.rawContent)
    if (isVelocity) {
      const parsed = parseVelocityImportant(file.rawContent)
      setVelocityDraft(parsed)
      setBaselineVelocity(parsed)
    } else {
      const parsed = parseBungeeImportant(file.rawContent)
      setBungeeDraft(parsed)
      setBaselineBungee(parsed)
    }
  }, [file.rawContent, file.loading, isVelocity])

  const dirty = useMemo(() => {
    if (editMode === 'raw') return rawDraft !== baselineRaw
    if (isVelocity) {
      return (Object.keys(velocityDraft) as (keyof VelocityImportantValues)[]).some(
        (key) => velocityDraft[key] !== baselineVelocity[key],
      )
    }
    return (Object.keys(bungeeDraft) as (keyof BungeeImportantValues)[]).some(
      (key) => bungeeDraft[key] !== baselineBungee[key],
    )
  }, [
    editMode,
    rawDraft,
    baselineRaw,
    isVelocity,
    velocityDraft,
    baselineVelocity,
    bungeeDraft,
    baselineBungee,
  ])

  const handleReset = () => {
    setRawDraft(baselineRaw)
    setVelocityDraft(baselineVelocity)
    setBungeeDraft(baselineBungee)
  }

  const handleSave = async () => {
    if (editMode === 'raw') {
      const ok = await file.save(rawDraft)
      if (ok) {
        setBaselineRaw(rawDraft)
        if (isVelocity) {
          const parsed = parseVelocityImportant(rawDraft)
          setVelocityDraft(parsed)
          setBaselineVelocity(parsed)
        } else {
          const parsed = parseBungeeImportant(rawDraft)
          setBungeeDraft(parsed)
          setBaselineBungee(parsed)
        }
      }
      return
    }

    try {
      const next = isVelocity
        ? mergeVelocityImportant(baselineRaw, velocityDraft)
        : mergeBungeeImportant(baselineRaw, bungeeDraft)
      const ok = await file.save(next)
      if (ok) {
        setRawDraft(next)
        setBaselineRaw(next)
        if (isVelocity) setBaselineVelocity(velocityDraft)
        else setBaselineBungee(bungeeDraft)
      }
    } catch (error: unknown) {
      toast.error(error instanceof Error ? error.message : 'Failed to apply form changes')
    }
  }

  if (file.loading) {
    return (
      <p className="py-8 text-[0.8125rem] text-[var(--ae-text-muted)]">Loading {filename}</p>
    )
  }

  if (file.error) {
    return <p className="py-8 text-[0.8125rem] text-[var(--ae-status-fault)]">{file.error}</p>
  }

  return (
    <div className="space-y-4">
      <ConfigFileNotices
        existed={file.existed}
        filename={filename}
        isRunning={isRunning}
      />

      {editMode === 'raw' ? (
        <RawEditorPanel content={rawDraft} onContentChange={setRawDraft} filename={filename} />
      ) : isVelocity ? (
        <VelocityConfigForm draft={velocityDraft} onChange={setVelocityDraft} />
      ) : (
        <BungeeConfigForm draft={bungeeDraft} onChange={setBungeeDraft} />
      )}

      <ConfigActionBar
        dirty={dirty}
        saving={file.saving}
        onReset={handleReset}
        onSave={() => void handleSave()}
      />
    </div>
  )
}
